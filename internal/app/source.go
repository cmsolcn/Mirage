package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/fetch"
	"github.com/cmsolcn/mirage/internal/merge"
	"github.com/cmsolcn/mirage/internal/model"
	"github.com/cmsolcn/mirage/internal/subconv"
)

// prepareSource 执行“拉取（仅 http(s) URL）→ 规范化（Clash/base64/明文 URI）→
// 追加 source.nodes”，返回 Clash YAML 字节、fetch 元数据与警告。
//
// 失败语义：
//   - HTTP 拉取失败保持 fetch 原有分类（持久错误 69 / 临时错误 75），不会退化为只用 nodes；
//   - 内容无法识别/节点 URI 非法/超过上限 → 包装为 ErrUpstream（69），live 不变；
//   - inline 节点源（source.url 为节点 URI，或仅 source.nodes）跳过 HTTP 拉取，
//     Metadata 状态码为 0、ReceivedBytes 为内联文本字节数。
func prepareSource(ctx context.Context, src model.Source, httpClient fetch.Doer) ([]byte, fetch.Metadata, []string, error) {
	rawURL := strings.TrimSpace(src.URL)
	nodesText := joinNodeURIs(src.Nodes)

	if rawURL == "" || subconv.IsNodeURI(rawURL) {
		parts := make([]string, 0, len(src.Nodes)+1)
		if rawURL != "" {
			parts = append(parts, rawURL)
		}
		for _, raw := range src.Nodes {
			if node := strings.TrimSpace(raw); node != "" {
				parts = append(parts, node)
			}
		}
		if len(parts) == 0 {
			return nil, fetch.Metadata{}, nil, fmt.Errorf("%w: 未配置 source.url 或 source.nodes", ErrUpstream)
		}
		inline := []byte(strings.Join(parts, "\n"))
		norm, err := subconv.Normalize(inline)
		if err != nil {
			return nil, fetch.Metadata{}, nil, fmt.Errorf("%w: %v", ErrUpstream, err)
		}
		warns := make([]string, 0, len(norm.Warnings)+1)
		if rawURL != "" {
			warns = append(warns, "source.url 为节点 URI，已跳过 HTTP 拉取")
		} else {
			warns = append(warns, "仅配置 source.nodes，已跳过 HTTP 拉取")
		}
		warns = append(warns, norm.Warnings...)
		content, extraWarns, xerr := applyExtraProxies(norm.Content, src.ExtraProxiesFile)
		if xerr != nil {
			return nil, fetch.Metadata{}, nil, xerr
		}
		warns = append(warns, extraWarns...)
		meta := fetch.Metadata{ReceivedBytes: int64(len(inline))}
		return content, meta, warns, nil
	}

	raw, err := fetch.Fetch(ctx, fetch.Options{
		URL:       src.URL,
		UserAgent: src.UserAgent,
		Timeout:   time.Duration(src.Timeout),
		Retries:   src.Retries,
		Client:    httpClient,
	})
	if err != nil {
		return nil, fetch.Metadata{}, nil, err
	}
	norm, err := subconv.Normalize(raw.Body)
	if err != nil {
		return nil, fetch.Metadata{}, nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	content := norm.Content
	warns := append([]string(nil), norm.Warnings...)
	if len(src.Nodes) > 0 {
		appended, _, appendWarns, aerr := subconv.AppendNodes(content, []byte(nodesText))
		if aerr != nil {
			return nil, fetch.Metadata{}, nil, fmt.Errorf("%w: %v", ErrUpstream, aerr)
		}
		content = appended
		warns = append(warns, appendWarns...)
	}
	content, extraWarns, xerr := applyExtraProxies(content, src.ExtraProxiesFile)
	if xerr != nil {
		return nil, fetch.Metadata{}, nil, xerr
	}
	warns = append(warns, extraWarns...)
	return content, raw.Metadata, warns, nil
}

// maxExtraProxiesBytes 是面板额外节点文件的大小上限。
const maxExtraProxiesBytes = 8 << 20

// applyExtraProxies 把面板管理的额外节点（source.extra_proxies_file）追加进规范化后的配置。
//
// 语义：
//   - 未配置、文件不存在或为空：原样返回（保持 Clash 输入字节不变）；
//   - 按节点 name 去重：基础配置已存在的同名节点跳过，额外文件内重名也跳过；
//   - 仅当确有追加时重新渲染；节点名/凭据/URI 不进入错误或警告文本。
//   - 失败返回 ErrUpstream（同步退出 69），不触碰 live。
func applyExtraProxies(content []byte, path string) ([]byte, []string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return content, nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return content, nil, nil
		}
		return nil, nil, fmt.Errorf("%w: 无法读取 source.extra_proxies_file", ErrUpstream)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return content, nil, nil
	}
	if len(raw) > maxExtraProxiesBytes {
		return nil, nil, fmt.Errorf("%w: source.extra_proxies_file 超过 %d 字节上限", ErrUpstream, maxExtraProxiesBytes)
	}
	var extra struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(raw, &extra); err != nil {
		return nil, nil, fmt.Errorf("%w: source.extra_proxies_file 不是合法 YAML", ErrUpstream)
	}
	if len(extra.Proxies) == 0 {
		return content, nil, nil
	}
	base, err := merge.Parse(content)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	proxies, ok := base["proxies"].([]any)
	if !ok {
		return nil, nil, fmt.Errorf("%w: 基础配置缺少 proxies 列表", ErrUpstream)
	}
	names := make(map[string]bool, len(proxies)+len(extra.Proxies))
	for _, item := range proxies {
		if m, ok := item.(map[string]any); ok {
			if name, ok := m["name"].(string); ok {
				names[name] = true
			}
		}
	}
	appended := 0
	for _, proxy := range extra.Proxies {
		name, _ := proxy["name"].(string)
		typ, _ := proxy["type"].(string)
		if strings.TrimSpace(name) == "" || strings.TrimSpace(typ) == "" {
			return nil, nil, fmt.Errorf("%w: source.extra_proxies_file 含缺少 name/type 的节点", ErrUpstream)
		}
		if names[name] {
			continue
		}
		names[name] = true
		proxies = append(proxies, map[string]any(proxy))
		appended++
	}
	if appended == 0 {
		return content, nil, nil
	}
	base["proxies"] = proxies
	out, err := merge.Render(base)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: 渲染额外节点失败", ErrUpstream)
	}
	return out, []string{fmt.Sprintf("已合并面板额外节点 %d 个", appended)}, nil
}

// joinNodeURIs 拼接 source.nodes 为 URI 行文本。
func joinNodeURIs(nodes model.NodeURIList) string {
	parts := make([]string, 0, len(nodes))
	for _, raw := range nodes {
		if node := strings.TrimSpace(raw); node != "" {
			parts = append(parts, node)
		}
	}
	return strings.Join(parts, "\n")
}

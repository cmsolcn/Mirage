package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/fetch"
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
		meta := fetch.Metadata{ReceivedBytes: int64(len(inline))}
		return norm.Content, meta, warns, nil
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
	return content, raw.Metadata, warns, nil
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

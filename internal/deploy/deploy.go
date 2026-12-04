// Package deploy 负责把候选配置下发到运行中的 mihomo：controller 热重载、
// 重载后探测，以及失败时用 last-good 自动回滚。
//
// 设计依据：docs/design.md §7.1 步骤 10–11、§8.2（自动回滚）、§9.3（探测）。
// 所有外部副作用（HTTP）都可通过 Doer 注入，测试使用 httptest。
package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/fsutil"
)

// ErrReload 表示 controller 热重载失败（HTTP 非 204 / 超时 / 连接失败）。
var ErrReload = errors.New("热重载失败")

// ErrProbe 表示重载后的健康探测失败。
var ErrProbe = errors.New("重载后探测失败")

// ErrRollback 表示用 last-good 回滚失败。
var ErrRollback = errors.New("回滚失败")

// maxResponseBody 限制读取 controller 响应体的大小（错误信息截断用）。
const maxResponseBody = 4 << 10

// Doer 是 HTTP 客户端接口（http.Client 满足；测试可注入）。
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Controller 是 mihomo controller API 客户端。
type Controller struct {
	Address string // 原始地址（host:port 或 scheme://host:port），写入 state.json
	BaseURL string
	Secret  string
	Client  Doer
	Timeout time.Duration
}

// NewController 创建 controller 客户端；address 不带 scheme 时默认 http://。
func NewController(address, secret string, client Doer, timeout time.Duration) *Controller {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	base := strings.TrimRight(address, "/")
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	return &Controller{Address: address, BaseURL: base, Secret: secret, Client: client, Timeout: timeout}
}

// Reload 原子下发配置：PUT /configs?force=true，body {"path": livePath}，期望 204（design §7.1 步骤 10）。
func (c *Controller) Reload(ctx context.Context, livePath string) error {
	body, err := json.Marshal(map[string]string{"path": livePath})
	if err != nil {
		return fmt.Errorf("%w: 编码请求: %v", ErrReload, err)
	}
	status, data, err := c.do(ctx, http.MethodPut, "/configs?force=true", body)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrReload, err)
	}
	if status != http.StatusNoContent {
		return fmt.Errorf("%w: controller 返回 HTTP %d: %s", ErrReload, status, summarize(data))
	}
	return nil
}

// Version 调用 GET /version 做健康探测，返回内核版本（design §9.3）。
func (c *Controller) Version(ctx context.Context) (string, error) {
	status, data, err := c.do(ctx, http.MethodGet, "/version", nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrProbe, err)
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("%w: /version 返回 HTTP %d: %s", ErrProbe, status, summarize(data))
	}
	var v struct {
		Meta    bool   `json:"meta"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return "", fmt.Errorf("%w: 解析 /version 响应: %v", ErrProbe, err)
	}
	if v.Version == "" {
		return "", fmt.Errorf("%w: /version 响应缺少 version 字段", ErrProbe)
	}
	return v.Version, nil
}

// do 发送请求并返回状态码与（截断的）响应体；网络错误/超时原样返回供上层包装。
func (c *Controller) do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	return resp.StatusCode, data, nil
}

// ProbeConnectivity 经代理发 GET 探测（design §9.3，默认关闭）。
func ProbeConnectivity(ctx context.Context, target string, client Doer) error {
	if client == nil {
		return fmt.Errorf("%w: 未配置探测客户端", ErrProbe)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("%w: 构造探测请求: %v", ErrProbe, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: 连通性探测请求失败: %v", ErrProbe, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBody))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%w: 连通性探测返回 HTTP %d", ErrProbe, resp.StatusCode)
	}
	return nil
}

// NewProxyClient 构造经 mixed-port 的 HTTP 探测客户端。
func NewProxyClient(proxyAddress string, timeout time.Duration) Doer {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	proxyURL, err := url.Parse("http://" + proxyAddress)
	if err != nil {
		return &http.Client{Timeout: timeout}
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(proxyURL),
			DisableKeepAlives: true,
		},
	}
}

// Rollback 用 last-good 恢复 live 并再次热重载（design §8.2 步骤 1–5）。
// 注意：不重复跑内核校验，因为 last-good 是曾经被内核接受过的配置。
func Rollback(ctx context.Context, ctrl *Controller, livePath, lastGoodPath string, opts fsutil.Options) error {
	data, err := os.ReadFile(lastGoodPath)
	if err != nil {
		return fmt.Errorf("%w: 读取 last-good（%s）: %v", ErrRollback, lastGoodPath, err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc) == 0 {
		return fmt.Errorf("%w: last-good 不是可解析的非空 YAML: %v", ErrRollback, err)
	}

	tmp, err := fsutil.WriteTemp(livePath, data)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRollback, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := fsutil.Commit(tmp, livePath, opts); err != nil {
		return fmt.Errorf("%w: 写回 live: %v", ErrRollback, err)
	}
	committed = true

	if err := ctrl.Reload(ctx, livePath); err != nil {
		return fmt.Errorf("%w: 回滚后重载失败: %v", ErrRollback, err)
	}
	return nil
}

// summarize 把响应体压成单行摘要，避免日志里出现多行/超长内容。
func summarize(data []byte) string {
	text := strings.Join(strings.Fields(string(data)), " ")
	if text == "" {
		return "(空响应体)"
	}
	const limit = 200
	if len(text) > limit {
		text = text[:limit] + "…"
	}
	return text
}

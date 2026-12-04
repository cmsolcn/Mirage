// Package fetch 通过 HTTP 拉取订阅原始内容，只返回字节与元数据，
// 不解析业务模型（解析与合并分别属于 internal/app 与 internal/merge）。
//
// 失败分类遵循 docs/design.md §7.2：
//   - 永久失败（Permanent）：401/403/404、内容非 YAML/HTML、响应体超限等，映射退出码 69；
//   - 临时失败（Temporary）：连接超时/DNS/TLS 握手/5xx，已按 retries 重试仍失败，映射退出码 75。
//
// 错误信息中的 URL 一律经 log.RedactURL 脱敏，绝不携带 sub-id/token。
package fetch

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/log"
)

// MaxBodyBytes 是订阅响应体上限（3 MiB），与 docs/design.md §7.1 步骤 1 一致。
const MaxBodyBytes = 3 << 20

const (
	defaultTimeout = 20 * time.Second
	defaultBackoff = 500 * time.Millisecond
)

// ErrorKind 表示拉取失败的重试语义。
type ErrorKind int

const (
	// Permanent 表示重试无意义（认证失败/路径错误/内容不可用）。
	Permanent ErrorKind = iota
	// Temporary 表示网络抖动或上游 5xx，重试耗尽后仍失败。
	Temporary
)

// Error 是拉取失败的结构化错误；Message 与 Err 均已脱敏。
type Error struct {
	Kind    ErrorKind
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

// Unwrap 支持 errors.Is/As 判断底层错误。
func (e *Error) Unwrap() error { return e.Err }

// Metadata 是订阅响应的可观测元数据（不含密钥）。
type Metadata struct {
	StatusCode                 int
	ContentType                string
	ProfileUpdateIntervalHours int    // 响应头缺失或非法时为 0
	SubscriptionUserinfo       string // 原始响应头值，供 status 展示流量/到期
	ReceivedBytes              int64
}

// Result 是一次成功拉取的结果。
type Result struct {
	Body     []byte
	Metadata Metadata
}

// Doer 是 http.Client 的最小接口，便于测试注入；*http.Client 满足该接口。
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Options 描述一次订阅拉取。
type Options struct {
	URL       string
	UserAgent string
	Timeout   time.Duration // 单次请求的总超时（连接+读取），<=0 时用 20s
	Retries   int           // 仅对网络错误/5xx 重试的次数（0 表示不重试）
	Backoff   time.Duration // 重试间隔，<=0 时用 500ms
	Client    Doer          // 为 nil 时使用 http.DefaultClient
}

// Fetch 拉取订阅：GET → 校验状态码/大小/内容形态 → 提取元数据。
// 网络错误与 5xx 会按 Options.Retries 重试，其余错误立即返回。
func Fetch(ctx context.Context, opts Options) (*Result, error) {
	if strings.TrimSpace(opts.URL) == "" {
		return nil, &Error{Kind: Permanent, Message: "订阅 URL 为空"}
	}
	display := log.RedactURL(opts.URL)
	if _, err := url.Parse(opts.URL); err != nil {
		return nil, &Error{Kind: Permanent, Message: "订阅 URL 无法解析", Err: err}
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	backoff := opts.Backoff
	if backoff <= 0 {
		backoff = defaultBackoff
	}
	client := opts.Client
	if client == nil {
		client = http.DefaultClient
	}

	attempts := opts.Retries + 1
	var last *Error
	for attempt := 1; attempt <= attempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return nil, &Error{Kind: Temporary, Message: "拉取订阅 " + display + " 已取消", Err: ctx.Err()}
			case <-time.After(backoff):
			}
		}
		res, ferr := fetchOnce(ctx, client, opts.URL, opts.UserAgent, timeout)
		if ferr == nil {
			return res, nil
		}
		if ferr.Kind == Permanent {
			return nil, &Error{Kind: Permanent, Message: "拉取订阅 " + display + " 失败：" + ferr.Message, Err: ferr.Err}
		}
		last = ferr
	}

	return nil, &Error{
		Kind:    Temporary,
		Message: fmt.Sprintf("拉取订阅 %s 临时失败（已重试 %d 次）：%s", display, opts.Retries, last.Message),
		Err:     last.Err,
	}
}

// fetchOnce 发起一次请求并完成内容校验。
func fetchOnce(ctx context.Context, client Doer, rawURL, userAgent string, timeout time.Duration) (*Result, *Error) {
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &Error{Kind: Permanent, Message: "构造 HTTP 请求失败", Err: stripURLError(err)}
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	req.Header.Set("Accept", "application/yaml, text/yaml, text/plain, */*")

	resp, err := client.Do(req)
	if err != nil {
		if isCertificateError(err) {
			return nil, &Error{Kind: Permanent, Message: "TLS 证书校验失败（自建面板请配置受信任证书）", Err: stripURLError(err)}
		}
		return nil, &Error{Kind: Temporary, Message: "网络错误（连接/DNS/TLS/超时）", Err: stripURLError(err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		return nil, &Error{Kind: Temporary, Message: "读取响应体失败", Err: stripURLError(err)}
	}
	if int64(len(body)) > MaxBodyBytes {
		return nil, &Error{Kind: Permanent, Message: fmt.Sprintf("响应体超过 %d MiB 上限", MaxBodyBytes>>20)}
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, &Error{Kind: Permanent, Message: "订阅响应为空"}
	}
	contentType := resp.Header.Get("Content-Type")
	if isHTML(contentType, body) {
		return nil, &Error{Kind: Permanent, Message: "上游返回 HTML 页面（订阅路径可能错误，或面板要求登录）"}
	}

	md := Metadata{
		StatusCode:           resp.StatusCode,
		ContentType:          contentType,
		SubscriptionUserinfo: resp.Header.Get("Subscription-Userinfo"),
		ReceivedBytes:        int64(len(body)),
	}
	if v := strings.TrimSpace(resp.Header.Get("Profile-Update-Interval")); v != "" {
		if n, convErr := strconv.Atoi(v); convErr == nil && n >= 0 {
			md.ProfileUpdateIntervalHours = n
		}
	}
	return &Result{Body: body, Metadata: md}, nil
}

// statusError 把非 200 状态码映射为结构化错误（docs/design.md §7.2）。
func statusError(code int) *Error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return &Error{Kind: Permanent, Message: fmt.Sprintf("HTTP %d（认证失败或订阅失效，检查 sub-id）", code)}
	case http.StatusNotFound:
		return &Error{Kind: Permanent, Message: fmt.Sprintf("HTTP %d（订阅路径不存在，检查 3x-ui subClashPath 配置）", code)}
	}
	if code >= 500 {
		return &Error{Kind: Temporary, Message: fmt.Sprintf("HTTP %d（上游服务异常）", code)}
	}
	return &Error{Kind: Permanent, Message: fmt.Sprintf("HTTP %d", code)}
}

// isHTML 判断响应是否为 HTML 页面：优先看 Content-Type，其次看内容前缀。
func isHTML(contentType string, body []byte) bool {
	if strings.Contains(strings.ToLower(contentType), "text/html") {
		return true
	}
	trimmed := bytes.ToLower(bytes.TrimSpace(body))
	return bytes.HasPrefix(trimmed, []byte("<!doctype")) || bytes.HasPrefix(trimmed, []byte("<html"))
}

// isCertificateError 判断是否为证书链/主机名校验类错误（重试无意义）。
func isCertificateError(err error) bool {
	var unknownAuthority x509.UnknownAuthorityError
	var invalidCert x509.CertificateInvalidError
	var hostname x509.HostnameError
	return errors.As(err, &unknownAuthority) || errors.As(err, &invalidCert) || errors.As(err, &hostname)
}

// stripURLError 去掉 *url.Error 外壳，避免错误文本里带出完整订阅 URL（含 sub-id）。
// *url.Error 的 Err 字段只包含底层网络错误（主机/端口层面）。
func stripURLError(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) && uerr.Err != nil {
		return uerr.Err
	}
	return err
}

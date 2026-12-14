package profiles

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/log"
)

// Doer 是 HTTP 客户端抽象（便于测试注入）。
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// FetchOptions 是远程订阅拉取参数。
type FetchOptions struct {
	Doer      Doer
	URL       string
	UserAgent string
	Timeout   time.Duration
}

// SubscriptionMeta 是订阅响应头中的非正文元数据。
type SubscriptionMeta struct {
	// Userinfo 是 Subscription-Userinfo 原始值（流量/到期，可能为空）。
	Userinfo string
	// IntervalHours 是 Profile-Update-Interval（小时），0 表示未提供。
	IntervalHours int
}

// FetchResult 是一次远程订阅拉取的结果。
type FetchResult struct {
	Body []byte
	Meta SubscriptionMeta
}

// FetchContent 拉取远程订阅内容（上限 MaxContentBytes；拒绝 HTML 响应）。
func FetchContent(ctx context.Context, opts FetchOptions) ([]byte, error) {
	res, err := FetchSubscription(ctx, opts)
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// FetchSubscription 拉取远程订阅内容并返回响应头元数据（流量/更新间隔）。
func FetchSubscription(ctx context.Context, opts FetchOptions) (*FetchResult, error) {
	if err := validateURL(opts.URL); err != nil {
		return nil, err
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}
	doer := opts.Doer
	if doer == nil {
		doer = &http.Client{Timeout: opts.Timeout}
	}
	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" {
		userAgent = "mirage/panel"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, opts.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造订阅请求: %w", err)
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/yaml, text/yaml, application/json, text/plain")
	response, err := doer.Do(request)
	if err != nil {
		return nil, fmt.Errorf("拉取订阅 %s 失败: %w", log.RedactURL(opts.URL), err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("订阅 %s 返回 HTTP %d", log.RedactURL(opts.URL), response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxContentBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取订阅内容: %w", err)
	}
	if len(body) > MaxContentBytes {
		return nil, fmt.Errorf("%w: 订阅内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, fmt.Errorf("%w: 订阅内容为空", ErrInvalid)
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html") ||
		strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "text/html") {
		return nil, fmt.Errorf("%w: 订阅返回了 HTML（检查 URL 是否有效）", ErrInvalid)
	}
	meta := SubscriptionMeta{
		Userinfo: strings.TrimSpace(response.Header.Get("Subscription-Userinfo")),
	}
	if raw := strings.TrimSpace(response.Header.Get("Profile-Update-Interval")); raw != "" {
		if hours, err := strconv.Atoi(raw); err == nil && hours > 0 {
			meta.IntervalHours = hours
		}
	}
	return &FetchResult{Body: body, Meta: meta}, nil
}

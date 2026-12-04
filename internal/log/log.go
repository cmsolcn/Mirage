// Package log 提供统一的 slog 初始化与敏感信息脱敏函数。
package log

import (
	"io"
	"log/slog"
)

// New 创建输出到 w 的文本 logger。verbose 为 true 时输出 Debug 级别。
func New(w io.Writer, verbose bool) *slog.Logger {
	level := slog.LevelInfo
	if verbose {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

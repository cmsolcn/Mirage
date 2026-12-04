// Package version 保存构建期通过 -ldflags -X 注入的版本信息。
package version

import "fmt"

var (
	// Version 是语义化版本号，例如 "0.1.0"。
	Version = "0.1.0-dev"
	// Commit 是构建对应的 git commit 短哈希。
	Commit = "none"
	// Date 是构建时间（UTC）。
	Date = "unknown"
)

// String 返回形如 "0.1.0-dev (commit abc1234, built 2026-01-01T00:00:00Z)" 的描述。
func String() string {
	return fmt.Sprintf("%s (commit %s, built %s)", Version, Commit, Date)
}

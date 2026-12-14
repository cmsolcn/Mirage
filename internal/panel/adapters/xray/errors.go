package xray

import "errors"

// ErrNotCompiled 表示当前构建未启用 xray 支持（仅 `xray` build tag 构建包含）。
var ErrNotCompiled = errors.New("此构建未包含 Xray 支持，请使用 `make build-xray`（-tags xray）构建")

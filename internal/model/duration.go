package model

import (
	"fmt"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration 表示以 Go duration 字符串（例如 "20s"、"1m30s"）书写的时长。
// 只接受非空字符串且必须大于 0；数字（如 20）视为非法输入。
type Duration time.Duration

// Duration 返回底层 time.Duration。
func (d Duration) Duration() time.Duration { return time.Duration(d) }

// String 返回 Go duration 字符串形式。
func (d Duration) String() string { return time.Duration(d).String() }

// UnmarshalYAML 实现 yaml.Unmarshaler。
func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	var s string
	if err := node.Decode(&s); err != nil {
		return fmt.Errorf("第 %d 行：时长必须是字符串（示例：20s、1m30s）: %w", node.Line, err)
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("第 %d 行：非法时长 %q（示例：20s、1m30s）: %w", node.Line, s, err)
	}
	if v <= 0 {
		return fmt.Errorf("第 %d 行：时长必须大于 0，实际为 %q", node.Line, s)
	}
	*d = Duration(v)
	return nil
}

// MarshalYAML 实现 yaml.Marshaler。
func (d Duration) MarshalYAML() (any, error) { return time.Duration(d).String(), nil }

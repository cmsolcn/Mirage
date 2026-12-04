package log

import (
	"bytes"
	"strings"
	"testing"
)

func TestNewVerboseWritesAllLevels(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, true)

	l.Debug("调试消息", "key", "value")
	l.Info("信息消息")
	l.Warn("警告消息")
	l.Error("错误消息")

	out := buf.String()
	for _, want := range []string{"DEBUG", "INFO", "WARN", "ERROR", "调试消息", "key=value"} {
		if !strings.Contains(out, want) {
			t.Errorf("输出缺少 %q，完整输出:\n%s", want, out)
		}
	}
}

func TestNewNonVerboseDropsDebug(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)

	l.Debug("调试消息")
	l.Info("信息消息")

	out := buf.String()
	if strings.Contains(out, "调试消息") {
		t.Errorf("非 verbose 不应输出 Debug，得到:\n%s", out)
	}
	if !strings.Contains(out, "信息消息") {
		t.Errorf("应输出 Info，得到:\n%s", out)
	}
}

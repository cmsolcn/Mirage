// Package config 读取并严格校验 Mirage 的三个 YAML 输入文件。
//
// 三个文件均为严格解析（未知字段报错）：sources.yaml 必需，
// overlay.yaml 与 patches.yaml 可选（不存在时对应字段为 nil）。
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/model"
)

// Set 是一次加载得到的全部输入配置。
type Set struct {
	Sources *model.Sources
	Overlay *model.Overlay // overlay.yaml 不存在时为 nil
	Patches *model.Patches // patches.yaml 不存在时为 nil
}

// LoadAll 从 dir 读取 sources.yaml（必需）、overlay.yaml 与 patches.yaml（可选）。
// 返回的 warnings 为需要提醒用户的非致命问题。
func LoadAll(dir string) (*Set, []string, error) {
	sources, warns, err := LoadSources(filepath.Join(dir, "sources.yaml"))
	if err != nil {
		return nil, nil, err
	}

	set := &Set{Sources: sources}

	overlay, ow, err := LoadOverlay(filepath.Join(dir, "overlay.yaml"))
	if err != nil {
		return nil, nil, err
	}
	set.Overlay = overlay
	warns = append(warns, ow...)

	patches, pw, err := LoadPatches(filepath.Join(dir, "patches.yaml"))
	if err != nil {
		return nil, nil, err
	}
	set.Patches = patches
	warns = append(warns, pw...)

	return set, warns, nil
}

// decodeStrict 读取 YAML 文件并严格解码到 out：未知字段报错、只允许单个文档、空文件报错。
func decodeStrict(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s: %w", path, err)
	}
	return decodeStrictBytes(path, data, out)
}

// decodeStrictBytes 同 decodeStrict，但输入为内存中的 YAML 字节。
func decodeStrictBytes(path string, data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	if err := dec.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s: 文件为空", path)
		}
		return fmt.Errorf("%s: %w", path, err)
	}

	var extra any
	err := dec.Decode(&extra)
	switch {
	case err == nil:
		return fmt.Errorf("%s: 只允许一份 YAML 文档（检测到多余内容）", path)
	case errors.Is(err, io.EOF):
		return nil
	default:
		return fmt.Errorf("%s: %w", path, err)
	}
}

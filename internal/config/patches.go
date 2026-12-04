package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/cmsolcn/mirage/internal/model"
)

// LoadPatches 解析 patches.yaml。文件不存在时返回 (nil, nil, nil)。
func LoadPatches(path string) (*model.Patches, []string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("读取 %s: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return &model.Patches{Version: 1}, nil, nil
	}

	var patches model.Patches
	if err := decodeStrictBytes(path, data, &patches); err != nil {
		return nil, nil, err
	}
	if patches.Version != 1 {
		return nil, nil, fmt.Errorf("%s: version 必须为 1（当前为 %d）", path, patches.Version)
	}

	var warns []string
	for i := range patches.Patches {
		rule := &patches.Patches[i]
		label := ruleLabel(i, *rule)

		if len(rule.Match) == 0 {
			warns = append(warns, fmt.Sprintf("补丁 %s 的 match 为空，将匹配所有节点", label))
		}
		for key, val := range rule.Match {
			pattern, ok := val.(string)
			if !ok {
				continue // 非字符串值按精确比较处理，无需预编译
			}
			if _, err := regexp.Compile(pattern); err != nil {
				return nil, nil, fmt.Errorf("%s: 补丁 %s 的 match.%s 不是合法正则: %w", path, label, key, err)
			}
		}
		for key := range rule.Set {
			if err := validatePatchPath(key); err != nil {
				return nil, nil, fmt.Errorf("%s: 补丁 %s 的 set.%s: %w", path, label, key, err)
			}
		}
		for j, delPath := range rule.Delete {
			if err := validatePatchPath(delPath); err != nil {
				return nil, nil, fmt.Errorf("%s: 补丁 %s 的 delete[%d]: %w", path, label, j, err)
			}
		}
	}
	return &patches, warns, nil
}

// validatePatchPath 校验点路径：非空、且不含空段（design §6.4）。
func validatePatchPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("不能为空")
	}
	for _, part := range strings.Split(path, ".") {
		if strings.TrimSpace(part) == "" {
			return fmt.Errorf("路径 %q 含空段", path)
		}
	}
	return nil
}

// ruleLabel 生成用于错误/日志的规则标识。
func ruleLabel(index int, rule model.PatchRule) string {
	if rule.Name != "" {
		return fmt.Sprintf("#%d(%s)", index+1, rule.Name)
	}
	return fmt.Sprintf("#%d", index+1)
}

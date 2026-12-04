package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/cmsolcn/mirage/internal/model"
)

// LoadOverlay 解析 overlay.yaml。文件不存在时返回 (nil, nil, nil)。
// overlay 是自由配置树，不接受 KnownFields 的"未知字段报错"，但会：
//   - 拒绝 overlay 中直接出现 proxies / proxy-providers；
//   - 校验指令键的类型；
//   - 拒绝未知的 prepend-*/append-* 指令键。
func LoadOverlay(path string) (*model.Overlay, []string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("读取 %s: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return &model.Overlay{Raw: map[string]any{}}, nil, nil
	}

	var raw map[string]any
	if err := decodeStrictBytes(path, data, &raw); err != nil {
		return nil, nil, err
	}

	ov := &model.Overlay{Raw: map[string]any{}}
	for key, val := range raw {
		switch key {
		case "prepend-rules":
			list, err := toStringSlice(path, key, val)
			if err != nil {
				return nil, nil, err
			}
			ov.PrependRules = list
		case "append-rules":
			list, err := toStringSlice(path, key, val)
			if err != nil {
				return nil, nil, err
			}
			ov.AppendRules = list
		case "prepend-proxies":
			list, err := toMappingSlice(path, key, val)
			if err != nil {
				return nil, nil, err
			}
			ov.PrependProxies = list
		case "append-proxies":
			list, err := toMappingSlice(path, key, val)
			if err != nil {
				return nil, nil, err
			}
			ov.AppendProxies = list
		case "prepend-proxy-groups":
			list, err := toMappingSlice(path, key, val)
			if err != nil {
				return nil, nil, err
			}
			ov.PrependProxyGroups = list
		case "append-proxy-groups":
			list, err := toMappingSlice(path, key, val)
			if err != nil {
				return nil, nil, err
			}
			ov.AppendProxyGroups = list
		case "proxies":
			return nil, nil, fmt.Errorf("%s: overlay 中不允许出现 %q；增删节点请使用 prepend-proxies / append-proxies", path, key)
		case "proxy-providers":
			return nil, nil, fmt.Errorf("%s: overlay 中不允许出现 %q；Mirage 采用完整本地配置模式", path, key)
		default:
			if strings.HasPrefix(key, "prepend-") || strings.HasPrefix(key, "append-") {
				return nil, nil, fmt.Errorf("%s: 未知指令键 %q", path, key)
			}
			ov.Raw[key] = val
		}
	}
	return ov, nil, nil
}

// toStringSlice 把 YAML 值转换为 []string。
func toStringSlice(path, key string, val any) ([]string, error) {
	list, ok := val.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: %q 必须是字符串数组", path, key)
	}
	out := make([]string, 0, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s: %q[%d] 必须是字符串", path, key, i)
		}
		out = append(out, s)
	}
	return out, nil
}

// toMappingSlice 把 YAML 值转换为 []any，且要求每个元素都是映射（proxy/group 定义）。
func toMappingSlice(path, key string, val any) ([]any, error) {
	list, ok := val.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: %q 必须是映射数组", path, key)
	}
	for i, item := range list {
		if _, ok := item.(map[string]any); !ok {
			return nil, fmt.Errorf("%s: %q[%d] 必须是映射", path, key, i)
		}
	}
	return list, nil
}

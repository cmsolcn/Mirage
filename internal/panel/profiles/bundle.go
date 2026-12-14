package profiles

import (
	"errors"
	"fmt"
	"strings"
)

// 备份包常量：用于识别与版本兼容。
const (
	// BundleKind 是备份包标识。
	BundleKind = "mirage-panel-backup"
	// BundleSchema 是当前备份包 schema 版本。
	BundleSchema = 1
	// ModeMerge 导入时保留已有档案，同名跳过。
	ModeMerge = "merge"
	// ModeReplace 导入前清空已有档案（危险操作，需显式指定）。
	ModeReplace = "replace"
)

// Bundle 是面板「订阅档案」整包备份（不含任何凭据/密钥配置）。
type Bundle struct {
	Schema     int             `json:"schema"`
	Kind       string          `json:"kind"`
	ExportedAt string          `json:"exported_at"`
	Profiles   []BundleProfile `json:"profiles"`
}

// BundleProfile 是备份包中的单个档案（含完整内容快照与内置订阅 token）。
type BundleProfile struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	URL           string `json:"url,omitempty"`
	UserAgent     string `json:"user_agent,omitempty"`
	IntervalHours int    `json:"interval_hours"`
	SubToken      string `json:"sub_token,omitempty"`
	Userinfo      string `json:"userinfo,omitempty"`
	Content       string `json:"content"`
}

// ImportResult 是备份导入结果。
type ImportResult struct {
	Imported     int      `json:"imported"`
	Skipped      int      `json:"skipped"`
	SkippedNames []string `json:"skipped_names,omitempty"`
}

// ExportBundle 导出全部订阅档案（含内容快照、userinfo 与内置订阅 token）。
//
// 备份只包含节点配置与订阅元数据，不包含面板密钥、用户哈希或控制器 secret；
// 因此备份文件本身仍含节点凭据，应当作敏感文件保管。
func ExportBundle(store Store) (*Bundle, error) {
	list, err := store.List()
	if err != nil {
		return nil, err
	}
	bundle := &Bundle{
		Schema:     BundleSchema,
		Kind:       BundleKind,
		ExportedAt: nowUTC(),
		Profiles:   make([]BundleProfile, 0, len(list)),
	}
	for _, item := range list {
		content, err := store.Subscription(item.ID)
		if err != nil {
			return nil, fmt.Errorf("读取订阅 %q 内容: %w", item.Name, err)
		}
		entry := BundleProfile{
			Name:          item.Name,
			Type:          item.Type,
			URL:           item.URL,
			UserAgent:     item.UserAgent,
			IntervalHours: item.IntervalHours,
			SubToken:      strings.TrimPrefix(item.SubPath, "/sub/"),
			Userinfo:      encodeUserinfo(item.Usage),
			Content:       string(content),
		}
		bundle.Profiles = append(bundle.Profiles, entry)
	}
	return bundle, nil
}

// encodeUserinfo 把解析后的 usage 还原为 Subscription-Userinfo 头格式。
func encodeUserinfo(usage *Usage) string {
	if usage == nil {
		return ""
	}
	return fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", usage.Upload, usage.Download, usage.Total, usage.Expire)
}

// ImportBundle 导入备份包。
//
//   - mode=merge：保留已有档案，同名档案跳过并在结果中列出；
//   - mode=replace：先清空全部已有档案再导入。
//
// 每个档案在导入前都会做完整校验；任何一项非法则整个导入失败且不产生变更
// （replace 模式也会在删除前完成校验）。内置订阅 token 尽量保留，非法/冲突时重新生成。
func ImportBundle(store Store, bundle *Bundle, mode string) (*ImportResult, error) {
	if bundle == nil {
		return nil, fmt.Errorf("%w: 备份包为空", ErrInvalid)
	}
	if bundle.Schema != BundleSchema || bundle.Kind != BundleKind {
		return nil, fmt.Errorf("%w: 不是 Mirage 面板备份包（schema=%d kind=%q）", ErrInvalid, bundle.Schema, bundle.Kind)
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = ModeMerge
	}
	if mode != ModeMerge && mode != ModeReplace {
		return nil, fmt.Errorf("%w: 不支持的导入模式 %q（可选 merge/replace）", ErrInvalid, mode)
	}
	if len(bundle.Profiles) == 0 {
		return nil, fmt.Errorf("%w: 备份中没有订阅档案", ErrInvalid)
	}
	// 预校验：名称/类型/URL/内容，以及包内名称唯一。
	names := make(map[string]bool, len(bundle.Profiles))
	for index, item := range bundle.Profiles {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 第 %d 个档案缺少名称", ErrInvalid, index+1)
		}
		if names[name] {
			return nil, fmt.Errorf("%w: 备份中档案名称 %q 重复", ErrInvalid, name)
		}
		names[name] = true
		kind := strings.TrimSpace(item.Type)
		if kind == "" {
			kind = TypeManual
		}
		if kind != TypeRemote && kind != TypeManual {
			return nil, fmt.Errorf("%w: 档案 %q 的类型 %q 不受支持", ErrInvalid, name, item.Type)
		}
		if kind == TypeRemote {
			if err := validateURL(item.URL); err != nil {
				return nil, fmt.Errorf("档案 %q: %w", name, err)
			}
		}
		if item.IntervalHours < 0 {
			return nil, fmt.Errorf("%w: 档案 %q 的同步间隔不能为负", ErrInvalid, name)
		}
		if _, _, err := parseContent([]byte(item.Content)); err != nil {
			return nil, fmt.Errorf("档案 %q: %w", name, err)
		}
	}

	existing, err := store.List()
	if err != nil {
		return nil, err
	}
	existingNames := make(map[string]bool, len(existing))
	for _, item := range existing {
		existingNames[item.Name] = true
	}
	if mode == ModeReplace {
		for _, item := range existing {
			if err := store.Delete(item.ID); err != nil && !errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("清空已有档案 %q: %w", item.Name, err)
			}
		}
		existingNames = map[string]bool{}
	}

	result := &ImportResult{}
	for _, item := range bundle.Profiles {
		name := strings.TrimSpace(item.Name)
		if existingNames[name] {
			result.Skipped++
			result.SkippedNames = append(result.SkippedNames, name)
			continue
		}
		kind := strings.TrimSpace(item.Type)
		if kind == "" {
			kind = TypeManual
		}
		if _, err := store.Create(Input{
			Name:          name,
			Type:          kind,
			URL:           item.URL,
			UserAgent:     item.UserAgent,
			IntervalHours: item.IntervalHours,
			Content:       []byte(item.Content),
			Userinfo:      item.Userinfo,
			SubToken:      item.SubToken,
		}); err != nil {
			return result, fmt.Errorf("导入档案 %q: %w", name, err)
		}
		result.Imported++
		existingNames[name] = true
	}
	return result, nil
}

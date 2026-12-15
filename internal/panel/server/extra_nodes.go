package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

// extraManifest 记录远程档案中通过节点管理导入的节点名（手动档案的节点始终全部纳入）。
// 文件含节点名（不含凭据），权限 0600；与 panel-extra-nodes.yaml 同目录。
type extraManifest struct {
	Version  int                 `json:"version"`
	Profiles map[string][]string `json:"profiles"`
}

// extraNodesHeader 是自动生成的额外节点文件说明。
const extraNodesHeader = "# Mirage 面板管理的额外节点（自动生成，请勿手工编辑）。\n" +
	"# 由同步器 source.extra_proxies_file 读取；来源：手动订阅档案全部节点 + 远程档案导入节点。\n" +
	"# 删除节点/档案/刷新后自动回收；与基础配置重名的节点在同步时跳过。\n"

// defaultExtraManifestPath 返回与额外节点文件同目录的 manifest 路径。
func defaultExtraManifestPath(extraNodesFile string) string {
	if strings.TrimSpace(extraNodesFile) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(extraNodesFile), "panel-extra-manifest.json")
}

// rebuildExtraNodes 根据当前订阅档案重建面板额外节点文件与 manifest。
//
// 语义：
//   - 手动档案（manual）：全部节点纳入额外节点；
//   - 远程档案（remote）：仅纳入 manifest 记录且仍存在于档案中的导入节点；
//   - 重名节点只保留一次；空结果写 proxies: []（同步器看到空列表不追加）；
//   - 原子写 0600；凭据只写入该文件，不进入日志/错误/审计。
func (s *Server) rebuildExtraNodes() error {
	if s.extraNodesFile == "" || s.profiles == nil {
		return nil
	}
	s.extraMu.Lock()
	defer s.extraMu.Unlock()

	list, err := s.profiles.List()
	if err != nil {
		return fmt.Errorf("列出订阅档案: %w", err)
	}
	old := s.loadExtraManifestLocked()
	next := extraManifest{Version: 1, Profiles: map[string][]string{}}
	seen := make(map[string]bool)
	out := make([]map[string]any, 0)
	for _, p := range list {
		content, err := s.profiles.Subscription(p.ID)
		if err != nil {
			if errors.Is(err, profiles.ErrNotFound) {
				continue
			}
			return fmt.Errorf("读取订阅档案: %w", err)
		}
		proxies, err := clashProxies(content)
		if err != nil {
			s.logger.Warn("解析订阅档案节点失败，已跳过额外节点", "profile", p.ID, "error", err)
			continue
		}
		if p.Type == profiles.TypeManual {
			for _, proxy := range proxies {
				name := proxyName(proxy)
				if name == "" || seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, proxy)
			}
			continue
		}
		wanted := make(map[string]bool)
		for _, name := range old.Profiles[p.ID] {
			wanted[name] = true
		}
		if len(wanted) == 0 {
			continue
		}
		names := make([]string, 0, len(wanted))
		for _, proxy := range proxies {
			name := proxyName(proxy)
			if name == "" || !wanted[name] || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, proxy)
			names = append(names, name)
		}
		if len(names) > 0 {
			next.Profiles[p.ID] = names
		}
	}

	if err := writeExtraFile(s.extraNodesFile, out); err != nil {
		return err
	}
	if s.extraManifestFile != "" {
		if err := writeJSONFileAtomic(s.extraManifestFile, next); err != nil {
			return err
		}
	}
	return nil
}

// syncExtraNodes 是重建的日志包装：失败只记录，不影响已成功的档案写操作
// （额外节点未更新时，下一次成功重建/同步会再纳入；内核 live 不会因此被破坏）。
func (s *Server) syncExtraNodes() {
	if err := s.rebuildExtraNodes(); err != nil {
		s.logger.Warn("更新面板额外节点失败", "error", err)
	}
}

// updateRemoteImports 记录/回收远程档案的导入节点；replace=true 时以 after 全量为准。
// 手动档案不走 manifest（重建时动态全量纳入）。
func (s *Server) updateRemoteImports(id string, replace bool, before, after []string) {
	if s.extraNodesFile == "" || s.extraManifestFile == "" {
		return
	}
	s.extraMu.Lock()
	defer s.extraMu.Unlock()
	m := s.loadExtraManifestLocked()
	if replace {
		m.Profiles[id] = append([]string(nil), after...)
	} else {
		have := make(map[string]bool)
		for _, n := range before {
			have[n] = true
		}
		for _, n := range after {
			if !have[n] {
				m.Profiles[id] = append(m.Profiles[id], n)
			}
		}
	}
	// 只保留仍存在于档案中的导入节点，并去重。
	cur := make(map[string]bool)
	for _, n := range after {
		cur[n] = true
	}
	seen := make(map[string]bool)
	kept := make([]string, 0, len(m.Profiles[id]))
	for _, n := range m.Profiles[id] {
		if cur[n] && !seen[n] {
			seen[n] = true
			kept = append(kept, n)
		}
	}
	if len(kept) > 0 {
		m.Profiles[id] = kept
	} else {
		delete(m.Profiles, id)
	}
	if err := writeJSONFileAtomic(s.extraManifestFile, m); err != nil {
		s.logger.Warn("更新面板额外节点 manifest 失败", "error", err)
	}
}

// removeRemoteImport 从 manifest 删除单个导入节点。
func (s *Server) removeRemoteImport(id, name string) {
	if s.extraManifestFile == "" {
		return
	}
	s.extraMu.Lock()
	defer s.extraMu.Unlock()
	m := s.loadExtraManifestLocked()
	list := m.Profiles[id]
	kept := make([]string, 0, len(list))
	for _, n := range list {
		if n != name {
			kept = append(kept, n)
		}
	}
	if len(kept) > 0 {
		m.Profiles[id] = kept
	} else {
		delete(m.Profiles, id)
	}
	if err := writeJSONFileAtomic(s.extraManifestFile, m); err != nil {
		s.logger.Warn("更新面板额外节点 manifest 失败", "error", err)
	}
}

func (s *Server) loadExtraManifestLocked() extraManifest {
	m := extraManifest{Version: 1, Profiles: map[string][]string{}}
	if s.extraManifestFile == "" {
		return m
	}
	raw, err := os.ReadFile(s.extraManifestFile)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("读取面板额外节点 manifest 失败，按空处理", "error", err)
		}
		return m
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		s.logger.Warn("面板额外节点 manifest 非法，按空处理", "error", err)
		return extraManifest{Version: 1, Profiles: map[string][]string{}}
	}
	if m.Version == 0 {
		m.Version = 1
	}
	if m.Profiles == nil {
		m.Profiles = map[string][]string{}
	}
	return m
}

func clashProxies(content []byte) ([]map[string]any, error) {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, errors.New("档案内容不是合法 YAML")
	}
	return doc.Proxies, nil
}

func proxyName(proxy map[string]any) string {
	name, _ := proxy["name"].(string)
	return strings.TrimSpace(name)
}

func writeExtraFile(path string, proxies []map[string]any) error {
	var b strings.Builder
	b.WriteString(extraNodesHeader)
	if len(proxies) == 0 {
		b.WriteString("proxies: []\n")
	} else {
		raw, err := yaml.Marshal(map[string]any{"proxies": proxies})
		if err != nil {
			return fmt.Errorf("渲染额外节点: %w", err)
		}
		b.Write(raw)
	}
	return writeFileAtomic(path, []byte(b.String()), 0o600)
}

func writeJSONFileAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 manifest: %w", err)
	}
	raw = append(raw, '\n')
	return writeFileAtomic(path, raw, 0o600)
}

// writeFileAtomic 以 0600 原子写入（同目录临时文件 + rename），确保凭据文件不出现半写。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建目录: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".mirage-extra-*")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("设置权限: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("替换文件: %w", err)
	}
	return nil
}

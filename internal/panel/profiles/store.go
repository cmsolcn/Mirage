package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// base 是内存态仓库；FileStore/MockStore 通过嵌入复用其逻辑。
type base struct {
	mu       sync.Mutex
	records  map[string]*record
	onSave   func(*record) error
	onRemove func(id string) error
}

func newBase() *base { return &base{records: make(map[string]*record)} }

// List 返回全部订阅档案摘要（按创建时间排序）。
func (b *base) List() ([]Summary, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Summary, 0, len(b.records))
	for _, rec := range b.records {
		out = append(out, rec.summary())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Get 返回订阅档案详情。
func (b *base) Get(id string) (Detail, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return Detail{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return rec.detail(), nil
}

// Create 新建订阅档案。
func (b *base) Create(in Input) (Detail, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Detail{}, fmt.Errorf("%w: 名称不能为空", ErrInvalid)
	}
	kind := strings.TrimSpace(in.Type)
	if kind == "" {
		kind = TypeManual
	}
	if kind != TypeRemote && kind != TypeManual {
		return Detail{}, fmt.Errorf("%w: 不支持的类型 %q", ErrInvalid, kind)
	}
	if in.IntervalHours < 0 {
		return Detail{}, fmt.Errorf("%w: 同步间隔不能为负", ErrInvalid)
	}
	if in.IntervalHours == 0 {
		in.IntervalHours = 12
	}
	if kind == TypeRemote {
		if err := validateURL(in.URL); err != nil {
			return Detail{}, err
		}
	}
	content, err := normalizeContent(in.Content)
	if err != nil {
		return Detail{}, err
	}
	if _, _, err := parseClashContent(content); err != nil {
		return Detail{}, err
	}
	id, err := newID()
	if err != nil {
		return Detail{}, fmt.Errorf("生成订阅 ID: %w", err)
	}
	token, err := newToken()
	if err != nil {
		return Detail{}, fmt.Errorf("生成订阅 token: %w", err)
	}
	now := nowUTC()
	rec := &record{
		ID: id, Name: name, Type: kind, URL: strings.TrimSpace(in.URL),
		UserAgent: strings.TrimSpace(in.UserAgent), IntervalHours: in.IntervalHours,
		CreatedAt: now, UpdatedAt: now, SubToken: token, Content: content,
		Userinfo: strings.TrimSpace(in.Userinfo),
	}
	b.mu.Lock()
	// 备份恢复时尽量保留原内置订阅 token；非法或与他人冲突时回退为新 token。
	if wanted := strings.ToLower(strings.TrimSpace(in.SubToken)); validSubToken(wanted) && !b.tokenUsedLocked(wanted) {
		rec.SubToken = wanted
	}
	b.records[id] = rec
	b.mu.Unlock()
	if b.onSave != nil {
		if err := b.onSave(rec); err != nil {
			return Detail{}, fmt.Errorf("保存订阅档案: %w", err)
		}
	}
	return rec.detail(), nil
}

// Update 更新订阅档案元数据（名称/URL/UA/间隔）。
func (b *base) Update(id string, in Update) (Detail, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return Detail{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return Detail{}, fmt.Errorf("%w: 名称不能为空", ErrInvalid)
		}
		rec.Name = name
	}
	if in.URL != nil {
		if err := validateURL(*in.URL); err != nil {
			return Detail{}, err
		}
		rec.URL = strings.TrimSpace(*in.URL)
	}
	if in.UserAgent != nil {
		rec.UserAgent = strings.TrimSpace(*in.UserAgent)
	}
	if in.IntervalHours != nil {
		if *in.IntervalHours < 0 {
			return Detail{}, fmt.Errorf("%w: 同步间隔不能为负", ErrInvalid)
		}
		rec.IntervalHours = *in.IntervalHours
	}
	if b.onSave != nil {
		if err := b.onSave(rec); err != nil {
			return Detail{}, fmt.Errorf("保存订阅档案: %w", err)
		}
	}
	return rec.detail(), nil
}

// Delete 删除订阅档案。
func (b *base) Delete(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.records[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	delete(b.records, id)
	if b.onRemove != nil {
		return b.onRemove(id)
	}
	return nil
}

// ReplaceContent 用新内容替换快照（订阅刷新）；intervalHours>0 时同步 Profile-Update-Interval。
func (b *base) ReplaceContent(id string, content []byte, userinfo string, intervalHours int) (Detail, error) {
	normalized, err := normalizeContent(content)
	if err != nil {
		return Detail{}, err
	}
	if _, _, err := parseClashContent(normalized); err != nil {
		return Detail{}, err
	}
	content = normalized
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return Detail{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	rec.Content = content
	rec.Userinfo = strings.TrimSpace(userinfo)
	if intervalHours > 0 {
		rec.IntervalHours = intervalHours
	}
	rec.UpdatedAt = nowUTC()
	rec.LastError = ""
	if b.onSave != nil {
		if err := b.onSave(rec); err != nil {
			return Detail{}, fmt.Errorf("保存订阅档案: %w", err)
		}
	}
	return rec.detail(), nil
}

// AddNodes 导入节点到快照。
func (b *base) AddNodes(id string, nodeYAML []byte, replace bool) (AddResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return AddResult{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	content, added, replaced, err := addNodes(rec.Content, nodeYAML, replace)
	if err != nil {
		return AddResult{}, err
	}
	rec.Content = content
	rec.UpdatedAt = nowUTC()
	if b.onSave != nil {
		if err := b.onSave(rec); err != nil {
			return AddResult{}, fmt.Errorf("保存订阅档案: %w", err)
		}
	}
	return AddResult{Added: added, Replaced: replaced, NodeCount: countNodes(content)}, nil
}

// RemoveNode 删除节点。
func (b *base) RemoveNode(id, name string) (Detail, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return Detail{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	content, err := removeNode(rec.Content, name)
	if err != nil {
		return Detail{}, err
	}
	rec.Content = content
	rec.UpdatedAt = nowUTC()
	if b.onSave != nil {
		if err := b.onSave(rec); err != nil {
			return Detail{}, fmt.Errorf("保存订阅档案: %w", err)
		}
	}
	return rec.detail(), nil
}

// ExportNodes 导出节点。
func (b *base) ExportNodes(id, format string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return exportNodes(rec.Content, format)
}

// Subscription 返回完整配置 YAML。
func (b *base) Subscription(id string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return rec.Content, nil
}

// ByToken 按内置订阅 token 查找内容。
func (b *base) ByToken(token string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, rec := range b.records {
		if subtleEqual(rec.SubToken, token) {
			return rec.Content, nil
		}
	}
	return nil, fmt.Errorf("%w: token", ErrNotFound)
}

// tokenUsedLocked 判断 token 是否已被其他档案占用（调用方需持有锁）。
func (b *base) tokenUsedLocked(token string) bool {
	for _, rec := range b.records {
		if subtleEqual(rec.SubToken, token) {
			return true
		}
	}
	return false
}

// validSubToken 校验内置订阅 token 格式（32 位小写十六进制）。
func validSubToken(token string) bool {
	if len(token) != 32 {
		return false
	}
	for i := 0; i < len(token); i++ {
		ch := token[i]
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func validateURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%w: 订阅 URL 不能为空", ErrInvalid)
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: 订阅 URL 必须是 http(s) 地址", ErrInvalid)
	}
	return nil
}

// Duplicate 复制档案：新 ID、新内置订阅 token、独立快照副本；名称追加「 (副本)」。
func (b *base) Duplicate(id string) (Detail, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.records[id]
	if !ok {
		return Detail{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	newRecID, err := newID()
	if err != nil {
		return Detail{}, fmt.Errorf("生成订阅 ID: %w", err)
	}
	token, err := newToken()
	if err != nil {
		return Detail{}, fmt.Errorf("生成订阅 token: %w", err)
	}
	now := nowUTC()
	name := strings.TrimSpace(rec.Name) + " (副本)"
	copyRec := &record{
		ID:            newRecID,
		Name:          name,
		Type:          rec.Type,
		URL:           rec.URL,
		UserAgent:     rec.UserAgent,
		IntervalHours: rec.IntervalHours,
		CreatedAt:     now,
		UpdatedAt:     now,
		Userinfo:      rec.Userinfo,
		SubToken:      token,
		Content:       append([]byte(nil), rec.Content...),
	}
	b.records[newRecID] = copyRec
	if b.onSave != nil {
		if err := b.onSave(copyRec); err != nil {
			delete(b.records, newRecID)
			return Detail{}, fmt.Errorf("保存订阅档案: %w", err)
		}
	}
	return copyRec.detail(), nil
}

// ExportAllNodes 导出全部档案的节点（仅节点，不含订阅 URL/token/用量）。
func (b *base) ExportAllNodes(format string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	export := NodesExport{
		Schema:     1,
		Kind:       NodesExportKind,
		ExportedAt: nowUTC(),
		Profiles:   make([]NodesExportProfile, 0, len(b.records)),
	}
	ids := make([]string, 0, len(b.records))
	for id := range b.records {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := b.records[ids[i]], b.records[ids[j]]
		if left.CreatedAt != right.CreatedAt {
			return left.CreatedAt < right.CreatedAt
		}
		return left.Name < right.Name
	})
	for _, id := range ids {
		rec := b.records[id]
		_, proxies, err := parseContent(rec.Content)
		if err != nil {
			return nil, err
		}
		export.Profiles = append(export.Profiles, NodesExportProfile{
			Name:    rec.Name,
			Type:    rec.Type,
			Proxies: proxies,
		})
	}
	return renderNodesExport(export, format)
}

// FileStore 是磁盘仓库（目录 0700、文件 0600）。
type FileStore struct {
	*base
	dir string
}

// NewFileStore 打开/创建目录仓库。
func NewFileStore(dir string) (*FileStore, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("订阅档案目录不能为空")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("解析订阅档案目录: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("创建订阅档案目录: %w", err)
	}
	if err := os.Chmod(abs, 0o700); err != nil {
		return nil, fmt.Errorf("设置订阅档案目录权限: %w", err)
	}
	store := &FileStore{base: newBase(), dir: abs}
	files, err := filepath.Glob(filepath.Join(abs, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("扫描订阅档案: %w", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("读取 %s: %w", filepath.Base(file), err)
		}
		var rec record
		if err := json.Unmarshal(data, &rec); err != nil {
			return nil, fmt.Errorf("解析 %s: %w", filepath.Base(file), err)
		}
		store.records[rec.ID] = &rec
	}
	store.onSave = store.persist
	store.onRemove = store.removeFile
	return store, nil
}

func (s *FileStore) path(id string) string { return filepath.Join(s.dir, id+".json") }

func (s *FileStore) persist(rec *record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".profile-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path(rec.ID)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func (s *FileStore) removeFile(id string) error {
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// MockStore 是内存仓库（开发模式），带一个示例订阅。
type MockStore struct{ *base }

const mockContent = `proxies:
  - name: mock-hk-01
    type: vless
    server: 127.0.0.1
    port: 443
    uuid: 00000000-0000-0000-0000-000000000001
    tls: true
    network: tcp
  - name: mock-jp-01
    type: trojan
    server: 127.0.0.1
    port: 443
    password: example
    sni: example.com
  - name: mock-us-01
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-128-gcm
    password: example
proxy-groups:
  - name: PROXY
    type: select
    proxies: [mock-hk-01, mock-jp-01, mock-us-01, DIRECT]
rules:
  - MATCH,PROXY
`

// NewMock 创建带示例订阅的内存仓库。
func NewMock() *MockStore {
	store := &MockStore{base: newBase()}
	now := nowUTC()
	store.records["p-demo0001"] = &record{
		ID: "p-demo0001", Name: "示例订阅", Type: TypeRemote,
		URL: "https://example.com/sub/mock", IntervalHours: 12,
		CreatedAt: now, UpdatedAt: now, SubToken: "00112233445566778899aabb",
		Content: []byte(mockContent),
		Userinfo: "upload=1342177280; download=21474836480; total=107374182400; expire=" +
			strconv.FormatInt(time.Now().Add(20*24*time.Hour).Unix(), 10),
	}
	return store
}

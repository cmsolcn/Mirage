package profiles

import (
	"strings"
	"testing"
)

func TestExportBundle(t *testing.T) {
	store := NewMock()
	bundle, err := ExportBundle(store)
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	if bundle.Schema != BundleSchema || bundle.Kind != BundleKind || bundle.ExportedAt == "" {
		t.Fatalf("bundle header = %+v", bundle)
	}
	if len(bundle.Profiles) != 1 {
		t.Fatalf("profiles = %d", len(bundle.Profiles))
	}
	p := bundle.Profiles[0]
	if p.Name != "示例订阅" || p.Type != TypeRemote || p.SubToken != "00112233445566778899aabb" {
		t.Fatalf("profile = %+v", p)
	}
	if !strings.Contains(p.Content, "proxies:") || !strings.Contains(p.Userinfo, "total=107374182400") {
		t.Fatalf("content/userinfo = %q / %q", p.Content, p.Userinfo)
	}
}

func TestImportBundleMergeAndReplace(t *testing.T) {
	target, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	if _, err := target.Create(Input{Name: "已有订阅", Type: TypeManual, Content: []byte(testContent)}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	bundle := &Bundle{
		Schema: BundleSchema, Kind: BundleKind, ExportedAt: nowUTC(),
		Profiles: []BundleProfile{
			{Name: "已有订阅", Type: TypeManual, Content: testContent},
			{
				Name: "恢复订阅", Type: TypeRemote, URL: "https://example.com/sub",
				IntervalHours: 6, SubToken: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				Userinfo: "upload=1; download=2; total=3; expire=4",
				Content:  testContent,
			},
		},
	}
	res, err := ImportBundle(target, bundle, ModeMerge)
	if err != nil {
		t.Fatalf("ImportBundle merge: %v", err)
	}
	if res.Imported != 1 || res.Skipped != 1 || len(res.SkippedNames) != 1 || res.SkippedNames[0] != "已有订阅" {
		t.Fatalf("merge result = %+v", res)
	}
	list, _ := target.List()
	if len(list) != 2 {
		t.Fatalf("list len = %d", len(list))
	}
	// 保留 token 与 userinfo。
	if _, err := target.ByToken("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatalf("preserved token not found: %v", err)
	}
	var restored *Summary
	for i := range list {
		if list[i].Name == "恢复订阅" {
			restored = &list[i]
		}
	}
	if restored == nil || restored.Usage == nil || restored.Usage.Total != 3 || restored.Usage.Expire != 4 {
		t.Fatalf("restored usage = %+v", restored)
	}

	// replace：清空后导入 2 个（同名不再跳过）。
	res, err = ImportBundle(target, bundle, ModeReplace)
	if err != nil {
		t.Fatalf("ImportBundle replace: %v", err)
	}
	if res.Imported != 2 || res.Skipped != 0 {
		t.Fatalf("replace result = %+v", res)
	}
	list, _ = target.List()
	if len(list) != 2 {
		t.Fatalf("list len after replace = %d", len(list))
	}
	// 同名手动档案也被替换为备份中的版本（token 重新生成）。
	if _, err := target.ByToken("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatalf("token after replace: %v", err)
	}
}

func TestImportBundleRejectsInvalidWithoutChanges(t *testing.T) {
	store, _ := NewFileStore(t.TempDir())
	seed, err := store.Create(Input{Name: "保留", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	cases := []struct {
		name   string
		bundle *Bundle
		mode   string
	}{
		{name: "nil", bundle: nil, mode: ModeMerge},
		{name: "bad schema", bundle: &Bundle{Schema: 2, Kind: BundleKind, Profiles: []BundleProfile{{Name: "x", Content: testContent}}}, mode: ModeMerge},
		{name: "bad kind", bundle: &Bundle{Schema: 1, Kind: "other", Profiles: []BundleProfile{{Name: "x", Content: testContent}}}, mode: ModeMerge},
		{name: "empty", bundle: &Bundle{Schema: 1, Kind: BundleKind}, mode: ModeMerge},
		{name: "bad mode", bundle: &Bundle{Schema: 1, Kind: BundleKind, Profiles: []BundleProfile{{Name: "x", Content: testContent}}}, mode: "overwrite"},
		{name: "missing name", bundle: &Bundle{Schema: 1, Kind: BundleKind, Profiles: []BundleProfile{{Content: testContent}}}, mode: ModeMerge},
		{name: "duplicate name", bundle: &Bundle{Schema: 1, Kind: BundleKind, Profiles: []BundleProfile{{Name: "x", Content: testContent}, {Name: "x", Content: testContent}}}, mode: ModeReplace},
		{name: "bad content", bundle: &Bundle{Schema: 1, Kind: BundleKind, Profiles: []BundleProfile{{Name: "x", Content: "foo: bar"}}}, mode: ModeReplace},
		{name: "bad remote url", bundle: &Bundle{Schema: 1, Kind: BundleKind, Profiles: []BundleProfile{{Name: "x", Type: TypeRemote, URL: "ftp://x", Content: testContent}}}, mode: ModeMerge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ImportBundle(store, tc.bundle, tc.mode); err == nil {
				t.Fatalf("expected error")
			}
			list, _ := store.List()
			if len(list) != 1 || list[0].ID != seed.ID {
				t.Fatalf("store changed after failed import: %+v", list)
			}
		})
	}
}

func TestImportBundleTokenConflict(t *testing.T) {
	store, _ := NewFileStore(t.TempDir())
	first, err := store.Create(Input{
		Name: "first", Type: TypeManual, Content: []byte(testContent),
		SubToken: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	if first.SubPath != "/sub/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("first sub path = %q", first.SubPath)
	}
	bundle := &Bundle{
		Schema: BundleSchema, Kind: BundleKind,
		Profiles: []BundleProfile{
			{Name: "second", Type: TypeManual, Content: testContent, SubToken: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		},
	}
	res, err := ImportBundle(store, bundle, ModeMerge)
	if err != nil || res.Imported != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	list, _ := store.List()
	if len(list) != 2 {
		t.Fatalf("list len = %d", len(list))
	}
	for _, item := range list {
		if item.Name == "second" && item.SubPath == "/sub/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
			t.Fatalf("token conflict was not resolved: %+v", item)
		}
	}
	// 原 token 仍指向第一个档案。
	if _, err := store.ByToken("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"); err != nil {
		t.Fatalf("original token lost: %v", err)
	}
}

func TestCreateWithSubToken(t *testing.T) {
	store, _ := NewFileStore(t.TempDir())
	valid, err := store.Create(Input{Name: "v", Type: TypeManual, Content: []byte(testContent), SubToken: "cccccccccccccccccccccccccccccccc"})
	if err != nil || valid.SubPath != "/sub/cccccccccccccccccccccccccccccccc" {
		t.Fatalf("valid token: %+v %v", valid, err)
	}
	for _, bad := range []string{"short", "ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ", "ccccccccccccccccccccccccccccccccc"} {
		created, err := store.Create(Input{Name: "bad-" + bad, Type: TypeManual, Content: []byte(testContent), SubToken: bad})
		if err != nil {
			t.Fatalf("create %q: %v", bad, err)
		}
		token := strings.TrimPrefix(created.SubPath, "/sub/")
		if !validSubToken(token) || token == bad {
			t.Fatalf("bad token %q not regenerated: %q", bad, token)
		}
	}
}

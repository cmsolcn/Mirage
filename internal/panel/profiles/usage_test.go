package profiles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseSubscriptionUserinfo(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want *Usage
	}{
		{name: "empty", raw: "", want: nil},
		{name: "garbage", raw: "hello", want: nil},
		{
			name: "full",
			raw:  "upload=123; download=456; total=789; expire=1767225600",
			want: &Usage{Upload: 123, Download: 456, Total: 789, Expire: 1767225600},
		},
		{
			name: "spaces and unknown keys",
			raw:  " upload = 10 ; download=20 ; total=100 ; expire=0 ; reset=5 ",
			want: &Usage{Upload: 10, Download: 20, Total: 100, Expire: 0},
		},
		{
			name: "no expire",
			raw:  "upload=1; download=2; total=3",
			want: &Usage{Upload: 1, Download: 2, Total: 3},
		},
		{
			name: "negative ignored",
			raw:  "upload=-1; download=2; total=3; expire=4",
			want: &Usage{Upload: 0, Download: 2, Total: 3, Expire: 4},
		},
		{name: "wrong values", raw: "upload=x; download=y", want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseSubscriptionUserinfo(tc.raw)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("got %+v, want nil", got)
				}
				return
			}
			if got == nil || *got != *tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestFetchSubscriptionMeta(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/with-meta":
			w.Header().Set("Content-Type", "application/yaml")
			w.Header().Set("Subscription-Userinfo", "upload=10; download=20; total=30; expire=40")
			w.Header().Set("Profile-Update-Interval", "6")
			_, _ = w.Write([]byte(testContent))
		case "/no-meta":
			_, _ = w.Write([]byte(testContent))
		}
	}))
	defer server.Close()
	ctx := context.Background()
	res, err := FetchSubscription(ctx, FetchOptions{Doer: server.Client(), URL: server.URL + "/with-meta", Timeout: time.Second})
	if err != nil {
		t.Fatalf("FetchSubscription: %v", err)
	}
	if res.Meta.Userinfo != "upload=10; download=20; total=30; expire=40" || res.Meta.IntervalHours != 6 {
		t.Fatalf("meta = %+v", res.Meta)
	}
	usage := ParseSubscriptionUserinfo(res.Meta.Userinfo)
	if usage == nil || usage.Total != 30 || usage.Expire != 40 {
		t.Fatalf("usage = %+v", usage)
	}
	plain, err := FetchSubscription(ctx, FetchOptions{Doer: server.Client(), URL: server.URL + "/no-meta", Timeout: time.Second})
	if err != nil {
		t.Fatalf("FetchSubscription plain: %v", err)
	}
	if plain.Meta.Userinfo != "" || plain.Meta.IntervalHours != 0 {
		t.Fatalf("plain meta = %+v", plain.Meta)
	}
}

func TestUsagePersistedAndRefreshed(t *testing.T) {
	dir := t.TempDir()
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	detail, err := store.Create(Input{
		Name: "remote", Type: TypeRemote, URL: "https://example.com/sub",
		Content:  []byte(testContent),
		Userinfo: "upload=100; download=200; total=1000; expire=1767225600",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if detail.Usage == nil || detail.Usage.Upload != 100 || detail.Usage.Total != 1000 {
		t.Fatalf("detail usage = %+v", detail.Usage)
	}
	list, _ := store.List()
	if len(list) != 1 || list[0].Usage == nil || list[0].Usage.Download != 200 {
		t.Fatalf("list usage = %+v", list)
	}
	// 刷新：新内容 + 新 userinfo + Profile-Update-Interval 持久化。
	updated, err := store.ReplaceContent(detail.ID, []byte(testContent), "upload=300; download=400; total=1000; expire=1767225600", 6)
	if err != nil {
		t.Fatalf("ReplaceContent: %v", err)
	}
	if updated.Usage == nil || updated.Usage.Upload != 300 || updated.Usage.Download != 400 {
		t.Fatalf("updated usage = %+v", updated.Usage)
	}
	if updated.IntervalHours != 6 {
		t.Fatalf("updated interval = %d，期望 6", updated.IntervalHours)
	}
	// 重新打开仓库，确认 userinfo 落盘。
	reopened, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reopened.Get(detail.ID)
	if err != nil || got.Usage == nil || got.Usage.Upload != 300 {
		t.Fatalf("reopened usage = %+v err=%v", got.Usage, err)
	}
	// 没有 userinfo 的刷新应清空 usage；响应头缺失（interval=0）时保留原 interval。
	cleared, err := reopened.ReplaceContent(detail.ID, []byte(testContent), "", 0)
	if err != nil || cleared.Usage != nil {
		t.Fatalf("cleared usage = %+v err=%v", cleared.Usage, err)
	}
	if cleared.IntervalHours != 6 {
		t.Fatalf("cleared interval = %d，期望保留 6", cleared.IntervalHours)
	}
}

func TestMockStoreUsage(t *testing.T) {
	store := NewMock()
	list, _ := store.List()
	if len(list) != 1 || list[0].Usage == nil || list[0].Usage.Total <= 0 || list[0].Usage.Expire <= 0 {
		t.Fatalf("mock usage = %+v", list)
	}
}

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/mock"
)

func TestPanelInfo(t *testing.T) {
	started := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	s := New(Options{
		Core:   mock.New(),
		Title:  "test",
		Logger: discardLogger(),
		Panel: PanelInfo{
			Version:     "0.2.12-dev",
			Commit:      "abc1234",
			StartedAt:   started,
			AuthEnabled: true,
			TOTPEnabled: true,
		},
	})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/panel")
	if err != nil {
		t.Fatalf("GET /api/v1/panel: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var info PanelInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if info.Version != "0.2.12-dev" || info.Commit != "abc1234" {
		t.Errorf("version/commit = %q/%q", info.Version, info.Commit)
	}
	if !info.StartedAt.Equal(started) {
		t.Errorf("started_at = %v, want %v", info.StartedAt, started)
	}
	if !info.AuthEnabled || !info.TOTPEnabled {
		t.Errorf("auth/totp = %v/%v, want true/true", info.AuthEnabled, info.TOTPEnabled)
	}
}

func TestPanelInfoDefaultStartedAt(t *testing.T) {
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger()})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/panel")
	if err != nil {
		t.Fatalf("GET /api/v1/panel: %v", err)
	}
	defer resp.Body.Close()
	var info PanelInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if info.StartedAt.IsZero() {
		t.Errorf("started_at should default to server start time")
	}
	if info.AuthEnabled || info.TOTPEnabled {
		t.Errorf("default auth/totp should be false")
	}
}

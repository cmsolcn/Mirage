// Package webui 内嵌阶段二面板的前端静态资源。
//
// 构建期 `make web-build` 会把 `web/dist/` 复制到 `internal/panel/webui/dist/`
// （该目录除 .gitkeep 外不进仓库）；没有构建过时回退到 `index.html` 占位页。
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed index.html
var fallbackIndex []byte

//go:embed all:dist
var dist embed.FS

// Handler 返回前端静态资源处理器（SPA 回退到 index.html）。
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil || !hasIndex(sub) {
		return fallbackHandler()
	}
	fileServer := http.FileServerFS(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" || p == "index.html" {
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		if _, err := fs.Stat(sub, p); err != nil {
			// SPA 路由回退。
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func hasIndex(fsys fs.FS) bool {
	_, err := fs.Stat(fsys, "index.html")
	return err == nil
}

func fallbackHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(fallbackIndex)
	})
}

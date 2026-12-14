# v0.2.1 发布清单

对照 [plan §7.2](plan.md#72-v010-发布-gate) 的 v0.1 发布 gate 与阶段二补充项。

| # | 检查项 | 状态 |
|---|---|---|
| 1 | `go build ./... && go vet ./... && go test ./... && gofmt -l` 全绿 | ✅ 2026-12-14 |
| 2 | `make web-check` 预算门禁（JS≤120KB/CSS≤15KB gzip） | ✅ JS 56.7KB / CSS 8.98KB |
| 3 | 假环境全链路（mock core + 真实 mihomo 沙盒 e2e-real PASS=13） | ✅ |
| 4 | 生产实例升级与回归（登录/SSE/运行时设置/缓存/规则命中/配置校验） | ✅ 2026-12-14 |
| 5 | systemd 单元与自愈（kernel/sync/panel，kill -9 自动拉起） | ✅ |
| 6 | 日志/state/ps/仓库无凭据泄露 | ✅（真实截图不入仓库） |
| 7 | 文档：CHANGELOG、release notes、design/plan/README/AGENTS | ✅ |
| 8 | 产物：`make release RELVER=0.2.1`（4 二进制 + SHA256SUMS） | ✅ |
| 9 | 打 annotated tag `v0.2.1` 并推送 | ✅ |
| 10 | 24h soak / 浏览器堆复测 | ⏳ 目标机待执行 |
| 11 | Debian 12 arm64 真机安装/重启/timer/POC-4/POC-5 | ⏳ 用户环境 |

## 发布后回填

- 真机验收结果回填 `docs/design.md §12.5/§12.7` 与 `docs/release-checklist.md`。
- 24h soak 数据回填 `docs/perf-report.md`。
- GitHub Release 正文与附件上传（本机无 gh/token，需网页上传或提供 token）。

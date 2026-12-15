# v0.2.1 发布清单（历史记录）

> 历史版本状态：**已发布**（2026-12-14，annotated tag `v0.2.1`）｜最后更新：2026-12-15（补充历史标注与链接）
> 发布说明：[release-notes-v0.2.1.md](release-notes-v0.2.1.md)｜对照 [plan.md](plan.md) §7.2（v0.1 发布 gate）与阶段二补充项（[plan.md](plan.md) §11）。

| # | 检查项 | 状态 |
|---|---|---|
| 1 | `go build ./... && go vet ./... && go test ./... && gofmt -l` 全绿 | ✅ 2026-12-14 |
| 2 | `make web-check` 预算门禁（JS≤120KB/CSS≤15KB gzip） | ✅ JS 56.7KB / CSS 8.98KB（发布时数据） |
| 3 | 假环境全链路（mock core + 真实 mihomo 沙盒 e2e-real PASS=13） | ✅ |
| 4 | 生产实例升级与回归（登录/SSE/运行时设置/缓存/规则命中/配置校验） | ✅ 2026-12-14 |
| 5 | systemd 单元与自愈（kernel/sync/panel，kill -9 自动拉起） | ✅ |
| 6 | 日志/state/ps/仓库无凭据泄露 | ✅（真实截图不入仓库） |
| 7 | 文档：CHANGELOG、release notes、design/plan/README/AGENTS | ✅ |
| 8 | 产物：`make release RELVER=0.2.1`（4 二进制 + SHA256SUMS） | ✅（构建产物不入库，已清理；可从 `v0.2.1` tag 重建） |
| 9 | 打 annotated tag `v0.2.1` 并推送 | ✅ |
| 10 | 24h soak / 浏览器堆复测 | ⏳ 目标机待执行（**截至 2026-12-15 仍未回填**） |
| 11 | Debian 12 arm64 真机安装/重启/timer/POC-4/POC-5 | ⏳ 用户环境（**截至 2026-12-15 仍未回填**） |

## 发布后回填（截至 2026-12-15 仍待完成）

- 真机验收结果回填 [design.md](design.md) §12.5/§12.7 与发布清单；v0.1 清单 [release-checklist.md](release-checklist.md) 为未单独发布的历史记录。
- 24h soak 与浏览器堆@5000 数据回填 [perf-report.md](perf-report.md)。
- GitHub Release 正文与附件上传（本机无 gh/token，需网页上传或提供 token）。

## 相关记录

[v0.2.2 发布清单](release-checklist-v0.2.2.md) · [v0.2.0 发布清单](release-checklist-v0.2.0.md) · [v0.3.0 发布清单（候选）](release-checklist-v0.3.0.md) · [CHANGELOG.md](../CHANGELOG.md) · [screenshots/README.md](screenshots/README.md)

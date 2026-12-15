# v0.2.2 发布清单（历史记录）

> 版本：v0.2.2（P8.7）｜发布：2026-12-14｜状态：**已发布**（annotated tag `v0.2.2`；截至 2026-12-15 为最新正式 tag）｜最后更新：2026-12-15（补充历史标注、有效链接与产物说明）
> 发布说明：[release-notes-v0.2.2.md](release-notes-v0.2.2.md)｜后续版本：[v0.3.0 发布清单（候选）](release-checklist-v0.3.0.md)（tag 待用户确认）。

| # | 项目 | 状态 | 证据/说明 |
|---|---|---|---|
| 1 | 单元/集成测试全绿 | ✅ | `make check` 全绿 |
| 2 | 前端类型/构建/预算 | ✅ | `make web-check`：JS gzip≈58.6KB（≤120KB）、CSS gzip≈9.1KB（≤15KB）；vitest 16 passed（均为发布时数据；当前 75.0KB / 12.6KB、vitest 33，见 [perf-report.md](perf-report.md)） |
| 3 | 面板功能沙盒验证 | ✅ | provider 详情/连接详情 API 与页面、配置应用进度提示 |
| 4 | Xray 配置下发沙盒验证 | ✅ | 正常 apply 真实重启、坏 JSON 400 live 不变、注入重启失败 500 rolled_back、审计 rollback-failed（沙盒 Xray-core v26.11.9；非真机部署） |
| 5 | 生产部署验证 | ✅ | 旧生产 `/home/Mirage` 升级 v0.2.2，登录/meta/providers/configs-runtime 200（历史记录；当前生产为标准布局 `0.3.4-dev`/`d5a1d23`，旧 `/home/Mirage` 已归档，见 [ops-runbook.md](ops-runbook.md)） |
| 6 | 文档同步 | ✅ | CHANGELOG/发布说明/panel-ui/design/plan；2026-12-15 补充历史状态与有效链接 |
| 7 | 产物与校验 | ✅ 历史 | `dist/` 4 个二进制 + `SHA256SUMS`（构建产物不入库，已清理；可从 `v0.2.2` tag 重建） |
| 8 | tag | ✅ | annotated `v0.2.2` 已推送 |
| 9 | 24h soak | ⏳ | 待目标机/长稳观察（**截至 2026-12-15 仍未回填**） |
| 10 | Debian 12 arm64 真机验收 | ⏳ | 待用户 VPS 执行 `scripts/e2e-real.sh` 回填（**截至 2026-12-15 仍未回填**） |

## 相关记录

[v0.2.1 发布清单](release-checklist-v0.2.1.md) · [v0.2.0 发布清单](release-checklist-v0.2.0.md) · [v0.3.0 发布清单（候选）](release-checklist-v0.3.0.md) · [CHANGELOG.md](../CHANGELOG.md) · [perf-report.md](perf-report.md) · [screenshots/README.md](screenshots/README.md)

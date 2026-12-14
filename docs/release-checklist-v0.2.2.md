# v0.2.2 发布清单

> 版本：v0.2.2（P8.7）｜计划发布：2026-12-14｜状态：已发布

| # | 项目 | 状态 | 证据/说明 |
|---|---|---|---|
| 1 | 单元/集成测试全绿 | ✅ | `make check` 全绿 |
| 2 | 前端类型/构建/预算 | ✅ | `make web-check`：JS gzip≈58.6KB（≤120KB）、CSS gzip≈9.1KB（≤15KB）；vitest 16 passed |
| 3 | 面板功能沙盒验证 | ✅ | provider 详情/连接详情 API 与页面、配置应用进度提示 |
| 4 | Xray 配置下发沙盒验证 | ✅ | 正常 apply 真实重启、坏 JSON 400 live 不变、注入重启失败 500 rolled_back、审计 rollback-failed |
| 5 | 生产部署验证 | ✅ | 生产 `/home/Mirage` 升级 v0.2.2，登录/meta/providers/configs-runtime 200 |
| 6 | 文档同步 | ✅ | CHANGELOG/发布说明/panel-ui/design/plan |
| 7 | 产物与校验 | ✅ | `dist/` 4 个二进制 + `SHA256SUMS` |
| 8 | tag | ✅ | annotated `v0.2.2` 已推送 |
| 9 | 24h soak | ⏳ | 待目标机/长稳观察 |
| 10 | Debian 12 arm64 真机验收 | ⏳ | 待用户 VPS 执行 `scripts/e2e-real.sh` 回填 |

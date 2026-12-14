# v0.3.0 发布清单

> 版本：v0.3.0（P9–P14 + O1–O4 收口）｜计划发布：2026-12-14｜状态：**发布候选，tag 待用户确认**
> 发布说明：[release-notes-v0.3.0.md](release-notes-v0.3.0.md)｜运维手册：[ops-runbook.md](ops-runbook.md)

| # | 项目 | 状态 | 证据/说明 |
|---|---|---|---|
| 1 | 单元/集成测试全绿 | ✅ | `make check` 全绿（含 audit/profiles/server 新增 11 组）；`gofmt` 空 |
| 2 | 前端类型/构建/预算 | ✅ | `npx tsc --noEmit`；`make web-check`：JS gzip 75.0KB（≤120）、CSS gzip 12.6KB（≤15）；vitest 28 passed |
| 3 | 面板功能沙盒验证 | ✅ | mock：订阅复制 201、导出 YAML/JSON（`token_leak=False`）、写操作 204→审计 5 条含 ok/error/actor/detail；设置页操作审计六列；截图 `docs/screenshots/o4/` |
| 4 | 同步器联动验证 | ✅ | 生产：`/healthz` 200；`GET /api/v1/sync`（登录后 `available:true`）；`POST /api/v1/sync/run` 200 exit=0；未登录 401；无 CSRF 403；未配置/忙 409/超时 504 单测覆盖 |
| 5 | 生产部署验证 | ✅ | 生产 `/home/Mirage` 升级 `0.3.3-dev`（`c5fe4bb`）：UI 200（`index-DSKHuha_.js`）、登录 200、`PATCH /configs` 204 后审计 `configs.patch|ok|admin|info`、导出 JSON 200、未鉴权审计 401；四服务 active |
| 6 | 升级/回滚演练 | ✅ | 2026-12-14：0.3.2-dev（`e7b5a66`）↔ 0.3.3-dev（`c5fe4bb`）二进制回滚+再升级，`healthz`/bundle/登录/四服务全部恢复；`cp` 覆盖运行中二进制报 ETXTBSY → 用 `install`（记录在 ops-runbook） |
| 7 | 文档同步 | ✅ | README（现状/功能/截图/发布链接）、CHANGELOG（`[0.3.0]`/`[0.2.2]`）、release-notes/checklist v0.3.0、ops-runbook、design/plan/roadmap/panel-ui/AGENTS 同步；文档链接/围栏检查通过 |
| 8 | 安全审计 | ✅ | 审计不含请求体/凭据/配置内容（单测 `SUPER-SECRET-PASSWORD` 不落审计）；导出不含 URL/token/用量（单测 token 不泄露）；`actions.jsonl` 0600；生产审计仅含 `configs.patch|ok|admin|info` |
| 9 | 产物与校验 | ⏳ | tag 确认后执行 `make release RELVER=0.3.0` → `dist/`（amd64/arm64 × 常规/xray + `SHA256SUMS`）；产物不入库；演练构建已验证 `make release` 流程 |
| 10 | tag | ⏳ | **待用户确认**后创建 annotated `v0.3.0` 并推送（最新 tag 仍 `v0.2.2`）；打 tag 后禁止改写历史 |
| 11 | GitHub Release | ⏳ | 网页上传 `dist/` 附件 + 粘贴 release-notes 正文（本机无 gh/token） |
| 12 | 24h soak | ⏳ | 待目标机：`scripts/perf.sh --connections 5000 --soak 86400`，回填 `docs/perf-report.md` |
| 13 | Debian 12 arm64 真机验收 | ⏳ | 待用户 VPS 执行 `scripts/e2e-real.sh`（安装/重启/timer/POC-4/POC-5），回填 design §12.5/§12.7 |
| 14 | 浏览器堆@5000 复测 | ⏳ | 待目标机 Chrome CDP `Runtime.getHeapUsage`；上次 5k 连接≈5.2MiB（预算 25MiB） |

## 发布步骤（用户确认后）

```bash
# 1) 确认 HEAD 与 CI
git status --short && git log --oneline -1
# 2) 构建发布产物
make web-build && make release RELVER=0.3.0
ls -l dist/ && cat dist/SHA256SUMS
# 3) 打 tag 并推送
git tag -a v0.3.0 -m "Mirage v0.3.0：统一项目（同步器 + 面板）发布候选收口（P9–P14 + O1–O4）"
git push origin v0.3.0
# 4) GitHub Release：粘贴 docs/release-notes-v0.3.0.md 正文，上传 dist/ 4 个二进制与 SHA256SUMS
# 5) 发布后回填：#12–#14
```

## 回滚方案

- 二进制：`install -o www -g www -m 0755 <备份二进制> /home/Mirage/bin/mirage && systemctl restart mirage-panel`，`/healthz` 校验 commit；见 [ops-runbook.md §4](ops-runbook.md)。
- 配置：`mirage rollback --dir /etc/mirage`；订阅档案：设置页导入备份；数据库/状态无 schema 迁移，降级无需额外步骤。

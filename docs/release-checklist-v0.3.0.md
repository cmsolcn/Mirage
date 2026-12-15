# v0.3.0 发布清单

> 版本：v0.3.0（v0.2.2 之后：**P9–P14 + O1–O5**）｜收尾校验：**2026-12-15**｜状态：**发布候选，tag 与 GitHub Release 待用户确认**
> 发布说明：[release-notes-v0.3.0.md](release-notes-v0.3.0.md)｜运维手册：[ops-runbook.md](ops-runbook.md)｜运行态：[runtime-architecture.md](runtime-architecture.md)｜变更记录：[CHANGELOG.md](../CHANGELOG.md)
> 版本事实：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` 尚未打 tag；`v0.1.0` 未单独发布（内容随 `v0.2.0` 交付）。生产 `/home/Mirage` 运行 `0.3.4-dev`（commit `ec5e061`），回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）。
> 图例：✅ 已完成/已验证；⏳ 待用户确认或目标环境；❌ 未通过。**未执行项不得写成已完成。**

| # | 项目 | 状态 | 证据 / 说明 |
|---|---|---|---|
| 1 | 单元/集成测试全绿 | ✅ | 2026-12-15：`make check` 全绿（CGO_ENABLED=0 build + vet + test + gofmt）；`go test -tags xray ./... -count=1` 全绿；`go test -race ./...` 全绿；`go vet -tags xray ./...` 与 xray 构建通过；linux/arm64 交叉构建通过；`Test*` 函数 365 个（含 xray 标签拆分的 serve 测试）。收尾提交：`715400b`/`cb4bc6c`/`d1b6afc`/`9521b86`/`ec5e061` + 依赖整理 `c022916`（`go mod tidy`，无代码/二进制变化）。 |
| 2 | 前端类型/构建/预算 | ✅ | `make web-check`：JS gzip **75.0KB**（≤120KB）、CSS gzip **12.6KB**（≤15KB）；vitest **7 文件 33 passed**；`tsc --noEmit` 与 Vite 构建通过；登录页回归新增 5 个 vitest；Icon 回归经真实浏览器验证。 |
| 3 | OpenAPI 契约 | ✅ | `api/openapi.yaml` 重写为 v0.3.0 全量契约：**56 ops / 50 paths / 69 schemas**，`servers: [/]`，cookieAuth + csrfToken；覆盖 P0–P14 与 O1–O4（profiles/backup/sync/audit/dns/runtime/config apply+progress/auth/`healthz`/`/sub/{token}` 等）；YAML 解析与路由差集校验通过。此前「仅 P0–P3」的限制已解除。 |
| 4 | 面板功能沙盒与真实浏览器验证 | ✅ | mock 冒烟：复制 201、`/profiles/export` YAML/JSON（`token_leak=False`）、写操作 204→审计含 ok/error/detail、空审计返回 `[]`；真实 Chromium（mock 与生产）：未登录显示登录表单→登录成功→9 个 tab 可切换、无错误横幅；当前截图 19 张 + `docs/screenshots/README.md`（全部合成数据，浏览器 JS 堆约 2.4–4.2MiB@24 连接演示数据）。 |
| 5 | 同步器联动验证 | ✅ | 单测覆盖：未配置/未启用 501、并发忙 409、超时 504、锁占用、固定 argv 不经 shell；2026-12-14 生产（0.3.3-dev）验证 `GET /api/v1/sync`（登录后 `available:true`）、`POST /api/v1/sync/run` 正常执行（exit=0）、未登录 401、无 CSRF 403；2026-12-15 生产（0.3.4-dev）通过面板手动触发同步已执行，审计记录 `sync.run|error|exit=69`（上游证书过期，属预期），live/last-good 未变。 |
| 6 | 安全审计 | ✅ | 审计不含请求体/凭据/配置正文（单测 `SUPER-SECRET-PASSWORD` 不落审计）；导出不含 URL/token/用量（单测 token 不泄露）；`actions.jsonl`/`audit.jsonl` 0600；生产审计仅见 `configs.patch|ok|admin|info`（2026-12-14）与 `sync.run|error|exit=69`（2026-12-15），无凭据；TLS 诊断错误 URL 脱敏；登录页/会话回归有单测；面板默认仅监听本机，生产 `auth.enabled=true`、`cookie_secure=true`；截图与文档无真实凭据/上游地址。 |
| 7 | 文档同步 | ✅ | 2026-12-15 全量重写并校验：README、AGENTS、CHANGELOG、v0.3.0 发布说明/清单、design、plan、ops-runbook、runtime-architecture、panel-ui、optimization-roadmap、panel-parity、perf-report、security-totp；历史发布记录保留并标注状态；统一版本表述（最新 tag v0.2.2 / v0.3.0 候选 tag 待确认 / 生产 0.3.4-dev ec5e061）；旧截图路径清除；相对链接与代码围栏自检通过。 |
| 8 | 生产部署验证 | ✅ | 2026-12-15 将 `/home/Mirage` 升级到 `0.3.4-dev`（`ec5e061`，built 2026-12-15T02:55:38Z，linux/amd64，plain 构建含内嵌前端）：四服务 active（`mirage-panel`/`mirage-kernel`/`mirage-dashboard`/`mirage-sync.timer`）；`/healthz` 返回 `{"status":"ok","version":"0.3.4-dev","commit":"ec5e061",...}`；`/` 经 8443 200；未登录 `/api/v1/meta` 401；真实 Chromium 登录成功、9 个 tab 可切换、无错误横幅、会话 Cookie `HttpOnly`；6060 不再监听（无 pprof）；面板 RSS 约 14.8MB（重启+一次登录后；argon2id 登录校验有 64MiB 瞬时峰值，非常驻）。**注**：当前同步 69 系上游 3x-ui 证书过期（见第 17 行与 README 故障排查），非 Mirage 缺陷；live/last-good sha `579bb8bd…` 未变、`last_success_at=2026-12-14T23:10:09+08:00`、`reload_pending=false`。 |
| 9 | 升级/回滚演练 | ✅ 已演练 / 备份就绪 | 2026-12-14 生产完成 0.3.2-dev（`e7b5a66`）↔ 0.3.3-dev（`c5fe4bb`）二进制回滚+再升级，`healthz`/bundle/登录/四服务全部恢复；2026-12-15 升级 0.3.4-dev 时保留回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`），回滚步骤见发布说明与 ops-runbook；本次升级后未再次执行回滚（如需复演由用户确认）。 |
| 10 | 部署与仓库清理 | ✅ | 生产 `/home/Mirage` 约 260MB → **85MB**：删除 22 个旧版本/临时二进制（0.1.0–0.3.2 各 `.bak`、arm64 临时二进制、`mirage.bak-*` 等）、旧测试/截图目录、`overlay.yaml.bak-*`、旧日志、临时脚本等；保留当前 `mirage`/`mihomo`、回滚备份 `mirage-0.3.3.bak`、配置/状态/live/last-good、`panel-history`、`panel-profiles`、日志、nginx/TLS、脚本与全部非 git MD。仓库删除 **97 张旧分阶段截图**，替换为当前 19 张 + README；`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、内嵌前端构建资产由 lead 在收尾时清理（不入库）；`web/node_modules` 保留作开发依赖。 |
| 11 | 发布产物与校验 | ✅ 验证构建 / ⏳ 最终重建 | 2026-12-15 已用 `make release RELVER=0.3.0` 从 `ec5e061` 验证构建成功：产出 `dist/mirage-linux-{amd64,arm64}{,-xray}` 4 个二进制 + `SHA256SUMS`，版本 `0.3.0`（commit `ec5e061`）。**收尾后 `dist/` 等构建产物清理、不入库；待 tag 确认后在最终 tag 提交上重新执行 `make release RELVER=0.3.0` 重建并生成最终 `SHA256SUMS`，本清单不记录最终 tag 提交 hash 与最终产物校验值。** |
| 12 | tag | ⏳ 待用户确认 | **尚未创建** `v0.3.0` annotated tag；最新 tag 仍为 `v0.2.2`。用户确认后按下方步骤在最终收尾提交上打 tag 并推送；**打 tag 后禁止改写历史**。 |
| 13 | GitHub Release | ⏳ 待用户确认 | 尚未创建；本机无 `gh`/token，需网页上传最终重建的 4 个二进制 + `SHA256SUMS` 并粘贴发布说明正文。 |
| 14 | 24h soak | ⏳ 待目标环境 | 未执行；复现：`scripts/perf.sh --connections 5000 --soak 86400`，结果回填 `docs/perf-report.md` 与本清单。当前仅有 2026-12-15 的 5000 连接/10s 数据（connections p50 6.58ms/p95 9.77ms；overview p50 1.45ms/p95 2.29ms；RSS 23.6–25.3MB；goroutine 15；CPU 8.2%）与更早的 300s 级 soak。 |
| 15 | Debian 12 arm64 真机验收 | ⏳ 待用户 VPS | 未执行；待用户执行 `scripts/e2e-real.sh`（安装/重启/timer/POC-4/POC-5）并回填 design §12.5/§12.7。2026-12-15 本地 `scripts/e2e-real.sh` 为沙箱 **PASS=13 FAIL=0**（合成订阅 + 真实 mihomo v1.19.34，TUN 未启用），**不等同真机验收**。 |
| 16 | 浏览器 JS 堆@5000 复测 | ⏳ 待目标环境 | 未复测；需目标机 Chrome CDP `Runtime.getHeapUsage`（预算 25MB@500）。此前记录 5k 连接约 5.2MiB（v0.2.0 阶段）；本轮截图采集 24 连接演示数据为 2.4–4.2MiB，不能替代 5000 连接复测。 |
| 17 | 生产同步恢复与安全残留 | ⏳ 待用户/上游 | ① 同步 69：上游 3x-ui 面板证书过期，需上游续期（或修复 ACME/反代）；Mirage 不跳过校验，续期后下一轮 timer/手动同步自动恢复，无需改 live；当前无自定义 CA 配置项。② 生产初始管理员密码文件仍有效（仓库外，未改），建议用户轮换并删除。③ `/home/Mirage`、`/root` 下非 git 部署 MD 保留未修改（按用户要求），部分 systemd 化后已过时，是否更新由用户决定。 |

## 发布步骤（用户确认后执行；当前尚未执行）

```bash
# 1) 确认 HEAD、工作树与 CI（最终收尾提交；docs-only，不改代码/二进制）
git status --short && git log --oneline -5

# 2) 在最终 tag 提交上重新构建发布产物（自动先 web-build）
make release RELVER=0.3.0
ls -l dist/ && cat dist/SHA256SUMS

# 3) 打 annotated tag 并推送（仅用户确认后执行）
git tag -a v0.3.0 -m "Mirage v0.3.0：统一项目（同步器 + 面板）P9–P14 + O1–O5 发布候选收尾"
git push origin v0.3.0

# 4) GitHub Release（网页）：粘贴 docs/release-notes-v0.3.0.md 正文，
#    上传 dist/ 的 mirage-linux-amd64、mirage-linux-amd64-xray、mirage-linux-arm64、
#    mirage-linux-arm64-xray 与 SHA256SUMS

# 5) 发布后回填：24h soak、Debian 12 arm64 真机验收、浏览器堆@5000 复测；
#    如需记录最终产物 SHA256SUMS，补充到 GitHub Release 与发布后说明
```

- 发布前确认 `make check`、`go test -tags xray ./...`、`go test -race ./...`、`cd web && npm test`、`make web-check` 均通过（CI + 收尾已验证）。
- 最终构建不要在 `ec5e061` 上直接打 tag：收尾 docs 提交后，最终 tag 提交应包含当前文档与截图；在该提交上重建产物并生成最终 `SHA256SUMS`。
- 若用户决定不发布 `v0.3.0`：保持最新 tag `v0.2.2` 与候选文档状态，不创建 tag/Release，不回写「已发布」。

## 回滚方案

- **二进制**：`install -o www -g www -m 0755 /home/Mirage/bin/mirage-0.3.3.bak /home/Mirage/bin/mirage && systemctl restart mirage-panel`，`/healthz` 校验版本回到 `0.3.3-dev` / `c5fe4bb`；生产还检查 8443 UI、登录与四服务 active；不要用 `cp` 覆盖运行中的二进制（ETXTBSY）。标准布局把路径换成 `/opt/mirage/mirage` 并重启 `mirage-panel`。
- **配置**：`mirage rollback --dir /etc/mirage`（标准布局）或生产带 `--dir/--config/--state-dir/--mihomo` 参数；面板「配置 → 恢复」；订阅档案：设置页导入备份。
- **兼容性**：无 schema 迁移，降级无需额外步骤；面板重启约 1 秒，内核与同步不受影响。
- **详细步骤**：见 [ops-runbook.md](ops-runbook.md) §升级与回滚、[release-notes-v0.3.0.md](release-notes-v0.3.0.md#回滚)。
- 回滚后如需再升级，按发布说明中的升级步骤执行并校验 `/healthz`；2026-12-14 已在生产验证回滚→再升级路径，2026-12-15 回滚备份已就绪。

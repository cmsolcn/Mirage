# Mirage 优化收尾总结（O1–O5）与后续建议

> 状态：**O1–O5 已完成**（2026-12-14）；**2026-12-15 收尾**完成回归修复、TLS 诊断、OpenAPI 全量契约、xray 测试/CI、文档/截图/部署清理与验证。`v0.3.0` annotated tag 与 GitHub Release 待用户确认（最新正式 tag 仍为 `v0.2.2`）。
> 生产：`/home/Mirage` 运行 **0.3.4-dev（commit `ec5e061`）**；上一运行版本/回滚备份为 0.3.3-dev（`c5fe4bb`）。v0.1.0 未单独发布，内容并入 v0.2.0。
> 依据与事实来源：[design.md](design.md) §16、[plan.md](plan.md) §11、[panel-ui.md](panel-ui.md)、[perf-report.md](perf-report.md)、[panel-parity.md](panel-parity.md)；预算红线（JS gzip ≤120KB、CSS ≤15KB、浏览器堆 ≤25MB@500、后端 RSS ≤80MB@5k）不回退。
> 最后更新：2026-12-15。

## 1. 背景与关键发现

**背景**：v0.2.2 之后陆续完成 P8.6–P14（运行时设置、详情弹窗、Xray 配置下发、订阅/节点管理与用量、UI 统一、备份恢复、设置页、DNS 查询），但发布物、文档与「面板 ↔ 同步器」联动尚未收口。2026-12-14 制定 O1–O5 排期，按 **实用性 → UI → 交互 → 功能 → 发布** 推进并当日完成；2026-12-15 对生产升级后的真实浏览器、同步失败、发布构建与文档做收尾，又发现并修复若干遗留问题。

### 1.1 排期审阅发现（2026-12-14，保留原编号）

| 编号 | 发现 | 收口结果 |
|---|---|---|
| U1 | 图表/Donut/Dialog 硬编码中文，英文界面残留 | O2：全部走 i18n 词典 |
| U2 | `Card.tsx`、`UPlotChart.tsx` 无引用 | O2：删除死代码 |
| U3 | 主题仅 3 模式、无强调色 | O2：新增橙/蓝/绿/紫 4 强调色 × 亮/暗（`data-accent` + localStorage） |
| U4 | 首屏无加载骨架 | O2：`SkeletonRows` 加载态；空态延后显示 |
| U5 | README/截图停留在 P8.7 前 | O5 重写；2026-12-15 重新采集 19 张当前 UI 截图与索引 |
| U6 | 无头 Chromium 截图头部图标缺失 | 初判为截图伪影；2026-12-15 真实浏览器复现为 `Icon` 静态 JSX 复用回归，已修复（`715400b`） |
| I1 | 刷新/收藏后 tab 与筛选丢失 | O3：hash 路由 + 筛选/排序 localStorage 持久化 |
| I2 | 配置无未保存提示、应用前无 diff | O3：未保存 Badge、离开确认、`beforeunload`、应用前 diff 预览 |
| I3 | 无键盘快捷键 | O3：`/` 聚焦搜索、`Ctrl/Cmd+S` 校验 |
| I4 | 连接/日志不能导出 | O3：CSV 导出（UTF-8 BOM，当前筛选结果） |
| I5 | 移动端表格列多、触达面积小 | P10 统一整改 + 390×844 截图；触达/可访问性继续打磨列入后续 |
| I6 | 后端错误中文透传到英文界面 | 常见写操作可读文案已补（O4/F6）；错误码统一列入后续 |
| F1 | 面板不感知同步器（不读 `state.json`） | O1：`GET /api/v1/sync` + 总览「同步器状态」卡片 |
| F2 | 无法从面板触发同步 | O1：固定 argv `sync.run_command` + `POST /api/v1/sync/run`（鉴权/CSRF/并发锁 409/超时 504） |
| F3 | 无免鉴权探活 | O1：`GET /healthz`（仅状态/版本/commit/时间） |
| F4 | 无订阅复制、无全局节点导出 | O4：`POST /api/v1/profiles/{id}/duplicate`、`GET /api/v1/profiles/export`（仅节点，不含 URL/token/用量） |
| F5 | 写操作缺审计 | O4：`internal/panel/audit`（环形 200 + `actions.jsonl`，17 类写操作成功/失败） |
| F6 | 写操作错误多依赖裸状态码 | O4 补规则越界等可读文案；统一错误码列入后续 |
| F7 | 更多语言/WebDAV/DNS 表单/Xray 日志 | 未做，保留在 `panel-parity.md` 后续可选 |
| P1 | 升级/回滚/备份演练步骤散落 | O5：`docs/ops-runbook.md` |
| P2 | CHANGELOG/发布说明滞后 | O5：CHANGELOG 拆 `[0.3.0]`/`[0.2.2]`，发布说明/清单 v0.3.0；2026-12-15 补 `[Unreleased]` |
| P3 | 订阅默认 UA 与 `Profile-Update-Interval` | 文档提示可逐档案设 UA；2026-12-15 修复间隔头落库（`715400b`） |
| P4 | 24h soak、真机、浏览器堆@5000 待环境 | 仍挂起，列入发布后回填（未完成，不声称通过） |
| P5 | 前端测试仅 4 文件 16 用例 | 2026-12-15 为 7 文件 33 用例；组件/e2e 仍以 CDP 人工核对为主 |
| P6 | `make build` 不触发 `web-build` | 文档标注；`make release` 已自动 `web-build` |

### 1.2 2026-12-15 收尾发现

| 发现 | 处理 |
|---|---|
| 登录页不出现（P12 引入）：`authAPI.session()` 把 401 的 `{"error":…}` 当会话 | `715400b` 抽出 `parseSessionResponse`；5 个 vitest；真实 Chromium 验证登录→9 tab |
| 头部/设置页图标缺失：`Icon` 的 `PATHS` 为模块级静态 JSX，复用同一图标时被 Solid 搬移 DOM | `715400b` 改为工厂函数；真实浏览器核对 |
| `Profile-Update-Interval` 响应头未落库 | `715400b` remote 创建/刷新同步为 `interval_hours`（缺失保留原值）；补存储层与 server 测试 |
| TLS 证书失败文案笼统 | `cb4bc6c` 细分过期/尚未生效/不受信任/主机名不匹配/其它无效；均永久失败 69、不重试、URL 脱敏 |
| OpenAPI 契约停留在 P0–P3 | `9521b86` 重写为 v0.3.0 全量契约（56 ops / 50 paths / 69 schemas），路由差集校验通过 |
| `-tags xray` 下 serve 测试尝试绑定 8081/6060 | `d1b6afc` 按构建标签拆分测试；CI 增 `go test -tags xray` 与前端 `npm test` |
| Makefile 默认版本落后 | `d1b6afc`：`VERSION ?= 0.3.4-dev`、`RELVER ?= 0.3.0` |
| 生产同步自 2026-12-14 23:19 起失败 | 根因是上游面板 HTTPS 证书过期（非 Mirage 缺陷）：退出 69，live/last-good 不变；处置为上游续期，见 §5 |
| 构建/部署/截图残留 | 旧截图 97 张清理并重拍 19 张；生产 260MB→85MB；移除生产 `--pprof`（6060 关闭）；构建产物最终清理 |

## 2. O1–O5 完成总结（2026-12-14）

| 阶段 | 主题 | 主要交付 | 验收/证据 | 状态 |
|---|---|---|---|---|
| **O1** | 实用核心：面板↔同步器联动 + 探活 | `panel.yaml` `sync.*`；`internal/panel/syncview`；`GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`；总览「同步器状态」卡片（结果/时间/节点/SHA/待重载/错误 + 刷新/立即同步） | 单测（panelcfg/syncview/server）；生产 `/healthz` 200、`GET /api/v1/sync` 返回真实 state、手动触发 exit 0；401/403/409/501 边界；证据见 [design.md](design.md) §16.15、[plan.md](plan.md) §11.14、[panel-ui.md](panel-ui.md) §19 | ✅（`8769d71`） |
| **O2** | UI 一致性、强调色与加载态 | 4 强调色主题（橙/蓝/绿/紫 × 亮/暗，设置页单选卡）；图表/Donut/Dialog i18n；删 `Card`/`UPlotChart`；`SkeletonRows` | 英文界面无中文残留；`npm test`、`make web-check` 通过；当前主题/设置页截图见 [screenshots/README.md](screenshots/README.md)；证据见 design §16.16、plan §11.15、panel-ui §20 | ✅（`1b9aa64`） |
| **O3** | 交互体验 | hash 路由与筛选/排序持久化；未保存守卫与 `beforeunload`；应用前 diff 预览；`/`、`Ctrl/Cmd+S`；连接/日志 CSV 导出 | `persist.test.ts`/`export.test.ts`；CDP e2e 覆盖直达 hash、未保存留/离、快捷键、导出 BOM、diff；证据见 design §16.17、plan §11.16、panel-ui §21 | ✅（`deae48b`） |
| **O4** | 功能补齐 | 订阅复制；全局节点导出（仅节点）；写操作审计（环形 200 + `actions.jsonl`，17 类成功/失败，`GET /api/v1/audit/actions`）；设置页「操作审计」；错误文案补漏 | `audit`/`profiles`/`server` 新增测试（含凭据不落审计、导出不泄露 token/URL）；mock 冒烟；证据见 design §16.18、plan §11.17、panel-ui §22 | ✅（`3cbdeca`，修复 `c5fe4bb`） |
| **O5** | 发布与文档 | [docs/ops-runbook.md](ops-runbook.md)；[v0.3.0 发布说明](release-notes-v0.3.0.md) / [发布清单](release-checklist-v0.3.0.md)；README、CHANGELOG、升级→回滚→再升级演练 | 文档链接/围栏；`make check`；演练恢复 healthz/登录/四服务；证据见 [plan.md](plan.md) §11.18 | ✅（`3e7d5af`；**tag 待用户确认**） |

> 说明：O5 完成不代表 v0.3.0 已发布；当前正式 tag 仍为 `v0.2.2`，v0.3.0 为发布候选。发布后验证（24h soak、Debian 12 arm64 真机、浏览器堆@5000）仍未完成。

## 3. 2026-12-15 收尾解决项

| 项 | 结果 | 证据 |
|---|---|---|
| 登录页回归 | `parseSessionResponse` 区分 200 会话 / 200 SPA 回退 / 401 错误；新增 5 个 vitest；真实 Chromium 未登录→登录表单→登录→9 个 tab 正常；生产已复验 | `715400b`；[web/src/api.ts](../web/src/api.ts)、[web/src/auth.test.ts](../web/src/auth.test.ts) |
| 图标回归 | `Icon` `PATHS` 改工厂函数，头部 tab/主题切换与设置页主题卡图标恢复 | `715400b`；`web/src/components/ui/Icon.tsx` |
| 订阅间隔同步 | 远程创建/刷新将 `Profile-Update-Interval` 写入 `interval_hours`；响应头缺失保留原值（新建缺省仍 12）；`Store.ReplaceContent` 增参数；新增 `TestProfileIntervalFromUpstream` 与存储断言 | `715400b`；OpenAPI 描述同步 |
| TLS 证书诊断 | 五类文案：已过期 / 尚未生效 / 不受信任 / 主机名不匹配 / 其它无效；均为永久失败（69、不重试）；URL 脱敏；兼容 Go 1.24 将 NotYetValid 报为 Expired；新增确定性证书单测与表驱动分类测试；design §7.2 已同步 | `cb4bc6c`；[internal/fetch/fetch.go](../internal/fetch/fetch.go)、[internal/fetch/fetch_test.go](../internal/fetch/fetch_test.go) |
| OpenAPI 全量契约 | 重写为 v0.3.0：**56 个操作 / 50 个 path / 69 个 schema**；覆盖 `/healthz`、`/sub/{token}`、auth、profiles、backup、sync、audit、dns、runtime、config apply/progress 等；标注 cookieAuth + csrfToken；YAML 解析与路由差集校验通过 | `9521b86`；[api/openapi.yaml](../api/openapi.yaml) |
| xray 标签测试与 CI | serve 测试拆为 `serve_noxray_test.go`（默认构建拒绝 xray）与 `serve_xray_test.go`（xray 构建验证初始化并走到 auth 文件校验，不绑定 8081/6060）；CI 增 `go test -tags xray ./... -count=1`、前端 `npm test` | `d1b6afc`；[.github/workflows/ci.yml](../.github/workflows/ci.yml) |
| Makefile 默认版本 | `VERSION ?= 0.3.4-dev`、`RELVER ?= 0.3.0`（可命令行覆盖） | `d1b6afc`；[Makefile](../Makefile) |
| 文档/截图清理 | 旧分阶段验收截图 97 张全部删除；重拍 19 张当前 UI 截图（浅色/深色/移动端/英文）并新增 [screenshots/README.md](screenshots/README.md)；仓库文档统一按最终事实重写 | 截图索引与复现方法见 screenshots/README.md |
| 部署清理 | 生产 `/home/Mirage` 260MB→85MB：清理 22 个旧/临时二进制、测试产物、旧截图、旧日志、临时脚本等；保留当前二进制、`mihomo`、回滚备份 `mirage-0.3.3.bak`、配置/状态/live/last-good/审计/nginx/TLS 与非 git MD；`mirage-panel.service` 移除 `--pprof`（6060 关闭）、timer `OnBootSec` 60s→45s 对齐模板 | 详见 [runtime-architecture.md](runtime-architecture.md)、[ops-runbook.md](ops-runbook.md) |
| 构建产物与发布演练 | 从 `ec5e061` 执行 `make release RELVER=0.3.0` 成功产出 4 个二进制 + `SHA256SUMS`（版本 0.3.0）；收尾清理 `dist/`、根 `mirage`、`web/dist`、`internal/panel/webui/dist` 资产等构建产物（不入库） | tag 确认后须在最终 tag 提交上**重新执行** `make release RELVER=0.3.0` |

## 4. 收尾验证结果（2026-12-15）

| 项目 | 结果 |
|---|---|
| Go 检查 | `go test ./...` 全绿（默认构建 352 个测试函数）；`go test -tags xray ./...` 全绿（363 个）；`go test -race ./...` 全绿；`go vet -tags xray ./...` 通过；`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./...` 通过；`gofmt -l` 空 |
| 前端检查 | `make web-check`：JS gzip **75.0KB**（≤120KB）、CSS gzip **12.6KB**（≤15KB）；vitest **7 文件 33 passed**（`npm test`） |
| 性能（5k 连接 + 10 SSE，10s） | connections p50 6.58ms / p95 9.77ms / body 1.78MB；overview p50 1.45ms / p95 2.29ms；filtered p50 3.90ms；RSS 25.3MB→23.6MB（GC 波动）；goroutines 15；CPU 8.2%。详见 [perf-report.md](perf-report.md) |
| 浏览器 JS 堆 | 2026-12-15 截图采集：约 **2.4–4.2 MiB**（24 连接演示数据，开发机 Chrome headless + CDP）；5000 连接目标机复测仍待回填 |
| 真实内核 E2E | 本地合成订阅 + 真实 mihomo v1.19.34 沙箱：`scripts/e2e-real.sh` **PASS=13 FAIL=0**（dry-run/-t、首写、热重载、no-op、面板不可达 75、`--no-reload` 失败 0、恢复、无 secret 泄露；TUN 未启用；未触碰生产） |
| 真实浏览器 UI | mock 与生产均验证：登录页→登录→9 个 tab 正常、无错误横幅；主题/图标回归恢复后正常；当前截图 19 张见 [screenshots/README.md](screenshots/README.md) |
| 生产升级 | `/home/Mirage` 升级 **0.3.4-dev（`ec5e061`）**，built 2026-12-15T02:55:38Z；四服务 active；`/healthz` 200 且返回 commit `ec5e061`；经 8443 访问首页 200；未登录 `/api/v1/meta` 401；admin 登录成功；6060 不再监听 |
| 生产同步现状 | `last_result=source-unavailable`（上游证书过期）；手动 sync 退出 69；live 与 last-good SHA 保持 `579bb8b…`（失败不炸线）；`state.json` 记录新 TLS 文案；`last_success_at=2026-12-14T23:10:09+08:00`；`reload_pending=false` |
| 发布产物 | 从 `ec5e061` 验证构建 4 二进制 + `SHA256SUMS`（版本标签 `0.3.0`；与生产 `0.3.4-dev` 为同一提交的不同构建标签，不是两个代码版本）；产物为临时验证物，已在收尾清理，不入库 |

## 5. 生产现状与待用户处理事项（2026-12-15）

- **部署**：`mirage 0.3.4-dev`（`ec5e061`）；panel/kernel/dashboard/timer 四个 systemd 单元 active（`mirage-sync.service` 为 oneshot，由 timer 触发）；监听 `127.0.0.1:7891/9091/8081` 与 nginx `0.0.0.0:8443`；`--pprof` 已从生产单元移除（6060 关闭，需要压测时用 `scripts/perf.sh` 的临时 mock 实例）。布局、命令与故障处理见 [ops-runbook.md](ops-runbook.md) 与 [runtime-architecture.md](runtime-architecture.md)。
- **同步失败事件**：上游 3x-ui 面板 HTTPS 证书于 2026-12-14T15:19:02Z（北京时间 23:19）过期；自 23:19 起每 30 分钟失败一次，退出码 69，状态 `source-unavailable`。Mirage 行为符合设计：不写 live、不重试、记录错误并提示「TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）」。**处置在上游**（续期证书/检查 ACME 或反代）；恢复后下一轮 timer 或手动同步自动成功，无需改 Mirage/live。**不要**通过跳过 TLS 校验绕过；当前无自定义 CA 配置项（系统信任库或 `SSL_CERT_FILE` 可影响 Go 根证书）。
- **仓库外资产**：生产机上的非 git 部署 MD 与历史备份按用户要求保留未修改/未删除；其中部分内容在 systemd 化后已过时，对外以仓库文档为准。相关处置建议不在仓库文档展开，由交接说明提醒用户。
- **构建产物**：收尾结束时 `dist/`、根 `mirage`、`web/dist` 与 `internal/panel/webui/dist` 资产已清理；`web/node_modules` 保留用于开发。v0.3.0 tag 确认后重新构建发布产物。

## 6. 后续建议（未完成 / 按需排期）

| 编号 | 优先级 | 事项 | 现状与建议 |
|---|---|---|---|
| R1 | P0 | **v0.3.0 tag 与 GitHub Release** | 待用户确认；tag 应打在最终文档提交上（打 tag 后禁止改写历史）；在最终 tag 提交上重新 `make release RELVER=0.3.0` 并上传 4 二进制 + `SHA256SUMS`，正文用 [release-notes-v0.3.0.md](release-notes-v0.3.0.md) |
| R2 | P0 | **上游证书续期运维** | 上游面板续期证书或检查 ACME/反代；恢复后验证下一轮 sync 自动恢复、`last_result=ok`；建议为上游证书到期加监控告警 |
| R3 | P0 | **发布后验证回填** | 24h soak（`scripts/perf.sh --connections 5000 --soak 86400`）；Debian 12 arm64 真机安装/重启/timer/POC-4 TUN/POC-5 故障演练；浏览器堆@5000 目标机复测。以上仍未完成，不得以 2026-12-15 开发机/沙箱结果替代 |
| R4 | P1 | **自定义 CA 配置** | 当前依赖系统信任库或 `SSL_CERT_FILE`；自建/自签上游面板场景建议增加显式 `ca_file`（config/panel），仍禁止跳过校验；同步更新 design §7.2 与 README 故障排查 |
| R5 | P1 | **Xray 真机/沙箱验证与双核决策** | Xray 仅在 `-tags xray` 构建启用；本机与生产当前只运行 mihomo；Xray 能力经 Xray-core v26.11.9 沙盒验证，无连接/代理/规则/日志/DNS（501 降级）；`XrayStore` 未实现 `SetOnStage`，apply 进度可能停留 `validating` 至 done/failed；需真机验证统计前置条件（`policy.system.stats*`）并确认双核并存/变体发布策略 |
| R6 | P1 | **审计与日志轮转** | 写操作审计为内存 200 条 + `history_dir/actions.jsonl` 追加（无轮转/远程汇聚）；配置下发 `audit.jsonl` 同样只追加；`panel.log`/`mihomo.log` 未见轮转策略。建议加 logrotate/保留期/大小上限与失败告警（如同步 69） |
| R7 | P2 | **多用户 / 只读角色** | 当前单管理员 + 可选 TOTP；只读账号/多用户角色与细粒度权限仍未实现（AGENTS §10 待确认） |
| R8 | P2 | **错误码统一** | 已知差异：`PATCH /api/v1/configs` 非法 log-level 由内核拒绝 → 500，非 log-level 键/类型错 → 400；`PATCH /api/v1/rules/disable` 非数字/负下标 400、越界/空集合 500；未知 provider → 500；`POST /api/v1/config/apply` 回滚成功 500+`rolled_back=true`、回滚失败 500+`rolled_back=false`。建议统一可机读错误码并同步 OpenAPI/前端映射，避免旧稿误写 404/回滚语义 |
| R9 | P2 | **移动端与可访问性** | 已有 390×844 截图、键盘 tab/焦点管理/skip-link/reduced-motion；Lighthouse a11y 目标与触达面积/对比度未做系统化验收，建议补自动检查与人工审计 |
| R10 | P2 | **其他可选** | WebDAV 定时备份；全局节点导入（当前回灌走单档案导入/备份导入）；DNS 表单化（受 mihomo `/configs` 能力限制）；更多语言/主题；同步周期自适应（`Profile-Update-Interval` 已落库到档案 `interval_hours`，但同步器仍固定 30 分钟，是否自适应待确认）；`/healthz` 接入监控告警；新增端点同步 OpenAPI 契约 |
| R11 | P3 | **构建与文档维护** | `make build` 仍不自动 `web-build`（易嵌入旧前端；发布走 `make release`）；非 git 历史 MD 是否清理需用户决策；后续版本按本套清单继续同步设计/计划/参考文档与截图 |

## 7. 约束与不做（继续有效）

- 不改变 D15 安全下发与「失败不炸线」：任何配置 apply 必须走 L1 + 内核原生校验 + diff + 原子写 + 探测 + last-good 回滚；不绕过 `mihomo -t`/`xray run -test`。
- 不新增运行时依赖（前端仅 SolidJS/uPlot，后端白名单依赖不变）；预算红线不回退。
- 手动同步的 `run_command` 是运维配置的固定 argv（`panel.yaml` 0600）：不接受请求参数、不经 shell、不做任意命令执行；未配置时接口 501、按钮隐藏。
- `/healthz` 仅返回状态/版本/commit/时间，不含节点、路径、凭据；审计不含请求体/凭据/配置内容；订阅备份含节点凭据，按敏感文件保管。
- 不把真实 IP/凭据/订阅路径写入仓库；`v0.3.0` 未确认前不打 tag、不声称已发布；未完成的目标机项不编造。

## 8. 证据与索引

- 设计/计划/UI：[design.md](design.md) §16（§16.15–§16.18 为 O1–O4）、[plan.md](plan.md) §11.5/§11.14–§11.18、[panel-ui.md](panel-ui.md) §19–§22。
- 性能与预算：[perf-report.md](perf-report.md)；功能对照：[panel-parity.md](panel-parity.md)。
- 运维与运行态：[ops-runbook.md](ops-runbook.md)、[runtime-architecture.md](runtime-architecture.md)、[security-totp.md](security-totp.md)。
- 截图：[screenshots/README.md](screenshots/README.md)（19 张当前 UI 截图与复现方法）。
- 发布与契约：[api/openapi.yaml](../api/openapi.yaml)、[CHANGELOG.md](../CHANGELOG.md)、[release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)、历史版本发布说明/清单（v0.1.0、v0.2.0–v0.2.2）。

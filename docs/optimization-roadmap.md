# Mirage 优化收尾总结（O1–O5）与后续建议

> 状态：**O1–O5 已完成**（2026-12-14）；**2026-12-15 第一轮收尾**完成回归修复、TLS 诊断、OpenAPI 全量契约、xray 测试/CI、文档/截图/部署清理与验证；**第二轮**完成 D17 通用订阅/节点格式、D18 简化部署、Kumo 风格图表/布局、本机真机验收与生产迁移；**第三轮 UI v3**完成 Cloudflare 风格壳层、三页增强、浏览器 JS 堆减负与面板 RSS 修复；**第四轮**完成表单/单节点/代理页修复、内核内存说明、一条命令安装/彻底卸载。`v0.3.0` annotated tag 与 GitHub Release 待用户确认（最新正式 tag 仍为 `v0.2.2`）。
> 生产：标准布局两服务（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`；`mirage-kernel` + `mirage-panel`，原生 HTTPS `:8443`、内置 30m 调度、`--no-tun`），运行 **`mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08；第四轮已重部署）**；面板 RSS 15–21MB（≈20.9MB），mihomo 内核 62–71MB（≈71.1MB，另计），`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`；旧 `/home/Mirage`（`ec5e061` + `mirage-0.3.3.bak`）已停用归档；第三/二轮生产曾为 `b543ef6`/`3c439d8`。v0.1.0 未单独发布，内容并入 v0.2.0。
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

### 1.3 2026-12-15 第二轮发现与处理

| 发现 | 处理 |
|---|---|
| 订阅来源局限于 3x-ui/Clash，用户需要 Clash/Xray/base64/明文 URI/节点 URI 通用输入 | D17：新增 `internal/subconv`、`source.nodes`、`init --url` 节点 URI、面板写路径规范化、错误脱敏；Clash 原字节透传（`7bd6ed4`） |
| 部署需 nginx + sync timer + 手写配置，机制复杂 | D18：原生 HTTPS（`tls.*`）、内置 `sync.auto_interval`、两服务、一条命令 `install.sh`；旧 nginx/timer 退役（`d76b661`） |
| 真实订阅返回 `Content-Type: text/html` 但正文为 base64 URI，被误判 HTML | HTML 判定改 body-first（trim 后以 `<` 开头才拒绝）；真 HTML 仍拒绝（`7bd6ed4`；E2E 验证） |
| 迁移生产时 `ExecStartPre` sync 无法 chown live 属组 `mihomo`（退出 74） | kernel unit 增加 `CAP_CHOWN`（`3c439d8`）；生产重跑/验证通过 |
| 旧 `country.mmdb` 小写且无效（MMDB invalid），`mihomo -t` 缺工作目录 | E2E/安装脚本规范为 `Country.mmdb`、`mihomo -t -d HOME_DIR`（`52c0fe5`）；换有效 geodata |
| 图表“太丑”、图标/文案/对齐与间距不统一 | 参考 Kumo Charts 重做图表 + 全页对齐/间距 + 清理冗余 CSS；19 张截图重拍（`03cffdb`） |
| 用户要求以本机作真机验收参考（非仅等 VPS） | 真实订阅（6 节点）+ 真实 mihomo + 标准布局生产完成 E2E PASS=13、真实同步/延迟/代理/9 tab/API 验收（TUN 关闭；VPS/TUN 仍 ⏳） |

### 1.4 2026-12-15 第三轮（UI v3 / 内存减负）发现与处理

| 发现 | 处理 |
|---|---|
| 用户要求更接近 Cloudflare 控制台的视觉与信息架构、并降低内存占用 | `b3ff71f`：左侧分组导航 + 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动抽屉；细边框/无重阴影/留白；19 张截图重拍（`kumo-reference.md` §8） |
| 代理/订阅/规则三页功能需加强 | 代理 KPI/分组卡/虚拟化节点表（收藏/多选/并发 4 批量测速/详情）/Provider 详情；订阅 KPI/筛选排序/批量刷新/类型分布/虚拟化节点管理/导入导出/复制链接；规则 KPI/筛选排序/虚拟化表/批量启停（PATCH map）/详情复制 payload/命中条形图/Provider 更新 |
| 浏览器内存偏高（Overview 持有完整连接/规则、日志常驻、长列表） | `summary.ts` 聚合摘要 + 连接/日志按 tab 活跃持有/离开释放 + 长列表虚拟化；mock 5000 连接总览 4137→2154KiB（-48%）、代理/订阅/规则/日志/流量 -44%~-46%、离开连接页回总览 4507→2674KiB（-41%）；连接页 4208→4148KiB（-1%，完整列表仅此页）；500 连接 2.15–3.16MiB；DOM 213–469 |
| 面板登录后 RSS 偏高（argon2id 临时 64MiB 未归还，实测 ≈98MB；旧面板 ≈20.5MB） | `b543ef6`：登录后 `debug.FreeOSMemory()` 归还 OS → 登录后 15–17MB（生产 CDP 实测约 17.8MB）；不改变认证语义 |
| 第三轮发布构建缺口 | 旧发布验证构建在 `3c439d8`（不含 UI v3/内存修复）；最终 tag 提交上重建并验证（⏳） |

### 1.5 2026-12-15 第四轮（表单/单节点/代理页/安装卸载）发现与处理

| 发现 | 处理 |
|---|---|
| Dialog 输入逐字失焦 | 根因 `open={form()!==null}` 每次输入换对象触发 `createEffect` 重跑 `focus()`；改布尔边沿 + 微任务焦点校验 + 关闭仅恢复仍连接元素；CDP 0 失焦 |
| 单节点/节点 URI 无法新建 | 来源「手动导入·节点 URI」+ 工具栏「导入节点」+ `profile-utils` 识别 URI；空 URL 非空内容归 manual；节点管理支持单/多 URI；生产 CDP 创建→1 节点→删除恢复 |
| 代理页分组/切换/测速体验差 | 后端 `Proxy.all` + mock 内置策略；前端 `proxy-utils` 过滤内置伪节点/GLOBAL、selector 下拉只用 all、自动组只读解析最终出口、当前分组/节点切换/高亮/并发测速；生产 CDP 分组 2/真实节点 6/PROXY all 8 项/自动组无下拉 |
| mihomo 内存疑问（62–71MB） | 实测为内核 Go 运行时+规则/geodata/映射正常量级（最小合成≈45.9MB、加 GEOIP≈46.9MB；旧归档 mihomo≈109MB）；总览改「内核内存」并注明不含面板；面板 15–21MB（≈20.9MB） |
| 安装/卸载步骤多 | `95e5469` 一条命令安装（自动构建/发现/下载校验 mihomo v1.19.34 + geodata/自签/随机密码/healthz）与彻底卸载（`--keep-data`/`--purge-legacy`）；隔离 S1–S16 + lead smoke 全绿 |
| 发布构建缺口 | 旧验证在 `3c439d8`（不含第三/四轮）；最终 tag 提交上重建（⏳） |

## 2. O1–O5 完成总结（2026-12-14）

| 阶段 | 主题 | 主要交付 | 验收/证据 | 状态 |
|---|---|---|---|---|
| **O1** | 实用核心：面板↔同步器联动 + 探活 | `panel.yaml` `sync.*`；`internal/panel/syncview`；`GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`；总览「同步器状态」卡片（结果/时间/节点/SHA/待重载/错误 + 刷新/立即同步） | 单测（panelcfg/syncview/server）；生产 `/healthz` 200、`GET /api/v1/sync` 返回真实 state、手动触发 exit 0；401/403/409/501 边界；证据见 [design.md](design.md) §16.15、[plan.md](plan.md) §11.14、[panel-ui.md](panel-ui.md) §19 | ✅（`8769d71`） |
| **O2** | UI 一致性、强调色与加载态 | 4 强调色主题（橙/蓝/绿/紫 × 亮/暗，设置页单选卡）；图表/Donut/Dialog i18n；删 `Card`/`UPlotChart`；`SkeletonRows` | 英文界面无中文残留；`npm test`、`make web-check` 通过；当前主题/设置页截图见 [screenshots/README.md](screenshots/README.md)；证据见 design §16.16、plan §11.15、panel-ui §20 | ✅（`1b9aa64`） |
| **O3** | 交互体验 | hash 路由与筛选/排序持久化；未保存守卫与 `beforeunload`；应用前 diff 预览；`/`、`Ctrl/Cmd+S`；连接/日志 CSV 导出 | `persist.test.ts`/`export.test.ts`；CDP e2e 覆盖直达 hash、未保存留/离、快捷键、导出 BOM、diff；证据见 design §16.17、plan §11.16、panel-ui §21 | ✅（`deae48b`） |
| **O4** | 功能补齐 | 订阅复制；全局节点导出（仅节点）；写操作审计（环形 200 + `actions.jsonl`，17 类成功/失败，`GET /api/v1/audit/actions`）；设置页「操作审计」；错误文案补漏 | `audit`/`profiles`/`server` 新增测试（含凭据不落审计、导出不泄露 token/URL）；mock 冒烟；证据见 design §16.18、plan §11.17、panel-ui §22 | ✅（`3cbdeca`，修复 `c5fe4bb`） |
| **O5** | 发布与文档 | [docs/ops-runbook.md](ops-runbook.md)；[v0.3.0 发布说明](release-notes-v0.3.0.md) / [发布清单](release-checklist-v0.3.0.md)；README、CHANGELOG、升级→回滚→再升级演练 | 文档链接/围栏；`make check`；演练恢复 healthz/登录/旧布局四服务（历史）；证据见 [plan.md](plan.md) §11.18、§13 | ✅（`3e7d5af`；**tag 待用户确认**；第二轮已迁移标准布局两服务） |
| **第四轮 修复/安装** | 体验与安装收口（2026-12-15） | `e5f1ca5`（Proxy.all）、`95e5469`（一条命令安装/卸载）、`d5a1d23`（表单失焦/单节点/代理页/内核内存/截图 v3.1）；文档 [design §16.20.9](design.md)、[ops-runbook](ops-runbook.md) | 全量 Go 检查/49 vitest/JS 93.0KB/CSS 14.5KB/安装卸载 S1–S16+lead smoke；生产 CDP 0 失焦/单节点创建删除/代理 6 节点/RSS≈20.9MB；证据 [plan.md](plan.md) §15 | ✅（生产已重部署 `d5a1d23`；**发布构建待最终 tag 重建**） |
| **第三轮 UI v3 / 内存** | 体验与内存收口（2026-12-15） | `b3ff71f`（Cloudflare 风格壳层、代理/订阅/规则增强、浏览器内存优化、19 截图）；`b543ef6`（登录后归还 argon2id 临时内存）；文档见 [design §16.20.8](design.md)、[perf-report §5](perf-report.md)、[panel-ui](panel-ui.md) | 浏览器 5000 连接各页 2.15–4.15MiB（v2 4.08–4.51MiB）；500 连接 2.15–3.16MiB；JS 89.4KB/CSS 14.3KB；vitest 8/37；生产 CDP 9 tab/console 0/溢出 0；RSS 15–18MB；证据见 [plan.md](plan.md) §14 | ✅（生产已重部署 `b543ef6`；**发布构建待最终 tag 重建**） |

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
| 构建产物与发布演练 | 从 `ec5e061` 执行 `make release RELVER=0.3.0` 成功产出 4 个二进制 + `SHA256SUMS`（版本 0.3.0）；收尾清理 `dist/`、根 `mirage`、`web/dist`、`internal/panel/webui/dist` 资产等构建产物（不入库） | tag 确认后须在最终 tag 提交上**重新执行** `make release RELVER=0.3.0`；第二轮已在 `3c439d8` 上重新验证构建 |
| 第二轮：通用格式/简化部署/UI/真机验收（2026-12-15） | D17 subconv + `source.nodes`/节点 URI（`7bd6ed4`）；D18 原生 HTTPS/内置调度/两服务/一条命令（`d76b661`）；E2E 适配（`52c0fe5`）；Kumo Charts + 布局 + 19 截图（`03cffdb`）；kernel `CAP_CHOWN`（`3c439d8`）；生产迁移标准布局并验收（E2E PASS=13、真实同步 6 节点、6/6 延迟 102–192ms、代理 204≈48ms、9 tab/401/403/CSRF、浏览器无错误）；旧初始密码文件删除 | 详见 [plan.md](plan.md) §13 与 [design.md](design.md) §16.20 |

## 4. 收尾验证结果（2026-12-15）

| 项目 | 结果 |
|---|---|
| Go 检查（第一轮） | `go test ./...` 全绿（默认构建 352 个测试函数）；`go test -tags xray ./...` 全绿（363 个）；`go test -race ./...` 全绿；`go vet -tags xray ./...` 通过；arm64 交叉构建通过；`gofmt -l` 空；**第二轮最终树：425 个测试函数（默认 412 / xray 423）** |
| 前端检查 | 第一轮：75.0/12.6KB；第二轮：80.3/13.9KB、vitest 7 文件 33 passed；第三轮：89.4/14.3KB、vitest 8 文件 37 passed；**第四轮：JS gzip 93.0KB（≤120KB）、CSS gzip 14.5KB（≤15KB；余量约 0.5KB），vitest 10 文件 49 passed（新增 `profile-utils` 5、`proxy-utils` 6、`summary` +1）** |
| 性能（5k 连接 + 10 SSE，10s） | connections p50 6.58ms / p95 9.77ms / body 1.78MB；overview p50 1.45ms / p95 2.29ms；filtered p50 3.90ms；RSS 25.3MB→23.6MB（GC 波动）；goroutines 15；CPU 8.2%。详见 [perf-report.md](perf-report.md) |
| 浏览器 JS 堆 | 第一轮：约 2.4–4.2MiB（24 连接）；第二轮：24 连接 3.4–4.4MiB、500 连接 ≈4.8/4.3MiB；第三轮（mock 5000）：总览 2154KiB、连接 4148、代理 2199、订阅 2247、规则 2308、日志 2317、流量 2384、离开回总览 2674KiB；**第四轮：总览 2126KiB、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB**；@5000 目标机/真实规模复测仍 ⏳ |
| 真实内核 E2E | 第一轮：合成订阅 + 真实 mihomo 沙箱 PASS=13；**第二轮：真实订阅（6 节点，base64 URI）+ 真实 mihomo v1.19.34，临时目录、TUN 关闭：`scripts/e2e-real.sh` PASS=13 / FAIL=0**（含 `mihomo -t`、首写、controller、完整同步 reload、state ok、幂等 no-op、不可达 69/75 且 live 不变、`--no-reload` 失败保 live、恢复一致、无 secret 泄露） |
| 真实浏览器 UI | mock 与生产均验证：登录页→登录→9 个 tab 正常、无错误横幅；主题/图标回归恢复后正常；当前截图 19 张见 [screenshots/README.md](screenshots/README.md) |
| 生产升级（第一轮，历史） | 旧 `/home/Mirage` 升级 0.3.4-dev（`ec5e061`），四服务 active（panel/kernel/dashboard/timer）；现已停用归档 |
| 生产同步（第一轮，历史） | 旧上游证书过期：`last_result=source-unavailable`，手动 sync 退出 69，live/last-good 不变；旧布局归档后成为历史事件 |
| 生产迁移与验收（第二轮） | 标准布局两服务 active（`mirage-kernel` + `mirage-panel`）；原生 HTTPS 8443、7891/9091；无 nginx/timer/8081/6060；`/healthz` 200（0.3.4-dev/`3c439d8`）；真实同步 `no-op`（首次 `reloaded`）、6 节点、live=`last-good`（`22079a39…`）；6/6 延迟 **102–192ms**；代理 204≈48ms；9 tab/登录/401/403/CSRF/浏览器无 console error/横向溢出；旧初始密码文件已删除 |
| 发布产物 | 第一轮从 `ec5e061` 验证构建；**第二轮在最终代码 HEAD `3c439d8` 上重新执行 `make release RELVER=0.3.0`**：4 二进制（linux/amd64+arm64 × 普通/xray，version `0.3.0`，commit `3c439d8`）+ `SHA256SUMS`；`dist/` 清理不入库；最终 tag 提交上重建 |

## 5. 生产现状与待用户处理事项（2026-12-15 第二轮）

- **部署**：标准布局两服务 `mirage-kernel` + `mirage-panel`（均 active），**`mirage 0.3.4-dev`（`d5a1d23`，built 2026-12-15T07:56:53Z；第四轮 15:56 重部署）**；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`；面板原生 HTTPS `0.0.0.0:8443`、mihomo `127.0.0.1:7891/9091`；内置 `sync.auto_interval: 30m`；`--no-tun`；无 nginx/timer/8081/6060；日志 journald；旧 `/home/Mirage` 停用归档。布局、命令与故障处理见 [ops-runbook.md](ops-runbook.md) 与 [runtime-architecture.md](runtime-architecture.md)。
- **第三轮 UI v3/内存**：Cloudflare 风格壳层 + 代理/订阅/规则增强；19 张截图重拍（14:34–14:47 CST；总览 1440×1450）；生产 CDP：9 tab 全部可切换、总览/代理/订阅/规则正常渲染、console error/warning 0、横向溢出 0、登录 200；面板 RSS 登录后约 17.8MB（15–17MB 区间/当前约 18MB 波动；修复前 ≈98MB、旧面板 ≈20.5MB）；mihomo ≈62.5MB 为内核进程、不计入。详见 [plan.md §14](plan.md) 与 [perf-report §5](perf-report.md)。
- **真实订阅/同步**：通用格式 base64 URI（1 SS + 5 VLESS Reality，6 节点；真实凭据仅生产 0600，不入库）；首次完整同步 `reloaded`、当前 `no-op`；`proxy_count=6`、live=`last-good`（`22079a39…`）；6/6 延迟 **102–192ms**；代理 204≈48ms；无 userinfo 头（用量条不展示，interval 缺省 12h 仅档案元数据，sync 固定 30m）。
- **旧上游证书事件（历史）**：旧 3x-ui 上游证书于 2026-12-14T15:19:02Z 过期导致 69（失败不炸线）；旧布局已归档，第二轮换用通用格式真实订阅后同步正常。后续若再遇证书问题仍按 design §7.2 处理（不跳过校验、无自定义 CA 配置项）。
- **旧布局/仓库外资产**：`/home/Mirage`（旧二进制/配置/证书/nginx/非 git MD）保留未删；旧 unit 在迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（0600）；旧初始密码文件 `/root/.mirage-panel-initial-password` 已删除；归档/备份 tar 处置待用户决定。
- **构建产物**：`dist/`、根 `mirage`、`web/dist`、`internal/panel/webui/dist` 资产收尾清理、不入库；`web/node_modules` 保留用于开发。v0.3.0 tag 确认后在最终 tag 提交上重建。

## 6. 后续建议（未完成 / 按需排期）

| 编号 | 优先级 | 事项 | 现状与建议 |
|---|---|---|---|
| R1 | P0 | **v0.3.0 tag 与 GitHub Release** | 待用户确认；tag 应打在最终文档提交上（打 tag 后禁止改写历史）；在最终 tag 提交上重新 `make release RELVER=0.3.0` 并上传 4 二进制 + `SHA256SUMS`，正文用 [release-notes-v0.3.0.md](release-notes-v0.3.0.md) |
| R2 | P1 | **旧订阅/证书运维** | 旧 3x-ui 上游证书事件已随旧布局归档；当前通用格式真实订阅正常。建议对订阅源 TLS 证书到期与同步退出码（69/75）加监控告警；若再次遇到证书问题按 design §7.2 处理，不跳过校验 |
| R3 | P0 | **发布后验证回填** | 24h soak（`scripts/perf.sh --connections 5000 --soak 86400`）；Debian 12 arm64 VPS 真机安装/重启/内置调度/POC-4 TUN/POC-5；浏览器 JS 堆@5000 目标机复测。本机参考验收（Debian 13 amd64，TUN 关闭）已完成，不等同这些项；不得以开发机/沙箱结果替代 |
| R3b | P1 | **新布局回滚备份/演练与旧归档处置** | 新布局升级前自留二进制副本；如需回滚演练/旧 `/home/Mirage`、非 git MD、迁移前备份 tar 的清理，由用户确认后按 ops-runbook §4.3 执行 |
| R3c | P1 | **生产迁移常见坑** | `install.sh` 重跑按参数重建 `panel.yaml`（须带齐 `--listen/--tls` 等）；kernel unit 需保留 `CAP_CHOWN`；`Country.mmdb` 用有效文件且大写；详见 ops-runbook §4.1/§5.1 |
| R3e | P1 | **第四轮安装/卸载与内核内存** | 一条命令安装固定 mihomo v1.19.34 + geodata 并校验；卸载默认彻底清理（注意会删 `/usr/local/bin/mihomo`），`--keep-data`/`--purge-legacy` 按需；mihomo 62–71MB 为内核正常量级、不计入面板预算，不建议随意调 GOGC/GOMEMLIMIT；生产未执行安装/卸载 |
| R3d | P0 | **第三轮发布构建** | 现有 `make release RELVER=0.3.0` 验证在 `3c439d8`（不含 UI v3/内存修复）；tag 确认后在最终 tag 提交上重建并验证 4 二进制 + SHA256SUMS，确保包含 `b3ff71f`/`b543ef6`；不得用旧验证产物 |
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

- 设计/计划/UI：[design.md](design.md) §16（§16.15–§16.18 为 O1–O4、§16.19 第一轮、§16.20 第二轮）、[plan.md](plan.md) §11、§12、§13、[panel-ui.md](panel-ui.md)。
- 性能与预算：[perf-report.md](perf-report.md)；功能对照：[panel-parity.md](panel-parity.md)。
- 运维与运行态：[ops-runbook.md](ops-runbook.md)、[runtime-architecture.md](runtime-architecture.md)、[security-totp.md](security-totp.md)。
- 截图：[screenshots/README.md](screenshots/README.md)（19 张当前 UI 截图与复现方法）。
- 发布与契约：[api/openapi.yaml](../api/openapi.yaml)、[CHANGELOG.md](../CHANGELOG.md)、[release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)、历史版本发布说明/清单（v0.1.0、v0.2.0–v0.2.2）。

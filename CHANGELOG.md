# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 与语义化版本。

## [Unreleased] — 2026-12-15 第五轮：生产迁移自包含 `/home/Mirage`、README 精简与文档清理

> **未打 tag、未创建 GitHub Release**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` annotated tag 待用户确认。**代码 HEAD 与生产 = `5159466`**（第五轮：`8c9900b` install 新布局、`11e2394` panel 额外节点、`5159466` web v3.2）；生产运行 `mirage 0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08，linux/amd64），2026-12-15 16:52 部署于自包含 `/home/Mirage`；`/healthz` commit=`5159466`。旧 `/home/Mirage` www/nginx 归档、`/opt/mirage` 等旧布局与 `/root` 旧备份已删除；`backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak` 与迁移快照。发布验证构建仍在 `3c439d8`（不含第三/四/五轮），最终 tag 提交上须重建。

### Added

- **面板额外节点自动应用到内核（`11e2394`）**：`sources.yaml` 新增可选 `source.extra_proxies_file`（必须绝对路径；生产默认 `/home/Mirage/state/panel-extra-nodes.yaml`）；面板自动维护该文件（手动档案全部节点 + 远程档案通过节点管理导入的节点；删除节点/档案、刷新后自动回收；重名跳过；旧手动档案如 B 档案迁移后自动并入），导入/删除后自动重建并触发同步；同步器在规范化后追加（按 name 去重、空/缺失不改变 Clash 字节、仅追加时重渲染、上限 8MiB）；文件损坏/缺字段 → 同步退出 69、**不触碰 live**；凭据只写入该 0600 文件，不进日志/错误/审计。**生产 E2E**：初始同步后 **7 真实节点**（真实订阅 6 + 旧手动档案 B 的 1 个导入节点自动并入），PROXY `all`=9、自动 `all`=7、live=`last-good`（`4c9b4dae…`，4116 字节）、`last_result=ok`；合成 vless 临时手动档案创建后同步 exit 0/`proxy_count=8`、删除后回 `proxy_count=7`。**生产 E2E**：初始同步后 **7 真实节点**（真实订阅 6 + 旧手动档案 B 的 1 个导入节点自动并入），PROXY \`all\`=9、自动 \`all\`=7、live=\`last-good\`（\`4c9b4dae…\`，4116 字节）、\`last_result=ok\`；合成 vless 临时手动档案创建后同步 exit 0/\`proxy_count=8\`、删除后回 \`proxy_count=7\`。
- **总览 v3.2（`5159466`）**：实时流量图缩小；删除内核内存趋势图与内存 SSE（不再保留 `memoryPoints`/内存 SSE 订阅；traffic/connections/logs SSE 保留）；KPI「内核内存」保留；新增快捷切换卡（代理模式 规则/全局/直连 + PROXY 节点；生产 9 个 PROXY 选项）；导入/删除节点或手动档案后自动触发同步。**生产 CDP**：登录 200、9 tab、总览无内存趋势/KPI 在、快捷切换卡、模式切换 toast/真实 runtime global→rule、节点 DIRECT→自动（均恢复 rule/自动）、console error/warning 0、横向溢出 0、页面高 1273；订阅页有导入节点/自动同步提示。**实测**：vitest 10 文件 52 passed、JS 94.3KB/CSS 14.6KB、5000 连接堆总览 2055KiB/442 DOM 等、19 张截图 v3.2 重拍。

### Changed

- **生产布局迁移为自包含 `/home/Mirage`（`8c9900b`）**：`bin/{mirage,mihomo}`、`config/{sources,overlay,patches,panel,panel-users}.yaml` + `config/tls/`、`mihomo/{config.yaml,Country.mmdb,cache.db}`、`state/{state.json,last-good.yaml,lock,panel-history/,panel-profiles/}`、`backup/`；`/usr/local/bin/{mirage,mihomo}` 为软链；两服务 `mirage-kernel` + `mirage-panel` 直接指向 `/home/Mirage`（`ProtectHome=no`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`）。不再使用 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`。`/code/tools/Mirage` 仅作开发目录。
- **installer/units 新布局（`8c9900b`）**：`install.sh` 默认安装根改为 `/home/Mirage`；一条命令安装/自动构建/下载校验 mihomo v1.19.34 + geodata/自签 TLS/随机密码/启用两服务/healthz 行为保留；`--uninstall` 默认彻底清理 `/home/Mirage`、两 units 与软链；`--keep-data` 保留 `config/`、`mihomo/`、`state/` 与 `bin/mihomo`（移除 `bin/mirage`、units、软链）；旧归档已删，不再需要 `--purge-legacy`；`MIRAGE_ROOT` 隔离测试仍可用；`--sync-only` 兼容。
- **README 重写为精简版**（约 104 行）：能力、一条命令安装/卸载、面板访问、代理/订阅/规则要点、支持格式、`/home/Mirage` 布局、开发、保留文档索引、License；移除历史发布/长篇 FAQ/旧布局/旧归档说明。
- **文档集精简（25 → 10 个 MD）**：删除 15 篇历史/冗余文档（`plan`、`release-notes-v0.1.0/v0.2.0/v0.2.1/v0.2.2/v0.3.0`、`release-checklist` 及 v0.2.0/1/2、v0.3.0、`panel-v2-proposal`、`kumo-reference`、`optimization-roadmap`、`panel-parity`）；保留 README、AGENTS、CHANGELOG、design、ops-runbook、runtime-architecture、panel-ui、perf-report、security-totp、screenshots/README。历史发布/路线图/对照/调研追溯查 git 历史。
- **保留文档同步新布局与最终事实**：AGENTS（当前状态/生产 `/home/Mirage`/文档地图/提交/基线/待办/红线）、design（D18/§6.1/§16.20.10 生产布局、第五轮产品/测试/生产证据与提交）、ops-runbook（布局/安装/升级/卸载/回滚/备份/排障/命令速查全部改 `/home/Mirage`；7 节点/自动应用/快捷切换/RSS/备份）、runtime-architecture（拓扑/路径/16:52 快照）、perf-report（v3.2 堆/DOM/JS 94.3/CSS 14.6/52 tests/RSS 实测）、panel-ui（v3.2 截图/堆/52 tests/94.3/14.6 已回填）、security-totp（`/home/Mirage/config` 路径与 5159466）、screenshots/README（UI 已更新为 v3.2）；全部相对链接有效。
- **生产日常（16:52 部署 `5159466`）**：两服务 active；`/healthz` commit=`5159466`；原生 HTTPS `0.0.0.0:8443`、`127.0.0.1:7891/9091`、内置 30m、`--no-tun`；7 真实节点（订阅 6 + 旧手动档案 B 导入 1）、PROXY all=9/自动 all=7、live=`last-good` 4116 字节、`last_result=ok`；面板 RSS 15–28MB（当前约 17MB）、mihomo 内核 58.5–73MB（当前约 58.5MB，迁移后新进程；内核进程另计）；`backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、`pre-home-migration-20261215-1628.tar.gz`。
- 历史小节中指向已删除文档的链接已移除/改为普通文本；旧布局（`/opt/mirage` 等）只作为历史说明保留，不再作为当前生产。

## [Unreleased] — 2026-12-15 第四轮：表单/单节点/代理页修复、内核内存说明、一条命令安装与彻底卸载（历史记录）

> **未打 tag、未创建 GitHub Release**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` annotated tag 待用户确认。本小节与下方第三/二/一轮、`[0.3.0]` 共同构成发布候选。代码 HEAD **`d5a1d23`**；生产已重新部署为 **`mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08）**，标准布局两服务；`/opt/mirage` 仅当前二进制 + `mirage-b543ef6.bak` 一个回滚备份。发布验证构建仍在 `3c439d8`（不含第三/四轮），最终 tag 提交上须重建。真实数据/凭据不入库。

### Added

- **一条命令安装（`95e5469`）**：`sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<密码>']` 默认完成 `--panel --enable --init --tls` 自签、`0.0.0.0:8443`、内置 30m、`--no-tun`；自动定位/构建 mirage（`--no-build` 可禁）、自动发现/下载 mihomo **v1.19.34**（SHA256 + gzip + `mihomo -v` 校验）与 geodata（MetaCubeX country.mmdb，大小/MMDB/sidecar SHA256；失败仅警告）、未传密码随机生成仅打印一次、启用两服务并等待 healthz/state。新增 `--with-tun`/`--no-tls`/`--no-download`/`--no-build`/`--sync-only`/下载 URL/SHA 覆盖；兼容旧完整旗标与旧 sync-only 路径；幂等（已有 sources/users/证书不覆盖，panel.yaml 变更前备份）。
- **一条命令彻底卸载（`95e5469`）**：`sudo ./scripts/install.sh --uninstall` 默认停用/删除 `mirage-kernel/panel/sync/dashboard` units 与软链、`/opt/mirage`、`/etc/mirage`、`/var/lib/mirage`、`/etc/mihomo`、`/usr/local/bin/mihomo`、`/usr/local/bin/mirage`；`--keep-data` 保留配置/状态/mihomo；`--purge-legacy` 额外删除旧 `/home/Mirage`（默认不碰旧归档、`/root` 备份、nginx 系统配置）；幂等。
- **单节点/节点 URI 导入（`d5a1d23`）**：新建订阅来源新增「手动导入·节点 URI」；订阅页工具栏「导入节点」；自动识别 `vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5` URI；URL 为空但内容非空自动按手动导入；节点管理支持单条/多条 URI 导入；新增 `profile-utils.ts` 纯函数与 5 例 vitest。
- **代理页分组 `all`（`e5f1ca5`/`d5a1d23`）**：后端 mihomo adapter 返回分组可选成员 `all`（OpenAPI 已加；mock 对齐 GLOBAL + 6 个内置伪节点）；前端隐藏 GLOBAL 与 DIRECT/REJECT/PASS/COMPATIBLE 等内置伪节点；selector 下拉来自 `all`，url-test 等自动组只读并解析最终出口；新增当前分组（默认 PROXY）、节点「使用/切换」、当前项高亮、自动组禁切、测速全部/选中并发进度；新增 `proxy-utils.ts` 纯函数与 6 例 vitest。
- **内核内存说明（`d5a1d23`）**：总览「内存占用」改为「内核内存」并注明「内核进程，不含面板；面板进程约 15–20MB」（中英文）；mihomo RSS 62–73MB 为内核 Go 运行时+规则/geodata/映射的正常量级（最小合成配置≈45.9MB、加 GEOIP≈46.9MB），不是面板泄漏/UI 造成。

### Changed

- 前端预算：`make web-check` JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB；第三轮 89.4/14.3KB）；vitest **10 文件 49 passed**（新增 `profile-utils` 5、`proxy-utils` 6，`summary` +1）。
- 浏览器 JS 堆（mock，Chromium CDP GC 后，5000 连接）：总览 **2126KiB**、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB。
- 生产重部署 `d5a1d23`（15:56 +08）并完成 CDP 复核：登录 200；9 tab；表单/搜索逐字符 0 失焦；单节点导入创建（名称/内容 0 失焦、节点数=1、节点管理 1 节点）→ 删除成功（档案恢复 1 个）；代理页分组 2、真实节点 6、无 GLOBAL/COMPATIBLE 等、PROXY 下拉恰为 `all` 8 项、自动组无下拉、console 0/overflow 0；总览「内核内存」新文案（旧“内存占用”不存在）；面板 RSS ≈24MB、mihomo ≈73MB；两服务 active、同步 `no-op`/6 节点/live=`last-good` 不变。
- 19 张截图 v3.1 重拍（2026-12-15 15:47–15:55 CST；总览 1440×1470、其余桌面 1440×1100、登录 1440×1000、移动 390×844）；mock 数据：代理 2 真实节点、订阅 4 档案 8 节点；`SHOT_STRICT=1` console 0/溢出 0。
- 文档：README/AGENTS/CHANGELOG/design（D18 补充、§16.20.9、§16.4）/plan（§15 第四轮）/perf-report（内核内存实测+v3.1 堆）/panel-ui（v3.1）/panel-parity/optimization-roadmap/release notes/checklist/ops-runbook/runtime-architecture 同步；历史记录仅状态标注。

### Fixed

- **Dialog 逐字失焦**：`open={form()!==null}` 每次输入换对象使 `createEffect` 重跑 `panelRef.focus()`；改为布尔边沿信号 + 微任务校验面板内焦点 + 关闭仅恢复仍连接元素。CDP：名称/间隔/URL/内容/节点搜索/代理搜索逐字符输入 0 失焦，关闭焦点回触发按钮。
- **单节点添加失败**：新增来源类型与「导入节点」，`resolveProfileSubmission` 识别节点 URI/空 URL 非空内容，manual 隐藏 URL 显示内容提示，空 URL/空内容错误清晰；生产实测创建/删除成功。
- **代理页内置项/自动组体验**：后端暴露 `all`、mock 对齐；前端过滤伪节点/GLOBAL、自动组只读解析、节点切换/测速体验修复。
- **mihomo 内存疑问**：澄清 62–73MB 为内核正常量级（非面板/UI 泄漏），总览文案改为「内核内存」；面板 RSS 15–28MB（当前 24MB）。
- **安装/卸载复杂**：两条命令（安装/卸载）+ 自动下载校验 + keep-data/purge-legacy；隔离 smoke 与 lead 复核通过（`bash -n`/`--help`/安装卸载清理与保留/幂等）。

## [Unreleased] — 2026-12-15 第三轮：UI v3（Cloudflare 风格壳层、代理/订阅/规则增强、内存减负）（历史记录）

> **未打 tag、未创建 GitHub Release**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` annotated tag 待用户确认。本小节与下方第二轮、第一轮收尾、`[0.3.0]` 共同构成发布候选。代码 HEAD **`b543ef6`**；生产已重新部署为 **`mirage 0.3.4-dev`（commit `b543ef6`，built 2026-12-15T06:51:48Z = 14:51 +08）**，标准布局两服务。发布验证构建此前在第二轮代码 HEAD `3c439d8` 上完成（早于第三轮 `b3ff71f`/`b543ef6`）；**最终构建必须包含第三轮改动，并在最终 tag 提交上重新执行/验证**（`dist/` 不入库）。真实数据/凭据不入库。

### Added

- **Cloudflare 风格壳层（`b3ff71f`）**：左侧固定分组导航（236px）：概览（总览、流量）/ 网络（连接、代理、订阅）/ 策略与系统（规则、日志、配置、设置），当前项浅底 + 品牌色标记；顶栏含面包屑（Mirage / 分组 / 页面）、`⌘K` 命令面板（页面跳转 + 主题/语言命令，过滤、↑↓、Enter、Esc/遮罩）、内核状态 chip（kind/version/mode）、主题/语言 segmented、用户 chip/退出；细边框 + 无重阴影 + 更多留白；移动端（≤1080px）侧栏变抽屉（菜单/遮罩/Esc/导航后自动关闭）；页脚保留预算提示。保留 `#tab-*` id、`role=tablist/tab`、`aria-selected`、←/→ 键盘切换、`#/<tab>` hash 路由与 `/` 搜索聚焦；新增 `web/src/styles/shell.css`，`ui.css`/页面样式收敛。
- **代理页增强**：KPI 4 卡（分组/节点/可用/中位延迟）；分组卡（当前出口、Select 切换、分组测速）；虚拟化节点表（搜索、类型筛选、收藏 localStorage `mirage.proxies.favorites`、排序：默认收藏+延迟/延迟/名称/类型、全选/多选、**并发 4 批量测速**带进度/分批写入、节点详情 Dialog、单测速）；Provider 表 + 详情 Dialog（类型/vehicle/test_url/更新时间/节点列表）+ 更新 + 健康检查。
- **订阅页增强**：KPI 4 卡（档案/节点/平均用量/临近到期）；类型筛选 + 排序（更新时间/名称/节点数）；**顺序批量刷新远程档案**；档案卡用量/到期/节点类型分布；虚拟化节点管理（搜索/类型筛选/全选/批量删除/导入导出）；全局导出 YAML/JSON、复制订阅链接、新建/编辑/删除、备份入口保持。
- **规则页增强**：KPI 4 卡（总数/启用/禁用/累计命中）；搜索 + 状态/类型筛选 + 排序（默认/命中）；虚拟化规则表（复选框/开关/命中条形图/详情 Dialog/复制 payload）；**批量启停**（一次 `PATCH /api/v1/rules/disable` 提交 `{index: disabled}` map）；规则 Provider 更新；无 Xray 规则页。
- **浏览器内存减负**：新增纯函数 `web/src/summary.ts`（`summarizeConnections` 协议计数 + Top N 代理、`summarizeEgress`、`topRulesByHits`；不保留输入对象）与 `summary.test.ts`（4 例）；Overview 只消费摘要；完整 `connections` 数组仅在 Connections tab 活跃时保留、离开即清空；Logs 仅在 Logs tab 活跃时拉取/保留（上限 200）；Proxies/Rules/Subscriptions 节点管理统一 `virtualRange` 固定行高虚拟化。Chromium CDP GC 后（mock 5000 连接）：总览 4137→2154KiB（-48%）、连接 4208→4148（-1%，完整列表保留、虚拟渲染 19 行）、代理 4084→2199、订阅 4119→2247、规则 4136→2308、日志 4162→2317、流量 4251→2384、离开连接页回总览 4507→2674（-41%）；DOM 213–469（v2 147–426，功能增多）；500 连接 2.15–3.16MiB；24 连接演示 3.5–4.7MiB；@5000 目标机复测仍 ⏳。
- **测试/截图**：vitest **8 文件 37 passed**（新增 `summary.test.ts`）；19 张截图重拍（2026-12-15 14:34–14:47 CST；总览 1440×1450、登录 1440×1000、其余桌面 1440×1100、移动 390×844；`SHOT_STRICT=1` console 0/溢出 0）；`docs/screenshots/README.md` 与 `docs/kumo-reference.md` §8 更新。

### Changed

- 前端预算：`make web-check` JS gzip **89.4KB**（≤120KB）、CSS gzip **14.3KB**（≤15KB；第二轮 80.3/13.9KB）；无新运行时依赖/无 ECharts/CDN；无 Go 路由/API/OpenAPI 变更（新增 `api.setRulesDisabled(patch)` 仅复用现有 `PATCH /api/v1/rules/disable` map；批量操作在客户端顺序/受限并发调用现有端点）。
- 生产重部署为 `b543ef6`（14:51 +08）并完成 CDP 复核：`/healthz` 返回 `0.3.4-dev`/`b543ef6`；登录 200；9 tab 全部存在且可切换；总览/代理/订阅/规则正常渲染；console error/warning 0；横向溢出 0；面板 RSS 登录后约 17.8MB；两服务 active、端口/配置/状态不变（`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`）。
- 文档：README/AGENTS/CHANGELOG/design（§16.4、§16.9.3、§16.10、§16.11、§16.20.8）/plan（§14 第三轮）/perf-report/panel-ui/panel-parity/optimization-roadmap/release notes/checklist/ops-runbook/runtime-architecture/security-totp 同步第三轮；历史记录仅保留状态标注。

### Fixed

- **面板登录后 RSS 偏高（`b543ef6`）**：argon2id 校验按 `m=64MiB` 临时分配，Go 堆页未及时归还 OS，登录后面板 RSS 曾达 **≈98MB**（旧面板约 20.5MB）。在 `internal/panel/auth/middleware.go` 的 `VerifyPassword` 后调用 `debug.FreeOSMemory()` 归还临时内存（登录低频，代价可接受）；登录后 RSS **15–17MB**（当前观测约 18MB 波动，低于旧基线）。不改变哈希参数/会话/CSRF/限流/审计语义；登录失败路径同样归还。
- 迁移后首轮 `ExecStartPre` chown 失败（`CAP_CHOWN`，`3c439d8`）、小写 `country.mmdb`（`52c0fe5`）、`text/html` + base64 订阅误判（`7bd6ed4`）等第二轮修复保留。

## [Unreleased] — 2026-12-15 第二轮：通用订阅格式、简化部署、UI/图表优化与真机验收（历史记录）

> **第二轮记录（历史）**：以下为 2026-12-15 第二轮（D17/D18/Kumo 图表/本机真机验收）的变更；当前代码 HEAD 为 `b543ef6`、生产运行 `b543ef6`（第三轮已重部署，见上一小节）。第二轮代码 HEAD 为 `3c439d8`；曾于 `3c439d8` 上验证 `make release RELVER=0.3.0`（4 二进制 + `SHA256SUMS`，早于第三轮 UI/内存提交）；**最终 tag 确认后需在最终 tag 提交上重新执行 `make release RELVER=0.3.0` 重建**。真实订阅/节点/口令/主机名/IP 不入库。

### Added

- **通用订阅/节点格式（D17，`7bd6ed4`）**：新增纯 Go 包 `internal/subconv`（stdlib + yaml.v3，无新依赖）：自动识别 Clash YAML（原字节透传）/ base64 URI 列表（标准/raw/URL-safe、有无 padding、空白换行）/ 明文 URI 列表或单 URI；支持 `ss`（legacy/SIP002/明文、obfs-local/simple-obfs、v2ray-plugin）、`vless`（tls/reality/none；tcp/ws/grpc/http/h2；flow/sni/fp/pbk/sid/spx/alpn/packetEncoding）、`vmess`（base64 JSON）、`trojan`、`hysteria2/hy2`、`tuic`、`socks5/socks`；节点名 fragment 解码/确定性生成、重名 `" 2"`/`" 3"` 去重、≤5000 节点/8MiB；错误/警告只含行号/协议/字段名（不支持的协议只报 scheme），**不回显 URI/UUID/密码/公钥/节点名**；`allowInsecure` 映射 `skip-cert-verify` + 中间人风险警告（reality/none 下忽略并提示）。
- **同步来源扩展**：`sources.yaml` 的 `source.url` 支持 http(s) 订阅地址或**单个节点 URI**（跳过 HTTP 拉取）；新增可选 `source.nodes`（节点 URI 列表，与 url 拉取结果合并追加；仅 nodes 时跳过 HTTP 拉取；HTTP 拉取失败不退化）；`mirage init --url` 接受节点 URI；`deploy/sources.example.yaml` 增说明；配置期非法节点 URI → 65、拉取内容无法规范化 → 69，均不触碰 live。
- **面板写路径规范化**：订阅档案（远程拉取、手动粘贴、节点导入、备份导入）统一经 `subconv` 规范化为 Clash YAML 后存储；节点导入支持 `proxies` 映射/裸数组/URI 列表；内置 `/sub/{token}`、导出、用量、`Profile-Update-Interval` 行为不变；`api/openapi.yaml` 描述同步。
- **HTML 判定改 body-first**：`internal/fetch` 与 `profiles/fetch.go` 仅当正文 trim 后以 `<` 开头才判 HTML；部分订阅返回 `Content-Type: text/html` 但正文为 base64 URI 时正常放行（真实订阅即此情况），真 HTML 仍拒绝；新增 `html_body_test.go`。
- **简化部署（D18，`d76b661`）**：`panel.yaml` 新增 `tls: {cert_file,key_file}`（成对、绝对路径；启动加载失败退出 78；TLS 1.2+/HTTP2；TLS+auth 强制 `cookie_secure=true`）与 `sync.auto_interval`（默认 0；>0 需 `run_command`；标准安装 30m）；`mirage serve` 原生 HTTPS、`/ui` 与 `/ui/` 302 到 `/`、启动日志带 scheme；`syncview.StartScheduler`（首次在 interval 后触发；固定 argv/超时/互斥；并发跳过；不写 actions 审计/不更新 `last_run`；ctx 停止；日志只记退出码/耗时）。
- **两服务模板与一条命令安装**：新增 `deploy/mirage-kernel.service`（`ExecStartPre` 预同步 + `mihomo -d /etc/mihomo`；root + `CAP_CHOWN CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`；`DeviceAllow=/dev/net/tun`）；`deploy/mirage-panel.service` 更新为原生 HTTPS + 内置调度；删除 `deploy/mihomo.service.example`；`mirage-sync.service/.timer` 仅保留给 sync-only；`scripts/install.sh` 支持一条命令部署面板（`--panel --enable --init --url ... --mihomo-bin ... --geodata ... --mixed-port ... --controller-port ... --listen ... --tls|--tls-cert/--tls-key --admin-password ... --auto-interval ... --no-tun`；幂等、备份、密码经 stdin 哈希、自签/复用/复制证书、健康检查、停用移除旧 sync timer 与 nginx dashboard、`--uninstall`）；`--geodata` 小写 `country.mmdb` 规范为 `Country.mmdb`。
- **面板 UI/图表优化（`03cffdb`）**：参考 [Kumo Charts](https://kumo-ui.com/charts/) 重做图表（语义/分类色、渐变面积、平滑线、淡网格、无重轴边框、hover 十字线 + tooltip、可交互图例、内存阈值线、连接趋势柱状、Donut 重做、加载骨架/空态）；9 页 + 登录 + 顶栏对齐与间距统一，清理历史冗余 CSS（`style.css` 缩减 + `styles/polish.css`）；未引入 ECharts/新依赖/CDN（uPlot+SVG）；19 张截图重拍，`docs/screenshots/README.md` 与 `docs/kumo-reference.md` 更新。
- **测试**：subconv 表驱动（协议/参数/错误/脱敏/base64 变体/Clash 透传/去重/上限/AppendNodes）；config `source.nodes`/节点 URI/脱敏/上限；app 节点 URI/仅 nodes/base64/Clash+nodes/失败保 live/幂等/init；profiles 手动/远程/节点导入/备份/HTML；server 集成；panelcfg TLS/auto_interval；serve TLS 启动/证书失败/强制 cookie_secure；调度器；`/ui` 重定向。Go 测试函数 **425**（默认 412 / xray 423）。
- **真机验收（本机参考，TUN 关闭）**：真实订阅（base64 URI：1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34；E2E **PASS=13 / FAIL=0**；生产迁移标准布局（两服务、原生 HTTPS 8443、7891/9091、无 nginx/timer/8081/6060）；真实同步 `no-op`（首次 `reloaded`）、`proxy_count=6`、live=`last-good`（`22079a39…`，live 3612 字节）；6/6 节点延迟 **102–192ms**（生产复测；临时沙箱早期 346–1735ms 仅参考）；代理 204（约 48ms）；9 tab/登录/401/403/CSRF/同步 run=0；浏览器无 console error/横向溢出；旧初始密码文件已删除。
- **发布产物验证**：在最终代码 HEAD `3c439d8` 上 `make release RELVER=0.3.0` 产出 4 二进制（linux/amd64+arm64 × 普通/xray，version `0.3.0`，commit `3c439d8`）+ `SHA256SUMS`（`dist/` 清理不入库；最终 tag 提交上重建）。

### Changed

- 生产布局：由旧 `/home/Mirage`（www + nginx + timer，0.3.4-dev `ec5e061`，已归档）迁移到标准布局 `/opt/mirage` + `/usr/local/bin/{mirage,mihomo}` + `/etc/mirage`（含 `tls/panel.{crt,key}` 复用旧证书）+ `/etc/mihomo`（有效 `Country.mmdb`）+ `/var/lib/mirage`；旧 `mirage-dashboard`/`mirage-sync.*` 停用移除（旧 unit 在迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`）；旧 `/home/Mirage` 与非 git MD 保留未删；旧初始密码文件删除。
- 内核 unit 增加 `CAP_CHOWN`（`3c439d8`）：修复生产迁移首轮 `ExecStartPre` 的 sync 无法 chown live 属组 `mihomo`（退出 74）的问题；幂等重跑 install.sh exit 0 确认。
- E2E 脚本（`52c0fe5`）：`--geodata` 小写文件规范为 `Country.mmdb`；步骤 1 `mihomo -t` 使用 `-d HOME_DIR` 与 sync 校验一致；旧生产无效 `country.mmdb` 不再复用。
- `api/openapi.yaml`：补充通用格式/规范化描述；契约仍为 56 ops / 50 paths / 69 schemas。
- 文档：README/AGENTS/design（新增 D17/D18、§7.5/§7.6、§16.20、§4.3/§6/§11/§12/§13/§17 更新）/plan（§13 第二轮）/ops-runbook/runtime-architecture/panel-ui/panel-parity/perf-report/optimization-roadmap/security-totp/release notes/checklist 更新；旧截图、旧模板、旧 nginx/timer 生产表述清理（历史语境保留）；历史发布记录仅做状态标注/事实纠错。

### Fixed

- 真实订阅返回 `Content-Type: text/html` 但正文为 base64 URI 被误判 HTML 的问题（改 body-first）。
- 生产迁移时 /etc/mihomo live 无法 chown 为 `mihomo`（退出 74）的问题（kernel unit `CAP_CHOWN`，`3c439d8`）。
- 小写 `country.mmdb` 在 mihomo v1.19 不被识别、触发联网下载/超时的问题（`52c0fe5`/install.sh 规范为 `Country.mmdb`）。
- 旧 `/home/Mirage/mihomo/country.mmdb` 无效（MMDB invalid）的问题（换有效 geodata）。
- 旧下游/旧布局遗留：旧初始密码文件已删除；旧 `mirage-dashboard`/`mirage-sync.*` 已停用移除。
- 登录页/Icon/TLS 诊断/订阅间隔等第一轮修复保留（见下方第一轮小节）。

### Docs

- 本轮文档与验收回填由 lead 作为 docs 提交收口（仅改文档，不改代码/二进制）；未执行项保持 ⏳（tag/Release、24h soak、Debian 12 arm64 VPS/TUN、JS 堆@5000、Xray 真机、新布局回滚演练）。

## [Unreleased] — 2026-12-15 第一轮收尾（v0.3.0 发布候选；历史记录）

> **第一轮收尾记录（历史）**：以下为 2026-12-15 第一轮的修复、清理与验证；生产旧布局 `/home/Mirage`（`0.3.4-dev`/`ec5e061`）已在第二轮迁移后停用归档，当前状态以本轮（上一小节）与 [design §16.20](docs/design.md#1620-2026-12-15-第二轮通用订阅格式--简化部署--ui-与图表优化--真机验收本机参考) 为准。`v0.3.0` 仍待用户确认；第一轮曾从 `ec5e061` 验证构建（4 二进制 + `SHA256SUMS`），第二轮已在 `3c439d8` 上重新验证构建。

### Fixed

- 面板登录页回归（2026-12-15）：`authAPI.session()` 曾把鉴权启用时 `/api/v1/auth/session` 的 401 JSON（`{"error":…}`）当作已登录会话返回，导致未登录访问时登录表单不出现、面板直接显示 401 错误；现由纯函数 `parseSessionResponse` 区分 200 会话 / 200 SPA 回退 / 401 错误，新增 5 个 vitest 用例，并经真实 Chromium 验证登录→9 个 tab 正常。（commit `715400b`）
- 面板图标消失回归（2026-12-15）：`Icon` 的 `PATHS` 曾保存模块级静态 JSX 节点，同一图标同时出现在头部（主题切换、tab）与页面（总览卡片、设置页主题卡）时被 Solid 搬移，导致头部图标缺失；改为工厂函数，每次渲染创建独立节点。（commit `715400b`）
- 订阅拉取 TLS 证书错误细分（2026-12-15）：按证书过期 / 尚未生效 / 不受信任 / 主机名不匹配 / 其它无效输出可操作提示；保持永久失败（69）、不重试与 URL 脱敏；新增确定性证书单测与分类表驱动测试；design §7.2 已同步。（commit `cb4bc6c`）
- 订阅档案 `Profile-Update-Interval` 未落库（2026-12-15）：远程订阅创建/刷新时同步为 `interval_hours`（响应头缺失保留原值；创建缺省补 12h），新增 `TestProfileIntervalFromUpstream` 与存储层断言；OpenAPI 描述同步。（commit `715400b`）

### Changed

- CI 增加 `go test -tags xray ./... -count=1` 与前端 `npm test`（vitest）；`internal/cli` 的 serve 测试按 `xray` 构建标签拆分为 `serve_noxray_test.go` / `serve_xray_test.go`，xray 构建不再尝试绑定 8081/6060；CI 同时执行 xray build/vet 与 arm64 交叉构建。（commit `d1b6afc`）
- `Makefile` 默认版本更新为 `VERSION=0.3.4-dev`、`RELVER=0.3.0`（仍可命令行覆盖）。（commit `d1b6afc`）
- 依赖整理：`go mod tidy` 将 `golang.org/x/crypto`（argon2id）从 indirect 归入直接依赖，并清理 `go.sum` 中已不用的旧版本条目；仅 `go.mod`/`go.sum`，无新增/升级依赖、无代码/二进制变化。（commit `c022916`）
- `api/openapi.yaml` 补全为 v0.3.0 全量契约（56 个操作 / 50 个 path / 69 个 schema，覆盖 P0–P14 与 O1–O4；`servers: [/]`；cookieAuth + csrfToken；YAML 解析与路由差集校验通过）；此前仅 P0–P3 的限制解除。（commit `9521b86`）
- 部署模板/生产对齐（2026-12-15）：生产 `mirage-panel.service` 移除 `--pprof`（6060 不再监听；`--pprof` 仍为可选开发/压测开关，`scripts/perf.sh` 自带）；Description 更新为「Mirage 自研面板（mihomo/Xray 管理面板）」；`mirage-sync.timer` 的 `OnBootSec=45s` 与仓库模板对齐（原 60s），`OnUnitActiveSec=30min`、`Persistent=true` 不变。
- 部署清理：生产 `/home/Mirage` 从约 260MB 清理到约 85MB（删除 22 个旧版本/临时二进制、旧截图/测试产物、旧日志/脚本、旧 overlay 备份等）；保留当前二进制、mihomo、回滚备份 `mirage-0.3.3.bak`、配置/状态/live/审计及非 git 部署文档。
- 仓库清理：删除 97 张分阶段验收旧截图；替换为当前 UI 截图 19 张 + `docs/screenshots/README.md`（浅色中文 10、深色 4、移动端 3、英文 2；全部 mock 内核 + 合成数据，浏览器 JS 堆约 2.4–4.2 MiB@24 连接演示数据）。

### Added

- 文档全量重写（2026-12-15）：`README.md`、`AGENTS.md`、`CHANGELOG.md`、`docs/release-notes-v0.3.0.md`、`docs/release-checklist-v0.3.0.md`、`docs/design.md`、`docs/plan.md`、`docs/ops-runbook.md`、`docs/runtime-architecture.md`、`docs/panel-ui.md`、`docs/optimization-roadmap.md`、`docs/panel-parity.md`、`docs/perf-report.md`、`docs/security-totp.md` 与历史发布记录状态标注；统一版本表述为「最新 tag v0.2.2 / v0.3.0 发布候选（tag 待确认）/ 生产 0.3.4-dev ec5e061」。
- `docs/screenshots/README.md`：当前 19 张 UI 截图索引、合成数据说明与 CDP 复现命令。
- 验证证据（2026-12-15，收尾）：`make check`、`go test -tags xray ./...`、`go test -race ./...`、`go vet -tags xray`、xray 构建与 linux/arm64 交叉构建全绿；vitest 7 文件 33 passed；`make web-check` JS gzip 75.0KB / CSS gzip 12.6KB；`scripts/e2e-real.sh` 沙箱 PASS=13 FAIL=0（合成订阅 + 真实 mihomo v1.19.34，TUN 未启用）；`scripts/perf.sh --connections 5000 --duration 10`：connections p50 6.58ms / p95 9.77ms / body 1.78MB，overview p50 1.45ms / p95 2.29ms，filtered p50 3.90ms，RSS 基线 25.3MB / 负载 23.6MB（波动），goroutine 15，CPU 8.2%；`make release RELVER=0.3.0` 验证构建成功（4 二进制 + `SHA256SUMS`，从 `ec5e061`）。
- 生产验证（2026-12-15）：`/home/Mirage` 升级到 `0.3.4-dev`（`ec5e061`），四服务 active；`/healthz` 200；`/` 经 8443 200；未登录 `/api/v1/meta` 401；真实 Chromium 登录成功、9 个 tab 可切换、无错误横幅；回滚备份 `mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）保留。
- 生产同步事件记录（非缺陷）：2026-12-15 上游 3x-ui 面板 TLS 证书过期，同步按预期退出 69；live 与 `last-good`（sha `579bb8bd…`）未变，`last_result=source-unavailable`、`last_error` 含「TLS 证书已过期…」新文案；待上游续期自动恢复。

### Docs

- 新增/更新文档见上；历史发布记录（v0.1.0、v0.2.0、v0.2.1、v0.2.2）保留为历史，不改变其当时结论。
- 旧布局归档与旧初始密码文件已在后续轮次按用户要求清理；对外说明以仓库保留文档为准。

## [0.3.0] - 2026-12-14

发布候选（待用户确认后打 annotated tag `v0.3.0`）：统一项目优化 O1–O5 与面板能力补齐（P9–P14、P8.7）。历史发布说明/清单已随文档精简删除，追溯见 git 历史。

### Added

- 功能补齐（O4）：订阅档案复制（`POST /api/v1/profiles/{id}/duplicate`，新 ID/新内置订阅 token、名称追加 ` (副本)`、副本独立）；全局节点导出（`GET /api/v1/profiles/export?format=yaml|json`，仅节点，不含订阅 URL/token/用量）；写操作审计（`internal/panel/audit`：环形 200 条 + `history_dir/actions.jsonl`，记录连接关闭/切换节点/规则启停/运行时设置/Provider 更新/缓存清理/订阅与节点变更/备份导入/配置应用/手动同步等 17 类写操作的成功与失败，`GET /api/v1/audit/actions`，不含请求体与凭据）；订阅页「复制」「导出全部节点」与设置页「操作审计」卡片。
- 同步器状态与手动触发（O1）：总览新增「同步器状态」卡片（只读 `state.json`：结果/最近成功/节点数/SHA/待重载/错误），`panel.yaml` 新增 `sync.state_dir`/`sync.run_command`/`sync.timeout`；新增 `GET /healthz`（免鉴权探活）、`GET /api/v1/sync`、`POST /api/v1/sync/run`（固定 argv，不经 shell）。
- UI 一致性与主题（O2）：4 种强调色（橙/蓝/绿/紫，亮/暗两套，设置页「外观与语言」单选卡 + localStorage）；图表系列/Donut aria/Dialog 默认文案走 i18n（英文界面无中文残留）；无引用的 `Card`/`UPlotChart` 组件清理；代理/规则/配置/订阅页加载骨架（`SkeletonRows`，读屏播报）。
- 交互体验（O3）：tab 与 hash 路由联动（`#/connections` 可收藏/刷新保留、前进后退可用、Xray 非法页回退）；连接/规则/代理/日志筛选排序持久化；配置页「未保存」Badge、切换/刷新确认、`Ctrl/Cmd+S` 校验；应用前 diff 预览（`+N/-M` 与统一 diff）；`/` 聚焦当前页搜索框；连接/日志导出 CSV（UTF-8 BOM，Excel 中文不乱码）。

- 订阅档案与节点管理（P9）：订阅档案（远程/手动内容，`/api/v1/profiles`）、节点增删与导入/导出、内置订阅链接 `GET /sub/{token}`（与面板鉴权隔离、token 即凭据）；`internal/panel/profiles` 持久化（0600、原子写、重名/冲突校验）。
- 页面 UI 统一整改（P10）：连接/流量/代理/规则/日志/配置统一到 `page-head → card → table/list` 体系，表格列对齐、工具栏单行化、移动端适配。
- 订阅用量与到期展示（P11）：解析 `Subscription-Userinfo`，订阅卡片显示已用/总量/剩余天数/到期、上传下载量，≥80%/≥95% 告警色。
- 整包备份与恢复（P12）：`GET /api/v1/backup/export`、`POST /api/v1/backup/import?mode=merge|replace`，仅含订阅档案与 token/userinfo，不含面板密钥与用户；前端导入 Dialog 与危险操作确认。
- 设置页与面板信息（P13）：`GET /api/v1/panel`；外观与语言、备份与恢复（自配置页迁移）、关于（版本/内核/运行时长/认证/TOTP/预算）、操作审计（O4）与高级提示。
- DNS 查询测试与 MetaCubeXD 对照（P14）：`GET /api/v1/dns/query`（经内核 `/dns/query`，类型/RCName 白名单、Xray 501 降级）；功能对照账本（历史文档，已随精简删除）。
- 运维与发布（O5）：[docs/ops-runbook.md](docs/ops-runbook.md)（部署布局、健康检查、升级/回滚、故障处理、凭据轮换、发布后回填）；v0.3.0 发布说明/清单；升级→回滚→再升级演练记录。

### Fixed

- 空操作审计返回 `[]` 而非 `null`，前端对空值兜底（`c5fe4bb`）。
- 配置应用弹窗与 Xray 配置页文案/布局、订阅页操作按钮换行等 UI 问题（P14 前）。
- 运行时配置/规则等写操作缺审计的问题（O4 接入 17 类）。

## [0.2.2] - 2026-12-14

面板详情与 Xray 配置页（annotated tag `v0.2.2`）。历史发布说明已删除，追溯见 git 历史。

### Added

- 面板交互增强（P8.7）：代理 provider 详情 Dialog（`GET /api/v1/providers/{name}`）与连接详情 Dialog；Xray 模式开放「配置」tab，复用安全下发流水线（`xray run -test` → 原子写 → 重启 → 探测 → 失败回滚 → 审计）。

## [0.2.1] - 2026-12-14

界面重做与页面能力增强版本（annotated tag `v0.2.1`）：Kumo 参考的 UI 规范落地、移动端与可访问性、每页可操作能力扩展。历史发布说明已删除，追溯见 git 历史。

### Added

- UI 规范与组件（P8.5）：参考 Cloudflare Kumo（MIT）重做语义 token（表面层级/线条/圆角/焦点）、按钮/输入/下拉/开关/表格/对话框/Toast/空态组件与 43 个内联图标；总览重构（状态条 + 指标卡 + 流量/内存/连接趋势/网络类型/热门代理/出口延迟/规则命中 Top5）；连接页批量关闭 Dialog 化。
- 页面能力（P8.6）：运行时设置（模式/日志级别/混合端口/监听地址/allow-lan/IPv6/TCP 并发/统一延迟，`PATCH /configs` 即时生效且不落盘）、FakeIP/DNS 缓存清理、规则命中统计与排序、规则 Provider 更新、分组/单节点测速、连接排序/流量合计/关闭筛选结果、日志暂停/搜索/清空/自动滚动。
- 运维加固：`mirage-kernel.service`/`mirage-sync.service`/`mirage-sync.timer` systemd 化；面板 pump 断流自动重连（内核重启后 SSE 自动恢复）；`serve --pprof` 调试开关（仅本机）。
- 发布工具：`make release RELVER=0.2.1` 产物（amd64/arm64 × 普通/xray，SHA256SUMS）。

### Fixed

- 面板重启后不再依赖 `PartOf` 被动联动（`Restart=always`）；外部进程退出导致的面板/同步停摆问题（systemd 化）。
- 图表 x 轴窗口与刻度重复、图例亮色重叠、连接页虚拟表格行重叠、配置页开关行布局、规则 `hit_at` 零值显示 1970 等问题。

## [0.2.0] - 2026-12-14

首个正式发布版本（annotated tag `v0.2.0`，2026-12-14）：同步器（原 v0.1 范围）+ 自研面板（阶段二 P0–P8）。历史发布说明/清单已删除，追溯见 git 历史。

### Added

- 面板性能专项（P7）：`connections` SSE 快照改为发布端一次序列化并在订阅者间共享（5k 连接 + 10 SSE 场景峰值 RSS 99–114MB → 23–41MB、CPU 40%+ → ~8%）；新增 `scripts/perf.sh`/`make perf`（延迟/RSS/goroutine/CPU/soak/pprof heap）与 `docs/perf-report.md`；`serve --pprof` 本机调试开关（默认关闭）。
- 面板配置安全下发（P3）：live 原文编辑（运行时设置表单于 P8.6 补充；通用 YAML 表单未实现）+ L1/`mihomo -t`/`xray run -test` 校验 + diff + 原子写 + 重载/重启 + 探测 + last-good 回滚 + 审计（`panel-history/audit.jsonl`），违例即拒绝且 live 不变。
- 面板 Xray 适配（P4）：gRPC 统计（inbound/outbound/user 标签聚合、内存、版本）与配置安全下发（重启/探测/回滚）；无 API 的能力 501 降级；`make build-xray`/`-tags xray` 可选构建。
- 面板体验（P5）：明/暗/跟随系统主题、中英切换（无运行时依赖）、移动端断点与可访问性（tablist 键盘、skip-link、焦点环、reduced-motion）。
- 面板鉴权（P6）：argon2id 密码、`serve --hash-password`、会话 Cookie、CSRF token+Origin 双校验、RFC6238 TOTP、登录限流/锁定、`mirage-panel.service` 与 `install.sh --panel`。
- 统一二进制：`mirage serve` 自研面板（SolidJS+Vite 前端内嵌、SSE、单例上游流、低内存预算）。
- 订阅拉取：超时/重试/响应大小上限、`Permanent`/`Temporary` 错误分类、HTML 与错误 URL 诊断。
- overlay 深合并：map 递归合并、数组整体替换、`prepend-*`/`append-*` 指令、`proxies`/`proxy-providers` 禁写、`*`/`$ALL`/`[]` 占位展开、D9 默认分组与默认规则、悬空规则检查。
- 节点补丁引擎：`match`（点路径 + Go 正则/精确值，AND）+ `set`/`delete`，加载期校验与运行时冲突检测。
- 双层校验：L1 本地结构检查 + `mihomo -t` 内核校验，失败绝不替换 live。
- 原子写：同目录临时文件、`0640`、属组、文件与目录 `fsync`、`rename`。
- 重载与探测：`PUT /configs?force=true`、`GET /version` 控制器探测、可选连通性探测（默认关闭）。
- 失败自动回滚 `last-good`；回滚失败退出 70 并提示人工恢复步骤。
- `state.json` + `flock` 排它锁 + sha256 幂等 no-op；`status` 人类可读与 `--json` 输出。
- CLI：`init`（交互/非交互）、`sync`（`--dry-run`/`--output`/`--no-reload`/`--force`）、`status`、`rollback`、`version`。
- systemd 交付：`mirage-sync.service`/`.timer`、`mihomo.service.example`、`scripts/install.sh`（幂等、`--init`/`--enable`/`--uninstall`、安装 `/usr/local/bin/mirage` 命令入口）。
- 手动真机 E2E：`scripts/e2e-real.sh`（默认关闭 TUN、沙箱目录、含面板不可达故障演练）。
- 文档：`docs/design.md`、`docs/plan.md`、`AGENTS.md`、`docs/release-checklist.md`、README 用户文档。
- 开源发布准备：MIT `LICENSE`、GitHub Actions CI（`.github/workflows/ci.yml`）、Go module path `github.com/cmsolcn/mirage`、README 仓库地址/目标平台/许可证说明。
- 面板/运维：Xray 标签流量为空时提示统计前置条件（policy.system.stats*）；`install.sh` 新增 `--xray` 变体安装（含 gRPC 统计/配置下发）
- 自研面板（阶段二）：Go 单二进制 `mirage serve` + SolidJS 内嵌前端、SSE 单上游流；mihomo 只读/交互/配置安全下发（校验+diff+原子写+重载+回滚+审计）；Xray gRPC 统计/标签流量/配置应用与重启（`xray` build tag）；主题/i18n/移动端/可访问性；**P6 鉴权**：argon2id + 会话 Cookie + CSRF + 可选 TOTP + 登录限流/锁定，`mirage-panel.service` 与 `install.sh --panel`。

### Fixed

- `scripts/install.sh --init`：先播种 `patches.example.yaml` 导致 `mirage init` 因“输入文件已存在”失败；改为 `--init` 时不播种、交给 init 生成，配置已存在时跳过 init 并提示备份。
- `--no-reload`（或 `reload.mode=none`）下，拉取/校验失败时 CLI 不再误报“live 已替换/已重载”成功摘要：现输出“live 保持不变（退出 0）”并在 `SyncResult.KeptLive` 标记该降级路径。
- 修正 `.gitignore` 未跟踪 `internal/app/testdata/m4/{overlay,patches}.yaml`：此前干净 clone / GitHub Actions 会因缺少 M4 golden 依赖 fixture 而测试失败（已改为仅忽略仓库根目录输入文件）。
- `mirage status` / `mirage rollback` 等命令在非 root 用户下读取默认 `/etc/mirage` 被拒绝时，错误信息后追加提示：可改用 `--dir` 指定可读目录，或以 root（systemd）运行。
- 幂等 no-op 的摘要行现在携带 controller 版本（此前该字段为空），便于确认 controller 在线。

### Failure guarantees

- 任何失败路径：live 不变，或回滚到 `last-good`；回滚也失败时退出 70 并给出恢复指引。
- `--no-reload`/`reload.mode=none`：写入 live 后置 `reload_pending`，下次正常 sync 自动补重载并更新 last-good。

### Known limitations

- **POC-4 TUN 真机冒烟与真机安装 → 重启 → timer 未执行**（目标 VPS 为 Debian 12 arm64，由用户运行 `scripts/e2e-real.sh`），发布 gate 未全部满足，尚未打 `v0.1.0` tag。
- 开发与假环境验证在 Debian 13 amd64 完成；目标 VPS 架构 arm64（linux/arm64 交叉构建已通过）。
- 同步周期固定 30 分钟；`Profile-Update-Interval` 自适应、地区自动分组留到 v0.2。
- 规则含 `GEOIP` 且 mihomo 工作目录缺少 geodata（`Country.mmdb`/`geoip.metadb`）时，`mihomo -t` 会尝试联网下载；受限网络请预置 geodata（`scripts/e2e-real.sh --geodata`）或去掉 GEOIP 规则。

## [0.1.0] - 未单独发布

原计划在 VPS 真机验收后打 tag，随后进入阶段二统一重构；其同步器内容随 v0.2.0 一并交付，`v0.1.0` 不再单独打 tag（详见发布清单「版本关系」）。

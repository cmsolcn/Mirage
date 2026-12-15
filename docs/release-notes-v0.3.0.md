# Mirage v0.3.0 发布说明

> **发布状态**：**发布候选（2026-12-15 第四轮收口）**；`v0.3.0` annotated tag 与 GitHub Release 待用户确认后创建，**尚未发布**。最新正式 tag 仍为 `v0.2.2`；`v0.1.0` 未单独发布（内容随 `v0.2.0` 交付）。
> **范围**：v0.2.2 之后的 **P9–P14 + O1–O5**，加上 **2026-12-15 第一轮收尾**、**第二轮**（D17 通用订阅/节点格式、D18 简化部署、Kumo 风格图表与布局优化、本机真机验收参考）、**第三轮 UI v3**（Cloudflare 风格壳层、代理/订阅/规则增强、浏览器与面板内存减负）与**第四轮**（表单失焦/单节点导入修复、代理页分组重构、mihomo 内核内存说明、一条命令安装/彻底卸载）。明细见 [CHANGELOG.md](../CHANGELOG.md)，逐项状态见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)，运维步骤见 [ops-runbook.md](ops-runbook.md)。
> **构建与生产**：代码 HEAD 与生产运行 **`0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，linux/amd64）**，标准布局（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）+ 两服务（`mirage-kernel`、`mirage-panel`）；**第四轮已重新部署**（`/healthz` 返回 `0.3.4-dev`/`d5a1d23`），`/opt/mirage` 仅当前二进制 + `mirage-b543ef6.bak` 一个回滚备份。发布验证构建 `make release RELVER=0.3.0` 此前在第二轮代码 HEAD `3c439d8` 上完成（不含第三/四轮）；**最终构建必须包含第三/四轮改动，并在最终 tag 提交上重新执行/验证**（`dist/` 收尾清理、不入库）。旧 `/home/Mirage` 布局已停用归档。

## 亮点

- **通用订阅/节点格式（D17）**：不再局限于 3x-ui/Clash 订阅。`source.url` 支持 http(s) 订阅（正文自动识别 **Clash YAML / base64 URI 列表 / 明文 URI 列表/单个 URI**）或**单个节点 URI**；新增 `source.nodes` 节点 URI 列表（与 url 结果合并追加，仅 nodes 时跳过 HTTP 拉取）；`mirage init --url` 接受节点 URI。支持 `ss`（legacy/SIP002/明文、obfs-local/simple-obfs、v2ray-plugin）、`vless`（tls/reality/none；tcp/ws/grpc/http/h2；flow/sni/fp/pbk/sid/spx/alpn/packetEncoding）、`vmess`、`trojan`、`hysteria2/hy2`、`tuic`、`socks5/socks`。Clash YAML 原字节透传，旧行为零回归。详见 [design §7.5](design.md#75-订阅格式与节点规范化d17)。
- **简化部署（D18）**：`mirage serve` 原生 HTTPS（`panel.yaml tls.*`，TLS 1.2+/HTTP/2；证书加载失败退出 78；TLS+auth 强制 `cookie_secure=true`）；内置定时同步 `sync.auto_interval`（标准安装 30m；与手动触发互斥、不写 actions 审计/不更新 `last_run`）；标准部署只需 **两个常驻服务**（`mirage-kernel` + `mirage-panel`），**不再需要 nginx 反代与 sync timer**；`scripts/install.sh` 一条命令完成安装/配置/证书/管理员/启用/健康检查；`/ui`、`/ui/` 由 server 302 到 `/`。详见 [design D18](design.md#d18简化部署原生-https--内置定时同步--两服务2026-12-15-第二轮)。
- **面板 UI/图表优化（第二轮）**：参考 [Kumo Charts](https://kumo-ui.com/charts/) 重做图表——语义色/分类色、渐变面积、平滑线、淡网格、无重轴边框、hover 十字线 + tooltip、可交互图例（当前值/点击隐藏或恢复）、内存阈值参考线、连接趋势柱状、Donut 重做、加载骨架/空态；9 页 + 登录 + 顶栏图标/文案/对齐与间距统一，清理历史冗余 CSS。未引入 ECharts/新依赖/CDN（继续 uPlot+SVG）；19 张截图重拍。
- **UI v3：Cloudflare 风格壳层 + 代理/订阅/规则增强 + 内存减负（第三轮，`b3ff71f`/`b543ef6`）**：左侧分组导航（概览/网络/策略与系统）+ 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动端抽屉；细边框、无重阴影、更多留白。**代理**：KPI/分组卡/虚拟化节点表（搜索/类型/收藏/排序/多选/并发 4 批量测速/详情）/Provider 详情与操作；**订阅**：KPI/筛选排序/批量刷新远程/用量到期/节点类型分布/虚拟化节点管理（搜索/类型/全选/批量删除）/导入导出/复制订阅链接；**规则**：KPI/搜索状态类型筛选排序/虚拟化表/批量启停（一次 PATCH map）/详情与复制 payload/命中条形图/Provider 更新。**内存**：5000 连接浏览器 JS 堆总览 4137→2154KiB（-48%）、代理/订阅/规则/日志/流量各降约 44–46%、离开连接页回总览 4507→2674KiB；连接页 4208→4148KiB（完整列表保留，虚拟渲染 19 行）；**面板登录后 RSS 15–17MB**（修复前 argon2id 临时 64MiB 未归还曾致 ≈98MB；旧面板约 20.5MB）。JS gzip 89.4KB/CSS 14.3KB（≤120/15）；19 张截图重拍（总览 1440×1450）。详见 [design §16.20.8](design.md#16208-第三轮-ui-v3cloudflare-风格壳层三页增强与内存减负2026-12-15-14481451)。
- **第四轮修复与一条命令安装/卸载（`e5f1ca5`/`95e5469`/`d5a1d23`）**：修复 Dialog 逐字输入失焦（`open` 布尔边沿 + 微任务焦点校验）与单节点/节点 URI 添加（来源类型「手动导入·节点 URI」、工具栏「导入节点」、自动识别 vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5）；代理页按内核分组 `all` 重构（隐藏 GLOBAL 与 6 个内置伪节点、selector 下拉只用 `all`、自动组只读解析最终出口、当前分组/节点切换/高亮/并发测速）；澄清 mihomo 内核 RSS 62–71MB 为正常量级（非面板/UI 泄漏），总览改「内核内存」；`install.sh` 一条命令安装（自动构建 mirage、自动发现/下载并校验 mihomo v1.19.34 + geodata、自签 TLS、随机密码、启用两服务）与一条命令彻底卸载（`--keep-data`/`--purge-legacy`）。
- **本机真机验收（用户要求：本机环境作参考）**：Debian 13 amd64 + 真实 mihomo v1.19.34 + 真实订阅（通用格式 base64 URI：1 SS + 5 VLESS Reality，6 节点；真实凭据仅进生产 0600 配置）+ 标准布局生产；TUN 关闭。真实内核 E2E **PASS=13 / FAIL=0**；生产同步 `no-op`（首次 `reloaded`）、`proxy_count=6`、live=`last-good`（`22079a39…`）；6/6 节点延迟 **102–192ms**；代理 204（约 48ms）；浏览器登录 → 9 tab 无错误。详见 [design §16.20](design.md#1620-2026-12-15-第二轮通用订阅格式--简化部署--ui-与图表优化--真机验收本机参考)。
- **既有 v0.3.0 范围**：订阅档案与节点管理（P9）、全页面 UI 统一（P10）、订阅用量与到期（P11）、整包备份/恢复（P12）、设置页与面板信息（P13）、DNS 查询测试（P14）；同步器联动（O1）、外观与一致性（O2）、交互体验（O3）、功能补齐与写操作审计（O4）、运维手册与发布文档（O5）。
- **安全不变量保持不变**：配置下发仍走 L1 + 内核原生校验 + diff + 原子写 + 重载/重启 + 探测 + 失败回滚 `last-good`；`mirage sync` 失败不炸线；订阅拉取始终校验证书；错误/日志/审计/导出脱敏；前端预算不回归（**第三轮 JS gzip 89.4KB ≤120KB、CSS 14.3KB ≤15KB**；第二轮 80.3/13.9KB）。第三轮未改 API 路由/OpenAPI/Go 安全逻辑（仅登录后归还临时内存 4 行）；无新依赖。

## 2026-12-15 第四轮：表单/单节点/代理页修复、内核内存说明、一条命令安装与彻底卸载

> 用户第四轮反馈 5 项；无新运行时依赖。后端仅 `e5f1ca5`（Proxy.all 映射+测试）、脚本 `95e5469`、前端 `d5a1d23`。真实数据/凭据不入库；截图全部 mock + 合成数据。

### 提交与生产

| 提交 | 内容 |
|---|---|
| `e5f1ca5` | `feat(panel)`：代理分组暴露可选成员 `all`（mihomo adapter/core/mock/OpenAPI），mock 对齐内置策略/GLOBAL |
| `95e5469` | `feat(install)`：一条命令安装/彻底卸载；自动构建 mirage、自动发现/下载并校验 mihomo v1.19.34 + geodata；`--keep-data`/`--purge-legacy` |
| `d5a1d23` | `fix(web)`：Dialog 失焦/单节点导入修复、代理页重构、内核内存说明、19 张截图 v3.1 |
| （lead docs 提交） | 第四轮文档回填 |

- 生产：`mirage 0.3.4-dev`（`d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08）已重部署；`/healthz` commit=`d5a1d23`；两服务 active；`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`；面板 RSS ≈20.9MB、mihomo ≈71.1MB；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`；旧 `/home/Mirage` 归档未动。

### 修复与体验

- **Dialog 逐字失焦**：根因 `open={form()!==null}` 每次输入换对象使 Solid `createEffect` 重跑 `focus()`；改为布尔边沿 + 微任务校验面板内焦点 + 关闭仅恢复仍连接元素。CDP：名称/间隔/URL/内容/节点搜索/代理搜索逐字符 0 失焦，关闭焦点回触发按钮。
- **单节点/节点 URI**：来源新增「手动导入·节点 URI」；工具栏「导入节点」；`profile-utils.resolveProfileSubmission` 识别 `vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5` URI；URL 为空但内容非空自动按手动导入；节点管理支持单条/多条 URI 导入。生产 CDP：以合成 vless URI 创建单节点档案（节点数=1）→节点管理 1 节点→删除恢复。
- **代理页**：后端暴露分组 `all`；前端过滤内置伪节点/GLOBAL，selector 下拉只用 `all`，自动组（url-test 等）只读并解析最终出口；新增当前分组（默认 PROXY）、节点「使用/切换」、高亮、自动组禁切、测速全部/选中并发进度；保留收藏/搜索/排序/详情/Provider/虚拟化。生产 CDP：分组 2、真实节点 6（原 12 中的 GLOBAL/COMPATIBLE 等不再出现）、PROXY 下拉恰为 `all` 8 项、自动组无下拉、搜索 0 失焦、console 0/overflow 0。
- **mihomo 内核内存**：实测 62.5–71MB（当前 71.1MB；RssAnon≈33MB、RssFile≈37.6MB 二进制/geodata 映射）；同机最小合成配置≈45.9MB、加 GEOIP≈46.9MB；旧归档 mihomo 曾≈109MB；面板进程 15–21MB。结论为内核正常量级、非面板/UI 泄漏；总览改为「内核内存」并注明不含面板。不建议随意调 `GOGC/GOMEMLIMIT`。
- **一条命令安装/卸载**：安装 `sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<pw>']` 默认自动完成构建/下载校验（mihomo v1.19.34 SHA256/gzip/版本；geodata 大小/MMDB/sidecar，失败仅警告）/自签 TLS/随机密码/两服务/healthz；兼容旧完整旗标与 `--sync-only`。卸载 `--uninstall` 默认彻底清理（units/软链/`/opt/mirage`/`/etc/mirage`/`/var/lib/mirage`/`/etc/mihomo`/`/usr/local/bin/mihomo`）；`--keep-data` 保留配置/状态/mihomo；`--purge-legacy` 额外删除旧 `/home/Mirage`（默认不碰旧归档、`/root` 备份、nginx 系统配置）。
- **验证**：隔离场景 S1–S16 全过；lead 复核 `bash -n`/`--help`、一条命令安装/卸载隔离 smoke（exit 0；清理 root 内资产、保留 `/home/Mirage` 与 `/root` 备份、幂等）；生产未执行安装/卸载、旧 `/home/Mirage` 未动。

### 验证与预算（第四轮）

- 全量 Go 检查（`make check`、xray、race、vet、xray 构建、arm64 交叉构建）全绿；`gofmt -l` 空；Go 测试函数 **425**（默认 412 / xray 423）。
- 前端：vitest **10 文件 49 passed**（新增 `profile-utils` 5、`proxy-utils` 6、`summary` +1）；`make web-check` JS gzip **93.0KB**、CSS gzip **14.5KB**（余量约 0.5KB）。
- 浏览器 JS 堆（mock 5000 连接，CDP GC 后）：总览 **2126KiB**、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB。
- 截图：19 张 v3.1 重拍（2026-12-15 15:47–15:55 CST；总览 1440×1470、其余桌面 1440×1100、登录 1440×1000、移动 390×844；mock：代理 2 真实节点、订阅 4 档案 8 节点；`SHOT_STRICT=1` console 0/溢出 0）。
- **发布构建**：旧验证在 `3c439d8`（第二轮），不含第三/四轮；最终 tag 提交上重建并验证。

### 未完成项

v0.3.0 tag/Release、24h soak、Debian 12 arm64 VPS/TUN、浏览器 JS 堆@5000 目标机复测、Xray 真机、新布局回滚演练/备份（当前仅一个 `mirage-b543ef6.bak`）、旧 `/home/Mirage` 归档与非 git 文档处置，保持 ⏳。

## 2026-12-15 第三轮：UI v3（Cloudflare 风格壳层 / 代理·订阅·规则增强 / 内存减负）（历史记录）

> 用户第三轮要求：**参考 Cloudflare 控制台进一步美化 UI、降低内存占用**，重点丰富 **代理 / 订阅 / 规则**。无 Go 路由/API/OpenAPI 变更、无新依赖；浏览器端仅 `web/**` + 截图/参考文档；后端仅 `b543ef6` 登录内存归还 4 行。真实数据/凭据不入库；截图全部 mock + 合成数据。

### 提交与生产

| 提交 | 内容 |
|---|---|
| `b3ff71f` | `feat(web)`：Cloudflare 风格壳层、代理/订阅/规则增强、浏览器内存优化、19 张截图重拍、`kumo-reference.md` §8/`screenshots/README.md`；JS 89.4KB / CSS 14.3KB；vitest 8 文件 37 passed |
| `b543ef6` | `fix(panel)`：登录后 `debug.FreeOSMemory()` 归还 argon2id 临时内存（约 64MiB）；面板 RSS 登录后 15–17MB；不改变认证/会话/CSRF 语义 |
| （lead docs 提交） | 第三轮文档回填（仅文档） |

- 生产已重新部署为 **`mirage 0.3.4-dev`（commit `b543ef6`，built 2026-12-15T06:51:48Z = 14:51 +08）**；`/healthz` 返回 `version=0.3.4-dev`、`commit=b543ef6`；两服务 active、端口/配置/状态不变（`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`）；登录 `login ok`；面板 RSS 登录后约 15–18MB（当前观测随运行波动）。最新正式 tag 仍为 `v0.2.2`；`v0.3.0` tag/Release 仍待确认。
- **发布构建**：此前 `make release RELVER=0.3.0` 验证在 `3c439d8` 上完成（不含第三轮 UI/内存改动）；**最终构建须包含 `b3ff71f`/`b543ef6`，并在最终 tag 提交上重新执行/验证**。

### 壳层（Cloudflare 控制台式）

- 左侧固定分组导航（236px）：「概览」（总览、流量）/「网络」（连接、代理、订阅）/「策略与系统」（规则、日志、配置、设置），当前项浅底 + 品牌色标记；顶栏含面包屑（Mirage / 分组 / 页面）、`⌘K` 命令面板（页面跳转 + 主题/语言命令；过滤、↑↓、Enter、Esc/遮罩）、内核状态 chip、主题/语言 segmented、用户 chip/退出；细边框 + 无重阴影 + 更多留白；页脚保留预算提示。
- 移动端（≤1080px）侧栏变抽屉（菜单、遮罩、Esc、导航后自动关闭）；390×844 截图覆盖。
- 兼容：9 tab 全部可达；保留 `#tab-*` id、`role=tablist/tab`、`aria-selected`、←/→ 键盘切换、`#/<tab>` hash 路由、`/` 聚焦搜索、`Ctrl/Cmd+S` 配置校验；截图脚本兼容（`scripts/ui-shots.mjs` 未改）。

### 三页增强

- **代理**：KPI 4 卡（分组/节点/可用/中位延迟）；分组卡（当前出口、Select 切换、分组测速）；虚拟化节点表（搜索、类型筛选、收藏 localStorage `mirage.proxies.favorites`、排序：默认收藏+延迟/延迟/名称/类型、全选/多选、**并发 4 批量测速**带进度与分批写入、节点详情、单测速）；Provider 表 + 详情（类型/vehicle/test_url/更新时间/节点列表）+ 更新 + 健康检查。
- **订阅**：KPI 4 卡（档案/节点/平均用量/临近到期）；类型筛选 + 排序（更新时间/名称/节点数）；**顺序批量刷新远程档案**；档案卡用量/到期/节点类型分布；**虚拟化节点管理**（搜索/类型筛选/全选/批量删除/导入导出）；全局导出 YAML/JSON、复制订阅链接、新建/编辑/删除、备份入口（设置页）。
- **规则**：KPI 4 卡（总数/启用/禁用/累计命中）；搜索 + 状态/类型筛选 + 排序（默认/命中）；**虚拟化规则表**（复选框/开关/命中条形图/详情 Dialog/复制 payload）；**批量启停**（一次 `PATCH /api/v1/rules/disable` 提交 `{index: disabled}` map）；规则 Provider 更新；无 Xray 规则页。
- 新 API 辅助仅 `api.setRulesDisabled(patch)`（复用现有 `PATCH /api/v1/rules/disable` map；OpenAPI 无需变更）；批量操作在客户端顺序/受限并发调用现有单资源端点，失败逐项提示/保留旧状态，写操作审计仍由服务端写入。

### 内存减负

**浏览器（Chromium CDP，`HeapProfiler.collectGarbage` 后 `Runtime.getHeapUsage`；mock，5000 连接）**：

| 页面 | v2 基线（`9ad2b0c`） | v3（`b3ff71f`） | 变化 |
|---|---:|---:|---:|
| 总览 | 4137 KiB | 2154 KiB | **-48%** |
| 连接（完整列表仅此页保留；虚拟渲染 19 行） | 4208 KiB | 4148 KiB | -1%（完整列表仍在） |
| 代理 | 4084 KiB | 2199 KiB | **-46%** |
| 订阅 | 4119 KiB | 2247 KiB | **-45%** |
| 规则 | 4136 KiB | 2308 KiB | **-44%** |
| 日志（仅活跃时保留） | 4162 KiB | 2317 KiB | -44% |
| 流量 | 4251 KiB | 2384 KiB | -44% |
| 离开连接页回总览 | 4507 KiB | 2674 KiB | **-41%** |

- 500 连接同口径：总览 2297→2153KiB、连接 2752→2390KiB，其余 2.2–2.7MiB；24 连接演示 3.5–4.7MiB；DOM 节点 v2 147–426 → v3 213–469（功能增多，长列表虚拟化；5000 连接仍只渲染 19 行）；全部远低于 25MB@500 预算；**@5000 目标机复测仍 ⏳**。
- 实现：`web/src/summary.ts` 纯函数聚合（TCP/UDP/其他 + Top N 代理；出口摘要；Top N 规则；不保留输入对象；新增 `summary.test.ts` 4 例）；Overview 不再持有完整连接/规则数组；完整 `connections` 仅在 Connections tab 活跃时保留、离开即清空；Logs 仅在 Logs tab 活跃时拉取/保留（上限 200）；Proxies/Rules/Subscriptions 节点管理统一 `virtualRange` 固定行高虚拟化。基线用 git worktree 从 `9ad2b0c` 重建同脚本测量（Chromium 156 headless、1440×1100；遍历 Overview→Connections→Proxies→Subscriptions→Rules→Logs→Traffic→Overview）。

**面板后端 RSS（`b543ef6`）**：

- 旧面板 RSS 约 20.5MB；第三轮新面板登录后曾膨胀至 **≈98MB**（argon2id 校验 `m=64MiB` 临时分配未及时归还 OS）。
- 修复：`internal/panel/auth/middleware.go` 在 `VerifyPassword` 后调用 `debug.FreeOSMemory()`（登录低频，代价可接受）；不改变密码哈希参数/会话/CSRF/限流/审计语义。
- 结果：登录后生产面板 RSS **15–17MB**（部署后实测；当前观测约 18MB，随运行波动），低于旧面板约 20.5MB；mihomo 约 62.5MB（当前 65.6MB 波动）为内核进程、不计入面板 80MB 预算。

### 验证与预算（第三轮）

- 前端：vitest **8 文件 37 passed**（新增 `summary.test.ts` 4 例）；`make web-check`：JS gzip **89.4KB**（≤120）、CSS gzip **14.3KB**（≤15）；`tsc --noEmit` 与 Vite 构建通过；交互抽样：`Ctrl/Cmd+K` 命令面板打开/过滤/↑↓/Enter 跳转、移动端抽屉打开/导航后关闭/Esc/遮罩、图表沿用 hover/tooltip/图例。
- 截图：19 张重拍（2026-12-15 14:34–14:47 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1450、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` 下 console 错误/警告 0、横向溢出 0；mock 24 连接 JS 堆 3.5–4.7MiB；`screenshots/README.md` 与 `kumo-reference.md` §8 已由 UI agent 更新。
- 后端：仅 `b543ef6` 4 行（`runtime/debug`）；Go 测试函数基线仍 425（默认 412 / xray 423；第三轮未新增 Go 测试，最终树已由 lead 复核通过）；API 路由/OpenAPI/部署脚本/配置无变更；无新依赖。
- 生产已复核：重部署 `b543ef6`（`/healthz` commit=`b543ef6`）、登录 200（journal `login ok`）；真实 Chromium CDP：9 个 tab 全部存在且可切换（overview/traffic/connections/proxies/subscriptions/rules/logs/config/settings）、总览/代理/订阅/规则正常渲染、console error/warning 0、横向溢出 0；面板 RSS 登录后约 17.8MB；两服务 active、端口/同步状态不变（`no-op`/live=`last-good`）。详见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md) 与 [perf-report.md](perf-report.md)。
- 未完成项与第二轮相同（tag/Release、24h soak、Debian 12 arm64 VPS/TUN、JS 堆@5000 目标机、Xray 真机、回滚演练）保持 ⏳。

## 2026-12-15 第二轮：通用格式、简化部署、UI 与真机验收

### 通用订阅/节点格式（D17）

- 新包 `internal/subconv`（纯 Go + yaml.v3，无新依赖）：输入识别（Clash YAML 原字节透传 / base64 URI 列表 / 明文 URI 列表或单 URI）、协议→mihomo proxies 转换、确定性命名与重名去重、≤5000 节点/8MiB、错误与警告脱敏、`AppendNodes`。
- 错误只含**行号/协议/字段名**（不支持的协议只报 scheme），**不回显 URI、UUID、密码、公钥或节点名**；`source.url` 为节点 URI、`source.nodes[i]` 的错误分别只报协议/字段与索引；配置期非法节点 URI → 退出 **65**，HTTP 拉取内容无法规范化 → **69**，live 不变。
- `allowInsecure` 仅作用于 URI 节点自身 TLS 校验（`security=tls` → `skip-cert-verify: true` + 中间人风险警告；reality/none 下忽略并提示）；订阅拉取始终严格校验，两者分层。
- 内容识别 **HTML 以 body 为准**（trim 后以 `<` 开头才拒绝）：真实订阅返回 `Content-Type: text/html` 但正文为 base64 URI 时不再误拒（真 HTML 仍拒绝）；`fetch` 与 `profiles/fetch.go` 同步修复。
- 协议边界：vless xhttp/kcp、vmess kcp/quic 等传输报错；hysteria2 端口跳跃 `ports`/`mport` 等未知参数警告并忽略；TUIC 需 `uuid:password`；`spx` 写入 `reality-opts.spider-x` 并提示 mihomo 兼容性；不支持 base64(Clash YAML)；`source.url` 仅单个节点 URI（多节点用 `source.nodes` 或 URI 列表）。
- 面板 profiles 的远程/手动/节点导入/备份导入写路径统一规范化并存储为 Clash YAML；`/sub/{token}`、导出、用量、`Profile-Update-Interval` 行为不变；`api/openapi.yaml` 与 `deploy/sources.example.yaml` 同步说明。

### 简化部署（D18）与生产迁移

- `panel.yaml` 新增 `tls: {cert_file, key_file}`（严格：成对、绝对路径）与 `sync.auto_interval`（默认 0；>0 需 `run_command`）；TLS 证书加载失败/配置错误退出 **78**；`/ui` 重定向；启动日志带 scheme。
- 新增 `deploy/mirage-kernel.service`（替代删除的 `deploy/mihomo.service.example`），`deploy/mirage-panel.service` 更新为原生 HTTPS + 内置调度；`mirage-sync.service/.timer` 仅保留给 sync-only 安装；`deploy/panel.example.yaml` 增 `tls`/`auto_interval` 注释。
- `scripts/install.sh` 一条命令（`--panel --enable --init --url ... --mihomo-bin ... --geodata ... --mixed-port 7891 --controller-port 9091 --listen 0.0.0.0:8443 --tls-cert/--tls-key 或 --tls --admin-password ... --auto-interval 30m --no-tun`）：幂等、配置/用户备份、证书复用/自签/复制、密码经 stdin 哈希、健康检查、面板模式停用并移除旧 sync timer 与 nginx `mirage-dashboard`（旧 nginx 配置/证书不删），不触碰 `/home/Mirage`；`--uninstall` 保留配置/状态/内核。
- 生产迁移（2026-12-15 第二轮，已完成）：`/home/Mirage`（www + nginx + timer）→ 标准布局两服务。迁移实测修复：① 内核 unit 缺 `CAP_CHOWN` → `ExecStartPre` sync chown live 属组失败（退出 74）→ `3c439d8` 补齐能力；② 旧 `country.mmdb` 无效（MMDB invalid）→ 换有效 `Country.mmdb`（小写安装规范为大写）；③ E2E 适配 geodata 大小写与 `mihomo -t -d HOME_DIR`（`52c0fe5`）；④ `text/html` + base64 订阅（`7bd6ed4`）。第二次幂等重跑 install.sh（exit 0，保留 users/配置、重启 active 服务）确认运行 `3c439d8`。
- 旧 `/home/Mirage`（0.3.4-dev `ec5e061` + 回滚备份 `mirage-0.3.3.bak`）停用归档（目录/二进制/配置/证书/非 git MD 未删；旧 unit 在备份 tar）；旧初始密码文件 `/root/.mirage-panel-initial-password` 已在确认新口令登录后删除；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（仓库外，0600）。

### UI/图表与布局

- 图表：`web/src/components/charts.tsx`（TimeChart：面积渐变/平滑/阈值/柱状/hover 十字线与 HTML tooltip/图例交互/响应式/空与加载态）、`Donut.tsx`、`Overview/Traffic` 接入、sparkline 对齐；语义色/分类色 token 在 `tokens.css`；参考与差异见 [kumo-reference.md](kumo-reference.md)。
- 布局：9 页 + 登录 + 顶栏对齐与间距、同步卡移动端换行、表格数字对齐、工具栏/卡片头统一；`style.css` 缩减 + `styles/polish.css`；深浅主题/4 强调色/移动端/英文保持。
- 截图：19 张重拍（浅色中文 10 含 login、深色 4、移动 3、英文 2；总览 1440×1420、登录 1440×1000、其余桌面 1440×1100、移动 390×844；mock + 合成数据；console 错误/横向溢出 0）；[screenshots/README.md](screenshots/README.md) 与 [kumo-reference.md](kumo-reference.md) 已更新。

### 真机验收（2026-12-15，本机参考；TUN 关闭）

- **真实内核 E2E**：`scripts/e2e-real.sh --url '<真实订阅>' --mihomo /home/Mirage/bin/mihomo --geodata <有效 Country.mmdb>`（临时目录，真实 mihomo v1.19.34，TUN 未启用）：**PASS=13 / FAIL=0**。覆盖 `mihomo -t`、`--no-reload` 首次写入、controller 就绪、完整同步 reloaded、state ok、幂等 no-op、面板不可达 69/75 且 live 不变、`--no-reload` 失败保留旧 live、恢复后 live 与候选一致、日志无 secret 泄露。
- **生产同步**：真实订阅 HTTP 200；6 节点（1 SS + 5 VLESS Reality）；`state.json` 首次 `reloaded`、当前 `last_result=no-op`、`proxy_count=6`、`http_status=200`、`controller=v1.19.34`、`validate_ok=true`、`reload_pending=false`、`last_error` 空；live 与 `last-good` sha 均 `22079a39…`（live 3612 字节）；live 6 proxies、`mihomo -t` 通过、controller `/proxies` 含 6 节点 + 分组 `PROXY`/`自动`。
- **延迟/代理**：6/6 节点 delay 通过，**102–192ms**（临时沙箱早期 346–1735ms 仅参考）；`curl -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204` → **204，约 48ms**。
- **服务/端口**：`mirage-kernel` + `mirage-panel` active；`*:8443`（面板原生 HTTPS）、`127.0.0.1:7891`、`127.0.0.1:9091`；无 8081/6060、无 nginx、无 sync timer；journald 日志。
- **面板/API/浏览器**：`/healthz` 200（`0.3.4-dev`/`3c439d8`）；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；`POST /api/v1/auth/login` 200；`GET /api/v1/auth/session` 200；无 CSRF 写 403、带 CSRF `POST /api/v1/sync/run` 200（exit 0、no-op、约 901ms）；真实 Chromium（生产 HTTPS，自签）登录页 → admin 登录 → 9 tab 全部可切换；无 console error/exception（仅登录前预期 401）；无横向溢出；overview 2 个 uPlot canvas；页面内存约 52MB（非后端 RSS）。

### 2026-12-15 第一轮收尾（保留）

- 登录页回归（`parseSessionResponse` + 5 vitest）、Icon 工厂函数回归、TLS 证书诊断五类（过期/尚未生效/不受信任/主机名不匹配/其它无效，均 69 永久失败、URL 脱敏）、`Profile-Update-Interval` 落库、xray 标签测试与 CI、OpenAPI 全量（56 ops / 50 paths / 69 schemas）、`go mod tidy` 依赖整理、旧生产升级与清理、仓库截图 97→19 张、文档全量重写。详见 [design §16.19](design.md#1619-2026-12-15-收尾第一轮文档--清理--修复--验证) 与 [plan §12](plan.md#12-2026-12-15-第一轮收尾验证历史记录)。
- 历史事件：旧 3x-ui 上游证书过期（2026-12-14/15，退出 69、失败不炸线、live/last-good 不变）随旧布局归档；第二轮改用通用格式真实订阅后同步恢复正常。

## 验证摘要（2026-12-15 第四轮收口；含第三/二/一轮证据）

| 项 | 结果 | 说明 |
|---|---|---|
| 后端测试 | ✅（第二轮基线） | 第二轮最终树：`make check` 全绿；`go test -tags xray ./...`、`go test -race ./...` 全绿；`go vet -tags xray ./...`、xray 构建、linux/arm64 交叉构建通过；`gofmt -l` 为空；Go 测试函数 **425**（默认 412 / xray 423）。**第三轮仅 `b543ef6` 4 行认证内存归还（未新增 Go 测试）；最终树已由 lead 复核通过** |
| 前端 | ✅ | **第四轮**：vitest **10 文件 49 passed**（新增 `profile-utils` 5、`proxy-utils` 6、`summary` +1）；`tsc --noEmit` 与 Vite 构建通过；`make web-check`：JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB）。第三轮：8 文件 37 passed、89.4/14.3KB；第二轮：7 文件 33 passed、80.3/13.9KB |
| 第四轮 UI 修复 | ✅ | Dialog 逐字失焦修复（CDP 名称/间隔/URL/内容/节点搜索/代理搜索逐字符 0 失焦）；单节点/节点 URI 导入（来源「手动导入·节点 URI」+「导入节点」+ 自动识别 URI；生产 CDP 创建→1 节点→删除恢复）；代理页按分组 `all` 重构（生产 CDP 分组 2/真实节点 6/无 GLOBAL 等/PROXY 下拉 all 8 项/自动组无下拉/搜索 0 失焦/console 0/overflow 0）；总览「内核内存」新文案（旧“内存占用”不存在） |
| 一条命令安装/卸载 | ✅ | 脚本 `95e5469`；隔离 S1–S16 全过（安装/幂等/自动下载校验/clean uninstall/keep-data/purge-legacy/sync-only/旧显式 `--panel`/非法参数/非 root/生产路径快照/真实 amd64 资产 SHA256 与 `mihomo -v`/真实 MMDB sidecar/真实 `make build`）；lead 复核 `bash -n`/`--help`、安装+卸载隔离 smoke（exit 0；清理 root 内资产、保留 `/home/Mirage` 与 `/root` 备份、幂等）；生产未执行安装/卸载，保留现状 |
| 内核内存实测 | ✅ | mihomo RSS 62.5–71MB（当前 71.1MB；RssAnon≈33MB、RssFile≈37.6MB）；最小合成配置≈45.9MB、加 GEOIP≈46.9MB；旧归档 mihomo≈109MB；面板进程 15–21MB（当前 20.9MB）。结论：内核正常量级，非面板/UI 泄漏；不建议随意调 `GOGC/GOMEMLIMIT` |
| UI v3 壳层/三页 | ✅ | Cloudflare 风格左侧分组导航 + 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动端抽屉；9 tab 全部可达，保留 `#tab-*`/role=tab/键盘/hash；代理 KPI/分组卡/虚拟化节点表（收藏/多选/并发 4 批量测速/详情）/Provider 详情与操作；订阅 KPI/筛选排序/批量刷新/用量到期/类型分布/虚拟化节点管理/导入导出/复制链接；规则 KPI/筛选排序/虚拟化表/批量启停（PATCH map）/详情复制 payload/命中条形图/Provider 更新；交互抽样通过（命令面板、抽屉、图表） |
| 浏览器内存/预算 | ✅/⏳ | mock 5000 连接 CDP GC 后：总览 4137→2154KiB（-48%）、代理 4084→2199、订阅 4119→2247、规则 4136→2308、日志 4162→2317、流量 4251→2384、离开连接页回总览 4507→2674（-41%）；连接 4208→4148（-1%，完整列表仅此页保留、虚拟渲染 19 行）；500 连接 2.15–3.16MiB；DOM 213–469；全部远低于 25MB@500；**@5000 目标机复测 ⏳**；24h soak ⏳ |
| 面板/内核内存 | ✅ | 面板 RSS 15–21MB（当前 ≈20.9MB；第三轮修复前 ≈98MB、旧面板 ≈20.5MB；`b543ef6` 登录后 `debug.FreeOSMemory`）；mihomo 内核 RSS 62–71MB（当前 ≈71.1MB）属内核进程、不计入面板预算，已实测为 Go 运行时+规则/geodata/映射正常量级；不改变认证语义 |
| 真实内核 E2E | ✅ | `scripts/e2e-real.sh`（真实订阅 6 节点 + 真实 mihomo v1.19.34，TUN 关闭）**PASS=13 / FAIL=0**；临时沙箱 6/6 延迟通过（早期 346–1735ms） |
| 生产迁移与验收 | ✅ | 标准布局两服务 active；原生 HTTPS 8443、mihomo 7891/9091；真实同步 `no-op`/6 节点、live=`last-good`（`22079a39…`）；6/6 延迟 **102–192ms**；代理 204≈48ms；第二轮 9 tab/401/403/CSRF/登录/浏览器无错误；旧初始密码文件已删除；**第四轮已重部署 `d5a1d23` 并完成生产 CDP 复核（登录 200、9 tab、表单/搜索 0 失焦、单节点创建→1 节点→删除恢复、代理分组 2/真实节点 6/无内置伪节点/PROXY 下拉 all 8 项/自动组无下拉/console 0/溢出 0、RSS ≈20.9MB、同步/状态不变）** |
| 安装脚本 | ✅ | `bash -n`/`--help`；`MIRAGE_ROOT` 隔离场景 A/B/B2/B3/D/E/F/G/G2/H 全绿；生产首次迁移与幂等重跑（exit 0）通过 |
| 性能/预算 | ✅/⏳ | JS 93.0KB/CSS 14.5KB 在预算内（CSS 余量约 0.5KB）；浏览器 JS 堆（5000 mock）2.13–4.11MiB、500 连接 2.09–2.61MiB；面板 RSS 15–21MB、mihomo 62–71MB；perf 5000/10s 未重跑（沿用第一轮数据：connections p50/p95 6.58/9.77ms 等）；@5000 与 24h soak ⏳ |
| 发布产物验证构建 | ✅ 历史 / ⏳ 最终 | 第二轮曾在 `3c439d8` 上 `make release RELVER=0.3.0` 产出 4 二进制 + `SHA256SUMS`（version 0.3.0）。**该构建早于第三轮 `b3ff71f`/`b543ef6`；最终构建必须在最终 tag 提交上重新执行并包含 UI v3/内存修复**；`dist/` 不入库 |
| 截图/文档 | ✅ | 第三轮 19 张重拍（2026-12-15 14:34–14:47 CST；总览 1440×1450；console 0/溢出 0）；`screenshots/README.md` 与 `kumo-reference.md` §8 已更新；本轮文档（README/AGENTS/CHANGELOG/design/plan/perf/panel-ui/parity/roadmap/release notes/checklist/ops/runtime/security）同步；链接/围栏/旧截图/敏感信息自检 |

- 生产资源：面板后端 RSS 登录后 15–17MB（当前观测约 18MB 波动；第三轮修复后）；旧面板约 20.5MB；mihomo 约 62.5MB（当前 65.6MB 波动）属内核进程、不计入面板后端预算；浏览器侧页面内存约 52MB 为第二轮观测（第三轮未复测生产页面内存）。
- 未执行项保持 ⏳：`v0.3.0` tag/Release、24h soak、Debian 12 arm64 VPS 真机验收、TUN 真机、浏览器 JS 堆@5000、Xray 真机、新布局回滚演练。

## 升级方式

### 标准布局（当前生产；推荐）

**新机器一条命令安装（第四轮）**：`sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<密码>']`（自动构建/发现/下载校验 mihomo v1.19.34 + geodata、自签 TLS、启用两服务；TUN 用 `--with-tun`，离线用 `--mihomo-bin/--geodata --no-download`，仅同步器用 `--sync-only`）。卸载：`--uninstall`（默认彻底清理；`--keep-data` 保留配置/状态/mihomo；`--purge-legacy` 额外删除旧 `/home/Mirage`；注意默认会删 `/usr/local/bin/mihomo`）。

- 升级前：保留旧二进制副本（如 `/opt/mirage/mirage-<旧版本>.bak`）与配置备份；**重跑 `install.sh` 会按本次参数重建 `panel.yaml`**，务必带齐当前生产参数（`--listen 0.0.0.0:8443` + `--tls` 或 `--tls-cert/--tls-key`、`--auto-interval 30m`、`--no-tun`、`--mixed-port 7891 --controller-port 9091`）；不带 TLS 参数会回退为 loopback 明文 HTTP。完整步骤与回滚见 [ops-runbook.md §4](ops-runbook.md#4-升级与回滚)。

```bash
cd /code/tools/Mirage
make web-build && make build VERSION=0.3.4-dev     # 或使用 dist/mirage-linux-amd64（arm64 用 -arm64）
sudo scripts/install.sh --panel --enable --listen 0.0.0.0:8443 --tls \
  --auto-interval 30m --no-tun --mixed-port 7891 --controller-port 9091
# 追加 --mihomo-bin /path/to/mihomo [--geodata /path/to/Country.mmdb] 可同时升级内核/geodata
systemctl is-active mirage-kernel mirage-panel
curl -sk https://127.0.0.1:8443/healthz; echo
```

- 仅从发布产物升级：`sudo install -m 0755 /tmp/mirage-linux-amd64 /opt/mirage/.mirage.new && sudo mv -f /opt/mirage/.mirage.new /opt/mirage/mirage && sudo systemctl restart mirage-kernel mirage-panel`（不要用 `cp` 覆盖运行中的二进制，会 ETXTBSY）。
- 第三轮（UI v3 + 登录内存归还）为纯二进制/前端内嵌资源更新：**无配置/API/数据库 schema 变更**；替换二进制并重启 `mirage-panel`（或两服务）即可，无需重跑 `install.sh`、不改 `sources/overlay/patches/panel.yaml`。2026-12-15 14:51 生产已重部署 `b543ef6` 并核验 `/healthz`、登录与 RSS；升级前仍建议保留旧二进制副本。
- 首次从旧 `/home/Mirage` 迁移（2026-12-15 已完成）：见 [ops-runbook.md §4.2](ops-runbook.md#42-2026-12-15-第二轮迁移记录homemirage--标准布局)（迁移前备份、创建 `mihomo` 组、复用旧证书、旧 unit 清理、验证与回滚）；旧布局不再作为当前升级路径。
- 配置兼容：`panel.yaml` 新增 `tls`/`sync.auto_interval` 为可选；`sync.*`/`profiles.*` 等既有字段行为不变；`sources.yaml` 新增 `source.nodes`（可选）、`source.url` 支持节点 URI；旧 Clash 订阅配置无需迁移。
- 标准安装的 `mirage-kernel` 已含 `CAP_CHOWN`（`3c439d8`）；如自定义 unit，请保留 `CAP_CHOWN` 以免 `ExecStartPre` chown live 属组失败（退出 74）。

### sync-only 安装

`sudo scripts/install.sh --init --url '<订阅URL或节点URI>' --mihomo-bin /path/to/mihomo --enable` 安装 `mirage-sync.service/.timer`；内核可另装 `deploy/mirage-kernel.service` 或外部管理；升级时替换 `/opt/mirage/mirage` 并重启 timer/service。

## 回滚

- **新布局二进制/配置回滚**：升级前保留的 `/opt/mirage/mirage-<ver>.bak` 用 `install` + `mv` 原子替换回 `/opt/mirage/mirage` → `systemctl restart mirage-kernel mirage-panel`；验证 `/healthz` 版本/commit、服务、代理、面板。配置回滚：`panel.yaml.pre-upgrade-*` 或备份；live 回滚：`mirage rollback --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo` 或面板「配置 → 恢复」；订阅档案用设置页导入备份。详见 [ops-runbook.md §4.3](ops-runbook.md#43-回滚)。
- **回滚到旧 `/home/Mirage` 布局（历史路径；谨慎）**：停用新两服务 → 从迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz` 解包旧 units/配置/live/nginx/TLS → `systemctl daemon-reload` → 启用旧 `mirage-kernel`/`mirage-panel`/`mirage-sync.timer`/`mirage-dashboard`；旧 `/home/Mirage/bin/mirage`（`ec5e061`）与 `state/` 保留在归档中；旧备份 tar 不含 `/home/Mirage/bin`、`state/`、`panel-history/`、`panel-profiles/`（这些仍在归档目录）。完整步骤与注意事项见 [ops-runbook.md §4.3 B](ops-runbook.md#43-回滚)。
- **兼容性**：状态/档案/审计无 schema 迁移；同版本回滚只换二进制/配置并重启。2026-12-14 旧布局曾演练 0.3.2-dev ↔ 0.3.3-dev；2026-12-15 第二轮迁移后新布局未再次演练回滚（需用户确认后执行）。第三轮回滚只需换回旧二进制（如 `3c439d8` 构建）并重启 `mirage-panel`；无配置/数据迁移。
- 详细步骤与故障处理见 [ops-runbook.md](ops-runbook.md)。

## 已知限制

- **待目标环境验证（⏳，未完成，不得视为已通过）**：24h soak（`scripts/perf.sh --connections 5000 --soak 86400`）、Debian 12 arm64 VPS 真机验收（安装/重启/内置调度/POC-4 TUN/POC-5）、TUN 真机路径、浏览器 JS 堆@5000 复测（预算 25MB@500；历史 5.2MiB@5000 仅参考）。本机参考验收（Debian 13 amd64，TUN 关闭）已完成，不等同上述项。
- **真实订阅**：本轮样本为 base64 URI（1 SS + 5 VLESS Reality，6 节点），无 `Subscription-Userinfo` 头（用量条不展示；`interval_hours` 缺省 12h 仅面板档案元数据，sync 仍固定 30m）；真实凭据仅存生产 0600 配置，不入库/文档/截图/测试。
- **格式边界**：`source.url` 仅单个节点 URI（多节点用 `source.nodes`/URI 列表订阅）；不支持 base64(Clash YAML)；vless xhttp/kcp、vmess kcp/quic 等传输报错；hysteria2 端口跳跃（`ports`/`mport`）等未知参数警告并忽略；TUIC 需 uuid:password；节点自身 `allowInsecure` 有中间人风险且不改变订阅拉取校验。
- **Xray**：本机/生产未安装 xray-core（生产 `core.kind=mihomo`），Xray 能力仅在 Xray-core v26.11.9 沙盒验证；`xray` build tag 构建/单测已进 CI。Xray 模式无连接/代理/规则/日志能力（501），DNS 查询 501；`XrayStore` 未实现 `SetOnStage`；`mirage-xray` 变体是否单独发布待确认。
- **部署/认证**：单管理员 + 可选 TOTP（当前生产 off）；多用户/只读角色待确认；`auth.enabled=true` 缺 `auth.file` 启动失败（78）；TLS+auth 强制 `cookie_secure=true`；未启用鉴权时 `/api/v1/auth/*` 不挂载；`/sub/{token}` 无鉴权（token 即凭据）、`/healthz` 免鉴权仅版本/时间；生产未启用 pprof（6060 不监听）；TUN 默认关闭（`--no-tun`）。
- **审计/备份**：单机轻量实现（内存 200 条 + `actions.jsonl`），无自动轮转/远程汇聚；`detail` ≤200、`target` ≤120；需人工归档；迁移前备份 tar 与旧 `/home/Mirage` 归档按密钥保管、处置待用户决定。
- **其它**：全局节点导出不提供一键回灌；`Profile-Update-Interval` 自适应调度未实现；节点自动分组、live 结构化表单未实现；新布局未保留旧二进制回滚备份（升级前自留）；旧 `/home/Mirage` 归档/非 git 文档未修改。
- **第四轮边界**：一条命令安装的自动下载固定 mihomo v1.19.34 与 MetaCubeX geodata（离线需 `--mihomo-bin/--geodata --no-download`；可被 URL/SHA 环境变量覆盖用于镜像/测试）；卸载默认彻底清理并会删除 `/usr/local/bin/mihomo`，生产升级/回滚不要用 `--uninstall`；旧 `/home/Mirage` 仅在 `--purge-legacy` 时删除；代理页仅显示真实节点（内置伪节点/GLOBAL 隐藏），自动组只读；表单/单节点修复需 `d5a1d23` 或更新；mihomo 内核 62–71MB 为正常量级，不计入面板预算。
- **UI v3 边界**：命令面板为客户端命令（页面/主题/语言），无跨资源后端搜索；侧栏固定 236px、未做折叠为图标栏；长列表（连接/节点/规则）用固定行高虚拟化，超长名称省略 + title；批量测速受限并发 4、批量刷新/删除为顺序请求（失败逐项提示）；DOM 节点较 v2 增加（213–469，功能增多），但长列表仍只渲染可视行；CSS 预算 14.3KB/15KB 余量约 0.7KB，新增样式前先跑 `make web-check`；面板 RSS 为 OS 观测值，登录后 15–17MB，仍以 24h soak 为准；浏览器 JS 堆@5000 目标机复测仍 ⏳。
- **发布状态**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` tag 与 GitHub Release 待用户确认后创建（本机无 `gh`/token，Release 通过网页上传 4 二进制 + `SHA256SUMS`）；打 tag 后禁止改写历史。

## 完整变更

见 [CHANGELOG.md](../CHANGELOG.md)（`[Unreleased]` 第四轮、第三轮 UI v3、第二轮、第一轮收尾、`[0.3.0]`、`[0.2.2]` 等小节）。

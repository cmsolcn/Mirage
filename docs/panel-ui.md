# Mirage 面板 UI 规范（v0.3 当前实现）

> 状态：**2026-12-15 第五轮/v3.2 收口** · 对应生产 `0.3.4-dev`（commit `5159466`，2026-12-15 16:52 部署于自包含 `/home/Mirage`）与当前截图集（v3.2 于 2026-12-15 16:44–16:48 CST 重拍）· 最后更新 2026-12-15
> 权威顺序：[design.md](design.md) §16（架构/安全/行为）> 本文（信息架构、页面与组件规范）> [CHANGELOG.md](../CHANGELOG.md)（里程碑与验收摘要）。
> 视觉参考：Cloudflare/Kumo 公开规范（本仓库历史调研已随文档精简删除，查 git 历史）；截图：[screenshots/README.md](screenshots/README.md)。
>
> 本文描述**当前 UI 的规范与实现**（v3.2：v3 Cloudflare 控制台式壳层/三页增强 + 第四轮 Dialog/单节点/代理页/内核内存 + 第五轮总览精简/快捷切换/导入后自动同步），不是逐 Sprint 流水账；历史演进只保留必要节点（§11）。旧分阶段截图路径已删除，不再引用；文中的截图名均指 `docs/screenshots/` 下当前 19 张（v3.2 于 2026-12-15 16:44–16:48 重拍；总览浅 1440×1231/深 1440×1267/英 1440×1289，其余桌面 1440×1100、登录 1440×1000、移动 390×844）。Kumo 参考记录已随文档精简删除，追溯查 git 历史。

---

## 1. 范围、原则与预算

- 前端：`web/` 内 SolidJS + TypeScript + Vite + uPlot + 自写虚拟表格；构建产物由 `make web-build` 复制到 `internal/panel/webui/dist` 并用 `embed` 进单二进制；产物不入库。
- 参考 Cloudflare Kumo（`@cloudflare/kumo@2.20.0`，MIT）的语义 token 与组件配方；**不引入** React/Tailwind/组件库运行时/ECharts/图标字体/PWA/外链 CDN/外链字体。图标为内联 SVG。
- 页面只消费语义 token，不硬编码颜色；组件不直接请求 API（页面/数据层负责）；可交互元素有焦点环、aria 与键盘路径；危险操作必须 Dialog 确认。
- 预算（2026-12-15 第五轮 v3.2 实测）：首屏 JS gzip **94.3KB**（≤120KB）、CSS gzip **14.6KB**（≤15KB，**余量约 0.4KB**；第四轮 93.0/14.5KB）；浏览器 JS 堆 ≤25MB@500 为门禁（v3.2 mock 5000 连接各页 **2.0–4.3MiB**：总览 2055KiB/442 DOM、连接 4220/469、代理 2156/349、订阅 2171/257、规则 2218/307、日志 2180/218、流量 2310/213、离开连接页回总览 2543/442；第四轮 2126/4108/2200/2218/2281/2263/2349/2613KiB；24 连接采集 3.3–4.8MiB；**@5000 目标机复测 ⏳**）；面板后端 RSS **15–28MB（当前约 17MB；第三轮修复前 ≈98MB、旧面板 ≈20.5MB）**；mihomo 内核 RSS **58.5–73MB（当前约 58.5MB，迁移后新进程）**、不计入面板预算；后端 RSS@5k 压测 23.6MB（第一轮数据，未重跑）。
- 当前环境：mihomo 模式 9 个 tab；Xray 模式 5 个 tab（§2.3）；未启用鉴权时不显示登录页；启用后登录页为入口。

---

## 2. 信息架构与导航

### 2.1 顶层结构

- 启动：`App` 先调用 `authAPI.session()`（`parseSessionResponse` 区分 200 会话 / 200 SPA 回退匿名 / 401 → 登录页）；加载期间显示 `app.loading`。
- **登录页**（未认证）：品牌标题 + 用户名/密码/动态码（TOTP 可选）+ 提交按钮；401 显示"用户名或密码错误"，429 显示限流提示；无账号时由部署文档引导使用 `mirage serve --hash-password`（登录页不内嵌生成器）。
- **应用壳（v3）**：`Sidebar（左侧分组导航，236px）+ Topbar（面包屑/⌘K 搜索/内核状态/主题语言用户）+ Main + Footer`；移动端（≤1080px）侧栏变抽屉（菜单/遮罩/Esc/导航后自动关闭）；未保存切换确认 Dialog、ToastHost、全局错误条、Xray 降级提示、命令面板 Dialog。
- Sidebar：品牌 `Mirage`（橙底 M 标记 + 副标题）；分组导航 `role=tablist aria-orientation=vertical`：**概览**（总览、流量）/ **网络**（连接、代理、订阅）/ **策略与系统**（规则、日志、配置、设置）；当前项浅底 + 品牌色标记 + 左侧激活条；底部状态区（内核/版本/mode + 预算/版本信息）。Xray 模式隐藏连接/代理/规则/日志，仅保留可见 tab。
- Topbar：移动端菜单按钮 + 面包屑（`Mirage / 分组 / 页面`）+ 搜索入口（显示 `⌘K`，打开命令面板）+ 内核状态 chip（kind/version/mode，如 `mihomo vX · rule`）+ 主题 segmented 图标组（跟随系统/浅色/深色）+ 语言 segmented（中/EN）+ 用户 chip/退出（仅已登录）。
- **命令面板**：`Ctrl/Cmd+K` 打开；命令 = 可见页面跳转 + 主题（auto/light/dark）+ 语言（中文/English）；输入过滤（label+hint）、↑↓ 选择、Enter 执行、Esc/遮罩关闭；`role=dialog` + 项 `role=option`/`aria-selected`；打开自动聚焦输入框；`/` 仍聚焦页内搜索。
- Footer：`Mirage 面板 · SSE 单条上游流 · 预算：JS gzip ≤120KB / 浏览堆 ≤25MB@500 连接`（随语言切换）。
- 页面统一骨架：`page-head`（标题 + 副标题 + 右侧操作）→ KPI/stat 区 → `panel` 卡片（`panel-head`：标题/统计 + 工具条）→ 表格/图表/编辑器；加载骨架、空态、错误条内联展示。

### 2.2 Tab 与路由

| tab | 中文 | 英文 | 侧栏分组 | 路由 hash | Xray 模式 |
|---|---|---|---|---|---|
| overview | 总览 | Overview | 概览 | `#/overview` | ✅ |
| traffic | 流量 | Traffic | 概览 | `#/traffic` | ✅ |
| connections | 连接 | Connections | 网络 | `#/connections` | — |
| proxies | 代理 | Proxies | 网络 | `#/proxies` | — |
| subscriptions | 订阅 | Subscriptions | 网络 | `#/subscriptions` | ✅ |
| rules | 规则 | Rules | 策略与系统 | `#/rules` | — |
| logs | 日志 | Logs | 策略与系统 | `#/logs` | — |
| config | 配置 | Config | 策略与系统 | `#/config` | ✅ |
| settings | 设置 | Settings | 策略与系统 | `#/settings` | ✅ |

- 初始 tab 从 `location.hash` 读取（`readHashTab`）；非法或 Xray 不可用 tab 回退 `overview`；切换通过 `history.replaceState` 同步 hash；浏览器前进/后退由 `hashchange` 处理；`skip-link` 的 `#main` 不参与路由。

### 2.3 数据刷新模型

- 面板对上游只开一条 SSE 流（`/api/v1/events`：traffic 1s、connections、log、memory）；App 统一维护摘要与按需数据。
- 总览每 5s 刷新 overview/tags；同步状态卡 15s 轮询；设置页"关于"每 30s 刷新运行时长；Xray 标签 5s。
- **数据生命周期（v3 内存策略）**：Overview 只消费 `summary.ts` 聚合摘要（`summarizeConnections`/`summarizeEgress`/`topRulesByHits`），不持有完整连接/规则数组；完整 `connections` 数组仅在 Connections tab 活跃时拉取/保留，离开即清空；`logs` 仅在 Logs tab 活跃时拉取/保留（上限 200；SSE 仅在活跃时追加），离开清空；SSE `connections` 事件始终更新摘要与峰值，但仅在 `tab()==="connections"` 时写入完整列表；长列表（连接/代理节点/订阅节点/规则）统一 `virtualRange` 固定行高虚拟化。
- 静态预览/截图模式：URL 带 `?offline=1` 时跳过 SSE 与轮询（避免无头浏览器等待长连接），仅拉取初始快照。
- 写入操作成功后局部刷新或重新拉取；所有请求同源、携带会话 Cookie 与 CSRF header（写请求）。

---

## 3. 页面规范

### 3.1 总览（@overview@）

目的：一屏回答"内核是否健康、流量/连接/内存是否正常、同步器是否正常、出口与延迟如何"。

| 区块 | 内容 | 数据源 |
|---|---|---|
| 状态条 | 内核类型+版本、模式（rule/global/direct）、运行时长、controller 在线、当前出口（非 Xray） | `/meta`、`/overview`、`/proxies` |
| 指标卡 ×6 | 上传速率、下载速率、上传累计、下载累计、活动连接、**内核内存**（mihomo 内核进程 RSS；**不含面板**，副标题注明「面板进程约 15–20MB」；第四轮改名，**v3.2 保留该 KPI**），带迷你趋势线 | SSE traffic、`/overview`（v3.2 起不再订阅 memory SSE） |
| 快捷切换卡（v3.2 新增） | **代理模式**（规则 / 全局 / 直连，当前模式高亮）+ **PROXY 节点切换**（下拉选择/应用当前节点）；操作走既有运行时/代理接口并显示错误提示；与代理页状态一致 | `/overview`、`/proxies`、模式切换接口 |
| 同步器状态卡（O1） | 结果 Badge（成功/无变更/已写入未重载/已回滚/校验拒绝/订阅源不可用/读写失败/环境错误/配置错误/失败）、最近尝试/成功、节点数、配置 SHA（前 12 位）、last-good SHA、待重载、状态目录、`last_error`、最近手动触发（退出码/耗时/错误）；操作：刷新、立即同步（未配置/不可用显示提示） | `GET /api/v1/sync`、`POST /api/v1/sync/run` |
| 实时流量图（v3.2 缩小） | 双线渐变面积 + 平滑曲线（上/下，Kumo Charts 风格），120s 窗口，自适应 Y 轴，图例含当前值且可 hover 高亮/点击隐藏；**v3.2 降低高度/视觉权重**，为快捷切换卡与核心指标让位 | SSE traffic（环形 300 点） |
| ~~内存趋势~~（v3.2 移除） | **已删除**：不再保留 `memoryPoints` 信号/内存 SSE 订阅/内存趋势图；KPI「内核内存」保留；mihomo 内存说明口径见 [perf-report.md](perf-report.md) | — |
| 连接数趋势 | 近 5 分钟连接数**柱状趋势**（Kumo bar 风格，轴/tooltip/颜色同折线） | SSE connections 计数 |
| 网络类型 | TCP/UDP/其他 Donut（SVG，留缝 + 圆角端帽 + 中心总数 + 占比图例；hover 联动） | `/connections` 聚合 |
| 热门代理 Top5 | 按连接数聚合（链尾代理/规则），显示连接数/↑↓ | `/connections` 聚合 |
| 规则命中 Top5 | 按 `hit_count` 取前 5（>0），空态；Xray 模式隐藏 | `/rules` |
| 出口延迟 | 当前分组出口节点最近延迟 + 一键测速（≤100ms 绿 / <300ms 黄 / 其他红）；Xray 隐藏 | `/proxies`、`/proxies/:name/delay` |
| 标签流量（Xray） | inbound/outbound/user 标签 ↑↓ 表；空态提示统计前置条件（`policy.system.stats*`）；5s 刷新 | `/xray/tags` |
| 内核信息 | 内核、模式、内存、运行时长、controller 在线 | `/meta`、`/overview` |

> **v3.2 总览变更**：实时流量图缩小；删除内核内存趋势图与内存 SSE（`memoryPoints` 移除；traffic/connections/logs SSE 保留）；新增快捷切换卡（代理模式 + PROXY 节点）；导入节点/手动档案/删除后自动触发同步并重建额外节点（见 §3.5）。KPI「内核内存」保留。**v3.2 截图/堆/测试/生产 CDP 已回填（见 §9.1/§10）**；仅 @5000 目标机复测与 24h soak 仍 ⏳。

- 状态条与卡片在 Xray 模式自动降级：隐藏出口/延迟/规则命中，标签流量替换对应位置。
- 操作反馈：刷新按钮；立即同步按退出码 Toast（0 成功 / 75 临时失败 / 其他失败）；运行期间禁用并停止轮询。

### 3.2 连接（@connections@）

目的：查看实时连接、排查路由、关闭连接、导出当前视图。

- 工具条：计数 Badge、当前筛选结果流量合计（↑/↓）、排序 Select（默认顺序 / 按流量 / 按建立时间，持久化 `mirage.connections.sort`）、"关闭筛选结果"（仅搜索非空时显示）、"导出 CSV"、"关闭全部"（危险按钮 → Dialog 确认）。**没有**逐行勾选多选；批量语义为关闭筛选结果/关闭全部。
- 搜索：`Input`（`#page-search`，前置 search 图标），匹配主机/规则/进程/IP/链路/链；支持 `/` 快捷键聚焦。
- 虚拟表格列：时间、主机（含规则标签）、规则（中文化）、链路（面包屑）、来源→目标、↑/↓（速率/累计）、操作（详情 / 关闭图标）；固定行高虚拟化，仅渲染可视窗口。
- 行详情 Dialog：连接 ID、建立时间、主机/SNI、类型/网络、来源→目标、链路、规则、进程、流量与速率（`DetailList` 只读分组）；行点击可打开，行内按钮 `stopPropagation`。
- 关闭：单条关闭；"关闭全部"Dialog 确认后调用 `DELETE /api/v1/connections`，已关闭列表从当前视图隐藏；失败显示错误条/Toast。
- CSV 导出：当前筛选/排序结果，列为时间/主机/规则/链路/来源/目标/↑↓流量；UTF-8 BOM + RFC4180，文件名 `connections-YYYYMMDD-HHMMSS.csv`；导出后 Toast 条数。
- 空态/错误：无匹配显示空态；加载错误显示错误条；移动端 ≤720px 保留 时间/主机/流量/操作 4 列。

### 3.3 流量（@traffic@）

- 4 张指标卡：当前上传、当前下载、峰值上传（最近 2 分钟）、采样点（界面提示“最多 120 个”；图表固定 120s 窗口，前端缓冲上限 300 点）。
- 实时速率曲线（uPlot 渐变面积 + 平滑双线，120s 窗口；hover 十字线 + HTML tooltip（时间+上行/下行值）；图例含当前值、hover 高亮与点击隐藏/恢复；按 120s 固定窗口铺满，时间轴按秒去重，Y 轴自适应 1/2/5×10ⁿ 刻度；数据不足 2 点时显示骨架）。
- 边界：仅展示本次会话前端环形缓冲（SSE 1Hz）；不做历史持久化/聚合 Top 表（旧提案中的聚合表未实现）。

### 3.4 代理（@proxies@）

- **KPI 区**：4 张指标卡（分组数 / 真实节点数 / 可用数 / 中位延迟；延迟按当前节点延迟中位数，空态显示 `—`；内置伪节点/GLOBAL 不计入）。
- **分组区（v3.1 重构）**：分组卡片（名称、类型 Badge、真实节点数、当前选择/最终出口、**当前分组高亮**；selector 组显示可选成员 Select，**下拉只来自内核分组 `all`**；自动组（url-test/fallback/load-balance 等）只读并显示解析后的最终出口，禁止切换；分组测速调用 `/groups/{name}/delay`）；**隐藏 GLOBAL**（仅剩 GLOBAL 时回退显示）；内置策略（DIRECT/REJECT 等）不进入节点列表/分组卡。点击分组卡设为「当前分组」（默认首个 selector，即 PROXY）。
- **节点区（v3.1 虚拟化节点表）**：只显示真实节点（过滤 DIRECT/REJECT/REJECT-DROP/PASS/PASS-RULE/COMPATIBLE/DNS/BLOCK 等内置伪节点与分组）；工具条——搜索（`#page-search`）、类型筛选（全部/协议）、排序（默认：收藏+延迟/延迟/名称/类型，持久化 `mirage.proxies.sort`）、可用数（`n/m 可用`）、全选/清除、**批量测速**（并发 4，逐项更新/进度，失败保留旧值并提示）、测速全部；行——复选框、收藏星标（localStorage `mirage.proxies.favorites`）、名称/类型、延迟 Badge（ok/danger）、**「使用/切换」**（仅当前 selector 组且节点在其 `all` 成员中时可用，写 `PUT /groups/{name}` 的 `now`）、操作（测速、详情）；当前项高亮；固定行高虚拟化；详情 Dialog；单节点测速。
- **Provider 区**：表格式（Provider / 类型 / 节点数 / 更新时间 / 操作：详情、更新、健康检查）；更新时间本地化；更新与健康检查有 Toast/错误反馈；Provider 详情 Dialog：名称、类型、测速地址、更新时间、节点列表（名称/类型/延迟 Badge、alive）；未知 provider 返回可读错误（当前映射 500，见 design §16.18）。
- 空态：无分组/无节点/无 provider 分别显示空态；节点表无匹配时显示搜索空态；Xray 模式整页隐藏（连接/代理能力 501）。

### 3.5 订阅（@subscriptions@）

- **KPI 区**：4 张指标卡（档案数 / 节点总数 / 平均用量 / 临近到期数）。
- **自动应用到内核（v3.2）**：导入节点、创建/编辑手动档案、删除节点/档案或远程刷新后，面板自动重建额外节点文件（`/home/Mirage/state/panel-extra-nodes.yaml`；手动档案全部节点 + 远程档案导入节点，重名跳过、删除/刷新回收）并触发一次同步；同步失败不炸线（live 不变），状态/错误在总览/日志可见，可手动重试。旧手动档案节点迁移后自动并入。
- **新建来源与单节点（v3.1）**：新建 Dialog 来源类型「远程订阅 / 手动导入·节点 URI」；手动导入隐藏 URL、显示内容提示（可粘贴单条或多条 URI）；工具栏新增「导入节点」（直接为当前档案添加 URI 节点，无需新建档案）；空 URL/空内容给出明确错误；节点 URI 识别 vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5，并自动把 URL 填了节点 URI 的情况归为手动导入。
- **筛选与批量**：类型筛选（全部/远程/手动）、排序（更新时间/名称/节点数）；**批量刷新远程档案**（顺序刷新，显示进度/结果 Toast；手动档案跳过；失败保留旧快照并提示）；页头工具区：格式 Select（导出 YAML / 导出 JSON）、"导出全部节点"（仅节点，不含订阅 URL/内置 token/用量；空库 Toast 提示）、"新建订阅"（brand 按钮）。
- **订阅卡片**：名称、类型 Badge（远程订阅/手动导入）、节点数、URL（仅远程）、同步间隔（`interval_hours`）、更新时间、上次错误（若有）；用量区（`Subscription-Userinfo`）：进度条（≥80% 橙、≥95% 或过期红）、百分比、已用/总量（`total=0` 仅显示已用）、剩余天数/已过期/长期有效（`expire=0`）、上传/下载；**节点类型分布**（按协议计数标签/条）。
- 卡片操作：刷新订阅（remote，失败保留旧快照并显示错误）、节点管理、复制订阅链接（`navigator.clipboard`，失败回退 `prompt`）、导出 YAML、复制（O4 duplicate：新 ID/token/名称追加" (副本)"，成功后刷新列表 + Toast）、编辑、删除（危险确认）。
- 新建/编辑 Dialog：名称、类型、URL（remote）、User-Agent、同步间隔（小时）、手动内容；提交后刷新列表。
- **节点管理 Dialog（v3）**：内置订阅地址提示与复制；**虚拟化节点列表**（搜索、类型筛选、全选、复选框、批量删除（危险确认，顺序请求）、单节点删除）；导入区（YAML/JSON 文本框 + 覆盖同名开关 + 导入 + 导出节点 YAML/JSON）；内置订阅链接为 `/sub/{token}`，可填 `sources.yaml` 或外部客户端使用。
- 备份/恢复入口在设置页（§3.9），不在此页。
- 当前截图：`panel-subscriptions.png`（KPI、筛选、用量条、类型分布、卡片操作）。

### 3.6 规则（@rules@）

- **KPI 区**：4 张指标卡（规则总数 / 已启用 / 已禁用 / 累计命中）。
- **工具条**：搜索（类型/内容/策略）、启用状态过滤（全部/已启用/已禁用，持久化 `mirage.rules.filter`）、类型筛选（全部/类型）、排序（默认顺序/按命中 `mirage.rules.sort`）。
- **虚拟化规则表**：复选框 + 全选、启用 Switch（运行态临时启停，重启内核复位）、序号、类型（中文名/类型 Badge）、内容（payload，长文本省略 + title）、策略 Badge（REJECT 红/DIRECT 中性/其余品牌色）、命中数 + **命中条形图**（相对最大值；含最近命中时间 title）、操作（详情、复制 payload）。
- **批量启停**：选中若干规则后"批量启用/批量禁用"（危险操作 Dialog 确认；一次 `PATCH /api/v1/rules/disable` 提交 `{index: disabled}` map；失败显示可读错误并保留旧状态）。
- **规则详情 Dialog**：类型/内容/payload（等宽换行）/策略/命中；**复制 payload**（`navigator.clipboard`，失败回退 `prompt`）。
- 规则 Provider 卡片：Provider 名称/类型 Badge、规则数、更新时间、更新按钮（`PUT /api/v1/rule-providers/{name}`，Toast/错误反馈）；空态提示。
- 页头提示"规则命中与临时启停（重启内核后复位）"。
- 边界：越界禁用返回可读错误（当前映射 500，见 design §16.18）；无 Xray 规则页。

### 3.7 日志（@logs@）

- 工具条：内核日志级别 Select（silent/error/warning/info/debug，`PATCH /configs` 即时生效）、显示级别过滤（全部/…，持久化 `mirage.logs.level`）、搜索（`#page-search`）、暂停/继续（冻结当前快照）、清空、导出 CSV、当前条数。
- 列表：时间（本地化）、级别（彩色等宽徽标）、来源/消息（等宽、长文本换行）；新日志自动滚动到底部（暂停/清空后不强制）；`role="log" aria-live="polite"`。
- 内存保留最近 500 条（初始回填 200 条；v3 仅在 Logs tab 活跃时拉取/保留，离开清空；SSE logs 上限 200）；加载/清空/暂停状态有明确提示。
- CSV 导出：当前级别/搜索过滤结果（时间/级别/消息），UTF-8 BOM，`logs-YYYYMMDD-HHMMSS.csv`；空结果禁用导出。
- 边界：Xray 模式不显示日志页；暂停为前端冻结，不停止 SSE。

### 3.8 配置（@config@）

配置页由"运行时设置"与"live 原文安全下发"两条路径组成（见 design D15 实现现状）：

1. **运行时设置（仅 mihomo 模式显示，不落盘）**：模式（rule/global/direct）、日志级别、混合端口、绑定地址、允许局域网、IPv6、TCP 并发、统一延迟 8 个字段；修改即 `PATCH /api/v1/configs/runtime`，Toast + 错误反馈；顶部"立即生效"Badge；"清空 fake-IP 缓存"/"清理 DNS 缓存"按钮；说明"只修改内核运行态，不写入配置文件；重启后恢复文件配置"。
2. **配置编辑（原文模式）**：textarea 等宽编辑器（全宽、无行号/无语法高亮/无搜索/无撤销栈；浏览器原生撤销）；工具条：校验（`Ctrl/Cmd+S` 同效）、生成 diff、应用并热重载（brand）、恢复；有改动时显示"未保存"Badge。
3. **校验/应用/进度**：校验 = L1 + 内核原生校验（mihomo `-t` / xray `run -test -c`）；应用前先拉 diff 并在确认 Dialog（`size="lg"`）展示 `+N / -M` 与 unified diff（失败不阻塞确认）；确认后显示阶段提示（`GET /api/v1/config/apply/progress`：validating/writing/reloading/probing；Xray 可能停在 validating 至 done/failed，见 design §16.6）；结果 Toast：已应用/已回滚/无变化；失败显示错误条。应用成功后刷新原文、sha、审计。
4. **diff 卡**：新增/删除行计数 + unified 文本；内容相同显示提示。
5. **下发审计**：时间、actor、结果 Badge（applied/no-op/rolled_back 等）、sha 前→后、说明；空态。
6. **Xray 模式**：显示提示"配置应用会先执行 xray run -test 校验，再原子写入并重启 xray-core；失败自动回滚"；隐藏运行时设置与缓存清理；文案与 URL/API 保持一致。
7. **未保存守卫**：有改动时切换 tab、刷新/关闭页面会拦截（留在本页/放弃并离开）；离开后恢复原文；应用成功或"恢复"后清 dirty。
8. **边界**：编辑对象是 live 配置（非输入层），下次 `mirage sync` 会按输入重新渲染覆盖；没有 live 结构化表单（见 §10 已知限制）；未配置 `config.live_path` 时读取/写入显示错误（写接口 501）。

### 3.9 设置（@settings@）

| 区块 | 内容与交互 |
|---|---|
| 外观与语言 | 主题（跟随系统/浅色/深色，单选卡，写 `mirage.theme`，即时生效）；强调色（云橙/星蓝/松绿/紫罗兰，色点 + `aria-pressed`，写 `mirage.accent`）；语言（中文/English，写 `mirage.locale`，同步 `<html lang>`） |
| 网络工具 | DNS 查询测试（§3.9.1）；只读，不改变内核状态 |
| 备份与恢复 | 导出备份（下载 `mirage-backup-YYYYMMDD-HHMMSS.json`，含订阅档案/节点/内置 token/用量，不含面板密钥与用户）；导入备份（选择 JSON → 合并/替换单选 Dialog，替换红色危险确认 → 结果 Toast + 跳过名单）；行为见 design §16.12.2 |
| 操作审计 | 最近 30 条写操作（时间/操作者/操作/目标/结果 Badge/详情），刷新、骨架、空态、错误 banner；不展示请求体/凭据 |
| 关于 | 面板版本/commit、内核类型与版本、运行时长（30s 刷新）、访问认证、TOTP、当前用户、资源预算声明；附"高级提示"（运行时设置/缓存/规则命中在配置页；配置下发审计在配置页；备份含节点凭据） |

#### 3.9.1 DNS 查询测试

- 域名输入（带 search 图标；不使用 `#page-search`，以免与全局 `/` 快捷键冲突）、记录类型 Select（A/AAAA/CNAME/MX/NS/PTR/TXT/SRV/HTTPS/SVCB/CAA）、查询按钮（busy 显示"查询中…"）；回车即查询。
- 结果：域名/类型、RCode 徽标（NOERROR=ok、NXDOMAIN=neutral、其余=danger）、答案表（类型 Badge/名称/TTL/值，等宽、长值换行）；无答案显示"无答案记录"；错误用 `error-banner`。
- Xray 模式隐藏表单，显示"当前内核为 Xray，不支持 DNS 查询测试（该能力仅 mihomo 提供）"。
- 数据源：`GET /api/v1/dns/query?name=&type=`（经内核 `/dns/query`）；参数非法 400、Xray/不支持 501、上游失败 500；查询内容不写日志。

### 3.10 登录（@login@）

- 布局：居中品牌卡片，标题"登录 Mirage 面板"、副标题"面板已启用鉴权，请输入账号继续"；字段：用户名（users 图标）、密码（lock 图标，password）、动态码（key 图标，可选，提示"如已启用 TOTP"）、登录按钮（login 图标，提交中禁用）。
- 错误：401 → 用户名或密码错误；429 → 登录尝试过于频繁/锁定提示；其他错误显示原文；提交期间 loading。
- 会话恢复：页面加载先探测 `/api/v1/auth/session`；200 会话直接进入应用壳；401 展示登录页；200 HTML（未启用鉴权/SPA 回退）视为匿名无需登录。该逻辑由纯函数 `parseSessionResponse` 实现并有 5 个 vitest 用例（2026-12-15 回归修复，见 §11）。
- 回车提交；表单字段有 `autocomplete` 与 label/aria；无外链资源。
- 登录后 Topbar 显示用户 chip 与退出按钮；退出调用 `POST /api/v1/auth/logout` 并回到登录页。登录响应成功后进入 v3 壳层（侧栏 + 顶栏）；服务端在登录校验后归还 argon2id 临时内存（`b543ef6`，见 [perf-report](perf-report.md) §5.2）。
- 截图：`panel-login.png`（1440×1000）。

---

## 4. 设计 token 与 Kumo 参考

- token 文件：`web/src/styles/tokens.css`（亮/暗两套，`:root` / `[data-theme="dark"]` + `[data-accent]`；含 Kumo Charts 语义/分类色 `--chart-attention/warning/success/neutral/disabled`、`--chart-cat-1..6`、`--chart-up/down/memory/conn/grid/axis`），组件只消费语义变量；`web/src/styles/ui.css` 为组件与页面覆盖层（v3 大幅缩减）；**第三轮新增 `web/src/styles/shell.css`（753 行：侧栏/顶栏/命令面板/KPI/分组卡/虚拟表/抽屉/移动端）**；第二轮 `polish.css` 保留；`style.css` 继续精简。
- 语义层级（对齐 Kumo）：表面 `surface-canvas/base/elevated/recessed/tint/overlay/control/interact`、fill/fill-hover；文本 `text-default/strong/muted/subtle/inactive/placeholder/inverse`、`info/link`；线条 `line/line-hairline`；品牌 `brand/brand-hover/brand-fg/brand-soft`（默认 Mirage 橙 `#f6821f`）；状态 `up/down/memory/ping-good/ping-mid/ping-bad/warn/danger/ok`；圆角 4/6/8/10/12/full；间距 4/8/12/16/24/32；字号 meta 12 / body 13 / title 14 / h2 16 / h1 18；阴影 xs/card/pop；图表 `chart-grid/chart-axis/chart-up/down/memory`。
- 强调色（O2）：`data-accent="orange|blue|green|violet"` 覆盖 `--brand*` 亮/暗取值；默认橙；不改图表/状态色（up/down/memory）。
- 主题：auto 通过 `prefers-color-scheme` 实时解析；`<html data-theme>` 与 `color-scheme` 双写；初始化/监听在 `web/src/theme.ts`（`resolveTheme` 纯函数，单测覆盖）。
- 图表参考（2026-12-15 第二轮）：按 [Kumo Charts](https://kumo-ui.com/charts/) 公开规范做语义色/分类色、渐变面积、平滑曲线（单调三次不过冲）、极淡水平网格/无重轴边框、hover 十字线 + HTML tooltip、交互图例（当前值/点击隐藏或恢复）、阈值参考线、bar 模式、骨架/空态；**不引入 ECharts/新图表库/CDN**，用 uPlot + SVG 自研（`charts.tsx`/`Donut.tsx`）；视觉参考取证见 git 历史（kumo-reference 已删除）。
- 有意差异（相对 Kumo）：品牌橙（蓝作 info/link）；SolidJS + 语义 CSS 变量替代 React + Tailwind；内联 SVG 替代 phosphor 图标库；auto/light/dark 三态 + localStorage 替代 `light-dark()`；无 Tailwind 工具类、无运行时组件库；图表用 uPlot+SVG 替代 ECharts custom。
- **v3.2 视觉/交互增量（第五轮）**：总览实时流量图缩小；移除内核内存趋势图（保留 KPI）；新增快捷切换卡（代理模式 规则/全局/直连 + PROXY 节点切换）；导入/删除后自动同步（额外节点自动应用）；其余壳层/图表风格沿用 v3/v3.1。
- **v3.1 视觉/交互增量（第四轮）**：Dialog 打开/聚焦行为修复（防逐字失焦）；代理页分组卡当前项高亮、节点「使用/切换」按钮与自动组只读标识；总览「内核内存」文案（中文「内核内存」、英文对应译名，副标题注明不含面板）；其余视觉 token/壳层沿用 v3。
- **Cloudflare 控制台式参考（v3）**：左侧分组导航（236px，浅底/品牌标记）、顶栏面包屑、`⌘K` 搜索入口、细边框（1px hairline）、无重阴影、更多留白、KPI 卡 + 分组卡 + 虚拟表；参考取证/差异记录见 git 历史（kumo-reference 已删除）；不复制 Cloudflare 品牌/图标/文案，保留 Mirage 品牌橙与语义 token。
- 布局密度：紧凑两级（正文 13px、元信息 12px）；卡片/表格/工具条间距按 token；`panel`（Kumo 卡片体系）、`page-head`、`stat-grid`、`widget-grid`、`data-table`、`usage`、`settings-grid`、`about-grid` 等布局类 + v3 `kpi-grid`/`group-card`/`node-table`/`sidebar`/`topbar`/`command-palette` 等。

---

## 5. 组件与图标

### 5.1 组件（`web/src/components/ui/index.tsx` 与 `components/`）

| 组件 | 用途/要点 |
|---|---|
| `Button` | variant primary/brand/secondary/ghost/danger；size xs/sm/md；`icon` 前置；busy/disabled；危险操作二次确认 |
| `Badge` | tone neutral/ok/warn/danger/brand/up/down/memory；状态、策略、类型标签 |
| `StatCard` | 指标卡：图标 + 标题 + 值 + 副文本 + Sparkline |
| `Widget` | 页面区块（标题 + hint + 操作 + 内容；`span` 栅格 4/8/12） |
| `Sparkline` | 指标卡迷你趋势（SVG） |
| `MiniList` | 热门代理/规则命中列表 |
| `EmptyState` | 图标 + 标题 + 提示 |
| `Input` / `Select` / `Switch` | 表单控件：`icon`、`size`、`ariaLabel`、`id`（`#page-search`）；Switch 为 Kumo 圆角轨道 |
| `Dialog` | 三段式（标题+副标题+关闭 X / 可滚动内容 / 底部操作）；`size sm|md|lg`、`icon`、`confirmIcon/cancelIcon`、`danger`、`busy`、`hideCancel`；焦点陷阱、Esc/遮罩关闭、关闭后焦点还原 |
| `DetailList` | 详情分组（`DetailItem[]`：标签列 108px、值换行、`mono`/`Badge`） |
| `Tooltip` | 延迟/字段解释 |
| `toast()` + `ToastHost` | 操作结果反馈（default/ok/danger），自动消失 |
| `Skeleton` / `SkeletonRows` | 加载占位（`role=status` + `aria-label`） |
| `charts.tsx` | 通用 `TimeChart`（面积渐变/平滑/阈值/柱状/hover 十字线与 HTML tooltip/可交互图例/响应式/空与加载态；`TrafficChart`/`ConnectionsChart` 接入；`MemoryChart` **v3.2 起总览不再使用**）、`ChartSkeleton`、`Sparkline`；uPlot 消费 `--chart-*` 变量，重绘时读取当前 token（4 强调色联动 `--chart-conn`） |
| `Donut.tsx` | 网络类型环图（SVG 手绘：留缝 + 圆角端帽 + 中心值 + 占比图例；`role=img` + aria-label；hover 联动） |
| `summary.ts` | **v3 纯函数聚合**：`summarizeConnections`（TCP/UDP/其他 + Top N 代理）、`summarizeEgress`（PROXY 当前出口/延迟）、`topRulesByHits`（Top N 命中规则）；输出不引用输入对象；`summary.test.ts` 4 例 |
| 壳层（`App.tsx` + `styles/shell.css`） | 侧栏分组导航（tablist 垂直 + 键盘/aria）、顶栏面包屑/内核 chip/主题语言用户、`⌘K` 命令面板（页面/主题/语言；过滤/↑↓/Enter/Esc/遮罩）、移动抽屉/scrim、页脚预算提示；`prepareTab` 数据生命周期 |
| `profile-utils.ts` | **v3.1 纯函数**：节点 URI schemes 识别、`resolveProfileSubmission`（remote/manual/URL 为空但内容非空/节点 URI/编辑模式）与错误 key；`profile-utils.test.ts` 5 例 |
| `proxy-utils.ts` | **v3.1 纯函数**：内置伪节点过滤、可见分组（隐藏 GLOBAL）、selector/自动组判定、分组 `all` 成员分类、`now` 链路最终出口解析（环路保护）、默认当前分组、成员/切换判定；`proxy-utils.test.ts` 6 例 |

- 组件规则：只消费 token；不直接请求 API；可交互元素有 `:focus-visible`、`aria-*`、键盘路径；危险操作必须 Dialog；>24px 触达目标（移动端重点按钮紧凑化）。
- **Dialog 焦点规则（v3.1）**：`open` 必须是布尔/边沿信号（不要在每次输入时传入新对象）；打开时在微任务中确认 `document.activeElement` 仍在面板内，否则聚焦首个可聚焦元素；关闭时仅在触发元素仍连接时恢复焦点，避免输入逐字失焦/焦点跳回页面顶部。表单提交判定放纯函数（`profile-utils.ts`）并补 vitest。

### 5.2 图标（`web/src/components/ui/Icon.tsx`）

- 单一 `Icon` 组件，内联 SVG，`viewBox 0 0 24 24`、stroke 1.8、圆角线帽、`aria-hidden`；约 50 个 `IconName`：overview/connections/traffic/proxies/rules/logs/config/subscriptions(cloud)/settings、sun/moon/monitor/globe、search/refresh/close/play/pause/trash/filter/copy/edit/save/diff/check/alert/info、up/down/cpu/memory/clock/shield/gauge/server/terminal/device、users/lock/key/login/logout、download/upload/link/external/plus/chevron/arrow-up-right 等。
- **2026-12-15 修复**：`PATHS` 原为模块级静态 JSX 节点；同一图标多处复用（头部 tab/主题按钮 + 总览卡片/设置页主题卡）时 Solid 会搬移 DOM，导致先挂载处图标消失。现改为**工厂函数**（`Record<IconName, () => JSX.Element>`），每次渲染创建独立节点；真实 Chromium 验证头部与设置页图标恢复（见 design §16.19）。
- 图标通过 `Icon` 的 `name` 使用，新增图标需同时补 `IconName` 与 `PATHS` 工厂项，并检查 `ui-shots.mjs` 截图。

---

## 6. 主题、强调色、i18n、移动端与可访问性

- **主题**：auto/light/dark 三态；`localStorage["mirage.theme"]`；首屏初始化在 `initTheme()`，跟随系统时监听 `matchMedia` 变化；Header 的 segmented 图标组可快速切换（`aria-pressed` + title）。
- **强调色**：橙/蓝/绿/紫四选一；`localStorage["mirage.accent"]`；`data-accent` 即时生效；非法旧值经 `normalizeAccent` 回退 orange。
- **i18n**：`web/src/i18n.ts` + `i18n-extra.ts` 自研字典（zh/en 全量 key 对齐；`t(key, vars)` 插值）；`localStorage["mirage.locale"]`，缺省按 `navigator.language`；`<html lang>` 同步；`ruleZh`/`fmtTime` 随 locale；图表图例、Donut aria、Dialog 默认文案全部走字典（O2 收口）；英文界面无硬编码中文（**服务端返回的错误文案仍为中文**，见 §10）。
- **移动端（v3）**：≤1080px 侧栏变抽屉（菜单按钮 + `translateX` + scrim；导航后/Esc/遮罩关闭，打开时焦点管理）；顶栏搜索入口/主题语言/用户紧凑；≤720px 指标卡 2 列、widget/代理单列、KPI 换行、连接表保留 时间/主机/流量/操作 4 列（操作列不隐藏）、配置编辑器高度自适应、工具栏换行、`data-table` 横向滚动、日志三列；Dialog 宽度自适应；不产生横向页面滚动。移动端截图：`panel-mobile-overview.png`、`panel-mobile-connections.png`、`panel-mobile-settings.png`（390×844）。
- **可访问性**：skip-link 跳转 `#main`；`role=tablist/tab`（侧栏 `aria-orientation=vertical`）+ `aria-selected` + ←/→（含 Up/Down）+ Home/End；命令面板 `role=dialog` + `role=option`/`aria-selected`；移动抽屉 `aria-label` 与关闭按钮；`:focus-visible` 全局焦点环；表单 label/`aria-label`；表格 `scope="col"`；日志 `role="log" aria-live="polite"`；错误 `role="alert"`；`prefers-reduced-motion` 关闭动画；Dialog 焦点陷阱/Esc/遮罩/焦点还原；浅色主题对比度按 WCAG AA 选色（2026-12-14 抽检暗色关键文本 ≥4.5）。
- **边界**：uPlot 内部 DOM 可访问性有限（以数据表/文本摘要替代）；未引入自动化 axe 审计；不做多用户偏好/服务端同步；不做每主题独立图表配色。

---

## 7. 交互机制

### 7.1 hash 路由与持久化

- tab 与地址联动：`#/overview`、`#/connections`…；刷新/收藏/直达保持当前页；Xray 非法 tab 回退总览；`skip-link` 不触发路由。
- `persistedChoice(key, fallback, allowed)` 带白名单校验写 localStorage，非法/不可用静默回退：`mirage.connections.sort`、`mirage.rules.filter`、`mirage.rules.sort`、`mirage.proxies.sort`、**`mirage.proxies.favorites`**（收藏节点列表）、`mirage.logs.level`、`mirage.theme`、`mirage.accent`、`mirage.locale`。
- 当前页筛选/搜索不跨刷新持久化（除上述白名单）；不引入路由库。

### 7.2 快捷键

| 快捷键 | 行为 |
|---|---|
| `Ctrl/Cmd+K` | 打开命令面板（页面跳转 + 主题/语言；输入过滤、↑↓ 选择、Enter 执行）；输入框内也生效；Esc/遮罩关闭 |
| `/` | 聚焦当前页搜索框（`#page-search`）；输入框/下拉/文本域内不触发；当前页无搜索框（如流量/设置/关于）忽略；命令面板打开时不触发 |
| `Ctrl/Cmd+S` | 配置页触发校验（不应用，避免误触）；Dialog/忙碌/加载中忽略；仍会阻止浏览器保存 |
| `Esc` | 关闭命令面板/移动抽屉/Dialog（Dialog 等同取消；危险操作不自动确认） |
| `Tab/Shift+Tab` | Dialog/命令面板内焦点循环 |
| `←/→`（及 `↑/↓`、`Home/End`） | 在侧栏 tab 上切换（tablist 键盘导航）；非 tab 焦点不触发；命令面板内 ↑↓ 选择项 |

### 7.3 未保存守卫

- `web/src/guard.ts` 模块级 `unsaved` 信号；配置页 `dirty = content() !== original()` 实时同步；工具条显示"未保存"Badge。
- 切换 tab（点击、键盘、hashchange）时弹出确认 Dialog："留在本页" / "放弃并离开"；放弃后重置 dirty 与原文，再切到目标 tab 并同步 hash；"留在本页"保持原文与 hash。
- `beforeunload` 拦截刷新/关闭（浏览器默认提示）；应用成功或点击"恢复"后清除 dirty；离开配置页时清理信号。

### 7.4 应用前 diff 预览

- 配置页点击"应用并热重载"→ 请求 `POST /api/v1/config/diff` → 在确认 Dialog（`size="lg"`、danger、save 图标）展示 `+N / -M` 与 unified diff；diff 拉取失败不阻塞确认（由服务端校验兜底）。
- 确认后进入真实安全下发（D15）：L1 → 内核校验 → 备份 → 原子写 → 重载/重启 → 探测 → 失败回滚；进度通过 `/config/apply/progress` 轮询（400ms）显示；成功/失败/回滚 Toast 与错误条。

### 7.5 CSV 导出

- `web/src/export.ts`：RFC4180 转义（含逗号/引号/换行时加引号并双写引号）、UTF-8 BOM、文件名 `<kind>-YYYYMMDD-HHMMSS.csv`。
- 连接页导出当前筛选/排序结果（时间/主机/规则/链路/来源/目标/上/下流量）；日志页导出当前级别/搜索过滤结果（时间/级别/消息）；空结果禁用导出；导出后 Toast 条数；不落盘、不上传、不改变后端状态。

### 7.6 轮询、SSE 与静态预览

- SSE 连接由 App 单例维护；页面切换不重建上游流；隐藏标签页降频（浏览器节流）与面板侧限频由 design D14 约束。
- 数据生命周期：SSE `connections` 到达时总更新摘要/峰值，仅当 Connections tab 活跃才写入完整列表；`logs` 仅在 Logs tab 活跃时追加（上限 200）并保留；进入 tab 时按需拉取初始快照（`prepareTab`），离开时释放（见 §2.3）。
- 同步状态 15s 轮询（手动触发运行期间暂停）；总览 overview/tags 5s；关于运行时长 30s。
- `?offline=1` 跳过 SSE 与轮询，用于截图/静态预览。

### 7.7 内存模型（v3）

- 常驻：壳层、当前页可视数据、摘要（协议计数/Top N 代理/Top N 规则）、图表环形缓冲（流量/内存/峰值各 300 点）、最近日志（≤200，仅 Logs 活跃）。
- 按需：完整连接列表（仅 Connections）、订阅档案列表/档案节点、代理节点/Provider、规则表、日志；离开对应 tab 即释放完整数组（连接/日志在 App 层清空；其余随页面卸载）。
- 虚拟化：Connections、Proxies 节点表、Subscriptions 节点管理、Rules 表统一固定行高 `virtualRange`（只渲染可视窗口 + overscan；5000 连接仍约 19 行）。
- 聚合：`summary.ts` 纯函数不保留输入对象；Overview 不订阅/持有完整连接或规则数组。
- 预算验证与前后对比见 [perf-report.md](perf-report.md) §5；新增数据源必须说明归属 tab 与释放时机。

---

## 8. 数据契约与错误语义（UI 视角）

- 数据接口以 [api/openapi.yaml](../api/openapi.yaml) 与 [design.md](design.md) §16 为准；页面用到的端点：meta/overview/connections/proxies/providers/groups/rules/rule-providers/logs/configs/configs-runtime/config edit/validate/diff/apply/apply-progress/history/events/xray-tags/dns-query/profiles/backup/audit/sync/panel/auth/healthz/sub。
- 写操作统一带会话 Cookie 与 `X-CSRF-Token`（启用鉴权时）；401 触发重新登录，403 显示权限错误，409 并发/冲突，429 限流，501 未启用/不支持，504 超时。
- 已知状态码（与旧稿的差异，UI 按实际展示可读错误）：配置 apply 回滚成功 500 + `rolled_back=true`；回滚失败 500 + `rolled_back=false`；规则禁用越界 500；未知 provider 500；`PATCH /configs` 非法 log-level 500、非 log-level 键/类型 400；未启用鉴权时 `/api/v1/auth/*` 不挂载（SPA 回退，登录页不出现）。
- 错误展示：全局 `error-banner`、卡片内错误条、Toast 三种；不暴露请求体/凭据；服务端错误文案当前为中文。

---

## 9. 预算、验证与已知限制

### 9.1 当前验证（2026-12-15 第五轮 v3.2）

- `make web-check`：JS gzip **94.3KB** / CSS gzip **14.6KB**（上限 120/15；CSS 余量约 0.4KB）；`tsc --noEmit` 通过；Go 侧全量检查（`make check`、xray、race、vet）全绿、`gofmt -l` 空、测试函数 **433**（本轮 +8：app 4、config 1、server 3；lead 已复核）。
- vitest：**10 文件 / 52 passed**（format 6、virtual 5、i18n 3、theme 3、export 5、persist 6、auth 5、summary 5、profile-utils 5、proxy-utils 6 + 第五轮新增 3；vite/tsc 通过）。
- 第五轮 v3.2 实测：5000 连接堆总览 2055KiB/442 DOM、连接 4220/469、代理 2156/349、订阅 2171/257、规则 2218/307、日志 2180/218、流量 2310/213、离开回总览 2543/442；24 连接采集 3.3–4.8MiB；19 张截图 v3.2 重拍（16:44–16:48；`SHOT_STRICT=1` console 0/溢出 0）。
- 真实浏览器（Chromium/CDP）：第四轮 mock 采集 19 张截图 v3.1（`SHOT_STRICT=1`：console 错误/警告 0、横向溢出 0）；交互抽样——Dialog 名称/间隔/URL/内容/节点搜索/代理搜索逐字符 **0 失焦**、关闭焦点回触发按钮；单节点/节点 URI 导入；代理页分组/自动组只读/节点切换/批量测速；`Ctrl/Cmd+K` 命令面板、移动抽屉、三页批量操作、图表 hover/tooltip/图例（沿用）通过；深浅/4 强调色/移动/英文检查通过。
- **第五轮/v3.2 已复核（lead，生产 5159466）**：总览无内核内存趋势/KPI 在、流量卡缩小、快捷切换卡（规则/全局/直连 + 9 个 PROXY 选项）；模式切换 toast/真实 runtime global→rule、节点 DIRECT→自动并恢复 rule/自动；导入/删除节点/手动档案自动重建额外节点并触发同步（7→8→7 验证）；订阅页有「导入节点」与自动同步提示；console error/warning 0、横向溢出 0、总览页面高 1273。
- **生产浏览器（真实 HTTPS、自签；`5159466`）**：`https://<host>:8443/` 登录 200；9 个 tab 全部存在且可切换；表单/搜索逐字符 0 失焦；单节点导入/删除、代理页分组 2/真实节点 7/PROXY 下拉 `all` 9 项（自动组 7 项）/自动组无下拉；面板 RSS ≈17MB、mihomo 内核 ≈58.5MB（内核进程另计）。
- 浏览器 JS 堆（mock，CDP GC 后）：**5000 连接**各页 **2.0–4.3MiB**（v3.2：总览 2055KiB/442 DOM、连接 4220/469、代理 2156/349、订阅 2171/257、规则 2218/307、日志 2180/218、流量 2310/213、离开连接页回总览 2543/442；第四轮 2126/4108/2200/2218/2281/2263/2349/2613KiB）；24 连接采集 3.3–4.8MiB；**@5000 目标机复测仍 ⏳**。前后对比与实现见 [perf-report.md](perf-report.md) §5。
- 截图采集：`scripts/ui-shots.mjs`（保留 `#tab-*` 兼容）经 CDP 设视口、遍历页面并读取 `Runtime.getHeapUsage`；`SHOT_SEED` 写入合成演示数据；本次采集 2026-12-15 16:44–16:48 CST（v3.2；mock：代理 2 真实节点、订阅 4 档案 8 节点），复现方法见 [screenshots/README.md](screenshots/README.md)。

### 9.2 已知限制

1. **live 配置结构化表单未实现**：配置页为"运行时设置表单（不落盘）+ live 原文编辑（D15）"；D15 的"表单+原文"在现版本对应这两条路径，原文编辑无行号/搜索/撤销栈。
2. **批量语义**：连接页为"关闭筛选结果/关闭全部"（无逐行勾选多选）；规则页 v3 已支持多选批量启停（一次 PATCH map）；代理批量测速并发 4，订阅批量刷新/节点批量删除为顺序请求（失败逐项提示，无事务回滚）；代理「使用/切换」仅对当前 selector 组且节点在 `all` 内生效，自动组只读。
3. **服务端错误文案中文**：英文界面下后端错误仍为中文；未做前端错误码全量映射。
4. **Xray 降级**：连接/代理/规则/日志页隐藏；DNS 查询与运行时设置不可用；apply 进度可能停在 validating（`XrayStore` 未实现 `SetOnStage`）；日志/连接视图无 1:1 对等；Xray 仅沙盒验证（Xray-core v26.11.9），生产未启用。
5. **图表可访问性**：uPlot 内部 DOM 无完整键盘/读屏支持，依赖图例与数值文本；未做自动化 axe；未做图表数据表回退（除 Xray 标签表）。
6. **移动端**：仅响应式断点与紧凑布局，无独立触屏手势/原生壳；复杂表格依赖横向滚动或隐藏次要列。
7. **审计/备份边界**：操作审计仅内存 200 条 + 单文件 `actions.jsonl`，无轮转；备份含节点凭据、需妥善保管；全局节点导出仅节点、不可直接导入（通过单档案/备份导入）。
8. **偏好与个性化**：主题/强调色/语言/少量筛选仅存 localStorage，不跨设备同步；不做自定义主题编辑器；不做"当前出口 IP"面板查询（旧提案未实现）。
9. **性能回填**：第三轮已测 mock 5000 连接各页 2.15–4.15MiB 与 500 连接 2.15–3.16MiB、面板 RSS 15–17MB；**24h soak、目标机/真实规模 @5000 复测、第三轮 5000/10s 后端 perf 未完成**；当前后端 perf 为第一轮数据 + 历史 120–300s soak。详见 [perf-report.md](perf-report.md) §5.4。
10. **安全头/传输**：单二进制未设置 CSP/SRI（无外链资源）；对外暴露使用面板原生 HTTPS（`panel.yaml tls.*`，D18）或 TLS 反代 + 鉴权 + `cookie_secure`（design §11.4）。
11. **UI v3 边界**：命令面板为客户端命令（页面/主题/语言），无跨资源后端搜索；侧栏固定 236px、未做折叠为图标栏；长列表固定行高虚拟化，超高行/超长名称省略 + title；`mirage.proxies.favorites` 仅存本机 localStorage；批量操作非事务，部分失败会保留成功项并提示；DOM 节点较 v2 增加（213–469，功能增多）；CSS 预算余量约 0.7KB，新增样式须先跑 `make web-check`。

---

## 10. 截图集（当前 19 张）

> 全部来自 **mock 内核**（`mirage serve --mock-core --mock-connections 24`）与合成数据：`*.example.com`、全零 UUID、`127.0.0.1`/文档保留段、临时 state；不含真实订阅/节点凭据/生产数据。采集日期 **2026-12-15（16:44–16:48 CST）**，为 **UI v3.2** 版本；总览深/英分别为 1440×1267 / 1440×1289；索引与复现命令见 [screenshots/README.md](screenshots/README.md)。mock 数据：代理 2 真实节点、订阅 4 档案 8 节点。

| 分组 | 文件 | 页面 / 尺寸 |
|---|---|---|
| 桌面浅色中文（总览 1440×1231；登录 1440×1000；其余 1440×1100） | `panel-overview.png`、`panel-connections.png`、`panel-traffic.png`、`panel-proxies.png`、`panel-subscriptions.png`、`panel-rules.png`、`panel-logs.png`、`panel-config.png`、`panel-settings.png`、`panel-login.png` | 总览、连接、流量、代理、订阅、规则、日志、配置、设置、登录 |
| 桌面深色中文（总览 1440×1267；其余 1440×1100） | `panel-dark-overview.png`、`panel-dark-connections.png`、`panel-dark-config.png`、`panel-dark-settings.png` | 总览、连接、配置、设置 |
| 移动端 390×844 | `panel-mobile-overview.png`、`panel-mobile-connections.png`、`panel-mobile-settings.png` | 总览、连接、设置 |
| 英文浅色（总览 1440×1289；设置 1440×1100） | `panel-en-overview.png`、`panel-en-settings.png` | 总览、设置 |

- 截图集已替换旧的 97 张分阶段验收截图（sprint-a/b/c、kumo-fidelity、p8-6/7/8/9、p9–p14、o1–o4、旧 panel-*.png、xray-*.png）；**旧路径不再引用**。
- 新增/替换截图：必须用 mock 内核 + 合成数据；同步更新 `docs/screenshots/README.md`（日期/构建/说明）与本文映射；不得出现真实密钥/上游地址/节点信息。
- 复现：`mirage serve --mock-core --mock-connections 24 --listen 127.0.0.1:18099`；Chromium CDP `--remote-debugging-port=9333`；`WEB_LOCALE=zh|en`、`SHOT_THEME=light|dark|auto`、`SHOT_ACCENT=orange|blue|green|violet`、`SHOT_PREFIX`；命令见 README。

---

## 11. 历史演进（必要节点，非逐阶段日志）

| 时间 | 变化 | 去向 |
|---|---|---|
| 2026-12-14 | P5 主题（auto/light/dark）/i18n（zh-en）/移动端/可访问性；P8.5 起以 Kumo 为参考重做 token 与组件（Sprint A/B/C：总览、列表页、移动端、Dialog 焦点、对比度） | 当前 token/组件规范（§4–§6） |
| 2026-12-14 | P9 订阅页、P10 全页面统一（page-head/card/表格栅格）、P11 用量条、P12 备份恢复（后在 P13 迁至设置页）、P13 设置页/关于、P14 DNS 工具 | §3.5、§3.8、§3.9 |
| 2026-12-14 | P8.6 运行时设置/规则命中/Provider/测速/日志运维；P8.7 Provider/连接详情与 Xray 配置页；O1 同步卡片；O2 强调色/加载骨架；O3 hash 路由/守卫/diff/快捷键/CSV；O4 复制/全局导出/操作审计 | §3、§7 |
| 2026-12-15（第一轮） | 登录页回归修复（`parseSessionResponse`）、Icon 工厂函数修复、`Profile-Update-Interval` 落库；截图集 97→19 重采；TLS 诊断与 CI/xray 测试补齐 | §3.10、§5.2、§10；design §16.19 |
| 2026-12-15（第二轮） | Kumo Charts 参考落地（图表重做、交互图例/tooltip/阈值/柱状/Donut）；9 页 + 登录 + 顶栏对齐/间距统一；`style.css` 缩减 + `polish.css`；19 张截图重拍（总览 1440×1420）；JS/CSS 预算 80.3/13.9KB；500 连接堆 ≈4.8/4.3MiB | §3.1、§3.3、§4、§5、§9、§10；design §16.20 |
| 2026-12-15（第三轮 UI v3） | Cloudflare 控制台式壳层（左侧分组导航 + 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动抽屉）；代理 KPI/分组卡/虚拟化节点表（收藏/多选/并发 4 批量测速/详情）/Provider 详情；订阅 KPI/筛选排序/批量刷新/类型分布/虚拟化节点管理；规则 KPI/筛选排序/虚拟化表/批量启停（PATCH map）/详情复制 payload/命中条形图；`summary.ts` 聚合 + 连接/日志按 tab 持有 + 长列表虚拟化；面板登录后 `debug.FreeOSMemory`；19 张截图重拍（总览 1440×1450）；JS/CSS 89.4/14.3KB；5000 连接堆 2.15–4.15MiB；RSS 15–17MB | §2、§3.4–3.6、§4、§5.1、§7.7、§9、§10；design §16.9.3/§16.20.8 |
| 2026-12-15（第四轮 v3.1） | Dialog 逐字失焦修复（布尔边沿/微任务焦点/关闭恢复）；新建订阅「手动导入·节点 URI」+ 工具栏「导入节点」+ `profile-utils`；代理页按分组 `all` 重构（隐藏内置伪节点/GLOBAL、自动组只读解析、当前分组/节点切换/高亮/批量测速）+ `proxy-utils`；总览「内核内存」文案；19 张截图 v3.1 重拍（总览 1440×1470）；JS/CSS 93.0/14.5KB；5000 连接堆 2.13–4.11MiB；RSS 15–28MB、mihomo 内核 62–73MB | §2.3、§3.1、§3.4、§3.5、§4、§5.1、§7.7、§9、§10；design §16.20.9 |
| 2026-12-15（第五轮 v3.2） | 总览实时流量图缩小；删除内核内存趋势图与内存 SSE（KPI 内核内存保留）；新增快捷切换卡（代理模式 规则/全局/直连 + PROXY 节点切换）；导入/删除节点/手动档案自动重建额外节点并触发同步；生产迁移自包含 `/home/Mirage`；19 张截图 v3.2 重拍（总览浅 1440×1231/深 1267/英 1289）；JS/CSS 94.3/14.6KB；vitest 10 文件 52 passed；5000 连接堆 2.0–4.3MiB；生产 CDP 通过 | §2.3、§3.1、§3.5、§5.1、§9、§10；design §16.20.10 |

- 旧的逐 Sprint 证据（截图路径、临时预算值）保留在 git 历史与 CHANGELOG；当前规范以本文与当前截图为准。

---

## 12. 与 design / plan 的关系

- **design.md**：架构、D1–D18（D17 通用订阅格式、D18 简化部署）、安全下发（D15）、Xray 边界（D16）、§16 行为、§16.4/§16.9.3/§16.10/§16.11、§16.19 第一轮、§16.20 第二/三/四轮（§16.20.8 UI v3/内存、§16.20.9 第四轮）记录是事实来源；本文的页面/交互在行为冲突时以 design 为准，并回写本文。
- **screenshots/README.md**：当前截图的唯一索引与复现方法；本文 §10 与之对应。
- 历史发布/路线图/功能对照/调研文档已删除；能力变化同步本文、[design.md](design.md) 与 [CHANGELOG.md](../CHANGELOG.md)。
- 变更流程：行为/接口变更先改 design（与 OpenAPI）→ 再改 UI 与本文 → 更新截图与 plan 证据；不引用已删除的旧截图路径。

---

## 13. 维护清单（UI 改动时）

- [ ] 页面/交互与本规范一致；新增字段/端点同步 design 与 OpenAPI
- [ ] 组件只用 token；无硬编码颜色；亮/暗、zh/en、移动端/桌面检查
- [ ] 新图标走 `Icon` 工厂；不以模块级 JSX 复用节点
- [ ] 写操作有 loading/成功/失败反馈；危险操作经 Dialog；未保存守卫不被绕过
- [ ] `cd web && npm test` 通过；`make web-check` 预算不回退（当前 JS 89.4/CSS 14.3KB，CSS 余量约 0.7KB）；涉及 Xray 时检查降级
- [ ] **内存/数据生命周期**：新增数据不长期持有于非所属 tab；长列表走 `virtualRange`；纯函数聚合补 vitest；5000 连接堆不显著回退（基线见 [perf-report.md](perf-report.md) §5）
- [ ] **Dialog/表单**：`open` 用布尔边沿，不在输入时传新对象；打开/关闭焦点行为符合 §5.1；提交判定在纯函数并有 vitest；代理页隐藏内置伪节点/GLOBAL、自动组只读（§3.4）；总览内存文案为「内核内存」且注明不含面板
- [ ] **壳层兼容**：`#tab-*`/role=tab/键盘/hash 保留；命令面板与抽屉可键盘操作/Esc 关闭；移动端无横向溢出；截图脚本可定位 tab
- [ ] 截图：mock + 合成数据重采，更新 `docs/screenshots/README.md` 与本文映射；删除旧图
- [ ] 不提交构建产物；不写入真实凭据/上游地址

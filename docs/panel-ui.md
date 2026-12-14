# Mirage 面板 UI 规范（P8.5 视觉与信息密度专项）

> 状态：2026-12-14 起草（用户决策：继续自研面板，视觉参考 [Cloudflare Kumo](https://github.com/cloudflare/kumo)）。
> 权威顺序：`docs/design.md` §16（架构与安全）> 本文（UI 信息架构与组件）> `docs/plan.md`。
> 本文先列出全部页面架构与内容，再定义组件引入/自研顺序；实施按 Sprint A/B/C 推进。

## 0. 参考与边界

- **参考对象**：Cloudflare Kumo（React + Base UI + Tailwind v4）。**不直接引入**其 React 组件与 Tailwind（本项目前端为 SolidJS，且禁止运行时 CDN/外链字体）。
- **吸收其模式**：
  1. 语义 token（surface/text/line/status），禁止页面硬编码颜色；
  2. 表面层级 `base → elevated → recessed`；
  3. 亮/暗色自动切换（CSS 变量 + `data-theme`，组件内不写 `dark:` 分支）；
  4. 交互与可访问性（焦点环、键盘操作、aria、危险操作二次确认）；
  5. 密度：卡片/表格/工具条的间距与字号采用紧凑两级（默认 13px 正文、12px 元信息）。
- **不引入**：ECharts、组件库运行时、图标字体、PWA、外链字体；图标使用内联 SVG（按需 24×24，stroke 1.75）。
- **预算**：首屏 JS gzip ≤120KB、CSS ≤15KB（当前 42KB / 3.6KB，余量充足）；浏览器堆 ≤25MB@500 连接。

## 1. 设计 token（`web/src/styles/tokens.css`）

命名对齐 Kumo，映射到本项目 CSS 变量；亮/暗两套值，组件只消费语义变量。

| 类别 | token | 用途 |
|---|---|---|
| 表面 | `--surface-base / elevated / recessed` | 页面底、卡片、表头/嵌入式区域 |
| 文本 | `--text-default / muted / subtle / inverse` | 正文、辅助、弱提示 |
| 线条 | `--line / --line-hairline` | 边框、分隔线 |
| 品牌 | `--brand / --brand-fg / --brand-soft` | 主按钮、选中态、链接 |
| 状态 | `--up / --down / --memory / --ping (好/中/差) / --warn / --danger / --ok` | 流量、延迟、告警 |
| 控件 | `--control-bg / --control-border / --control-hover` | 输入、按钮、下拉 |
| 圆角 | `--radius-xs 4 / sm 6 / md 8 / lg 12 / full` | 卡片/按钮/标签 |
| 间距 | `--space-1..6`（4/8/12/16/24/32） | 布局 |
| 字号 | `--fs-meta 12 / body 13 / title 14 / h2 16 / h1 18` | 信息层级 |
| 阴影 | `--shadow-card / --shadow-pop` | 卡片、浮层 |
| 图表 | `--chart-grid / --chart-axis / --chart-up / --chart-down / --chart-memory` | uPlot 统一配色 |

## 2. 信息架构

- 顶层：登录页（未认证）→ 应用壳（Header / Tabs / Main / Footer）。
- Header：品牌（Mirage 面板）· 内核类型与版本（mihomo vX / Xray vX）· 运行时长 · 主题切换 · 语言切换 · 当前用户与退出。
- Tabs（mihomo 模式）：**总览 / 连接 / 流量 / 代理 / 规则 / 日志 / 配置**；Xray 模式仅 **总览 / 流量**（其余能力位降级并提示）。
- 页面统一骨架：`PageHeader(标题/副标题/右侧操作)` → `Toolbar(筛选/搜索/刷新)` → `Content(卡片网格 / 表格 / 编辑器)` → 错误与空态内联展示。

## 3. 页面架构与内容

### 3.1 总览（Overview）

目的：一屏回答"内核是否健康、现在跑多少流量、连接/内存是否正常、出口与延迟如何"。

| 区块 | 内容 | 数据源 | 状态 |
|---|---|---|---|
| 状态条 | 内核类型+版本、模式（rule/global/direct）、运行时长、当前出口节点、controller 在线 | `/meta`、`/overview`、`/proxies` | 已有 |
| 指标卡 ×6 | 上传速率、下载速率、上传累计、下载累计、活动连接、内存（inuse/limit） | SSE `traffic`/`memory`、`/overview` | 已有，重做视觉 |
| 实时流量图 | 双线面积图（上/下），窗口 1m/5m/15m，自适应 Y 轴，hover 游标，图例含当前值 | SSE `traffic`（环形 300 点） | 重做 |
| 内存曲线 | inuse 区域线（0–limit），hover 显示绝对值 | SSE `memory` | 新增图 |
| 连接数趋势 | 近 5 分钟连接数折线 | SSE `connections` 计数 | 新增 |
| 网络类型环图 | TCP / UDP / 其他 占比 + 中心总数 | `/connections` 实时聚合 | 新增 |
| 热门代理 Top5 | 按连接数聚合（`chains[0]`），显示节点名/类型/连接数/↑↓ | `/connections` 聚合 | 新增 |
| 延迟卡 | 当前出口节点延迟（最近一次节点延迟），一键测速（调用节点 delay） | `/proxies`、`/proxies/:name/delay` | 新增（复用 P2 接口） |
| 当前 IP（可选） | 出口 IP + 地区（经面板后端出站查询，可配置关闭） | 新接口（P9，默认关闭） | 待定 |
| 标签流量（Xray） | inbound/outbound/user 标签 ↑↓ | `/xray/tags` | 已有，迁移到新表格 |
| 内核信息 | 内存、运行时长、controller 地址、配置文件路径（脱敏） | `/meta`、`/overview` | 已有 |

### 3.2 连接（Connections）

- 工具条：搜索（主机/规则/进程/IP/链路）、协议筛选（TCP/UDP）、规则筛选、暂停采集、关闭全部、刷新。
- 统计头：总连接数、上行速率、下行速率、活跃代理数（聚合自当前集合）。
- 虚拟表格列：时间（HH:MM:SS）、主机（含规则标签）、网络/类型、规则（中文化）、链路（面包屑）、来源→目标、进程、↑速率/↓速率、↑累计/↓累计、操作（关闭）。
- 行详情抽屉：完整 metadata JSON（只读、可复制）、连接 ID。
- 批量操作：勾选多行 → 关闭所选（P2.5）。
- 空态/错误：无连接空态插图 + "关闭全部"确认 Dialog。

### 3.3 流量（Traffic）

- 窗口选择：1m/5m/15m/1h（前端环形缓冲，SSE 采样）。
- 指标卡：当前上行/下行、峰值上行/下行、采样点、累计（本次会话）。
- 双线面积图（uPlot）+ 各线统计（平均/峰值）。
- 聚合表（P8.5 二期）：按代理/规则/主机的流量 Top10（由连接快照聚合，标注"近似值"）。

### 3.4 代理（Proxies）

- 分组卡片：策略组名、类型标签、当前选择、节点列表（延迟条：<100ms 绿 / <300 黄 / 其他红）、点击切换（select 组）、整组测速。
- Provider 区：名称、类型/车辆类型、节点数、更新时间、更新/健康检查按钮、错误内联提示。
- 节点网格：搜索、排序（名称/延迟）、存活标记、最近延迟、类型标签、点击测速。
- 空态：无 provider/无分组提示。

### 3.5 规则（Rules）

- 工具条：搜索（类型/内容/策略）、类型筛选、启用全部/禁用全部（危险确认）。
- 表格：序号、启用开关（运行态，重启复位提示）、类型（中文名）、内容（payload）、策略（彩色标签）、说明（命中行为）。
- 置灰显示已禁用规则；顶部提示"仅本次运行生效，重启 mihomo 后恢复"。

### 3.6 日志（Logs）

- 工具条：级别筛选（debug/info/warning/error）、内核日志级别设置（PATCH /configs）、暂停滚动、清空视图、搜索。
- 列表：时间、级别徽标、来源（内核/面板）、消息（等宽字体、可复制）。
- 虚拟滚动（限 1000 条环形）；空态提示。

### 3.7 配置（Config）

- 双栏布局：左 = 原文编辑器（行号、等宽、搜索、撤销）；右 = 操作与结果面板。
- 工具条：读取/重新加载、格式化（JSON 美化，仅展示）、校验、查看差异、应用（危险确认 Dialog）、下载。
- 结果面板：校验状态（L1/内核原生）、diff（行级增删着色）、应用结果（applied/no-op/rolled_back + sha 前→后）、审计历史表（时间/操作者/动作/结果/sha/消息）。
- 边界提示：仅作用于 live 配置；未启用 config 时只读；失败不落 live（D15）。

### 3.8 登录（Login）

- 品牌区 + 表单（用户名、密码、TOTP 可选）、错误内联（401/429）、提交 loading；登录成功恢复会话并进入应用壳。
- 无账号时提示"运行 mirage serve --hash-password 生成哈希"。

## 4. 组件引入/自研清单（Kumo 模式 → Solid 实现）

| 组件 | Kumo 参考 | 本项目文件 | 说明 |
|---|---|---|---|
| Button/IconButton | Button | `components/ui/Button.tsx` | variant primary/secondary/ghost/danger；size sm/md |
| Card / StatCard | Card | `components/ui/Card.tsx` | 指标卡：图标+标题+值+趋势/副文本 |
| Badge / Tag | Badge | `components/ui/Badge.tsx` | 状态/规则/协议彩色标签 |
| Panel | Card/表面层级 | `components/ui/Panel.tsx` | 页区块（标题+操作+内容） |
| DataTable + VirtualTable | Table | `components/ui/Table.tsx` | 粘性表头、排序、虚拟行（复用 virtualRange） |
| Tabs | Tabs | `components/ui/Tabs.tsx` | 键盘 ←/→、aria-selected |
| Input/Search/Select/Switch | Input/Select/Switch | `components/ui/Field.tsx` | 统一控件样式与校验态 |
| Dialog/ConfirmDialog | Dialog | `components/ui/Dialog.tsx` | 危险操作二次确认、焦点锁定 |
| Tooltip/Popover | Tooltip | `components/ui/Tooltip.tsx` | 延迟/字段解释 |
| Toast/InlineMessage | Toast | `components/ui/Message.tsx` | 操作结果、错误条 |
| Skeleton/EmptyState/Spinner | Skeleton | `components/ui/State.tsx` | 加载/空态/错误 |
| Chart(uPlot wrapper) | —（自研） | `components/Chart.tsx` | 面积/折线统一 token、窗口、hover |
| Donut | —（自研 SVG） | `components/Donut.tsx` | TCP/UDP/其他 |
| Sparkline | —（自研 SVG） | `components/Sparkline.tsx` | 指标卡趋势 |
| Icon | @phosphor-icons/react | `components/ui/Icon.tsx` + `icons.ts` | 内联 SVG 图标集（约 20 个） |

组件规则：组件只消费 token；不直接请求 API（页面负责数据）；所有可交互元素有 `:focus-visible`、`aria-*`、键盘路径；危险操作必须 Dialog 确认。

## 5. 数据契约与缺口

- 已有：`/meta /overview /connections /proxies /rules /providers /logs /events /xray/tags` + P2 操作接口 + P3 配置接口。
- 新增（P8.5 可选，按需）：①`GET /api/v1/overview/extras`（出口 IP 可选、内存/连接历史由前端聚合则不需要）；②连接聚合 Top 代理/规则（P8.5 二期，可前端聚合）；③延迟目标（当前节点 delay 已足够，先不做多目标）。
- 页面新增数据流：memory/connection 趋势 = SSE 环形缓冲；热门代理/TCP-UDP = `/connections` 快照聚合。

## 6. 施工计划（P8.5）

- **Sprint A（总览对标）**：tokens.css + 基础组件（Button/Card/Badge/Panel/Icon/Chart/Donut/Sparkline/Table 骨架）→ Overview 重构（2–3 行模块网格：状态条、6 卡、流量+内存、连接趋势+环图、热门代理+延迟、标签流量、内核信息）→ i18n/预算/截图 → 提交。
- **Sprint B（列表页密度）**：Connections（抽屉/批量/筛选）、Proxies（分组卡+延迟条+provider）、Rules（筛选+危险操作）→ 提交。
- **Sprint C（细节）**：Traffic 聚合、Logs 虚拟滚动、Config 双栏+diff 着色、Login 打磨、移动端与可访问性复核 → 提交。
- 验收：每 Sprint 出 1440×1000 截图对比（ui-shots）、`make web-check` 预算不超、`make check` 绿、更新 `docs/plan.md` §11.5 证据。

## 7. 验收与回滚

- 视觉验收：总览页与参考图并排对比（信息密度 ≥ 参考；无硬编码颜色；亮/暗一致）。
- 性能验收：JS gzip ≤120KB、CSS ≤15KB、浏览器堆 ≤25MB@500、5000 连接列表 60fps（虚拟化）。
- 回滚：旧 `/ui/` 仍保留；前端资源嵌入二进制，回滚只需回退版本并重启面板。

## 8. 实施进展

### Sprint A（2026-12-14，进行中 → 已完成）

- token 层：`web/src/styles/tokens.css` 建立 Kumo 风格语义层（surface base/elevated/recessed/overlay、text default/muted/subtle、line/hairline、brand、up/down/memory/ping-*、radius/space/fs/chart），亮暗两套；旧样式变量映射到新 token，兼容存量页面。
- 组件层（`web/src/components/ui/`）：Button、Badge、StatCard、Widget、EmptyState、Sparkline、MiniList；`Icon.tsx` 35 个内联 SVG（不引图标库/字体）；`charts.tsx` 用 uPlot 实现流量/内存图（1/2/5×10ⁿ 自适应刻度、按 KB/MiB 取整、时间轴按秒去重）；`Donut.tsx` 实现网络类型环形图。
- 总览页重构：状态条 + 6 指标卡 + 8 个 widget（实时流量、内存趋势、连接数趋势、网络类型、热门代理、出口延迟、内核信息；Xray 模式为标签流量表）+ 刷新。
- 质量门禁：`make web-check` JS 49.0 KB gzip / 120 KB、CSS 5.9 KB / 15 KB；mock 500 连接时浏览器 JS 堆 ≈3.8 MiB（预算 25 MB@500）；`npm test` 4 文件 16 用例通过。
- 证据截图：`docs/screenshots/sprint-a/`（overview / connections / traffic，1440×1000，zh）。

### Sprint B（2026-12-14，已完成）/ Sprint C（计划）

- B（已完成，见 §10）：连接/代理/规则/日志/配置五页迁移到新组件（状态徽标、工具栏、空态、危险操作确认、Provider 区块、diff 双栏、原文编辑器与审计）；连接页虚拟表格保留。
- C：细节与验收（亮暗、移动端、键盘/对比度、体积/堆复测、真机部署回归）。

## 9. Kumo 参考落地（2026-12-14 第二轮）

按 [website-rebuild-skill](https://github.com/boyang-hu/website-rebuild-skill) 的取证方法，把开源 `@cloudflare/kumo@2.20.0`（MIT）当作规格书提取 token 与组件配方，登记差异后移植到 SolidJS（不克隆站点、不引入 Tailwind/React）。完整取证记录见 [`kumo-reference.md`](kumo-reference.md)。

### 9.1 token 重做

- `web/src/styles/tokens.css` 按 Kumo 语义层级重写：canvas → base → elevated → recessed → tint / overlay / control / interact / fill / fill-hover；line 与 hairline 分档；focus/shadow-edge/shadow-drop；圆角对齐 4/6/8/10/12；新增 `--text-strong/subtle/inactive/placeholder`、`--info/--link`（Kumo 蓝）与阴影档位。
- 品牌保留 Mirage 橙 `#f6821f`（登记差异，见 `kumo-reference.md §4`）；亮暗两套独立取值，旧变量（`--bg/--panel/--muted/...`）保留兼容别名，页面无需一次性改类名。

### 9.2 组件与交互

- 新增 `web/src/components/ui` 组件：`Input`/`Select`/`Switch`/`Tooltip`/`Dialog`/`Toast`（`toast()` + `<ToastHost/>`）/`Skeleton`，并补齐 `info/chevron-down/arrow-up-right/filter/copy/lock/users/key` 图标。
- 连接页「关闭全部」由 `window.confirm` 改为 Kumo 风格 `Dialog`（遮罩 82% + Esc/点遮罩关闭 + 危险确认按钮），成功/失败用 Toast 反馈。
- 顶部导航改为 Kumo segmented tabs（凹槽容器 + 选中 pill + hairline 描边），头部品牌收敛为单行；表格/按钮/输入/徽章全部按 Kumo 配方重绘（`ui.css` 末尾「Kumo 对齐覆盖层」）。

### 9.3 图表与验证

- 修复图表 x 轴按数据范围取刻度导致的 1 秒重复标签：始终铺满 120s/300s 窗口，时间刻度按 30s/60s 对齐（`charts.tsx`）。
- 预算：JS 51.6KB gzip、CSS 8.4KB gzip（上限 120/15）；浏览器堆 2.9MiB@120 连接；`make check`、`make web-check`、vitest 全绿。
- 截图（1440×1000，mock 内核）：`docs/screenshots/kumo-fidelity/{overview-light,overview-dark,connections-dark,config-dark}.png`。

### 9.4 有意差异（与 Kumo 的对照）

| 项 | Kumo | 本面板 |
|---|---|---|
| 品牌色 | 蓝 | 橙（保留识别色；蓝作 info/link） |
| 技术栈 | React + Tailwind v4 | SolidJS + 语义 CSS 变量 |
| 图标 | @phosphor-icons/react | 内联 SVG（无依赖） |
| 主题 | light-dark() 自动 | auto/light/dark 三态（localStorage） |

### 9.5 后续（Sprint B/C）

- Sprint B：连接/代理/规则/日志/配置五页按新组件迁移（工具栏/表格/空态/开关/对话框），补移动端与键盘操作验收。
- Sprint C：亮暗两套逐页截图对比 Kumo 规范、可访问性检查（对比度/焦点顺序）、预算与堆回归。

## 10. Sprint B 落地（2026-12-14）

在 Sprint A 的 token/组件基础上，把五个列表/操作页迁移到统一组件，并补空态与反馈：

| 页面 | 迁移内容 |
|---|---|
| 连接 | 搜索改用 `Input`；无匹配时 `EmptyState`；单条关闭改 `Button`；保留虚拟表格与「关闭全部」Dialog |
| 代理 | 分组切换改 `Select`（内置策略如「自动」回填进选项，修复空选）；节点延迟改 `Badge`（ok/danger）；provider 更新时间本地化；更新/健康检查用 `Button` 并 Toast 反馈；空节点 `EmptyState` |
| 规则 | 原生 checkbox 改 `Switch`（Kumo 圆角轨道）；策略改 `Badge`（REJECT 红/DIRECT 中性/其余品牌色）；启停 Toast；空态 |
| 日志 | 内核级别/过滤改 `Select`；空态；保留 `role=log` 与倒序渲染 |
| 配置 | 工具栏改 `Button`（应用为 brand）；`window.confirm` 改 `Dialog`；应用结果 Toast（applied/no-op/rolled-back）；审计结果改 `Badge`；空审计 `EmptyState` |

- 证据：`docs/screenshots/sprint-b/sprintb-*.png`（暗色 7 页）与 `sprintb-light-*.png`（亮色 7 页），1440×1000，zh；JS gzip 51.0KB / CSS 8.2KB（预算 120/15）；浏览器 JS 堆 2.7–3.4 MiB；`make check`、`make web-check`、vitest 16 用例全绿。
- 已知边界：Sprint C 待做（移动端断点、键盘焦点顺序、逐页对照与预算/堆回归）；生产实例未更新。

## 11. Sprint C 落地（2026-12-14）

移动端、键盘可达性与最后一轮回归：

- **移动端断点（≤720px）**：头部收敛为「品牌 + 主题/语言」一行、tab 条第二行横向滚动（隐藏滚动条）；指标卡 2 列、widget 单列、代理分组/节点单列；连接表降为 4 列（时间/主机/流量/操作），覆盖旧版误隐藏操作列的规则；配置编辑器高度自适应、工具栏换行；审计等 `data-table` 横向滚动；日志行改为 时间/级别/内容 三列；Dialog 宽度 `min(420px, 100vw-24px)`。
- **键盘与焦点**：Dialog 打开时自动聚焦确认按钮、Tab/Shift+Tab 在对话框内循环、Esc 关闭；关闭后焦点回到触发元素；输入/按钮统一 `:focus-visible` 焦点环；tablist 保留 ←/→ 切换与 `aria-selected`；skip-link 保留。
- **对比度抽检**（chromium CDP 计算，暗色主题，AA 普通文本阈值 4.5）：`.muted` 5.10、未选中 tab 4.68、指标卡副文本 5.95、页脚 5.44、按钮 7.39——均达标。
- **回归**：`make check` 全绿；vitest 4 文件/16 用例通过；`make web-check` JS **51.3KB gzip** / CSS **8.5KB gzip**（预算 120/15）；移动端 390×844 截图 7 张（`docs/screenshots/sprint-c/mobile-*.png`），浏览器 JS 堆 2.7–3.1 MiB。
- 已知边界：亮/暗两套桌面截图仍以 Sprint B 证据为准（本次未改桌面视觉）；生产实例未更新，部署需替换 `/home/Mirage/bin/mirage` 并重启 `mirage-panel.service`。


## 12. P8.6 页面能力增强（2026-12-14）

| 页面 | 新增内容 |
|---|---|
| 总览 | 规则命中 Top5 widget（按 hit_count，空态） |
| 连接 | 排序（默认/流量/建立时间）、筛选结果流量合计、关闭筛选结果、搜索保留 |
| 代理 | 全组测速（`GET /groups/{name}/delay`）、节点搜索、按延迟排序、可用数、分组头测试按钮 |
| 规则 | 搜索、启用/禁用过滤、按命中排序、命中数/最近命中、规则 Provider 面板（更新按钮） |
| 日志 | 内核级别、过滤、搜索、暂停/继续（冻结快照）、清空、自动滚动 |
| 配置 | 运行时设置面板（mode/log-level/端口/监听地址/allow-lan/ipv6/TCP 并发/统一延迟，即改即生效）、FakeIP/DNS 缓存清理、原文编辑与审计保留 |

- 组件复用：`Input/Select/Switch/Badge/Button/EmptyState/Dialog/Toast`；无新运行时依赖。
- 预算：JS gzip 56.7KB、CSS gzip 8.98KB；浏览器堆 3.4MiB@mock（登录后 95MB 属 argon2id 正常开销）。
- 截图：`docs/screenshots/p8-6/p86b-*.png`（7 页，1440×1000，暗色）。

## 13. P8.7 交互增强与 Xray 配置页（2026-12-14）

| 页面 | 新增交互 |
|---|---|
| 代理 | provider 行「详情」→ Dialog：测速地址、更新时间、节点列表（名称/类型/延迟徽标，alive/delay 着色） |
| 连接 | 行内「详情」→ Dialog：连接 ID、建立时间、主机/SNI、类型/网络、来源→目标、链路、规则、进程、流量与速率（只读） |
| 配置（Xray 模式） | 开放配置 tab：原文编辑 + 校验 + diff + 应用并重启 + 审计；隐藏 mihomo 专属运行时设置与缓存清理；提示「xray run -test → 重启 xray-core，失败自动回滚」 |

- 数据契约：`GET /api/v1/providers/{name}`（provider 详情，不支持的内核 501）；Xray 配置沿用 `/api/v1/config/{edit,validate,diff,apply,history}`。
- 预算：JS gzip 56.7KB（≤120KB）、CSS 8.8KB（≤15KB）；无新运行时依赖。
- 截图：`docs/screenshots/p8-7/xray-config.png`（Xray 沙盒 1440×1000）。

### 13.1 弹窗与页面布局优化（2026-12-14 晚）

**Dialog v2（Kumo 结构）**：`Dialog` 统一为「头部（标题 + 副标题 + 右上角关闭 X）/ 可滚动内容区 / 底部操作」三段式，支持 `sm|md|lg` 宽度、`hideCancel`、焦点陷阱（Tab 循环）、Esc/遮罩关闭与关闭后焦点还原；详情类弹窗仅保留 Close，不再出现「取消 + 关闭」重复按钮。

**DetailList 组件**：新增分组详情列表（`DetailItem[]` → 定义行），标签列固定 108px、值列自动换行、行间细分隔线、支持 `mono`（ID/IP）与 `Badge` 状态；连接详情按「连接信息 / 路由 / 流量」三组展示，provider 详情按「概要 + 节点列表」展示。

**页面布局整理**：
- 代理页 provider 区改为表格式（Provider / 节点数 / 更新时间 / 操作 表头 + 对齐列宽），修复节点数文案缺占位符的缺陷；分组卡与节点卡内边距统一。
- 连接页表格列宽重排（操作列 150px，Details/Close 不再被裁切）；表格高度随行数收缩（≤520px，避免少量数据时大片空白）；移动端四列（时间/主机/流量/操作）实测无溢出，操作按钮紧凑化。
- 详情弹窗截图（1440×1000，亮/暗）：`docs/screenshots/p8-8/{provider-detail,provider-detail-dark,connection-detail,connection-detail-dark}.png`；页面截图：`page-proxies.png`、`page-connections.png`；移动端：`mobile-connections.png`、`mobile-connection-dialog.png`。

**验证**：`make check` 全绿；`npm test` 16 passed；`make web-check` JS 59.5KB（≤120KB）、CSS 9.8KB（≤15KB）；亮/暗/移动端截图人工核对；交互回归（打开/关闭弹窗、Esc、Tab 循环、行点击）。

### 13.2 图标与交互控件（2026-12-14 晚，参考 Cloudflare 控制台）

**头部控件**
- 主题：由下拉框改为 segmented 图标组（monitor=跟随系统 / sun=亮 / moon=暗），`aria-pressed` + `title`，支持键盘与 focus ring；激活态 `bg-base + hairline ring`（暗色可辨）。
- 语言：globe 图标 + `中 / EN` segmented；移动端（≤720px）隐藏 globe 前缀、按钮紧凑化，tab 行横向滚动。
- 用户 chip 增加 `users` 图标；退出按钮保留 logout 图标。

**图标补齐（`Button.icon`，全部内联 SVG，无图标字体）**

| 场景 | 图标 |
|---|---|
| 通用 | refresh（刷新/更新）、check（校验）、diff（差异）、save（应用）、trash（关闭全部/缓存清理）、filter（关闭筛选） |
| 连接 | info（详情）、close（关闭） |
| 代理 | gauge（测速/测组）、info（provider 详情）、refresh（provider 更新）、shield（健康检查） |
| 规则/日志 | refresh（provider 更新）、play/pause（日志暂停）、trash（清空） |
| 登录 | login（提交）、users/lock/key（用户名/密码/TOTP 输入） |

**输入与弹窗**
- `Input` 新增 `icon`（前置图标，`.input-wrap` + 30px 左内边距）：连接/代理/规则/日志搜索框使用 `search`；登录三字段使用 users/lock/key。
- `Dialog` 新增 `icon`（标题前品牌色圆角图标）与 `confirmIcon/cancelIcon`：关闭全部（trash）、连接/Provider 详情关闭（close）、配置应用（save）。
- `Toast` 按 tone 显示 check / alert / info 图标，与文案基线对齐。

**交互修正**
- 连接表行点击可打开详情；行内「详情/关闭」按钮 `stopPropagation`，避免点关闭时同时弹出详情。
- 分段控件、图标按钮均保留 `focus-visible` 样式，触达目标 ≥24px。

**验证与证据**
- `make check` 全绿；`npm test` 16 passed；`make web-check` JS gzip 58.8KB（≤120KB）、CSS gzip 9.9KB（≤15KB）。
- 截图：`docs/screenshots/p8-9/{overview-light,overview-dark,connections-light,proxies-light,overview-mobile,connection-dialog}.png`。

## 15. 订阅页（P9）

- 信息架构：页头（标题 + 说明 + 新建）→ 空态/订阅卡片网格 → 表单 Dialog（新建/编辑）→ 节点管理 Dialog → 删除确认 Dialog。
- 订阅卡片：名称 + 类型 Badge（远程/手动）+ 节点数 Badge；元信息（URL、同步间隔、更新时间、上次错误）；操作：刷新（remote）、节点管理、复制订阅链接、导出 YAML、编辑、删除。
- 节点管理 Dialog：内置订阅地址提示；节点列表（名称/类型/删除）；导入区（YAML/JSON 文本框 + 覆盖同名开关 + 导入 + 导出 YAML/JSON）。
- 交互：所有异步操作有 busy/错误提示与 Toast；复制链接优先 `navigator.clipboard`，失败回退 `prompt`；导出通过 `fetch` 带会话 Cookie 下载。
- 预算：JS gzip 62.5KB / CSS gzip 10.9KB（上限 120/15）。

### 15.1 截图

![订阅档案：卡片列表与图标化操作](screenshots/p9/subscriptions-light.png)

- 卡片操作分级：主操作（刷新/节点管理）保留文字，次操作（复制链接/导出/编辑/删除）使用图标按钮 + title 提示，保证 570px 卡片内不换行。

## 16. 全页面统一整改（P10）

目标：除总览外的 6 个页面（连接/流量/代理/订阅/规则/日志/配置）全部收敛到同一套页面层：`page-head`（标题+说明）→ `card`（`card-head` 标题/统计 + 右侧工具条）→ 表格/列表；移动端保持可读。

- **统一规则**（`web/src/styles/ui.css`）：`.panel` 全量映射到卡片体系（标题 13.5px、卡头 11×16、分隔线、`radius-lg`）；卡头工具条固定搜索框宽度（210px）、标签横排不换行、窄屏自动换行；表格使用统一 12px 行高与固定栅格（连接 7 列 / 规则 5 列 / Provider 4 列）；按钮分三级（主操作文字、次操作图标 + title、危险操作 danger）。
- **逐页变化**：
  - 连接：新增 page-head；卡头「实时连接」+ 计数/合计/排序/关闭全部；搜索独立一行；行内详情/关闭改图标按钮；虚拟表格保持 7 列并适配移动端 4 列。
  - 流量：page-head + 4 张 StatCard（当前/峰值速率、采样点、窗口）+ 实时流量图 Card。
  - 代理：page-head；分组/节点/Provider 三张卡片；节点卡统一边框/圆角/紧凑间距；Provider 表头与操作列对齐。
  - 规则：page-head；卡头「规则列表」+ 统计副行（条数/命中）；5 列表格（启用/序号/类型/策略/命中）对齐；规则 Provider 补表头（Provider/规则数/更新时间/操作）。
  - 日志：page-head；卡头「实时日志」+ 内核级别/过滤/搜索/暂停/清空/计数单行排布。
  - 配置：page-head；「配置编辑器」与校验/diff/应用/恢复按钮同卡（textarea 全宽、去双层边框）；运行时设置卡、diff 卡、审计卡统一卡头；审计表加滚动容器。
- **校验**：`make check` 全绿；`make web-check` JS gzip 64.5KB / CSS 11.2KB（上限 120/15）；亮色 1440×1000 截图 8 张（`docs/screenshots/p10/`）。

### 16.1 订阅用量条（P11）

- 订阅卡片新增用量区域：`.usage-bar`（6px 圆角进度条，80–94% 橙色、≥95% 或已过期红色）+ `.usage-meta`（百分比、已用/总量、剩余天数/已过期/长期有效、上传/下载）。
- `total=0` 只显示已用；`expire=0` 显示长期有效；无 `userinfo` 的档案不渲染该区域。

![订阅用量条](screenshots/p11/subscriptions.png)

### 16.2 配置页「备份与恢复」（P12，P13 已迁移至设置页）

- **入口**：配置页底部新增「备份与恢复」卡片，与「下发审计」同卡体系；卡头右侧主操作「导出备份」（download 图标）+ 次操作「导入备份」（upload 图标，ghost）。说明行提示备份含节点凭据、不含面板密钥与用户信息。
- **导出**：`GET /api/v1/backup/export` 返回 JSON 附件（`mirage-backup-YYYYMMDD-HHMMSS.json`，`Content-Disposition: attachment`），含全部订阅档案（名称/类型/URL/UA/同步间隔/内置 token/原始 userinfo/内容快照）。前端通过临时 `<a download>` 触发下载，并 Toast 提示。
- **导入**：隐藏 `<input type="file" accept=".json">` → 解析并为非备份文件给出「不是有效的 Mirage 备份文件」Toast → 打开导入 Dialog（upload 图标标题、文件名、两种模式单选：合并（同名跳过）/替换（清空后导入，红色危险确认按钮））→ 确认后 `POST /api/v1/backup/import?mode=`，结果 Toast「导入完成：N 个，跳过 M 个」+ 跳过名单，关闭 Dialog。
- **行为**：合并模式保留已有档案、同名跳过；替换模式先清空再导入；整个导入先完整预校验（schema/kind/名称唯一/URL/内容）再变更，非法输入不产生任何改动；内置订阅 token 尽量保留，冲突或非法时重新生成。导入后 `/sub/{token}` 保持可用、用量信息随档案恢复。
- **校验**：`go test ./internal/panel/...`；`make check` 全绿；`make web-check` JS 65.3KB / CSS 11.7KB（gzip，上限 120/15）；截图 `docs/screenshots/p12/{config-backup,import-dialog}.png`。
- **顺带修复**：未启用鉴权（mock / auth.enabled=false）时 `/api/v1/auth/session` 不存在（SPA 回退 HTML）导致全局错误横幅 → `authAPI.session` 识别非 JSON 200 并视为匿名无需登录，不再出现 `Unexpected token '<'` 横幅。

## 17. 设置页（P13）

**入口**：顶部 tab 新增「设置」（settings 图标），位于「配置」之后；Xray 模式同样可见。

| 区块 | 内容 |
|---|---|
| 外观与语言 | 主题：跟随系统 / 浅色 / 深色（`option-card` 单选，aria-pressed，写入 localStorage 并即时切换）；语言：中文 / English（即时切换并同步 `<html lang>`） |
| 备份与恢复 | 导出备份（`download`，下载 `mirage-backup-*.json`）；导入备份（文件选择 → Dialog 选合并/替换 → 结果 Toast）；行为与 §16.2 相同，入口从配置页迁至此处 |
| 关于 | 面板版本 · commit、内核（kind + version）、面板运行时长（30s 刷新）、访问认证、两步验证 TOTP、当前用户、资源预算；数据来自 `GET /api/v1/panel` + `/api/v1/meta` + `/api/v1/auth/session` |
| 高级提示 | 运行时设置/缓存清理/规则命中在「配置」页；配置下发审计在「配置」页；备份含节点凭据，请妥善保管 |

**样式**：`.settings-grid`（两列，≤900px 单列）、`.option-row/.option-card`（aria-pressed 品牌描边 + 选中点）、`.about-grid`（三列 → 两列 → 单列）、`.about-wide` 跨列、`.settings-hint/.settings-note`。

**截图**：`docs/screenshots/p13/settings.png`、`settings-import.png`。

**顺带修复**：Xray 模式切换「订阅」/「设置」会被 effect 重置回总览 → 允许列表加入 `subscriptions`/`settings`；移除旧 `.app-header` 的 `backdrop-filter`（避免无 GPU 环境下的重绘伪影）；日志页工具栏换行修正。

## 18. 设置页 · 网络工具：DNS 查询测试（P14，2026-12-14）

- **入口**：设置页新增「网络工具」卡片（位于「外观与语言」与「备份与恢复」之间），只读诊断，不改变内核状态。
- **交互**：域名输入（`Input`，前置 search 图标，回车即查询）+ 记录类型 `Select`（A/AAAA/CNAME/MX/NS/PTR/TXT/SRV/HTTPS/SVCB/CAA）+「查询」按钮（busy 时禁用并显示"查询中…"）。查询结果区展示：域名、类型、RCode 徽标（NOERROR=绿、NXDOMAIN=中性、其余=红）与答案表格（类型 Badge / 名称 / TTL / 值，等宽字体、长值可换行）；无答案显示"无答案记录"；错误以 `error-banner` 展示。
- **Xray 降级**：`meta.kind === "xray"` 时隐藏表单，显示「当前内核为 Xray，不支持 DNS 查询测试（该能力仅 mihomo 提供）」。
- **数据来源**：`GET /api/v1/dns/query?name=&type=` → 经内核 DNS 模块（mihomo `/dns/query`）解析，返回 `{name,type,rcode,status,answers:[{name,type,ttl,data}]}`；参数非法 400、不支持 501、上游失败 500（设计见 design §16.14）。
- **预算/验证**：`make web-check` JS 68.6KB / CSS 12.1KB gzip（上限 120/15）；`make check` 全绿；vitest 16 passed；mock 面板实测 `example.com A` 返回 2 条记录、`nxdomain.invalid` 返回 NXDOMAIN、非法类型/域名 400。
- **截图**：`docs/screenshots/p14/dns-card.png`（DNS 卡片，含结果）、`docs/screenshots/p14/settings-dns.png`（设置页全貌）。

## 19. 总览 · 同步器状态卡片（O1，2026-12-14）

- **位置**：总览页指标卡下方、图表区上方（span=12 Widget）。
- **字段**：结果 Badge（成功/无变更/已写入未重载/已回滚/校验拒绝/订阅源不可用/读写失败/环境错误/配置错误/失败）、最近尝试、最近成功、节点数、配置 SHA、last-good SHA、待重载、状态目录；有 `last_error` 时以错误条展示；最近一次手动触发显示退出码与耗时。
- **动作**：标题栏右侧「刷新」（重新 GET /api/v1/sync）与「立即同步」（POST /api/v1/sync/run，busy 显示"同步中…"，完成后按退出码 Toast：0 成功、75 临时失败、其他失败）；未配置 `run_command` 显示提示文案；`available=false` 显示空态（state.json 不存在/不可读）。
- **刷新策略**：进入总览拉取一次 + 15s 轮询（手动触发运行期间不轮询；`?offline=1` 跳过轮询）。
- **i18n**：`overview.sync.*` 全部 zh/en；**截图**：`docs/screenshots/o1/overview-sync.png`（mock 状态：成功/3 节点/12 位 SHA）。


## 20. O2：UI 一致性、强调色与加载态（2026-12-14）

- **强调色**：设置页「外观与语言 → 强调色」四选一（橙/蓝/绿/紫），色点 + `option-card`（`aria-pressed`），即时生效并持久化；`data-accent` 驱动 `--brand*` 调色板（亮/暗各一套），按钮/激活 tab/徽标/链接/滑块/焦点环自动跟随。默认橙保持品牌识别；Kumo 蓝作为「星蓝」选项。
- **i18n 收口**：`charts.tsx` 系列 label、`Donut` aria-label、`Dialog` 默认按钮文案全部走 `t()`；新增 `common.loading`/`chart.*`/`accent.*`/`settings.accent*`；英文界面无中文残留（`format.ts` 规则名仅 zh 使用）。
- **死代码**：移除 `Card.tsx` 与 `UPlotChart.tsx`；页面统一 `StatCard`/`Widget`/`charts.tsx`/Kumo 组件。
- **加载态**：`SkeletonRows`（`role=status` + `aria-label`）用于代理/规则/配置/订阅页首次加载；空态只在 `!loading()` 后出现，避免"先闪空态再出数据"；加载失败保留错误条。
- **验证与截图**：`docs/screenshots/o2/`（`settings-default`、`settings-accent-blue`、`overview-accent-blue`、`overview-dark-en-green`；暗色英文 + 绿强调同时验证 i18n/主题/强调色三者组合）。
- **Sprint 后续**：O3 交互（hash 路由、未保存提示、快捷键、导出）→ O4 功能（订阅复制、全局导出、写审计）→ O5 文档与 v0.3.0。


## 21. O3：交互体验（2026-12-14）

- **hash 路由**：tab 即地址（`#/overview`、`#/connections`、…）；刷新/收藏/直达链接保持当前页；Xray 模式非法 tab 回退总览；浏览器前进后退可用；`skip-link` 不触发路由。
- **筛选与排序记忆**：连接排序（默认/按流量/按时长）、规则过滤与排序、代理排序、日志级别级别过滤写入 localStorage，刷新后保留；存储不可用（隐私模式）静默回退默认。
- **未保存守卫**：配置编辑器有改动时工具条出现「未保存」Badge；切换 tab/刷新/关闭页面会拦截（可留在本页或放弃并离开）；离开后原文恢复；`Ctrl/Cmd+S` 触发校验（不直接应用）。
- **应用前 diff 预览**：点「应用并热重载」先拉取 diff 并在确认弹窗内展示 `+N / -M` 与统一 diff；确认后才走 L1 + `mihomo -t` + 原子写 + 重载 + 探测 + 回滚。
- **快捷键**：`/` 聚焦当前页搜索框（输入控件内不触发）；配置页 `Ctrl/Cmd+S` 校验。
- **导出**：连接页「导出 CSV」（当前筛选/排序结果：时间/主机/规则/链路/来源/目标/流量）、日志页「导出 CSV」（当前级别/搜索过滤：时间/级别/消息）；UTF-8 BOM，Excel 打开中文不乱码；导出后 Toast 提示条数。
- **截图**：`docs/screenshots/o3/`（`config-unsaved`、`unsaved-dialog`、`apply-preview`、`connections-export`）。
- **验证**：`docs/plan.md §11.16`；`docs/design.md §16.17`。

## 22. O4 功能补齐（订阅复制 / 全局节点导出 / 操作审计）

- **订阅页**：页头工具区新增「导出全部节点」（格式 Select `YAML`/`JSON` + 按钮；空库 Toast 提示）；卡片操作区新增「复制」图标按钮（`copy`，复制成功刷新列表并 Toast「已复制订阅：… (副本)」）；原「刷新订阅/节点管理/导出/编辑/删除」保持不变（次操作图标 + `title` 提示）。
- **设置页**：在「备份与恢复」与「关于」之间新增「操作审计」卡片（`audit-table` 六列：时间/操作者/操作/目标/结果/详情）：结果用 `Badge`（`ok`=成功绿、`error`=失败红），操作名以等宽字体原样展示后端 action（如 `connection.close`、`runtime.patch`、`profile.duplicate`），目标缺省显示 `-`，详情单行省略带 `title`；右上「刷新」按钮；加载骨架 `SkeletonRows`、空态 `EmptyState`、错误 banner。
- **接口**：`GET /api/v1/audit/actions?limit=30`（新→旧）；`POST /api/v1/profiles/{id}/duplicate`；`GET /api/v1/profiles/export?format=yaml|json`。
- **文案**：`profiles.duplicate/duplicated/exportAll/exportAllHint/exportAllYaml/exportAllJson/exportAllEmpty/exportAllDone`、`settings.audit*`（zh/en）。
- **测试与验证**：`audit_test.go`、`profiles/export_test.go`、`server/audit_test.go`（凭据/URL/token 不泄露断言）；`tsc`、vitest 28、`make web-check` JS 74.8KB/CSS 12.9KB gzip；mock + CDP 截图核对（复制后卡片 2→3、导出工具栏、审计六列）；截图 `docs/screenshots/o4/`。
- **验证**：`docs/plan.md §11.17`；`docs/design.md §16.18`。

# Kumo UI 参考记录（面板视觉与交互）

> 用途：以 [Cloudflare Kumo](https://kumo-ui.com/) 为视觉与交互参考，完善 `mirage serve` 自研面板。
> 方法：按 [website-rebuild-skill](https://github.com/boyang-hu/website-rebuild-skill) 的"取证 → 规格 → 移植 → 登记差异"纪律执行；**不克隆站点**，而是把 Kumo 的开源包当作规格书。
> 取证对象：`@cloudflare/kumo@2.20.0`（MIT，npm tarball `https://registry.npmmirror.com/@cloudflare/kumo/-/kumo-2.20.0.tgz`，1,660,264 B，解包 8.9 MB）。取证文件：`dist/styles/theme-kumo.css`（token）、`dist/styles/kumo.css`（基础样式）、`dist/chunks/*.js`（组件 Tailwind 类配方）。本站不提交该包内容，只记录结论。
> 状态：**调研/参考记录（已采纳并实现）**。P8.5 起按本文落地，P10（页面统一整改）与 O2（4 强调色）继续沿用；§1–§4 保留 2026-12-14 的取证与差异登记，组件/页面实现与验收以 [design.md](design.md) §16、[panel-ui.md](panel-ui.md) 为准；**§7 为 2026-12-15 新增的 Kumo Charts 取证与图表落地映射**。
> 最后更新：2026-12-15（补充 Kumo Charts 参考与图表/布局落地，见 §7；补充 Cloudflare 控制台式壳层/导航/减负与内存对比，见 §8；补充 v3.1 用户反馈修复与代理页重构，见 §8.6；§1–§4 取证内容未改）。

## 1. 方法适配

| 复刻 skill 步骤 | 本项目做法 |
|---|---|
| 只读镜像取证 | 下载 npm 包到 `/tmp/kumo-pkg`，只读分析；不镜像文档站 |
| 源码为唯一裁决 | 以 `theme-kumo.css` 与实际 chunk 类名为准，不凭记忆/截图猜 |
| 不发明 | 只用 Kumo 有的 token/层级/组件配方；缺的用既有模式补齐 |
| 有意差异登记 | 见 §4（品牌色、无 Tailwind、图标自研等） |
| 验收 | `npm run build` + `make web-check` 预算 + chromium 截图人工核对 |
| 代码文档同提交 | 本文件与 token/组件改动同一提交 |

## 2. Token 规格（提取值）

Kumo 用 `light-dark()` 自动切换，表面分 5 层（canvas → base → elevated / recessed / tint）：

| token | light | dark |
|---|---|---|
| canvas | neutral-25 (oklch 98.75%) ≈ `#fbfbfb` | neutral-1000 (10%) ≈ `#191919` |
| base（卡片） | white `#fff` | neutral-925 (17%) ≈ `#2b2b2b` |
| elevated | neutral-75 (98%) ≈ `#fafafa` | neutral-975 (12%) ≈ `#1f1f1f` |
| recessed | neutral-125 (96%) ≈ `#f4f4f4` | neutral-950 (15%) ≈ `#262626` |
| tint | neutral-100 (97%) ≈ `#f5f5f5` | neutral-800 (26.9%) ≈ `#3d3d3d` |
| overlay | neutral-50 (97.5%) | neutral-800 |
| control | white | neutral-900 (21%) ≈ `#333` |
| interact | neutral-300 (87%) | neutral-700 (37.1%) |
| fill / fill-hover | neutral-200 / neutral-125 | neutral-800 / neutral-800 37.1% |
| line | `oklch(14.5% 0 0 / .1)` | neutral-750 (32%) ≈ `#525252` |
| hairline | neutral-150 (93.5%) ≈ `#efefef` | neutral-800 ≈ `#3d3d3d` |
| focus | neutral-950 (15%) ≈ `#262626` | neutral-150 ≈ `#efefef` |
| shadow-edge / shadow-drop | `rgba(0,0,0,.12)` / `rgba(0,0,0,.08)` | `rgba(255,255,255,.1)` / `rgba(0,0,0,.3)` |
| brand | `oklch(.5772 .2324 260)`（蓝） | 同色 mix 黑 10% |

圆角：`rounded-sm 4px / md 6px / lg 8px / xl 12px / full 999px`；控件高度：xs 20px、sm 26px、base 36px、lg 40px；字号：xs 12px、sm 13px、base 14px/20px。

## 3. 组件配方（提取）

- **Button**：`font-medium rounded-lg` + `focus-visible:ring-2 ring-kumo-brand`。secondary（默认）= `bg-kumo-base text-default ring-1 ring-kumo-line hover:bg-kumo-tint`；primary/destructive 用强调底色 + `emphasis-ring` + 顶部高光渐变（`gradient-start/end`）；ghost 无边框 hover 底色；outline 仅描边。尺寸见 §2。
- **Badge**：`rounded-full px-2 py-0.5 text-xs font-medium gap-1 whitespace-nowrap`，状态点为 `size-1.75 rounded-full`（≈7px）。
- **Input**：`border border-kumo-line rounded-lg`，focus `ring-[1.5px] ring-kumo-focus/50`，invalid `ring-kumo-danger`；placeholder 用 `text-subtle`。
- **Table**：隔行 `even:bg-kumo-elevated`（行底色走 `--kumo-table-row-bg`），无竖线、表头 sticky、横向滚动左右渐隐提示。
- **Tabs（segmented）**：容器 `rounded-lg bg-kumo-recessed p-0.5`；项 `h-6.5 rounded-md text-subtle aria-selected:text-default`；选中 pill `bg-kumo-base ring-1 ring-kumo-hairline/70 shadow-xs`。
- **Dialog**：遮罩 `bg-kumo-recessed opacity-80`，面板圆角+阴影，进出 150ms；Esc/遮罩关闭。
- **Switch**：轨道 `rounded-[5px]`（支持 squircle 时 10px），focus-visible ring-2 brand。
- **Empty / Banner / Toast**：tone 变体（info/success/warning/danger），图标+标题+描述+动作的固定排布。

## 4. 已登记的有意差异

| 项 | Kumo | Mirage | 原因 |
|---|---|---|---|
| 品牌色 | 蓝色 `oklch(.5772 .2324 260)` | 橙色 `#f6821f`（品牌）/ 蓝色作 `--info`/链接色 | 沿用面板既有识别色；语义 token 结构保持一致 |
| 样式技术 | Tailwind v4 + React | 纯 CSS 变量 + SolidJS | 前端为 Solid、禁新增运行时依赖；token 值等价映射 |
| 图标 | `@phosphor-icons/react` | 内联 SVG（35+ 图标） | 避免新增依赖与体积 |
| 组件 | 完整 React 组件库 | 仅移植用到的模式（按钮/输入/徽章/表格/tabs/dialog/tooltip/toast/empty） | 面板范围有限，按 P8.5 清单推进 |
| 主题 | `light-dark()` 自动 | `data-theme` 切换（auto/light/dark）+ 4 强调色（O2：橙/蓝/绿/紫，`data-accent`） | 支持手动覆盖与既有偏好存储；强调色仅覆盖 `--brand*` 语义变量，不改图表状态色 |

## 5. 验收

- 当前（2026-12-15，图表与布局重做后）：`make web-check` JS gzip **80.3KB**（≤120KB）、CSS gzip **13.9KB**（≤15KB）；vitest **7 文件 33 用例**通过；`make check` 全绿（Go 侧未因本轮改动而变更）。
- 验收截图：2026-12-15 重拍 19 张当前 UI（9 个 tab 的浅色中文 + 深色/移动端/英文组合），见 [screenshots/README.md](screenshots/README.md)。其中 2026-12-15 下午的截图集为 Kumo 风格图表 + 对齐重做后的版本；总览 1440×1420、其余桌面 1440×1100、登录 1440×1000、移动端 390×844。
- 浏览器交互与堆验证（2026-12-15）：Chromium CDP 实测图表 hover 十字线/tooltip、图例 hover 高亮与点击隐藏/恢复、环形图 hover 联动中心值、指针离开隐藏 tooltip；24 连接演示数据 JS 堆 3.4–4.4 MiB；`--mock-connections 500` 下总览 4800 KiB / 连接页 4453 KiB（虚拟列表仅渲染 19 行），低于 25MB 预算（5000 连接仍待目标机复测）。
- P8.5 初次验收的 7 页亮/暗分阶段截图已随往期截图清理，历史结论保留在 [plan.md](plan.md) 与各版本发布说明中。
- 相关页面与 token 的实现在 `web/src/styles/{tokens,ui}.css`、`web/src/components/ui/`、[panel-ui.md](panel-ui.md)；Kumo 参考的最终验收以 [design.md](design.md) §16 与 [panel-ui.md](panel-ui.md) 为准。

## 6. 归属

Kumo 为 Cloudflare 的 MIT 开源项目；本仓库不包含其代码或资源，仅参考其公开的设计 token 与组件视觉规范，遵从其许可证。方法论文档为 MIT 的 website-rebuild-skill。

---

## 7. Kumo Charts 参考与落地（2026-12-15 新增）

> 取证对象：[Kumo Charts](https://kumo-ui.com/charts/)、[Timeseries Chart](https://kumo-ui.com/charts/timeseries)、[Chart Colors](https://kumo-ui.com/charts/colors)（2026-12-15 抓取 HTML/截图至 `/tmp/subtest/kumo-*`，**不入库**；只读取公开文档中的 token/配方，不复制代码）。
> 目标：解决「图表太丑」——在不引入 ECharts/新依赖/CDN 的前提下，用既有 uPlot + SVG 实现 Kumo 的视觉与交互语言；同时统一 9 页 + 登录 + 顶栏的对齐与间距。

### 7.1 取证要点

| 主题 | Kumo 规格（公开文档） | 说明 |
|---|---|---|
| 色彩系统 | 三类：semantic（有极性数据）、categorical（无极性分类）、sequential（密度） | 本项目仅使用前两类；sequential 未用 |
| Semantic tokens | Attention `#FC574A`、Warning `#F8A054`、Success `#00A63E`、Neutral `#B9D6FF`、Disabled `#CBCBCB`、Skeleton `#DDDDDD` | 图表语义色比 badge 色更克制，避免视觉疲劳与“假紧急” |
| Categorical palette | `#4290F0`、`#F5B647`、`#E8649D`、`#8D58EE`、`#50C3B6`、`#D37536`（文档正文写 5 色但示例给出 6 个 hex） | 按最大感知距离排序、CVD 友好；超过 5 个系列按模循环 |
| 折线/面积 | 平滑曲线；`gradient` 开启后自系列色向下渐隐至透明 | 不牺牲线条清晰度的面积图 |
| 网格/坐标轴 | 极淡水平网格、muted 轴标签、无重边框轴线 | — |
| 阈值/参考线 | `thresholds`：水平参考线（value + color + 可选 label），示例为内存上限 | 对应本项目内存上限 |
| Tooltip | 十字线跟随（默认横向轴锁定）、时间戳 + 系列值；支持自定义 footer/HTML | 本项目实现为轴锁定垂直十字线 + 跟随 HTML tooltip |
| 图例 | 颜色点 + 名称 + 当前值；hover 高亮对应系列并淡化其他；click 隔离系列（再点恢复） | 本项目：hover 高亮 + click 隐藏/显示（点击最后一个可见系列时恢复全部） |
| Bar | `type="bar"` 柱状时序，轴/tooltip/颜色同折线 | 用于连接数趋势 |
| Loading | 与图表类型匹配的“安静”面积/柱形 skeleton | 数据不足 2 点时展示骨架 |
| 自定义图表 | Pie/Donut 等用 ECharts custom；本项目用 SVG 手绘 | 环形图留缝 + 圆角端帽 + 中心值 + 图例 |

### 7.2 本项目落地映射

| Kumo 模式 | 本项目实现 | 位置 |
|---|---|---|
| Semantic Attention / Warning / Success / Neutral / Disabled | `--chart-attention` / `--chart-warning` / `--chart-success` / `--chart-neutral` / `--chart-disabled`（暗色适配） | `web/src/styles/tokens.css` |
| Categorical 6 色 | `--chart-cat-1..6`（浅色取 Kumo 原值，暗色提亮；分类用于网络类型 TCP/UDP/其他等） | tokens.css；Overview 的 Donut 用 cat-1/cat-5/disabled |
| 上传/下载/内存/连接数 | `--chart-up`（=--up 绿）、`--chart-down`（=--down 蓝）、`--chart-memory`（紫）、`--chart-conn`（=--brand，随 4 强调色联动） | tokens.css；图表 redraw 时读取当前 token |
| 平滑折线 + 渐变面积 | uPlot `paths.spline()`（单调三次插值，不过冲）+ 每次绘制时按系列色生成 `CanvasGradient`（0.24 → 0.08 → 0） | `charts.tsx` → `areaFill`、`TimeChart` |
| 极淡水平网格/无轴线 | y 轴 `grid: {dash:[3,4]}` 使用 `--chart-grid`；x 轴无网格；轴 `ticks/border: {show:false}`；轴标签 `--chart-axis` 11px | `charts.tsx` → `AXIS_BASE`/`GRID` |
| 阈值/参考线 | 内存图在 `hooks.draw` 画虚线 + 右侧「上限 128 MB」标签（贴顶时自动下移）；图例附虚线色标项；y 轴范围预留 20% 余量 | `charts.tsx` → `drawThreshold`、`MemoryChart` |
| 十字线 + 跟随 tooltip | uPlot 垂直十字线（CSS 改用 `--chart-crosshair` 虚线）+ 光标点；HTML tooltip 显示本地时间 + 各可见系列色点/名称/值；贴右边自动翻转，指针离开/滚出图表即隐藏 | `charts.tsx` → `updateTip`、`.chart-tip`、`polish.css` |
| 可交互图例 | 颜色点 + 名称 + 当前/悬停值（tabular-nums）；hover/focus 高亮对应系列、其余淡化；click 隐藏/显示（`aria-pressed`，至少保留一个系列，最后可见项点击恢复全部）；隐藏系列不计入 y 范围 | `charts.tsx` → `chart-legend`、`applyHover`、`toggleSeries` |
| Bar 时序 | 连接数趋势：uPlot `paths.bars({size:[0.62,14,2], radius:[0.32,0], gap:1})`，品牌色纵向渐变、整数 y 轴、最近 40 个采样 | `charts.tsx` → `ConnectionsChart` |
| Donut | 纯 SVG 弧线：分段留 3.2° 缝隙 + 圆角端帽（小分段自动退化为 butt）、单段 100% 画整圆；中心值/标签；hover/focus/click 图例或弧段高亮并联动中心值（显示分段值 + 占比）；图例含色点/名称/值/占比 | `web/src/components/Donut.tsx`、`polish.css` |
| Sparkline | SVG 单调平滑线 + 渐变面积 + 末点圆点；置于指标卡数值右侧（避免英文长标签被截断），移动端隐藏 | `web/src/components/ui/index.tsx` → `Sparkline`/`StatCard` |
| Loading / 空态 | 数据 <2 点时显示面积/柱形 skeleton（带 36px 图例占位，加载前后不跳动）；空列表沿用既有 EmptyState | `charts.tsx` → `ChartSkeleton` |
| 暗色/浅色/4 强调色 | 所有图表颜色为 CSS token 函数，切主题/强调色后 MutationObserver 触发 `chart.redraw()`；环形图/图例/迷你趋势用 `var(--…)` 自动跟随；实测蓝/绿/紫强调色下连接数柱、按钮、图标同步换色，语义色不变 | `charts.tsx`、`tokens.css`、`polish.css` |

### 7.3 未采用项（有意差异）

| 项 | Kumo 做法 | 本项目 | 原因 |
|---|---|---|---|
| 图表库 | ECharts（`echarts/core` + 按需注册） | 既有 uPlot 1.6.32 + SVG | 禁止新依赖/体积门禁（JS ≤120KB）；uPlot 已满足时序/柱/交互需求，gzip 后 JS 80.3KB |
| React / Tailwind | React + Tailwind 组件 | SolidJS + 纯 CSS 变量 | 既有技术栈；不新增运行时 |
| Categorical 调色板循环 | 超过 5 个系列按模循环 | 当前图表最多 3 个分类（TCP/UDP/其他），已预留 6 色 | 需求未涉及更多分类 |
| Sequential scale / heatmap | 5 步单色阶 | 未实现 | 面板无密度/热力图场景 |
| Reference marker 区间 / Time range selection | 支持区间标记与缩放选择 | 未实现 | 实时 120s/300s 固定窗口；避免与 SSE 数据窗口冲突 |
| Tooltip footer / 自定义 HTML | ECharts formatter 返回 HTML | 固定时间 + 系列值结构 | 面板 tooltip 内容简单，保持可读与体积 |
| 轴标题（xAxisName/yAxisName） | 图表内显示轴名 | 用卡片头 hint（如“上传 / 下载（B/s）”“最近 120 秒”“上限 128 MB”） | 减少坐标轴占位，与卡片头对齐 |
| 环形图 | ECharts pie/custom | 纯 SVG 手绘 | 无新依赖、可精确控制缝隙/圆角/hover |
| 图例点击语义 | click 隔离单系列；再点恢复 | click 隐藏/显示；点击最后可见项恢复全部 | 同时满足“隐藏/显示系列”与至少保留一个系列；hover 高亮语义与 Kumo 一致 |

### 7.4 对齐与间距（同轮落地）

- 内容栅格：顶栏 / 主区 / 页脚共用 1240px 内容宽度（header 用 `padding-inline: max(20px, calc((100% - 1240px)/2))`，main/footer max-width 1288 含 24 padding）；标题、卡片、表格首列与顶栏品牌左对齐。
- 间距节奏 4/8/12/16/24：页头 → 状态条 → 指标卡 → 卡片统一 14px 纵向节奏；卡片头 12/14、卡片体 10/14；表格单元格 8–9/16。
- 组件对齐：按钮/徽标/输入/下拉统一 28px 工具条高度；图标与文字 `inline-flex/align-items:center`；指标卡等高、数值/单位/副标题/迷你趋势位置统一；连接表表头随虚拟滚动容器固定，列宽与数据行完全一致；代理/规则 Provider 表固定列宽 + 数字列右对齐；规则行开关与徽标居中；订阅卡片操作行贴底；配置运行时表单控件铺满列宽；设置页主题/语言/强调色分两行铺满；登录页品牌 + 标题 + 字段 + 主按钮（`btn-brand`）对齐。
- 移动端：同步器卡头 hint 独占第二行、标题不换行；状态条隐藏分隔线；连接表保留时间/主机/流量/操作四列；DNS 输入框独占一行；页头刷新按钮留在标题右侧，订阅工具条整行换行。
- CSS 收敛：重写 `web/src/style.css`（15.4KB → 3.0KB，仅保留重置与规则/日志/连接表基础栅格），删除与 Kumo 覆盖层冲突的旧配色/旧壳层规则；新增 `web/src/styles/polish.css` 作为最后加载的对齐与图表层（加载顺序 `style.css → tokens.css → ui.css → polish.css`）。CSS gzip 13.9KB（≤15KB）。

---

## 8. Cloudflare 控制台式壳层与内存减负（UI v3，2026-12-15 第二轮 UI 迭代）

> 参考对象：Cloudflare Dashboard 控制台（左侧分组导航 + 顶部工具条、面包屑、全局搜索、细边框卡片、低对比分区、移动端抽屉）。本轮目标：继续美化并降低浏览器内存占用；不引入新依赖，仍用 SolidJS + 纯 CSS + uPlot/SVG。

### 8.1 取证要点（Cloudflare 控制台模式）

| 模式 | 做法 | 本项目落地 |
|---|---|---|
| 导航 | 左侧固定分组侧栏，组标题小号大写；当前项浅底 + 品牌色标记 | `.sidebar` + `.nav-group/.nav-item/.nav-active-mark`；按「概览 / 网络 / 策略与系统」分组 9 个 tab |
| 顶栏 | 面包屑（产品 / 分组 / 页面）、全局搜索、账号/状态/主题入口 | `.topbar`：Mirage / 分组 / 页面 + `⌘K` 命令面板 + 内核状态 chip + 主题/语言/用户 |
| 搜索 | 全局搜索可跳转页面与命令 | 命令面板：输入过滤、↑↓ 选择、Enter 打开；同时支持主题/语言命令；Esc/遮罩关闭 |
| 表面 | 页底浅灰、卡片白底、1px 细边框、弱阴影；分区之间留白而非重边框 | 沿用 tokens.css 表面层级；`.sidebar/.topbar/.panel/.widget/.stat-card` 均 1px hairline + 极弱阴影 |
| 密度 | 小字号、紧凑行高、表格数字右对齐 | 12.5px 正文/11.5px 元信息；工具条控件统一 28px 高；表格数字 `tabular-nums` 右对齐 |
| 移动端 | 侧栏收起为抽屉，顶栏保留菜单与关键动作 | `@media(max-width:1080px)` 侧栏 `translateX(-100%)` + scrim；菜单按钮/抽屉关闭/导航后自动收起；390×844 截图覆盖 |
| 图标/文案 | 图标与文字垂直居中，统一 16px 线性图标 | `Icon` 工厂 + `inline-flex/align-items:center`；按钮/徽标/输入/表格行统一对齐 |

### 8.2 功能丰富（代理/订阅/规则）

- **代理**：KPI（分组/节点/可用/中位延迟）；分组卡（当前出口、select 切换、分组测速）；虚拟化节点表（搜索/类型/收藏/排序/多选/批量测速：并发 4 + 进度/toast/详情）；Provider 表与详情（更新/健康检查）。
- **订阅**：KPI（档案/节点/平均用量/临近到期）；类型筛选/排序；批量刷新远程（顺序 + 完成提示）；档案卡显示用量/到期/节点类型分布；节点管理改为虚拟化列表（搜索/类型/全选/批量删除）；保留导入导出/复制订阅链接/新建/编辑/删除。
- **规则**：KPI（总数/启用/禁用/累计命中）；搜索/状态/类型筛选/排序；虚拟化规则表（复选框 + 开关 + 命中条形图 + 详情/复制 payload）；批量启停（`PATCH /api/v1/rules/disable` map）；Provider 更新。

### 8.3 内存减负

| 项 | v2（HEAD `9ad2b0c`） | v3 | 说明 |
|---|---:|---:|---|
| 5000 连接 · 总览 | 4137 KiB | 2154 KiB | Overview 只消费聚合摘要（协议计数 + Top N 代理），不再持有 5000 个 Connection 对象 |
| 5000 连接 · 代理/订阅/规则/日志/流量 | 4084–4251 KiB | 2199–2384 KiB | 完整连接数组只在 Connections tab 活跃时保留，离开即清空；Logs 只在 Logs tab 活跃时拉取/保留；Proxies/Rules/Subscriptions 长列表虚拟化 |
| 5000 连接 · 离开连接页回总览 | 4507 KiB | 2674 KiB | 连接列表释放后堆回落 |
| 5000 连接 · 连接页 | 4208 KiB | 4148 KiB | 该页仍需要完整列表（这是功能需求），DOM 仅渲染 19 行 |
| 500 连接全页面 | 2331–2752 KiB | 2153–3162 KiB | 同上 |

测量：Chromium 156 headless、1440×1100；CDP `HeapProfiler.collectGarbage` 后 `Runtime.getHeapUsage`；页面遍历 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview；基线由 git worktree 从 HEAD 重建同一脚本测量。未引入新运行时依赖；长列表统一使用 `virtualRange` 固定行高虚拟化；每 tick 只做计数聚合，不再复制连接数组。

**v3.1 复测（2026-12-15 15:50，后端 `e5f1ca5` + 当前工作树，同脚本）：** 5000 连接总览 **2126**、连接 **4108**、代理 **2200**、订阅 **2218**、规则 **2281**、日志 **2263**、流量 **2349**、离开连接页回总览 **2613** KiB；500 连接 2092–2610 KiB；DOM 213–469。与 v3 基本持平（代理页节点仍只渲染 2 个真实节点，长列表虚拟化沿用）。

### 8.4 未采用项/取舍

| 项 | Cloudflare 控制台 | 本项目 | 原因 |
|---|---|---|---|
| 组件框架 | 内部 React 组件库/Tailwind | SolidJS + CSS token/原生 class | 既有技术栈；不新增依赖 |
| 全局搜索后端 | 跨资源搜索 API | 客户端命令面板（页面/主题/语言） | 面板无跨资源搜索 API，不扩 Go 契约；命令面板满足键盘导航与页面跳转 |
| 图表 | 自研/内部图表 | 维持 uPlot+SVG（见 §7） | 不引入 ECharts；体积/内存预算 |
| 主题 | 跟随系统 + 账号设置 | 既有 auto/light/dark + 4 强调色 | 保留既有偏好与 data-theme/data-accent |
| 侧栏折叠 | 可折叠为图标栏 | 桌面固定 236px；移动端抽屉 | 9 个 tab 数量有限，固定侧栏更易读；后续可扩展折叠 |

### 8.5 验收（2026-12-15 v3）

- `cd web && npm test`：**8 文件 37 passed**（新增 `summary.test.ts` 4 例：连接聚合/出口摘要/Top N 规则）。
- `make web-check`：**JS gzip 89.4KB**（≤120KB）、**CSS gzip 14.3KB**（≤15KB）。
- 截图：19 张全部重拍（浅色中文 10 / 深色 4 / 移动 3 / 英文 2），桌面 1440×1100（总览 1440×1450）、登录 1440×1000、移动 390×844；`SHOT_STRICT=1` 下 console 错误/警告 0、横向溢出 0。
- 交互抽样：命令面板 `Ctrl/Cmd+K` 打开、输入筛选、↑↓ 选择、Enter 跳转；移动端菜单打开抽屉、导航后自动关闭、Esc/遮罩关闭；图表 hover/tooltip/图例隐藏恢复沿用 §7 验收。

---

## 8.6 v3.1 用户反馈修复与代理页重构（2026-12-15 第四轮 UI 迭代）

> 背景：用户反馈 3 个 UI 问题 + 1 个文案误解。本轮不改 Go/路由/契约（后端 `Proxy.all` 由 `e5f1ca5` 提供），只改 `web/**`、`scripts/ui-shots.mjs`（未改）、`docs/screenshots/**`、`docs/kumo-reference.md`。

### 8.6.1 新建订阅表单输入一个字母就失焦（根因与修复）

- **根因**：`Subscriptions.tsx` 用 `open={form() !== null}` 传给 `Dialog`；`form` 是信号，输入时 `setForm({...state(), name: value})` 生成新对象 → `form()` 变化 → `Dialog` 内读取 `props.open` 的 `createEffect` 重跑 → `queueMicrotask(() => panelRef.focus())` 把焦点从输入框抢回对话框面板，于是每输入一个字符就失焦。
- **修复**（`web/src/components/ui/index.tsx`）：`const open = createMemo(() => !!props.open)`，Solid memo 以 `===` 比较布尔值，输入导致 `form` 换对象但 `open` 仍为 `true` 时不通知 effect；effect 仅在 open 真正翻转时聚焦/恢复。微任务内再检查 `open()` 与 `panelRef.contains(document.activeElement)`，不抢回已在面板内的焦点；关闭时仅在 `previousFocus.isConnected` 时恢复。保留原有 Esc、Tab 焦点圈定、遮罩点击关闭、`aria-modal` 语义。
- **CDP 实测**（`Input.insertText` 逐字符，检查每字符后 `document.activeElement`）：名称 10 字符 / 间隔 2 字符 / URL 34 字符 / 配置内容 71 字符 → 失焦均为 **0**；节点管理搜索 4 字符、代理页搜索 4 字符 → 0；关闭后焦点恢复到触发按钮「新建订阅」。
- **取舍**：不改成受控焦点管理库/不移除队列聚焦（首次打开仍聚焦面板，避免键盘焦点留在背景）；仅消除“布尔未变却重跑”的边沿误触发。

### 8.6.2 单节点添加（来源类型 + 自动判定 + 导入节点入口）

- **纯函数** `web/src/profile-utils.ts`：`NODE_URI_SCHEMES`（ss/vless/vmess/trojan/hysteria2/hy2/tuic/socks5/socks，对齐 `internal/subconv`）、`isNodeUri()`、`resolveProfileSubmission()`：
  - URL 是节点 URI（如用户把 `vless://…` 贴进 URL）→ 按 `manual` 提交，`content = content || url`；
  - 来源选「手动导入」→ 必须提供内容，否则返回 `profiles.errContent`；
  - URL 为空且内容非空（误选远程）→ 自动按 `manual`；
  - 否则 `remote`，仅接受 `http(s)://`（否则 `profiles.errRemoteUrl`）；
  - 编辑模式只更新元数据，不提交 content。
- **表单**：新建增加来源类型（远程订阅 / 手动导入 · 节点 URI，`option-card` 分段）；手动时隐藏 URL、显示内容 textarea 与 URI 提示；远程时显示 URL 与自动识别提示；URL 输入节点 URI 时实时提示「检测到节点 URI…」；来源说明、空 URL/空内容/非 http(s) 错误中英文齐备。
- **入口**：工具栏新增「导入节点」（直接打开手动模式，位于「新建订阅」前）；节点管理导入框说明与 placeholder 更新为单条 URI 示例（全零 UUID + `node.example.com`），支持单条/多条 URI、YAML/JSON 节点数组、含 proxies 片段；「覆盖同名节点」语义未变。
- **CDP 实测**（临时 mock panel，`profiles.dir=/tmp/t16-data/profiles`）：URL 填 `vless://…` 自动建 manual → 节点数 **1**（`vless-demo`）；「导入节点」+ `ss://…` → 节点数 **1**（`ss-demo`）；空 URL/空内容错误文案正确；节点管理粘贴单条 `vless://…` → 「已导入：新增 1，覆盖 0」，节点 3→4（200）。未触碰生产配置。

### 8.6.3 代理页重构（过滤内置项、分组 all、当前分组与节点切换）

- **问题**：真实 mihomo 有 GLOBAL + COMPATIBLE/DIRECT/PASS/PASS-RULE/REJECT/REJECT-DROP 等内置策略/伪节点；旧页把它们当真实节点（显示 12 节点）且所有下拉列出全部选项、自动组也能手选。
- **纯函数** `web/src/proxy-utils.ts`（+ `proxy-utils.test.ts` 6 例）：
  - `isBuiltinProxy` / `realNodes`：按 type（direct/reject/rejectdrop/pass/passrule/compatible/dns/block）+ 名称兜底过滤；分组不算内置节点；KPI/节点表/测速/多选只用真实节点。
  - `visibleGroups`：隐藏 GLOBAL；若只剩 GLOBAL（或过滤后为空）回退显示，避免空界面；`selectorGroups` / `canSwitchGroup`：仅 `select` 可手切（url-test/fallback/load-balance 交给内核）。
  - `groupMembers` / `describeMembers`：成员只取内核 `all`（缺失回退 now），保留顺序并分类 group/builtin/node；PROXY → `自动, DIRECT, node-a, node-b`。
  - `resolveFinalNode` / `groupEgress`：沿 `now` 链路解析最终出口（PROXY→自动→node-a；自动→node-a），带环路保护；`canSwitchTo` 校验成员与 selector。
  - `defaultCurrentGroup`：默认首个 selector（PROXY）。
- **页面**（`web/src/pages/Proxies.tsx`）：
  - 分组卡紧凑：点击卡片设为当前分组（`aria-current` + 品牌边框/浅底 + 「当前」pill）；PROXY 下拉仅列 `all`（值保留当前）；自动组只读显示「自动解析 自动 → node-a」+「由内核自动选择，不可手动切换」，无下拉；每卡仍有「测速全组」。
  - 节点区标题「节点 · 当前分组：PROXY」，副标题显示节点统计、当前出口（解析后）与自动组不可切换提示；新增「测速全部」与「测速选中」，并发 4、进度、逐批写回延迟、toast；仍保留收藏/搜索/类型/排序/多选/节点详情/Provider 详情/更新/健康检查/虚拟化。
  - 节点行：属于当前分组才显示切换操作；effective（解析后出口）高亮 + 名称旁圆点；当前精确项按钮禁用显示「当前」；其他项「使用」切当前 selector 并 toast「已将 PROXY 切换到 node-b」后刷新；自动组下按钮禁用「自动组不可切换」并带 tooltip；不在当前分组的节点显示「不在当前分组」。
  - **取舍**：当 PROXY→自动→node-a 时，node-a 行按 effective 高亮（显示真实出口），按钮仍为「使用」——点击会把 PROXY 从「自动」固定到 node-a；自动组本身可点选作为“当前分组”查看解析与延迟，但不可切换、行操作禁用。保留 GLOBAL 仅当它是唯一分组时显示（与真实极端配置兼容）。
- **CDP 实测**（mock `e5f1ca5`）：页面无 GLOBAL/COMPATIBLE/REJECT-DROP 等内置项；分组 2（PROXY/自动）、真实节点 2、KPI 2/2/2/180ms；PROXY 下拉选项恰为 `自动/DIRECT/node-a/node-b`；默认当前 PROXY、出口 `自动 → node-a`；点自动卡后当前分组=自动、两行禁用「自动组不可切换」；切回 PROXY 点 node-b「使用」→ API PROXY.now=node-b、行高亮/「当前」/toast 正常；下拉切回自动 → API PROXY.now=自动；「测速全部」→ 两行延迟更新（84ms/84ms）+「已完成 2 个节点测速」；console 错误 0、无横向溢出。

### 8.6.4 总览「内核内存」文案（消除面板占用误解）

- 背景：总览的 `memory_inuse` 来自 mihomo controller，生产约 62–70MB；面板进程仅约 15–20MB，旧文案「内存占用 / 内存趋势」易被误解为面板占用。
- 修改（不改布局）：KPI 标签 → **内核内存**；副标题 → **内核进程，不含面板；面板进程约 15–20MB**（`title` 补充上限）；图表标题 → **内核内存趋势**，hint → **mihomo 内核 · 上限 128.00 MB**；图例与内核信息卡 → **内核内存**；中英文同步。
- CDP 校验：页面存在上述新文案与 `title`，无旧「内存占用」；英文界面为 `Kernel memory` / `Kernel memory trend`。生产真实 RSS 仍以面板/内核分列（面板 ~17.8MB，mihomo ~62–70MB 属内核进程）。
- 顺带修复出口语义：`summarizeEgress()` 改为沿 `PROXY → 自动 → node-a` 解析最终节点与延迟（复用 `resolveFinalNode` + 新 vitest），总览状态条「当前出口」与延迟卡在 PROXY 选中自动组时也显示 `node-a` / `120 ms`，与代理页“自动解析 → node-a”一致。

### 8.6.5 验收（2026-12-15 v3.1）

- `cd web && npm test`：**10 文件 49 passed**（新增 `profile-utils.test.ts` 5 例、`proxy-utils.test.ts` 6 例、`summary.test.ts` 补 1 例自动组出口解析；原 8 文件 37 例）。
- `make web-check`：**JS gzip 93.0KB**（≤120KB）、**CSS gzip 14.5KB**（≤15KB，余量约 0.5KB）；`tsc --noEmit` / Vite 构建通过；构建无 CSS 语法告警（顺手清理了 `ui.css` 中旧壳层残留导致的 2 处 media 块语法错误与死规则）。
- 19 张截图全部重拍（浅色中文 10 / 深色 4 / 移动 3 / 英文 2；桌面 1440×1100、总览 1440×1470、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` 下 console 错误/警告 0、横向溢出 0；24 连接演示 JS 堆 3.7–4.8 MiB。
- 截图数据：mock 新数据下代理页仅 2 个真实节点；订阅页 4 档案（示例订阅远程 + Demo/备用/单节点演示手动）展示新增「导入节点」与手动单节点形态；同步状态 `proxy_count=8` 与档案节点总数一致（合成 state）。
- 内存 @5000 复测见 §8.3 末段；仍保持“连接完整列表仅 Connections tab 持有、Logs 仅活跃持有、Overview 仅聚合”策略。
- 未执行/限制：生产二进制未重部署（本轮仅 mock 验证；生产 UI 更新待 lead 构建/部署）；Logs 长列表仍为 100 条上限未虚拟化（其余长列表已虚拟化）；`make check`（Go）未改 Go 代码，由 lead 复核阶段执行。

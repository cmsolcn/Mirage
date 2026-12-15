# Kumo UI 参考记录（面板视觉与交互）

> 用途：以 [Cloudflare Kumo](https://kumo-ui.com/) 为视觉与交互参考，完善 `mirage serve` 自研面板。
> 方法：按 [website-rebuild-skill](https://github.com/boyang-hu/website-rebuild-skill) 的"取证 → 规格 → 移植 → 登记差异"纪律执行；**不克隆站点**，而是把 Kumo 的开源包当作规格书。
> 取证对象：`@cloudflare/kumo@2.20.0`（MIT，npm tarball `https://registry.npmmirror.com/@cloudflare/kumo/-/kumo-2.20.0.tgz`，1,660,264 B，解包 8.9 MB）。取证文件：`dist/styles/theme-kumo.css`（token）、`dist/styles/kumo.css`（基础样式）、`dist/chunks/*.js`（组件 Tailwind 类配方）。本站不提交该包内容，只记录结论。
> 状态：**调研/参考记录（已采纳并实现）**。P8.5 起按本文落地，P10（页面统一整改）与 O2（4 强调色）继续沿用；当前实现与验收以 [design.md](design.md) §16、[panel-ui.md](panel-ui.md) 为准，本文保留 2026-12-14 的取证与差异登记，**不再作为当前实现依据**。
> 最后更新：2026-12-15（仅补充状态与当前验收口径；§1–§4 取证内容未改）。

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

- 当前（2026-12-15）：`make web-check` JS gzip **75.0KB**（≤120KB）、CSS gzip **12.6KB**（≤15KB）；vitest **7 文件 33 用例**通过；`make check` 全绿。
- 验收截图：2026-12-15 重拍 19 张当前 UI（9 个 tab 的浅色中文 + 深色/移动端/英文组合），见 [screenshots/README.md](screenshots/README.md)。P8.5 初次验收的 7 页亮/暗分阶段截图已随往期截图清理，历史结论保留在 [plan.md](plan.md) 与各版本发布说明中。
- 相关页面与 token 的实现在 `web/src/styles/{tokens,ui}.css`、`web/src/components/ui/`、[panel-ui.md](panel-ui.md)；Kumo 参考的最终验收以 [design.md](design.md) §16 与 [panel-ui.md](panel-ui.md) 为准。

## 6. 归属

Kumo 为 Cloudflare 的 MIT 开源项目；本仓库不包含其代码或资源，仅参考其公开的设计 token 与组件视觉规范，遵从其许可证。方法论文档为 MIT 的 website-rebuild-skill。

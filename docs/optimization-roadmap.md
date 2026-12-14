# Mirage 全项目优化排期（UI / 交互 / 功能 / 实用性）

> 状态：**O1–O5 已完成**（O5 的 tag `v0.3.0` 待用户确认）· 最后更新：2026-12-14
> 依据：[panel-parity.md](panel-parity.md) 保持现状（仅增补）；[design.md](design.md) 为事实来源，冲突时先改 design；预算红线（JS gzip ≤120KB、CSS ≤15KB、浏览堆 ≤25MB@500、RSS ≤80MB@5k）不回退。
> 背景：v0.2.2 之后又完成了 P8.6–P14（运行时设置、详情弹窗、Xray 配置下发、订阅/节点管理、UI 统一、用量、备份恢复、设置页、DNS 查询），但发布物、文档与「面板↔同步器」联动尚未收口。本排期按 **实用性 → UI → 交互 → 功能 → 发布** 推进。

## 1. 审阅范围与证据

- 代码：`web/src`（9 页 + 组件/样式，约 5.4k 行 TS/TSX + 2.7k 行 CSS）、`internal/panel/**`（server/configstore/profiles/auth/xray/mock）、`internal/cli`、`scripts/`、`deploy/`、`Makefile`、CI。
- 文档：README、CHANGELOG、design/plan、panel-ui、panel-parity、perf-report、runtime-architecture、security-totp、发布清单 v0.1–v0.2.2。
- 生产：`/home/Mirage`（面板 0.2.13-dev、mirage-kernel/panel/sync.timer、nginx 8443、state 目录 `/home/Mirage/state`）。
- 方法：静态审阅 + 针对性 grep（硬编码中文/TODO/未用组件/路由对照）+ 与 MetaCubeXD 对照账本核对 + 生产运行态检查。

## 2. 发现清单（按维度）

### UI

| 编号 | 发现 | 影响 | 处理 | 优先级 |
|---|---|---|---|---|
| U1 | `charts.tsx` 图例「上传/下载/内存」、`Donut.tsx` aria-label「占比」、`Dialog` 默认「取消/确定/关闭」硬编码中文 | 英文界面出现中文残留 | 走 i18n；图表图例用 props/词典 | P0 |
| U2 | `components/Card.tsx`、`components/UPlotChart.tsx` 已无引用（死代码） | 维护噪音、体积误判 | 删除并核对引用 | P1 |
| U3 | 主题仅 3 模式；无强调色选项 | 与 MetaCubeXD「32 套主题」差距可感知 | 增加 4 套强调色（橙/蓝/绿/紫）× 3 模式，`data-accent` + localStorage；遵循 Kumo token | P1 |
| U4 | 首屏无加载骨架（卡片直接显示「—」）；错误条/提示条样式分散 | 慢网/内核不可用时观感差 | 增加轻量 Skeleton/加载文案，统一错误/空态样式 | P1 |
| U5 | README 面板小节停留在 P8.7 前；缺 P9–P14 功能与截图 | 新用户看不到能力 | O5 统一重写（功能清单 + 截图 + 运维/升级/备份演练） | P1 |
| U6 | 无头 Chromium 截图中设置页 header 图标不绘制（DOM/真实浏览器正常） | 仅截图伪影 | 文档记录；截图避开该页或接受 | P2 |

### 交互

| 编号 | 发现 | 影响 | 处理 | 优先级 |
|---|---|---|---|---|
| I1 | 刷新/收藏/分享后总览页重置，tab 不进 URL；连接/规则/日志的搜索筛选不保留 | 常用页无法直达，排查时反复输入 | hash 路由（`#/connections` 等）+ tab 恢复 + 关键筛选写入 hash/本地存储 | P0 |
| I2 | 配置编辑器无「未保存」提示、切换 tab/离开无确认；应用前仅 `confirm`，无 diff 预览 | 易误丢编辑；应用前看不到变更 | 未保存指示 + 切 tab/`beforeunload` 确认；应用确认 Dialog 内展示 diff 摘要（前 N 行/统计） | P0 |
| I3 | 无键盘快捷键 | 高频操作低效 | `/` 聚焦当前页搜索；`Ctrl/Cmd+S` 触发校验；`Esc` 已用于弹窗 | P1 |
| I4 | 连接/日志不能导出 | 排障难留证 | 导出当前筛选结果为 JSON/文本（前端生成下载，无新接口） | P1 |
| I5 | 移动端表格列多、操作按钮小 | 小屏可用性一般 | 复核 390px 截图，按需调整列与触达面积 | P2 |
| I6 | 后端错误为中文，英文界面下透传中文 | 英文体验不完整 | 前端常见错误映射/或后端错误加 code（按需，先文档记录） | P2 |

### 功能

| 编号 | 发现 | 影响 | 处理 | 优先级 |
|---|---|---|---|---|
| F1 | 面板**不感知同步器**：不读 `state.json`/last-good，看不到最近同步结果、节点数、sha、待重载 | 统一项目的核心联动缺失；排查「面板改了配置 vs sync 覆盖」时无依据 | `panel.yaml sync.state_dir`（默认 `/var/lib/mirage`）→ `GET /api/v1/sync` 只读快照；总览展示 | P0 |
| F2 | 无法从面板触发同步 | 每次改完订阅/源都要 SSH | `sync.run_command`（argv 数组、无 shell、超时 120s）+ `POST /api/v1/sync/run`；并发锁 409；鉴权+CSRF；审计 slog；生产配 `mirage sync --dir …` | P0 |
| F3 | `/healthz` 不存在（`/api/v1/meta` 需登录） | 反向代理/监控探活只能探 200 静态页 | 免鉴权 `GET /healthz` 返回 `{status,version,commit,time}` | P0 |
| F4 | 订阅无「复制」；节点导出仅单档案；无全局导入/导出 | 与 MetaCubeXD Profiles 对比有缺口 | 订阅复制按钮；全局导出（全部档案 YAML/JSON） | P1 |
| F5 | 审计仅覆盖配置下发；关闭连接/切换节点/规则开关/provider 操作无审计文件 | 事故追溯缺一环 | 写操作审计（`panel-audit.jsonl` 或并入现有审计结构） | P1 |
| F6 | 写操作失败错误多依赖裸状态码 | 可读性一般 | 统一 `writeError` 可读文案（已有基础，补漏） | P2 |
| F7 | 更多语言（ja/ko/ru）、WebDAV 定时备份、DNS 表单化、Xray 日志 | parity 可选；成本高 | 按需；先保持账本 ⚠️ 记录 | P2 |

### 实用性（运维 / 发布 / 兼容）

| 编号 | 发现 | 影响 | 处理 | 优先级 |
|---|---|---|---|---|
| P1 | 升级/回滚/备份恢复演练步骤散落 | 运维依赖记忆 | `docs/ops-runbook.md`：升级、回滚、备份/恢复、证书/TOTP、故障定位、/healthz 监控 | P1 |
| P2 | 最新 tag `v0.2.2` 之后已合入 P8.6–P14，CHANGELOG 缺 0.2.2 且 `[Unreleased]` 过时 | 发布不可追溯 | O5：CHANGELOG 补齐、release notes/checklist v0.3.0、README、tag（需用户确认版本） | P1 |
| P3 | 订阅默认 UA 为 `mirage/<version>`（可逐档案覆盖）；部分机场按 Clash UA 返回 YAML | 个别订阅可能返回 base64 链接被拒 | 文档标注 + 新建订阅表单提示推荐 `clash.meta`；不强制改默认 | P2 |
| P4 | 24h soak、真机验收、浏览器堆@5000 复测仍待环境 | 发布后回填项 | 保持挂起；O5 写清回填清单 | P2 |
| P5 | 前端测试仅 4 个纯函数文件（16 用例）；无组件/e2e 自动化 | 回归靠手工截图 | 补纯函数/逻辑测试；截图作为人工验收；CI 已有 build/budget | P2 |
| P6 | `make build` 不触发 web-build（需先 `make web-build`）；易踩坑 | 部署时可能嵌入旧 dist | 文档标注 + 可选 `build` 依赖检查；`make release` 已自动 | P2 |

## 3. 排期（O1 → O5）

| 阶段 | 主题 | 范围（编号） | 交付物 | 验收 | 估时 | 状态 |
|---|---|---|---|---|---|---|
| **O1** | 实用核心：面板↔同步器联动 + 探活 ✅ 已完成 | F1/F2/F3 | `panelcfg.sync`（state_dir/run_command/timeout）；`internal/panel/syncview`；`GET /api/v1/sync`、`POST /api/v1/sync/run`、`GET /healthz`；总览「同步状态」卡片（结果/时间/节点/sha/待重载 + 立即同步）；测试；设计/计划/文档；生产配置并验证 | 单测全绿；生产 GET 返回真实 state；受控触发 exit 0 并刷新 state；401/403/409/501 边界；`/healthz` 免鉴权 200；截图；预算不回退 | 1d | 已完成 |
| **O2** | UI 一致性 ✅ 已完成 | U1/U2/U3/U4 | 修 i18n 硬编码（图表/Donut/Dialog）；删死代码；4 强调色主题；加载/空态统一 | 英文界面无中文残留；accent 切换亮/暗正确；截图；预算内 | 1d | 已完成 |
| **O3** | 交互体验 ✅ 已完成 | I1/I2/I3/I4 | hash 路由+tab/筛选持久化；配置未保存/离开确认/应用前 diff 预览；`/`、`Ctrl+S` 快捷键；连接/日志导出 | 刷新/直达链接生效；未保存拦截生效；导出文件正确；截图+测试 | 1.5d | 已完成 |
| **O4** | 功能补齐 ✅ 已完成 | F4/F5/F6 | 订阅复制；全局节点导出；写操作审计；错误文案补漏 | 单测+手测；审计文件不含凭据；文档 | 1–1.5d | 已完成 |
| **O5** | 发布与文档 ✅ 已完成（tag 待用户确认） | U5/P1/P2/P3/P4/P6 | README 重写（P9–P14/O1–O4 + 截图）；CHANGELOG/发布说明/清单 v0.3.0；`docs/ops-runbook.md`；升级回滚演练；tag v0.3.0（需用户确认） | 文档链接/围栏校验；`make check`/CI；发布清单勾选；用户确认后打 tag | 0.5–1d | 已完成（tag 待确认） |

**合计约 5–6 人日**；O1 立即执行，O2–O4 按序（可并行度低，单人主线），O5 收口并请用户确认发布版本与 tag。

## 4. 约束与不做

- 不改变 D15 安全下发、不绕过 L1/`mihomo -t`、不引入新运行时依赖；`panel-parity.md` 只增补不改结论。
- 手动同步的 `run_command` 是**运维配置的固定 argv**（`panel.yaml` 0600），不接受请求参数、不经 shell、不做任意命令执行；未配置时接口 501、按钮隐藏。
- `/healthz` 仅返回版本/时间，不含节点、凭据、路径。
- 每次阶段完成：文档（design/plan/panel-ui/AGENTS）→ 测试/截图 → 提交 + push → 部署生产验证。

## 5. 追踪

- O1：已完成（2026-12-14）——`panelcfg.sync`、`internal/panel/syncview`、`GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`、总览「同步器状态」卡片（`overview.sync.*`）、`docs/screenshots/o1/overview-sync.png`、生产 `panel.yaml` 配置 `sync.*` 并验证；实现与验证证据见 `docs/design.md §16.15`、`docs/plan.md §11.14`、`docs/panel-ui.md §19`。
- O2：已完成（2026-12-14）——`theme.ts` 4 强调色（橙/蓝/绿/紫，`data-accent` + localStorage）；`i18n-extra` 增 `chart.*`/`common.loading`/`accent.*`/`settings.accent*`；`charts.tsx`/`Donut.tsx`/`Dialog` 去除硬编码中文；删除 `Card.tsx`/`UPlotChart.tsx`；`SkeletonRows` 加载态（Proxies/Rules/Config/Subscriptions）；截图 `docs/screenshots/o2/`；`make web-check` JS 71.7KB/CSS 12.5KB；证据见 `docs/design.md §16.16`、`docs/plan.md §11.15`、`docs/panel-ui.md §20`。
- O3：已完成（2026-12-14）——`web/src/persist.ts`（hash 路由 + 白名单持久化）、`guard.ts`（未保存守卫）、`export.ts`（CSV/BOM/文件名）；`App` hash 路由 + 未保存离开确认 + `/` 聚焦搜索；配置页未保存 Badge/`beforeunload`/`Ctrl+S` 校验/应用前 diff 预览；连接/日志 CSV 导出；连接/规则/代理/日志筛选持久化；测试 `persist.test.ts`/`export.test.ts`（vitest 28 passed）；CDP e2e 验证全部交互；截图 `docs/screenshots/o3/`；`make web-check` JS 73.6KB/CSS 12.6KB；证据见 `docs/design.md §16.17`、`docs/plan.md §11.16`、`docs/panel-ui.md §21`。
- O4：已完成（2026-12-14）——`POST /api/v1/profiles/{id}/duplicate`、`GET /api/v1/profiles/export?format=yaml|json`（仅节点，不含 URL/token/用量）；`internal/panel/audit`（环形 200 + `actions.jsonl`，17 类写操作成功/失败记录，`GET /api/v1/audit/actions`，actor=已鉴权用户或 local）；F6 错误文案（规则越界等）；前端订阅页「复制」「导出全部节点」、设置页「操作审计」卡片；测试 3 组新增；截图 `docs/screenshots/o4/`；`make web-check` JS 74.8KB/CSS 12.9KB；证据见 `docs/design.md §16.18`、`docs/plan.md §11.17`、`docs/panel-ui.md §22`。
- O5：已完成（2026-12-14，tag 待用户确认）——README 状态/面板能力/截图/运维链接重写；CHANGELOG 拆 `[0.3.0]`（O1–O4 + P9–P14）与 `[0.2.2]`；新增 `docs/ops-runbook.md`（部署布局/健康检查/升级回滚/故障处理/凭据轮换/发布后回填）、`docs/release-notes-v0.3.0.md`、`docs/release-checklist-v0.3.0.md`；升级→回滚→再升级演练（`install` 原子替换、ETXTBSY 教训）；证据见发布清单与 `docs/plan.md §11.18`。

# Mirage 面板截图（当前 UI · v3.1）

> 采集日期：**2026-12-15**（15:47–15:55 CST）；源码：工作树基于提交 `e5f1ca5`（后端 `Proxy.all` + mock 内置策略/GLOBAL 对齐）+ 本轮 UI v3.1 改动（未提交）；构建：`make web-build && make build BIN=/tmp/mirage-v31`（内核 mock `mock-1.0.0`）。
> 分辨率：桌面 **1440×1100**（总览 `panel-overview` / `panel-dark-overview` / `panel-en-overview` 为 **1440×1470**，完整展示三行卡片）、登录 **1440×1000**、移动端 **390×844**（1× DPR）。
> 全部截图来自 **mock 内核**（`mirage serve --mock-core --mock-connections 24`）与合成数据：节点/订阅仅 `*.example.com`、全零 UUID、`127.0.0.1`/文档保留段；同步状态来自临时目录中的合成 `state.json`；**不含真实订阅、节点凭据或生产数据**。
> v3.1 相对 v3：修复 Dialog 输入失焦；新建订阅支持「远程订阅 / 手动导入·节点 URI」并自动识别 `vless://`、`ss://` 等 URI（工具栏新增「导入节点」）；代理页过滤内置伪节点与 GLOBAL 组、按分组 `all` 渲染 selector 下拉、自动组只读解析、新增当前分组与节点「使用/切换」；总览内存文案明确为「内核内存」（mihomo 内核，面板进程另计）。

## 1. 桌面端 · 浅色 · 中文（1440×1100；总览 1440×1470）

| 文件 | 页面 | 说明 |
|---|---|---|
| [panel-overview.png](panel-overview.png) | 总览 | 6 张等高指标卡（「内核内存」标注内核进程不含面板、面板约 15–20MB）、同步器状态、流量/内核内存趋势、连接数柱状、网络类型环形图、热门代理、规则命中、出口延迟与内核信息；连接数据只保留聚合摘要 |
| [panel-connections.png](panel-connections.png) | 连接 | 搜索、排序、批量关闭、CSV 导出、连接详情；表头随虚拟滚动固定，5000 条连接仅渲染约 19 行 |
| [panel-traffic.png](panel-traffic.png) | 流量 | 4 张指标卡、实时速率曲线与可交互图例 |
| [panel-proxies.png](panel-proxies.png) | 代理 | 仅 2 个真实节点（`vless`），隐藏 GLOBAL 与 COMPATIBLE/DIRECT/PASS/PASS-RULE/REJECT/REJECT-DROP 6 个内置伪节点；PROXY（selector，下拉仅列 `all`：自动/DIRECT/node-a/node-b）与自动（url-test，只读显示 `自动 → node-a`）；当前分组、节点行高亮与「使用」、测速全部/选中、Provider 详情/更新/健康检查 |
| [panel-subscriptions.png](panel-subscriptions.png) | 订阅 | 4 个档案（示例订阅远程 + Demo/备用/单节点演示手动）；KPI、筛选/排序/批量刷新；工具栏「导入节点」；档案卡展示用量/到期/节点类型分布；节点管理（搜索/类型/全选/批量删除/虚拟列表/单条或批量 URI 导入） |
| [panel-rules.png](panel-rules.png) | 规则 | KPI（总数/启用/禁用/命中）、搜索/筛选/排序、虚拟化规则表（批量启停/详情/复制 payload/命中可视化）、规则 Provider 更新 |
| [panel-logs.png](panel-logs.png) | 日志 | 级别过滤、搜索、暂停/清空、CSV 导出；仅在日志 tab 活跃时保留日志 |
| [panel-config.png](panel-config.png) | 配置 | 运行时设置、缓存清理、live 编辑/校验/diff/应用、下发审计 |
| [panel-settings.png](panel-settings.png) | 设置 | 外观（主题/语言/强调色）、DNS 查询测试、备份恢复、操作审计、关于 |
| [panel-login.png](panel-login.png) | 登录 | `auth.enabled=true` 的登录页（1440×1000） |

## 2. 桌面端 · 深色（中文，1440×1100；总览 1440×1470）

[总览](panel-dark-overview.png) · [连接](panel-dark-connections.png) · [配置](panel-dark-config.png) · [设置](panel-dark-settings.png)

## 3. 移动端（中文，390×844）

[总览](panel-mobile-overview.png) · [连接](panel-mobile-connections.png) · [设置](panel-mobile-settings.png)

- 顶栏保留菜单/面包屑/搜索/主题/内核状态；侧边栏变为抽屉（点菜单打开，导航后自动关闭，Esc/遮罩关闭）。
- 总览/连接/设置均为响应式单列或双列；连接表保留 时间/主机/流量/操作 四列。

## 4. 英文界面（浅色，1440×1100；总览 1440×1470）

[总览](panel-en-overview.png) · [设置](panel-en-settings.png)

## 5. 复现方法

```bash
# 1) 构建（后端含 e5f1ca5 Proxy.all；前端 v3.1）
make web-build
make build BIN=/tmp/mirage-v31

# 2) 临时 mock 数据（全部合成；/tmp 下；不要使用生产 /etc/mirage/panel.yaml）
mkdir -p /tmp/t16-data/{profiles,state,history}
cat > /tmp/t16-panel.yaml <<'YAML'
listen: 127.0.0.1:18610
core: { kind: mock }
profiles: { dir: /tmp/t16-data/profiles }
sync: { state_dir: /tmp/t16-data/state, run_command: ["/bin/true"] }
YAML
# state.json 为合成示例：schema=1、source.proxy_count=8、固定时间与 sha；完整字段见 docs/design.md §10.1
# 可选：写入一个手动单节点档案（合成 vless URI，截图「订阅」页的“单节点演示”）
curl -s -X POST http://127.0.0.1:18610/api/v1/profiles -H 'Content-Type: application/json' \
  -d '{"name":"单节点演示","type":"manual","interval_hours":12,"content":"vless://00000000-0000-0000-0000-000000000000@node.example.com:443?security=tls&type=ws&path=%2Fdemo#单节点演示"}'

# 3) 启动 mock 面板与无头 Chromium（CDP 9333）
/tmp/mirage-v31 serve --mock-core --mock-connections 24 --listen 127.0.0.1:18610 \
  --panel-config /tmp/t16-panel.yaml &
chromium --headless=new --no-sandbox --remote-debugging-port=9333 \
  --user-data-dir=/tmp/mirage-chrome-v31 about:blank &

# 4) 截图（SHOT_SEED 写入 Demo 订阅/备用节点/审计/手动同步；全部合成节点）
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=light SHOT_SEED=1 \
  SHOT_OVERVIEW_HEIGHT=1470 node scripts/ui-shots.mjs http://127.0.0.1:18610 docs/screenshots 1440 1100
# 深色：SHOT_THEME=dark SHOT_ONLY=overview,connections,config,settings SHOT_OVERVIEW_HEIGHT=1470
# 英文：WEB_LOCALE=en SHOT_THEME=light SHOT_ONLY=overview,settings SHOT_OVERVIEW_HEIGHT=1470
# 移动：SHOT_ONLY=overview,connections,settings，宽高 390 844
```

- 环境变量：`WEB_LOCALE=zh|en`、`SHOT_THEME=light|dark|auto`、`SHOT_ACCENT=orange|blue|green|violet`、`SHOT_PREFIX`、`SHOT_ONLY`、`SHOT_OVERVIEW_HEIGHT`、`SHOT_SEED=1`、`SHOT_MODE=login`、`SHOT_STRICT=1`。
- 登录页截图：另起启用鉴权的临时实例（`auth.enabled=true` + 临时 `users.yaml`，argon2id 哈希由 `mirage serve --hash-password` 生成），执行 `SHOT_MODE=login node scripts/ui-shots.mjs http://127.0.0.1:18098 <out-dir> 1440 1000`。生产中请通过 HTTPS 访问。
- 本次采集结果：**console 错误/警告 0、横向溢出 0**；24 连接演示数据下 JS 堆 3.7–4.8 MiB。

## 6. 功能验证（CDP 实测，2026-12-15）

- **Dialog 焦点**：名称/间隔/URL/配置内容逐字符输入 10/2/34/71 次，失焦 0 次；节点搜索、代理搜索逐字符输入均 0 失焦；关闭后焦点恢复到触发按钮（「新建订阅」）；Esc/关闭/焦点圈定沿用原实现。
- **新建订阅**：远程 URL 填 `vless://…` 自动按 manual 提交，节点数 1；「导入节点」打开手动模式，SS URI 创建成功节点数 1；空 URL/空内容分别给出明确中文错误；节点管理单条 URI 导入「新增 1」。
- **代理**：0 个内置伪节点/GLOBAL 出现在页面；PROXY 下拉仅 `自动/DIRECT/node-a/node-b`；自动组无下拉、只读 `自动 → node-a` 且行按钮禁用为「自动组不可切换」；「使用」node-b 后 PROXY 出口变 node-b、行高亮与 toast 正常；下拉切回自动后恢复 `自动 → node-a`；「测速全部」完成 2 个节点并更新延迟；console 错误 0。
- **总览文案/出口**：存在「内核内存」「内核内存趋势」「内核进程，不含面板；面板进程约 15–20MB」，无旧「内存占用」；`summarizeEgress` 沿 PROXY→自动 解析到最终出口，状态条/延迟卡显示 `node-a` / `120 ms`。

## 7. 内存对比（mock，CDP `HeapProfiler.collectGarbage` + `Runtime.getHeapUsage`）

环境：Chromium 156 headless、1440×1100；对比基线为提交 `9ad2b0c` 的 v2 壳层（git worktree 重建）；v3.1 为当前工作树（`e5f1ca5` 后端 + v3.1 前端）；同脚本依次访问 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview。

| 页面（5000 连接） | v2 基线 JS 堆 | v3.1 JS 堆 | 变化 |
|---|---:|---:|---:|
| 总览 | 4137 KiB | 2126 KiB | **-49%** |
| 连接（完整列表仅此页保留；虚拟渲染 19 行） | 4208 KiB | 4108 KiB | -2%（完整列表仍在） |
| 代理 | 4084 KiB | 2200 KiB | **-46%** |
| 订阅 | 4119 KiB | 2218 KiB | **-46%** |
| 规则 | 4136 KiB | 2281 KiB | **-45%** |
| 日志（仅活跃时保留） | 4162 KiB | 2263 KiB | -46% |
| 流量 | 4251 KiB | 2349 KiB | -45% |
| 离开连接页回到总览 | 4507 KiB | 2613 KiB | **-42%** |

- 500 连接同口径：总览 2092 KiB、连接 2355 KiB、其余页面 2.2–2.6 MiB（v2 基线 2.3–2.8 MiB）。
- DOM 节点：v2 147–426；v3.1 213–469（页面功能更丰富、KPI/工具栏增多，但长列表虚拟化，5000 连接仍只渲染 19 行）。远低于 25MB 预算。
- 实现：Overview 不持有完整连接数组，只消费 `summarizeConnections()` 聚合；`connections` 仅在 Connections tab 活跃时保留、离开清空；Logs 仅在 Logs tab 活跃时保留（进入拉取最近 100 条）；Proxies 节点表 / Rules 规则表 / Subscriptions 节点管理均使用 `virtualRange` 固定行高虚拟化。

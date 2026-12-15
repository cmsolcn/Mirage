# Mirage 面板截图（当前 UI · v3.2）

> 采集日期：**2026-12-15**（16:44–16:48 CST）；源码：工作树基于提交 `5eae297` + 第五轮改动（后端 `source.extra_proxies_file` / 面板额外节点 / v3.2 总览；未提交）；构建：`make web-build && make build BIN=/tmp/mirage-v32`（内核 mock `mock-1.0.0`）。
> 分辨率：桌面 **1440×1100**；总览浅色中文 **1440×1231**、深色 **1440×1267**、英文 **1440×1289**（快捷切换提示换行导致高度差）；登录 **1440×1000**；移动端 **390×844**（1× DPR）。
> 全部截图来自 **mock 内核**（`mirage serve --mock-core --mock-connections 24`）与合成数据：节点/订阅仅 `*.example.com`、全零 UUID、`127.0.0.1`/文档保留段；同步状态来自临时目录中的合成 `state.json`；**不含真实订阅、节点凭据或生产数据**。
> **v3.2 变更**：实时流量卡缩小（约 197px 高，图表高度 112）；**移除内核内存趋势图、总览 memory SSE 与 `memoryPoints`**（KPI「内核内存」保留）；新增「快捷切换」卡（代理模式 规则/全局/直连 + PROXY 节点下拉，成员来自 `group.all`，显示当前出口/自动解析）；订阅变更（创建手动档案/导入节点/删除节点/删除档案/刷新远程等）自动检查 `syncStatus` 后触发同步，未配置/501 静默跳过，成功/失败与保存结果合并为单条 toast；导入/删除处新增“自动同步到内核”提示。

## 1. 桌面端 · 浅色 · 中文（1440×1100；总览 1440×1231）

| 文件 | 页面 | 说明 |
|---|---|---|
| [panel-overview.png](panel-overview.png) | 总览 | 6 张等高指标卡（「内核内存」标注内核进程不含面板、面板约 15–20MB）、同步器状态、紧凑实时流量（8 列）+ **快捷切换**（4 列：模式三按钮 + PROXY 节点 select/当前出口）、连接数柱状、网络类型环形图、热门代理、规则命中、出口延迟与内核信息；无内存趋势图 |
| [panel-connections.png](panel-connections.png) | 连接 | 搜索、排序、批量关闭、CSV 导出、连接详情；表头随虚拟滚动固定，5000 条连接仅渲染约 19 行 |
| [panel-traffic.png](panel-traffic.png) | 流量 | 4 张指标卡、实时速率曲线与可交互图例 |
| [panel-proxies.png](panel-proxies.png) | 代理 | 仅 2 个真实节点（`vless`），隐藏 GLOBAL 与 COMPATIBLE/DIRECT/PASS/PASS-RULE/REJECT/REJECT-DROP 6 个内置伪节点；PROXY（selector，下拉仅列 `all`：自动/DIRECT/node-a/node-b）与自动（url-test，只读显示 `自动 → node-a`）；当前分组、节点行高亮与「使用」、测速全部/选中、Provider 详情/更新/健康检查 |
| [panel-subscriptions.png](panel-subscriptions.png) | 订阅 | 4 个档案（示例订阅远程 + Demo/备用/单节点演示手动）；KPI、筛选/排序/批量刷新；工具栏「导入节点」；节点管理提示导入/删除后自动同步；档案卡展示用量/到期/节点类型分布 |
| [panel-rules.png](panel-rules.png) | 规则 | KPI（总数/启用/禁用/命中）、搜索/筛选/排序、虚拟化规则表（批量启停/详情/复制 payload/命中可视化）、规则 Provider 更新 |
| [panel-logs.png](panel-logs.png) | 日志 | 级别过滤、搜索、暂停/清空、CSV 导出；仅在日志 tab 活跃时保留日志 |
| [panel-config.png](panel-config.png) | 配置 | 运行时设置、缓存清理、live 编辑/校验/diff/应用、下发审计 |
| [panel-settings.png](panel-settings.png) | 设置 | 外观（主题/语言/强调色）、DNS 查询测试、备份恢复、操作审计、关于 |
| [panel-login.png](panel-login.png) | 登录 | `auth.enabled=true` 的登录页（1440×1000） |

## 2. 桌面端 · 深色（中文，1440×1100；总览 1440×1267）

[总览](panel-dark-overview.png) · [连接](panel-dark-connections.png) · [配置](panel-dark-config.png) · [设置](panel-dark-settings.png)

## 3. 移动端（中文，390×844）

[总览](panel-mobile-overview.png) · [连接](panel-mobile-connections.png) · [设置](panel-mobile-settings.png)

- 顶栏保留菜单/面包屑/搜索/主题/内核状态；侧边栏变为抽屉（点菜单打开，导航后自动关闭，Esc/遮罩关闭）。
- 总览快捷切换卡在移动端自然堆叠；连接表保留 时间/主机/流量/操作 四列。

## 4. 英文界面（浅色，1440×1100；总览 1440×1289）

[总览](panel-en-overview.png) · [设置](panel-en-settings.png)

## 5. 复现方法

```bash
# 1) 构建（后端含第五轮额外节点；前端 v3.2）
make web-build
make build BIN=/tmp/mirage-v32

# 2) 临时 mock 数据（全部合成；/tmp 下；不要使用生产 /home/Mirage/config/panel.yaml）
mkdir -p /tmp/t21-data/{profiles,state,history}
cat > /tmp/t21-panel.yaml <<'YAML'
listen: 127.0.0.1:18620
core: { kind: mock }
profiles: { dir: /tmp/t21-data/profiles }
sync: { state_dir: /tmp/t21-data/state, run_command: ["/bin/true"] }
YAML
# state.json 为合成示例：schema=1、source.proxy_count=8、固定时间与 sha；完整字段见 docs/design.md §10.1
# 可选：手动单节点档案（合成 vless URI，截图「订阅」页的“单节点演示”）
curl -s -X POST http://127.0.0.1:18620/api/v1/profiles -H 'Content-Type: application/json' \
  -d '{"name":"单节点演示","type":"manual","interval_hours":12,"content":"vless://00000000-0000-0000-0000-000000000000@node.example.com:443?security=tls&type=ws&path=%2Fdemo#单节点演示"}'

# 3) 启动 mock 面板与无头 Chromium（CDP 9333）
/tmp/mirage-v32 serve --mock-core --mock-connections 24 --listen 127.0.0.1:18620 \
  --panel-config /tmp/t21-panel.yaml &
chromium --headless=new --no-sandbox --remote-debugging-port=9333 \
  --user-data-dir=/tmp/mirage-chrome-v32 about:blank &

# 4) 截图（SHOT_SEED 写入 Demo 订阅/备用节点/审计/手动同步；全部合成节点）
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=light SHOT_SEED=1 \
  SHOT_OVERVIEW_HEIGHT=1231 node scripts/ui-shots.mjs http://127.0.0.1:18620 docs/screenshots 1440 1100
# 深色：SHOT_THEME=dark SHOT_ONLY=overview,connections,config,settings SHOT_OVERVIEW_HEIGHT=1267
# 英文：WEB_LOCALE=en SHOT_THEME=light SHOT_ONLY=overview,settings SHOT_OVERVIEW_HEIGHT=1289
# 移动：SHOT_ONLY=overview,connections,settings，宽高 390 844
```

- 环境变量：`WEB_LOCALE=zh|en`、`SHOT_THEME=light|dark|auto`、`SHOT_ACCENT=orange|blue|green|violet`、`SHOT_PREFIX`、`SHOT_ONLY`、`SHOT_OVERVIEW_HEIGHT`、`SHOT_SEED=1`、`SHOT_MODE=login`、`SHOT_STRICT=1`。
- 登录页截图：另起启用鉴权的临时实例（`auth.enabled=true` + 临时 `users.yaml`，argon2id 哈希由 `mirage serve --hash-password` 生成），执行 `SHOT_MODE=login node scripts/ui-shots.mjs http://127.0.0.1:18098 <out-dir> 1440 1000`。生产中请通过 HTTPS 访问。
- 本次采集结果：**console 错误/警告 0、横向溢出 0**；24 连接演示数据下 JS 堆 3.3–4.8 MiB。

## 6. 功能验证（CDP 实测，2026-12-15 v3.2）

- **总览布局**：无「内核内存趋势」/内存图；KPI「内核内存」保留；快捷切换卡存在，模式按钮 规则/全局/直连，节点 select 选项恰为 `自动/DIRECT/node-a/node-b`；实时流量图高 112px，流量/快捷卡等高约 197px；浅色/深色/英文/移动端无横向溢出、console 0。
- **模式切换**：点「全局」→ toast「已切换为全局模式」，GET `/api/v1/configs/runtime` 返回 `mode: "global"`（mock 的 `/api/v1/overview` 固定 `mode=rule`，刷新后界面会回到 rule，属 mock 限制；真实内核会返回新模式）。
- **节点切换**：select 选 node-b → toast「已切换到 node-b」，`GET /api/v1/proxies` 的 PROXY.now=node-b，卡内出口显示 `node-b`；选回自动 → 出口 `自动 → node-a`、API now=自动。
- **导入后同步**：临时 mock 配置 `sync.run_command=/tmp/t21-sync.sh`（记录调用并 exit 0）+ `state.json`：创建手动档案 → 「已保存 · 已同步到内核」，脚本调用 +1；节点管理导入单条 URI → 「已导入：新增 1，覆盖 0 · 已同步到内核」，调用 +1；删除节点 → 「节点已删除 · 已同步到内核」，调用 +1；删除档案 → 「已删除订阅 · 已同步到内核」，调用 +1；每次操作仅一条 toast。
- **未配置同步静默**：另起未配置 `run_command` 的 mock，创建手动档案仅 toast「已保存」，无同步后缀、无 console error（同步状态 `can_run=false` 时静默跳过；运行中 409/未配置 501 同样不报错）。
- **历史 v3.1 项**：Dialog 表单/搜索逐字符输入 0 失焦；单节点 URI 创建节点数=1；代理页无内置伪节点、自动组只读、使用/切换与批量测速均通过（沿用 v3.1 验收）。
- 未执行/限制：生产二进制未重部署（本轮 mock 验证，部署由 lead 执行）；mock 下模式切换刷新后回到 rule（上述 mock 限制）；409 busy 分支代码已处理但未构造并发测试。

## 7. 内存（mock，CDP `HeapProfiler.collectGarbage` + `Runtime.getHeapUsage`，5000 连接）

环境：Chromium 156 headless、1440×1100；同脚本依次访问 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview；v3.2 为当前工作树。

| 页面 | JS 堆 KiB | DOM 节点 | 备注 |
|---|---:|---:|---|
| 总览 | 2055 | 442 | 无 memoryPoints/内存 SSE；快捷切换一次拉取 proxies（小列表） |
| 连接 | 4220 | 469 | 完整列表仅此页保留，虚拟渲染 19 行 |
| 代理 | 2156 | 349 | 2 个真实节点 + 虚拟表 |
| 订阅 | 2171 | 257 | 4 档案；节点管理虚拟列表 |
| 规则 | 2218 | 307 | 2 条规则 + 虚拟表 |
| 日志 | 2180 | 218 | 仅活跃 tab 持有 100 条 |
| 流量 | 2310 | 213 | |
| 离开连接页回总览 | 2543 | 442 | 连接列表释放后回落 |

- 对比 v3.1（2126/4108/2200/2218/2281/2263/2349/2613 KiB）：总览因移除 memoryPoints/内存趋势再降约 71 KiB；其余基本持平/略降。均远低于 25MB@500 预算。
- 24 连接截图采集时 JS 堆 3.3–4.8 MiB；实现：Overview 只消费 `summarizeConnections()` 聚合；连接/日志按 tab 活跃持有；Proxies/Rules/Subscriptions 长列表虚拟化。

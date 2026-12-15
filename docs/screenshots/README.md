# Mirage 面板截图（当前 UI · v3）

> 采集日期：**2026-12-15**（14:34–14:47 CST）；源码：工作树基于提交 `9ad2b0c` + 本轮 UI v3 改动（未提交）；二进制：`CGO_ENABLED=0 go build -trimpath -o /tmp/mirage-v3 ./cmd/mirage`（未注入发布版本 ldflags，内核为 mock `mock-1.0.0`）。
> 分辨率：桌面 **1440×1100**（总览 `panel-overview` / `panel-dark-overview` / `panel-en-overview` 为 **1440×1450**，以完整展示三行卡片）、登录 **1440×1000**、移动端 **390×844**（1× DPR）。
> 全部截图来自 **mock 内核**（`mirage serve --mock-core --mock-connections 24`）与合成数据：节点服务器使用 `*.example.com`、演示订阅/审计通过 mock API 写入、同步状态来自临时目录中的合成 `state.json`；**不含真实订阅、节点凭据或生产数据**。
> v3 壳层参考 Cloudflare 控制台：左侧分组导航 + 顶栏（面包屑/全局命令面板/内核状态/主题语言用户）；细边框、无重阴影、更多留白；移动端抽屉导航。

## 1. 桌面端 · 浅色 · 中文（1440×1100；总览 1440×1450）

| 文件 | 页面 | 说明 |
|---|---|---|
| [panel-overview.png](panel-overview.png) | 总览 | 6 张等高指标卡、同步器状态、流量/内存趋势、连接数柱状、网络类型环形图、热门代理、规则命中、出口延迟与内核信息；连接数据只保留聚合摘要 |
| [panel-connections.png](panel-connections.png) | 连接 | 搜索、排序、批量关闭、CSV 导出、连接详情；表头随虚拟滚动固定，5000 条连接仅渲染约 19 行 |
| [panel-traffic.png](panel-traffic.png) | 流量 | 4 张指标卡、实时速率曲线与可交互图例 |
| [panel-proxies.png](panel-proxies.png) | 代理 | KPI（分组/节点/可用/中位延迟）、分组卡、虚拟化节点表（搜索/类型/排序/收藏/多选/批量测速/详情）、Provider 表与详情/更新/健康检查 |
| [panel-subscriptions.png](panel-subscriptions.png) | 订阅 | KPI（档案/节点/平均用量/临近到期）、类型筛选与排序、批量刷新远程、档案卡（用量/到期/节点类型分布）、节点管理（搜索/类型/全选/批量删除/虚拟列表）、导入导出与复制订阅链接 |
| [panel-rules.png](panel-rules.png) | 规则 | KPI（总数/启用/禁用/命中）、搜索/筛选/排序、虚拟化规则表（批量启停/详情/复制 payload/命中可视化）、规则 Provider 更新 |
| [panel-logs.png](panel-logs.png) | 日志 | 级别过滤、搜索、暂停/清空、CSV 导出；仅在日志 tab 活跃时保留日志 |
| [panel-config.png](panel-config.png) | 配置 | 运行时设置、缓存清理、live 编辑/校验/diff/应用、下发审计 |
| [panel-settings.png](panel-settings.png) | 设置 | 外观（主题/语言/强调色）、DNS 查询测试、备份恢复、操作审计、关于 |
| [panel-login.png](panel-login.png) | 登录 | `auth.enabled=true` 的登录页（1440×1000） |

## 2. 桌面端 · 深色（中文，1440×1100；总览 1440×1450）

[总览](panel-dark-overview.png) · [连接](panel-dark-connections.png) · [配置](panel-dark-config.png) · [设置](panel-dark-settings.png)

## 3. 移动端（中文，390×844）

[总览](panel-mobile-overview.png) · [连接](panel-mobile-connections.png) · [设置](panel-mobile-settings.png)

- 顶栏保留菜单/面包屑/搜索/主题/内核状态；侧边栏变为抽屉（点菜单打开，导航后自动关闭，Esc/遮罩关闭）。
- 总览/连接/设置均为响应式单列或双列；连接表保留 时间/主机/流量/操作 四列。

## 4. 英文界面（浅色，1440×1100；总览 1440×1450）

[总览](panel-en-overview.png) · [设置](panel-en-settings.png)

## 5. 复现方法

```bash
# 1) 构建前端并 embed 进二进制
cd web && npm run build && cd ..
mkdir -p internal/panel/webui/dist
find internal/panel/webui/dist -mindepth 1 ! -name .keep -exec rm -rf {} +
cp -a web/dist/. internal/panel/webui/dist/
CGO_ENABLED=0 go build -trimpath -o /tmp/mirage-v3 ./cmd/mirage

# 2) 临时 mock 数据（全部合成；/tmp 下；不要使用生产 /etc/mirage/panel.yaml）
mkdir -p /tmp/mirage-v3-data/{state,history,profiles}
cat > /tmp/mirage-mock-panel.yaml <<'YAML'
listen: 127.0.0.1:18601
core: { kind: mock }
profiles: { dir: /tmp/mirage-v3-data/profiles }
sync: { state_dir: /tmp/mirage-v3-data/state, run_command: ["/bin/true"] }
YAML
# state.json 为合成示例：schema=1、source.proxy_count=3、固定时间与 sha；完整字段见 docs/design.md §10.1

# 3) 启动 mock 面板与无头 Chromium（CDP 9333）
/tmp/mirage-v3 serve --mock-core --mock-connections 24 --listen 127.0.0.1:18601 \
  --panel-config /tmp/mirage-mock-panel.yaml &
chromium --headless=new --no-sandbox --remote-debugging-port=9333 \
  --user-data-dir=/tmp/mirage-chrome-profile about:blank &

# 4) 截图（SHOT_SEED 写入 Demo 订阅/备用节点/审计/手动同步；全部合成节点）
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=light SHOT_SEED=1 \
  SHOT_OVERVIEW_HEIGHT=1450 node scripts/ui-shots.mjs http://127.0.0.1:18601 docs/screenshots 1440 1100
# 深色：SHOT_THEME=dark SHOT_ONLY=overview,connections,config,settings SHOT_OVERVIEW_HEIGHT=1450
# 英文：WEB_LOCALE=en SHOT_THEME=light SHOT_ONLY=overview,settings SHOT_OVERVIEW_HEIGHT=1450
# 移动：SHOT_ONLY=overview,connections,settings，宽高 390 844
```

- 环境变量：`WEB_LOCALE=zh|en`、`SHOT_THEME=light|dark|auto`、`SHOT_ACCENT=orange|blue|green|violet`、`SHOT_PREFIX`、`SHOT_ONLY`、`SHOT_OVERVIEW_HEIGHT`、`SHOT_SEED=1`、`SHOT_MODE=login`、`SHOT_STRICT=1`。
- 登录页截图：另起启用鉴权的临时实例（`auth.enabled=true` + 临时 `users.yaml`，argon2id 哈希由 `mirage serve --hash-password` 生成），执行 `SHOT_MODE=login node scripts/ui-shots.mjs http://127.0.0.1:18098 <out-dir> 1440 1000`。生产中请通过 HTTPS 访问。
- 本次采集结果：**console 错误/警告 0、横向溢出 0**；24 连接演示数据下 JS 堆 3.5–4.7 MiB。

## 6. 内存对比（mock，CDP `HeapProfiler.collectGarbage` + `Runtime.getHeapUsage`）

环境：Chromium 156 headless、1440×1100；对比基线为 HEAD `9ad2b0c` 的 v2 壳层（git worktree 重建），v3 为当前工作树；均使用同一 `scripts/ui-shots.mjs`/measure 脚本，访问五个页面并返回总览。

| 页面（5000 连接） | v2 基线 JS 堆 | v3 JS 堆 | 变化 |
|---|---:|---:|---:|
| 总览 | 4137 KiB | 2154 KiB | **-48%** |
| 连接（完整列表仅此页保留；虚拟渲染 19 行） | 4208 KiB | 4148 KiB | -1%（完整列表仍在） |
| 代理 | 4084 KiB | 2199 KiB | **-46%** |
| 订阅 | 4119 KiB | 2247 KiB | **-45%** |
| 规则 | 4136 KiB | 2308 KiB | **-44%** |
| 日志（仅活跃时保留） | 4162 KiB | 2317 KiB | -44% |
| 流量 | 4251 KiB | 2384 KiB | -44% |
| 离开连接页回到总览 | 4507 KiB | 2674 KiB | **-41%** |

- 500 连接同口径：总览 2297→2153 KiB，连接 2752→2390 KiB，其余页面 2.2–2.7 MiB。
- DOM 节点：v2 147–426；v3 213–469（页面功能更丰富、KPI/工具栏增多，但长列表虚拟化，5000 连接仍只渲染 19 行）。远低于 25MB 预算。
- 实现：Overview 不再持有完整连接数组，只消费 `summarizeConnections()` 聚合（协议计数 + Top N 代理）；`connections` 数组仅在 Connections tab 活跃时保留、离开即清空；Logs 仅在 Logs tab 活跃时保留（进入时拉取最近 100 条）；Proxies 节点表 / Rules 规则表 / Subscriptions 节点管理均使用 `virtualRange` 固定行高虚拟化。

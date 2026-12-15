# Mirage 面板截图（当前 UI）

> 采集日期：**2026-12-15**（12:50–12:55 CST）；源码：工作树基于提交 `c13aaff`（含 task-9 UI/图表改动，未提交）；二进制：`CGO_ENABLED=0 go build -trimpath -o /tmp/mirage-ui ./cmd/mirage`（未注入发布版本 ldflags，内核为 mock `mock-1.0.0`）。
> 分辨率：桌面 **1440×1100**（总览 `panel-overview` / `panel-dark-overview` / `panel-en-overview` 为 **1440×1420**，以完整展示三行卡片）、登录 **1440×1000**、移动端 **390×844**（1× DPR）。
> 全部截图来自 **mock 内核**（`mirage serve --mock-core --mock-connections 24`）与合成数据：节点服务器使用 `*.example.com`、演示订阅与审计条目通过 mock API 写入、同步状态来自临时目录中的合成 `state.json`。**不含真实订阅、节点凭据或生产数据**。
> 旧的分阶段验收截图（sprint/p8–p14/o1–o4/xray）已作为往期残留清理；历史验收结论保留在 [plan.md](../plan.md) 与各版本发布说明中。

## 1. 桌面端 · 浅色 · 中文（1440×1100；总览 1440×1420）

| 文件 | 页面 | 说明 |
|---|---|---|
| [panel-overview.png](panel-overview.png) | 总览 | 内核状态条、6 张等高指标卡（迷你趋势在数值右侧）、同步器状态卡（示例 state）、实时流量/内存趋势（渐变面积 + 上限参考线）、连接数柱状趋势、网络类型环形图（含占比）、热门代理、规则命中、出口延迟与内核信息 |
| [panel-connections.png](panel-connections.png) | 连接 | 搜索、排序（默认/流量/时长）、批量关闭、CSV 导出、连接详情；表头与数据行同列对齐（表头随虚拟滚动固定） |
| [panel-traffic.png](panel-traffic.png) | 流量 | 4 张指标卡、实时上传/下载速率曲线与交互图例（悬停高亮、点击隐藏/显示） |
| [panel-proxies.png](panel-proxies.png) | 代理 | 分组/节点列表、切换、单节点/分组测速、Provider 列表（列对齐、名称/节点数/更新时间/操作） |
| [panel-subscriptions.png](panel-subscriptions.png) | 订阅 | 远程/手动档案（示例订阅含用量/到期条）、内置订阅 token、复制、节点管理、导入/导出、全局导出；等高卡片操作行贴底 |
| [panel-rules.png](panel-rules.png) | 规则 | 规则列表、命中统计、临时启停、排序；规则 Provider 表格数字列右对齐 |
| [panel-logs.png](panel-logs.png) | 日志 | 级别过滤、搜索、暂停/清空、自动滚动、CSV 导出；固定高度滚动区 |
| [panel-config.png](panel-config.png) | 配置 | 运行时设置表单（4 列对齐）、规则 Provider、缓存清理、live 原文编辑与校验/diff/应用、配置备份/下发审计 |
| [panel-settings.png](panel-settings.png) | 设置 | 外观（主题/语言/强调色三组对齐）、DNS 查询测试、备份与恢复、操作审计、关于 |
| [panel-login.png](panel-login.png) | 登录 | `auth.enabled=true` 时的登录页（含 TOTP 输入框；1440×1000） |

## 2. 桌面端 · 深色（中文，1440×1100；总览 1440×1420）

[总览](panel-dark-overview.png) · [连接](panel-dark-connections.png) · [配置](panel-dark-config.png) · [设置](panel-dark-settings.png)

## 3. 移动端（中文，390×844）

[总览](panel-mobile-overview.png) · [连接](panel-mobile-connections.png) · [设置](panel-mobile-settings.png)

- 顶栏换行：品牌 + 主题/语言在第一行，tab 横向滚动；页头刷新按钮留在标题右侧；总览「同步器状态」卡头不再挤压标题（hint 独占第二行）。
- 连接表保留 时间 / 主机 / 流量 / 操作 四列；表头与数据行对齐，操作按钮不换行。

## 4. 英文界面（浅色，1440×1100；总览 1440×1420）

[总览](panel-en-overview.png) · [设置](panel-en-settings.png)

## 5. 复现方法

```bash
# 1) 构建前端并 embed 进二进制
cd web && npm run build && cd ..
mkdir -p internal/panel/webui/dist
find internal/panel/webui/dist -mindepth 1 ! -name .keep -exec rm -rf {} +
cp -a web/dist/. internal/panel/webui/dist/
CGO_ENABLED=0 go build -trimpath -o /tmp/mirage-ui ./cmd/mirage

# 2) 临时 mock 数据（全部合成；/tmp 下，不触碰生产）
mkdir -p /tmp/mirage-ui-demo/{state,history,live}
cat > /tmp/mirage-ui-demo/live/config.yaml <<'YAML'
mixed-port: 17890
allow-lan: false
mode: rule
log-level: info
proxies:
  - { name: mock-node, type: socks5, server: 127.0.0.1, port: 1080 }
proxy-groups:
  - { name: PROXY, type: select, proxies: [mock-node, DIRECT] }
rules:
  - MATCH,PROXY
YAML
# state.json 为合成示例：schema=1、source.proxy_count=3、固定时间与 sha；完整字段见 docs/design.md §10.1
# panel.yaml：core.kind=mock、sync.state_dir 指向 /tmp/mirage-ui-demo/state、sync.run_command=["/bin/true"]（仅演示按钮）

# 3) 启动 mock 面板与无头 Chromium（CDP 9333）
/tmp/mirage-ui serve --panel-config /tmp/mirage-ui-demo/panel.yaml \
  --mock-core --mock-connections 24 --listen 127.0.0.1:18099 &
chromium --headless=new --no-sandbox --remote-debugging-port=9333 \
  --user-data-dir=/tmp/mirage-chrome-profile about:blank &

# 4) 截取浅色中文 9 页 + 写入合成演示数据（Demo 订阅/备用节点/审计/手动同步）
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=light SHOT_SEED=1 \
  SHOT_OVERVIEW_HEIGHT=1420 node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
# 深色：SHOT_THEME=dark SHOT_ONLY=overview,connections,config,settings SHOT_OVERVIEW_HEIGHT=1420
# 英文：WEB_LOCALE=en SHOT_THEME=light SHOT_ONLY=overview,settings SHOT_OVERVIEW_HEIGHT=1420
# 移动：SHOT_ONLY=overview,connections,settings，宽高 390 844
```

- 环境变量：`WEB_LOCALE=zh|en`、`SHOT_THEME=light|dark|auto`、`SHOT_ACCENT=orange|blue|green|violet`、`SHOT_PREFIX`、`SHOT_ONLY`（逗号分隔 tab）、`SHOT_OVERVIEW_HEIGHT`（总览单独高度）、`SHOT_SEED=1`（通过 mock API 写入合成订阅/审计/手动同步；可重复执行）、`SHOT_MODE=login`（只截登录页）、`SHOT_DIALOG=import`（导入备份对话框）、`SHOT_STRICT=1`（console 错误/横向溢出即失败）。
- `SHOT_SEED` 写入的内容：`Demo 订阅`（3 个 `*.example.com` 合成节点）、`备用节点`（1 个合成节点）、DNS 缓存清理 / 运行时 PATCH / 代理切换 / 手动同步的审计记录；`示例订阅` 为 mock 内置的合成订阅（含 21.25 GB / 100 GB 用量与 20 天到期示例）。
- 登录页截图：另起启用鉴权的临时实例（`auth.enabled=true` + 临时 `users.yaml`，argon2id 哈希由 `mirage serve --hash-password` 生成），再执行 `SHOT_MODE=login node scripts/ui-shots.mjs http://127.0.0.1:18098 <out-dir> 1440 1000`。生产中请通过 HTTPS 访问。
- 截图脚本会记录每页浏览器 JS 堆与横向溢出；`SHOT_STRICT=1` 下本次 19 张采集结果：**console 错误/警告 0、横向溢出 0**，24 连接演示数据下 JS 堆 3.4–4.4 MiB。
- **500 连接浏览器堆**：另起 `--mock-connections 500` 的 mock 实例（端口 18101），CDP `Runtime.getHeapUsage` 读数：总览 **4800 KiB（≈4.7 MiB）**、连接页 **4453 KiB（≈4.3 MiB）**；连接页虚拟列表仅渲染 **19 行**（数据 500 条）、无横向溢出，低于 25MB 预算。5000 连接复测仍需目标机执行，见 [perf-report.md](../perf-report.md) 与 AGENTS §11。

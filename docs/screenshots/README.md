# Mirage 面板截图（当前 UI）

> 采集日期：2026-12-15；二进制：提交 `0.3.4-dev`（含 2026-12-15 的登录页/图标修复）；分辨率：桌面 1440×1100、移动端 390×844（1× DPR）。
> 全部截图来自 **mock 内核**（`mirage serve --mock-core`）与合成数据：节点服务器使用 `*.example.com`、UUID 全零、临时目录中的示例 `state.json`。**不含真实订阅、节点凭据或生产数据**。
> 旧的分阶段验收截图（sprint/p8–p14/o1–o4/xray）已作为往期残留清理；历史验收结论保留在 [plan.md](../plan.md) 与各版本发布说明中。

## 1. 桌面端 · 浅色 · 中文（1440×1100）

| 文件 | 页面 | 说明 |
|---|---|---|
| [panel-overview.png](panel-overview.png) | 总览 | 内核状态条、指标卡、同步器状态卡（示例 state）、实时流量/内存/连接/协议分布/热门代理/规则命中/出口延迟 |
| [panel-connections.png](panel-connections.png) | 连接 | 搜索、排序（默认/流量/时长）、批量关闭、CSV 导出、连接详情 |
| [panel-traffic.png](panel-traffic.png) | 流量 | 实时与累计流量、采样数、连接/内存趋势 |
| [panel-proxies.png](panel-proxies.png) | 代理 | 分组/节点列表、切换、单节点/分组测速、Provider 列表与详情/更新/健康检查 |
| [panel-subscriptions.png](panel-subscriptions.png) | 订阅 | 远程/手动档案、内置订阅 token、用量与到期条、复制、节点管理、导入/导出、全局导出 |
| [panel-rules.png](panel-rules.png) | 规则 | 规则列表、命中统计、临时启停、排序 |
| [panel-logs.png](panel-logs.png) | 日志 | 级别过滤、搜索、暂停/清空、自动滚动、CSV 导出 |
| [panel-config.png](panel-config.png) | 配置 | 运行时设置表单、规则 Provider、缓存清理、live 原文编辑与校验/diff/应用、配置备份历史 |
| [panel-settings.png](panel-settings.png) | 设置 | 主题/强调色/语言、DNS 查询测试、备份与恢复、操作审计、关于 |
| [panel-login.png](panel-login.png) | 登录 | `auth.enabled=true` 时的登录页（含 TOTP 输入框） |

## 2. 桌面端 · 深色（中文，1440×1100）

[总览](panel-dark-overview.png) · [连接](panel-dark-connections.png) · [配置](panel-dark-config.png) · [设置](panel-dark-settings.png)

## 3. 移动端（中文，390×844）

[总览](panel-mobile-overview.png) · [连接](panel-mobile-connections.png) · [设置](panel-mobile-settings.png)

## 4. 英文界面（浅色，1440×1100）

[总览](panel-en-overview.png) · [设置](panel-en-settings.png)

## 5. 复现方法

```bash
# 1) 启动 mock 面板（默认只监听本机；--mock-connections 可调连接数）
./mirage serve --mock-core --mock-connections 24 --listen 127.0.0.1:18099

# 2) 启动无头 Chromium 并开启 CDP
chromium --headless=new --no-sandbox --remote-debugging-port=9333 \
  --user-data-dir=/tmp/mirage-chrome-profile about:blank &

# 3) 截图（脚本会遍历 9 个 tab 并记录浏览器 JS 堆）
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=light \
  node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=dark SHOT_PREFIX=panel-dark- \
  node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
```

- 环境变量：`WEB_LOCALE=zh|en`（语言）、`SHOT_THEME=light|dark|auto`（主题）、`SHOT_ACCENT=orange|blue|green|violet`（强调色）、`SHOT_PREFIX`（文件名前缀）。
- 更完整的演示数据（订阅档案、同步状态、写操作审计）通过 mock API 写入：`POST /api/v1/profiles`、`PUT /api/v1/proxies/{name}`、`PATCH /api/v1/configs`、`POST /api/v1/cache/dns/flush`、`POST /api/v1/sync/run`；`sync.state_dir` 指向临时目录中的合成 `state.json`。
- 登录页截图需要启用鉴权的临时 panel 配置（`auth.enabled=true` + 临时用户文件）；生产中请通过 HTTPS 访问。

# Mirage

Mirage 是一个「面板 + 同步器」统一项目：`mirage sync` 把 Clash YAML、base64/明文节点 URI、单节点 URI 或 `source.nodes` 安全同步成本机 mihomo 配置；`mirage serve` 提供自研轻量管理面板（原生 HTTPS、内置定时同步、代理/订阅/规则管理）。同一个静态二进制、同一套安全下发流水线；面板是唯一可选的常驻服务。

- 仓库：<https://github.com/cmsolcn/Mirage> · 许可证：[MIT](LICENSE) · 平台：Linux + systemd（amd64 / arm64）
- 当前生产：`0.3.4-dev`（commit `5159466`，linux/amd64；2026-12-15 16:52 部署）；最新正式 tag `v0.2.2`，`v0.3.0` 为发布候选（尚未打 tag）

## 能力

- **同步器**：订阅拉取 → 格式规范化 → overlay 合并 → 节点补丁 → L1 + `mihomo -t` → 原子写 → 热重载 → 探测 → 失败回滚 `last-good`；「失败不炸线」、幂等 no-op。
- **通用格式（D17）**：Clash YAML 原字节透传；base64/明文 URI 列表或单 URI；`source.nodes` 内联节点；支持 `ss`、`vless`（含 Reality）、`vmess`、`trojan`、`hysteria2/hy2`、`tuic`、`socks5`；确定命名/去重，上限 5000 节点 / 8MiB，错误只含行号/协议/字段名、不回显凭据。
- **面板**：总览、连接、流量、代理、订阅、规则、日志、配置、设置 9 页；左侧分组导航 + 顶栏面包屑/⌘K 命令面板/移动抽屉；Kumo 风格图表；明/暗/跟随系统、4 强调色、中/英文；登录 + 会话/CSRF/TOTP/限流；低内存预算（5000 连接 mock 各页堆 2.0–4.3MiB）。
- **简化部署（D18）**：原生 HTTPS（TLS 1.2+/HTTP2、证书失败退出 78）、内置 `sync.auto_interval`（标准 30m）、两个常驻服务（`mirage-kernel` + `mirage-panel`）——无需 nginx 与 sync timer。
- **安全**：配置下发走 L1 + 内核原生校验 + diff + 原子写 + 重载/探测 + 失败回滚（D15）；订阅拉取始终校验证书；错误/日志/审计/导出脱敏；管理员密码 argon2id；默认仅 loopback，对外必须 HTTPS + 鉴权。

## 快速开始

```bash
git clone https://github.com/cmsolcn/Mirage.git && cd Mirage

# 一条命令安装（自动构建/发现/下载校验 mihomo+geodata/自签 TLS/两服务/健康检查）
sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<密码>']

# 卸载（默认清理 /home/Mirage、units、软链；见下）
sudo ./scripts/install.sh --uninstall
```

一条命令默认：`--panel --enable --init --tls` 自签、监听 `0.0.0.0:8443`、内置 30m 同步、`--no-tun`；自动定位/构建 `mirage`，自动发现/下载并校验 **mihomo v1.19.34**（SHA256 + gzip + 版本）与 `Country.mmdb`（失败仅警告）；未传密码且无用户文件时随机生成并只打印一次；已有配置/证书/用户不覆盖。需要 TUN 加 `--with-tun`；仅同步器用 `--sync-only`；离线用 `--mihomo-bin/--geodata --no-download`。旧完整旗标仍兼容。

## 面板访问与日常操作

- **访问**：`https://<host>:8443/`（自签证书首次需手动信任/继续访问），用户名 `admin`，密码为安装时 `--admin-password` 或输出的随机密码。
- **服务**：`systemctl status mirage-kernel mirage-panel`；日志 `journalctl -u mirage-kernel -u mirage-panel -f`；探活 `curl -sk https://127.0.0.1:8443/healthz`。
- **总览**：KPI（含「内核内存」：mihomo 内核进程 RSS，约 58.5–73MB，当前约 58.5MB；不含面板，面板约 15–28MB、当前约 17MB）、同步器状态、缩小的实时流量图、连接数趋势、网络类型/热门代理/规则命中/出口延迟；**快捷切换卡**可直接切换代理模式（规则/全局/直连）与 PROXY 节点（当前 PROXY 可选 9 项：7 个真实节点 + 自动 + DIRECT；自动组 7 个真实节点）。内核内存趋势图/内存 SSE 已移除（仅保留 KPI）。
- **代理**：分组卡显示当前选择与最终出口；节点表只显示真实节点（隐藏 GLOBAL 与 DIRECT/REJECT/PASS/COMPATIBLE 等内置伪节点）；selector 组可切换/「使用」，自动组只读；支持搜索、收藏、排序、多选、并发批量测速、详情与 Provider 管理。
- **订阅**：新建来源支持「远程订阅 / 手动导入·节点 URI」；工具栏「导入节点」可粘贴单条或多条 URI；支持筛选/排序、远程批量刷新、用量/到期、节点类型分布、虚拟化节点管理（全选/批量删除/导入导出）、复制订阅链接与整包备份恢复。单条节点 URI 也可直接在节点管理导入。**导入节点/手动档案会自动应用到内核**（手动档案全部节点 + 远程档案导入节点；删除/刷新自动回收、重名跳过；导入/删除后自动触发同步，失败不炸线）。生产已验证：旧手动档案 B 的 1 个导入节点自动并入，订阅 6 节点 + 1 = **7 个真实节点**；临时手动档案创建后同步 8 节点、删除后回到 7。
- **规则**：搜索/状态/类型筛选、排序、命中条形图、详情与复制 payload、批量启停（一次 `PATCH /api/v1/rules/disable` map）、规则 Provider 更新。

## 工作方式

- `mirage sync`（oneshot）读取 `sources.yaml` → 拉取/规范化 → 与 `overlay.yaml` 合并 → 应用 `patches.yaml` → L1 校验 → `mihomo -t` → 原子写入 live → 热重载 → 探测；任何一步失败都不替换 live（必要时回滚 `last-good`）。
- `mirage serve` 常驻：对 mihomo 只开一条 SSE 上游流（traffic/connections/logs/memory），前端通过同源 `/api/v1/*` 读取；内置调度按 `sync.auto_interval` 触发 `mirage sync`（与手动触发互斥）。
- 面板写操作（节点导入、配置 apply、规则启停、订阅刷新等）走鉴权 + CSRF + 审计；配置下发必须经 D15 流水线，不允许绕过内核校验直接写 live。面板额外节点写入 `/home/Mirage/state/panel-extra-nodes.yaml`，由同步器按 `source.extra_proxies_file` 合并进内核配置（按名去重；文件损坏/失败返回 69、不动 live）。

## 订阅/节点格式

`sources.yaml` 的 `source.url` 可为订阅 URL 或单个节点 URI；`source.nodes` 为节点 URI 列表（与 url 结果合并追加；仅 nodes 或 url 为节点 URI 时跳过 HTTP 拉取）。订阅正文自动识别：

- Clash YAML（原字节透传）
- base64 URI 列表（标准/URL-safe、有/无 padding、含换行）
- 明文 URI 列表或单个 URI

支持协议：`ss`（legacy/SIP002/明文、obfs、v2ray-plugin）、`vless`（tls/reality/none；tcp/ws/grpc/http/h2）、`vmess`、`trojan`、`hysteria2/hy2`、`tuic`、`socks5`。不支持的协议/参数按行报错或警告，不回显 URI/凭据；`allowInsecure` 仅作用于该节点并产生警告。面板写路径（远程/手动/节点导入/备份）会统一规范化为 Clash YAML。

配置文件（`/home/Mirage/config/` 或开发用 `deploy/`）：
- `sources.yaml`：订阅源/节点；`overlay.yaml`：DNS、分组、规则等；`patches.yaml`：节点补丁；`panel.yaml`：面板/内核/同步/TLS/鉴权；`panel-users.yaml`：argon2id 用户与可选 TOTP。

## 生产布局（自包含 `/home/Mirage`）

`/code/tools/Mirage` 仅为开发仓库；生产安装自包含在 `/home/Mirage`，不再使用 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`。

| 路径 | 内容 |
|---|---|
| `/home/Mirage/bin/{mirage,mihomo}` | 面板/同步二进制与 mihomo 内核；升级前可在此保留回滚备份 |
| `/home/Mirage/config/` | `sources.yaml`、`overlay.yaml`、`patches.yaml`、`panel.yaml`、`panel-users.yaml`（0600）、`tls/panel.{crt,key}` |
| `/home/Mirage/mihomo/` | `config.yaml`（live）、`Country.mmdb`、`cache.db` 与内核工作目录 |
| `/home/Mirage/state/` | `state.json`、`last-good.yaml`、`lock`、`panel-history/`（下发审计/备份）、`panel-profiles/`（订阅档案）、`panel-extra-nodes.yaml` + `panel-extra-manifest.json`（面板额外节点） |
| `/home/Mirage/backup/` | 回滚备份与迁移快照（当前 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、`pre-home-migration-20261215-1628.tar.gz`）；升级覆盖旧 mirage 前自动备份 |
| `/usr/local/bin/{mirage,mihomo}` | 指向 `/home/Mirage/bin/` 的软链 |
| `/etc/systemd/system/` | `mirage-kernel.service` + `mirage-panel.service`（仅两服务；无 nginx、无 sync timer） |
| 端口/日志 | `0.0.0.0:8443`（原生 HTTPS）、`127.0.0.1:7891`（mixed）、`127.0.0.1:9091`（controller）；日志 journald |

卸载：`sudo ./scripts/install.sh --uninstall` 默认停止/禁用并删除两服务 units 与软链、`/home/Mirage` 全部（含 `backup/`）；`--keep-data` 保留 `config/`、`mihomo/`、`state/` 与 `bin/mihomo`（仍移除 `bin/mirage`、`backup/`、units、软链）。注意：默认卸载会删除 `/usr/local/bin/mihomo` 软链与其指向的内核及全部数据/凭据；需要保留先用 `--keep-data` 或先复制到安全位置。旧 www/nginx 布局归档与 `/root` 旧备份已清理；迁移快照与回滚备份在 `/home/Mirage/backup/`，升级/回滚前请自行再备份。

## 开发

```bash
cd /code/tools/Mirage
make web-build && make build   # 构建前端并内嵌，产出静态二进制（Xray 变体：make build-xray BIN=mirage-xray）
make check            # build + vet + test + gofmt
make web-check        # tsc + vite build + gzip 预算（JS≤120KB / CSS≤15KB；当前 94.3/14.6KB）
cd web && npm test    # vitest（10 文件 52 passed）
```

Go 1.24+；Node（仅构建前端）v24 / npm 11；真实 E2E/性能/截图脚本见 `scripts/`。**不要**在生产目录跑开发构建；生产更新用发布产物或 `/home/Mirage/bin` 原子替换。

## 文档

| 文档 | 内容 |
|---|---|
| [docs/design.md](docs/design.md) | 架构与行为事实来源、D1–D18、配置/格式/TLS/退出码、面板与部署设计 |
| [docs/ops-runbook.md](docs/ops-runbook.md) | 运维手册：`/home/Mirage` 布局、证书、升级/卸载/回滚、排障、安全 |
| [docs/runtime-architecture.md](docs/runtime-architecture.md) | 运行态：服务拓扑、模块、权限、当前实例快照 |
| [docs/panel-ui.md](docs/panel-ui.md) | 面板 UI 规范（壳层/页面/交互/内存策略） |
| [docs/perf-report.md](docs/perf-report.md) | 性能与内存报告（浏览器堆、面板 RSS、mihomo 内核内存） |
| [docs/security-totp.md](docs/security-totp.md) | 面板 TOTP 启用指南 |
| [docs/screenshots/README.md](docs/screenshots/README.md) | 当前 19 张 UI 截图索引与合成数据/复现说明 |
| [AGENTS.md](AGENTS.md)、[CHANGELOG.md](CHANGELOG.md) | 协作公约；版本变更记录 |

历史发布说明/清单、路线图、功能对照与调研记录已随文档精简删除（25 → 10 个 MD），需要追溯请查 git 历史。

## License

[MIT](LICENSE)

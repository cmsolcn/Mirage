# Mirage

[![CI](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml/badge.svg)](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml)

把 **3x-ui 订阅**安全地同步成本机 **mihomo 配置**的编排器。

> 状态：**v0.1.0 候选**（M0–M8 功能完成；本地测试、假环境全链路与错误码矩阵已验证），待目标 VPS（Debian 12 arm64）真机验收后打 `v0.1.0` tag。
> **2026-12-14 起进入阶段二（v0.2，开发中）**：Mirage 重构为「**面板 + 同步器**」统一项目，新增 `mirage serve` 自研轻量面板（mihomo + Xray），不再依赖 metacubexd。
> 阶段二进度：**P8–P14 与 O1–O4 完成 / v0.3.0 发布候选**（mihomo+Xray 面板、订阅档案与节点管理、配置安全下发、鉴权/CSRF/TOTP、性能专项；O1 同步器状态与手动同步、O2 4 强调色主题、O3 hash 路由/未保存守卫/快捷键/导出、O4 订阅复制/全局节点导出/操作审计；v0.2.2 已发布；`v0.3.0` 待用户确认后打 tag；24h soak 与真机验收作为发布后验证回填）。
> 仓库：<https://github.com/cmsolcn/Mirage>；设计事实来源见 [docs/design.md](docs/design.md)，开发计划与发布 gate 见 [docs/plan.md](docs/plan.md)，面板调研记录见 [docs/panel-v2-proposal.md](docs/panel-v2-proposal.md)，运行态（服务/端口/模块/排障）见 [docs/runtime-architecture.md](docs/runtime-architecture.md)，运维手册（升级/回滚/故障/凭据轮换）见 [docs/ops-runbook.md](docs/ops-runbook.md)，优化排期见 [docs/optimization-roadmap.md](docs/optimization-roadmap.md)，MetaCubeXD 功能对照见 [docs/panel-parity.md](docs/panel-parity.md)。

**同步器** `mirage sync` 是 oneshot CLI，由 systemd timer 周期触发，固定流水线：

```
3x-ui 订阅 → overlay 深合并 → 节点补丁 → 本地 L1 校验 → mihomo -t 内核校验
          → 原子写入 → controller 热重载 → 探测 → 失败自动回滚 last-good
```

它**不重写**订阅转换器、内核协议栈与节点协议生成。
节点协议与订阅生成交给 3x-ui，TUN/DNS/分流交给 mihomo；同步器只补"安全下发"这一层。

**阶段二（v0.2，发布准备中）**：新增 `mirage serve` 自研面板——SolidJS 轻量前端 + Go 单二进制、内嵌静态资源、SSE 单上游流、低内存预算；支持 mihomo 与 Xray。面板与同步器共享模型/校验/状态，**不再依赖 metacubexd/zashboard**。架构与里程碑见 [docs/design.md §16](docs/design.md)、[docs/plan.md §11](docs/plan.md)。

## 核心保障

- **失败不炸线**：未通过 `mihomo -t` 的配置绝不落到 live 路径；重载/探测失败自动回滚 `last-good`；回滚也失败时退出码 70 并要求人工介入。
- **幂等**：同输入两次渲染字节一致（sha256 相同且 controller 健康时为 no-op，不重载、不更新 last-good）。
- **跟随上游**：订阅输出原样透传，字段缺失才用 `patches.yaml` 补齐（Reality 等）。
- **sync 零常驻**：`sync/init/status/rollback` 不监听端口、不建数据库、不开守护循环；常驻仅来自可选的阶段二面板进程。

## 环境要求

- Linux + systemd（amd64 / arm64）。目标 VPS：**Debian 12 arm64**（用户确认）；开发与假环境验收：Debian 13 amd64；
- root 安装；
- Go 1.24+（**仅从源码构建时需要**；发布二进制无运行时依赖）；
- [mihomo](https://github.com/MetaCubeX/mihomo)（`mihomo -t` 与 `PUT /configs` 可用，建议 ≥ v1.19）；
- 3x-ui 面板与订阅地址（`/mihomo/<sub-id>`，需在面板开启 Clash 订阅）。

## 安装（从源码）

```bash
git clone https://github.com/cmsolcn/Mirage.git Mirage && cd Mirage
make build                      # 生成静态二进制 ./mirage
sudo scripts/install.sh --init --url 'https://panel.example.com:2096/mihomo/SUBID' --enable
```

`install.sh` 会：安装二进制到 `/opt/mirage/mirage` 并创建 `/usr/local/bin/mirage` 软链；创建 `/etc/mirage`(0700)、`/var/lib/mirage`(0700)、`/etc/mihomo`(0750)；安装 `mirage-sync.service`/`.timer`；（未用 `--init` 时）放置 `deploy/patches.example.yaml`；`--init` 由 `mirage init` 生成三个输入文件（0600）；`--enable` 启用 timer（也可稍后手动 `systemctl enable --now mirage-sync.timer`）。

`mirage init` 生成的 `sources.yaml` 默认 `mihomo.config_path=/etc/mihomo/config.yaml`、`state.dir=/var/lib/mirage`；
`overlay.yaml` 默认 `mixed-port: 7890`、`external-controller: 127.0.0.1:9090` 与随机 `secret`。

### Debian 12 arm64 提示

- mihomo 选择 `mihomo-linux-arm64-compatible` 发布包（≥ v1.19），放到 `/usr/local/bin/mihomo` 并 `chmod +x`；
- TUN 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `/dev/net/tun`，见 [deploy/mihomo.service.example](deploy/mihomo.service.example)；
- 精简系统先装常用工具（`apt-get install -y curl ca-certificates make tar`），`scripts/e2e-real.sh` 需要 `curl` 与 `make`；
- 规则含 `GEOIP` 时依赖 geodata（`Country.mmdb`/`geoip.metadb`）：在线环境首次运行会自动下载，离线请预置，或先删除 GEOIP 规则；
- 同步周期固定 30 分钟；timer 在开机 45s 后首次触发（`Persistent=true` 会补跑错过的触发）。

**手动安装**（不用脚本）：

1. `sudo install -D -m 0755 ./mirage /opt/mirage/mirage`
2. `sudo ln -sfn /opt/mirage/mirage /usr/local/bin/mirage`（创建命令入口）
3. `sudo mkdir -p /etc/mirage && sudo chmod 700 /etc/mirage`，然后 `sudo mirage init --url ...`
4. `sudo install -m 0644 deploy/mirage-sync.service deploy/mirage-sync.timer /etc/systemd/system/`，`sudo systemctl daemon-reload`
5. 按 [deploy/mihomo.service.example](deploy/mihomo.service.example) 配置 mihomo 的 systemd unit（TUN 需 `CAP_NET_ADMIN`/`DeviceAllow=/dev/net/tun`）。

## 快速开始

```bash
# 1. 检查输入（注意 sources.yaml 权限 0600，不要提交到版本库）
sudo vi /etc/mirage/sources.yaml   /etc/mirage/overlay.yaml

# 2. 预览合并后的候选配置：不写 live、不重载
mirage sync --dir /etc/mirage --dry-run

# 3. 首次写入 + mihomo 启动（mihomo unit 的 ExecStartPre 也会做这一步）
sudo systemctl start mihomo
sudo mirage sync --dir /etc/mirage

# 4. 查看状态；开启 30 分钟定时同步
mirage status --dir /etc/mirage
sudo systemctl enable --now mirage-sync.timer
```

## 配置说明

`/etc/mirage/` 下三个文件（均由 `mirage init` 生成，`0600`）：

| 文件 | 作用 | 关键点 |
|---|---|---|
| `sources.yaml` | 订阅来源与运行时设置 | 严格 schema；支持 `url` 或 `panel_url`+`sub_id`；`http` 仅回环地址或显式 `allow_insecure_http` |
| `overlay.yaml` | 覆盖层（运行配置/分组/规则） | map 递归合并、数组整体替换；禁止写 `proxies`/`proxy-providers`；支持 `prepend-rules`/`append-rules` 等指令；`"*"`/`$ALL`/`[]` 占位展开全部节点 |
| `patches.yaml` | 节点字段补丁（可选） | `match`（点路径 + 正则/精确值，AND）+ `set`/`delete`；`3x-ui` 输出齐全时可留空 |

- **mihomo 工作目录**：live config 必须位于 `mihomo -d <dir>` 目录内（默认 `/etc/mihomo/config.yaml`），否则 `PUT /configs` 会因 SAFE_PATHS 拒绝。
- **`overlay.yaml` 至少要包含** `mixed-port`、`external-controller`、`secret`（Mirage 靠它们重载/探测）以及 `tun`/`dns`/分组等运行配置。
- 示例见 [deploy/sources.example.yaml](deploy/sources.example.yaml)、[deploy/overlay.example.yaml](deploy/overlay.example.yaml)、[deploy/patches.example.yaml](deploy/patches.example.yaml)。

## 日常运维

| 命令 | 用途 |
|---|---|
| `mirage sync --dir /etc/mirage` | 手动同步（timer 调用的同一条命令） |
| `mirage sync --dry-run [--output FILE]` | 预览候选配置，不写 live、不重载 |
| `mirage sync --no-reload` | 只写 live 不重载（适合 mihomo 停止/首装；成功会置 `reload_pending`） |
| `mirage sync --force` | 跳过 no-op，强制校验+重载 |
| `mirage status [--json]` | 最近状态、controller 在线情况、订阅节点数 |
| `mirage rollback` | 手工恢复 `last-good` 并重载 |
| `journalctl -u mirage-sync.service` | 查看同步日志（固定摘要行 `sync ok: N proxies, sha=…, reloaded`） |

退出码：`0` 成功/no-op；`64` 参数错误；`65` 本地输入错误；`69` 订阅源不可用；`70` 内部错误或回滚失败（需人工）；`71` 环境问题（如找不到 mihomo）；`74` 本地读写失败；`75` 临时失败/已回滚（systemd 视为成功）；`78` 候选配置被校验拒绝、live 未改动。

## 故障排查

| 现象 | 处理 |
|---|---|
| 退出 69 / 401、403 | 检查 `sub-id` 是否有效、面板是否开启 Clash 订阅；不要与手机复用同一 sub（HWID 超限可能返回"能连但不可用"的配置） |
| 退出 75，日志"controller 不可达" | 确认 mihomo 在跑、`external-controller` 地址与 `overlay.yaml` 一致、`secret` 正确；live 已被回滚到 last-good |
| 退出 78，日志含 `test failed` | 候选配置被 `mihomo -t` 拒绝；按日志修正 overlay/patches；live 未改动 |
| `mihomo -t` 超时，日志含 `Can't find MMDB, start download` | 规则含 `GEOIP` 但缺少 geodata，mihomo 正尝试联网下载：在 mihomo `-d` 目录放置 `Country.mmdb`/`geoip.metadb`（或 `--geodata` 给 `scripts/e2e-real.sh`），离线环境可删掉 GEOIP 规则 |
| 退出 71 | 找不到 mihomo：设置 `mihomo.binary` 或 `--mihomo /usr/local/bin/mihomo` |
| 日志"属组 mihomo 不存在" | 未安装 mihomo 的用户/组，属组设置被跳过；可创建组或忽略（文件仍为 0640） |
| 退出 70，日志"回滚失败，需要人工介入" | 按日志提示：`mirage status`、检查 `/var/lib/mirage/last-good.yaml`，必要时手工恢复 live 后 `systemctl restart mihomo` |
| TUN 不生效 | mihomo unit 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW`（或 root）与 `DeviceAllow=/dev/net/tun`；示例见 `deploy/mihomo.service.example` |
| 面板 401/403 | 401：未登录或会话过期，检查 `auth.enabled`、Cookie 名 `mirage_session` 与系统时间；403：缺少 `X-CSRF-Token` 或 Origin 不匹配（写操作必须由面板页面发起） |
| 面板 429 | 登录失败触发了限流（10 次/分钟）或锁定（5 次失败锁 5 分钟，重启服务复位） |
| 面板 501 | Xray 模式下连接/代理/规则/配置等能力受 gRPC API 限制（design §16.6），属预期降级 |
| 面板配置 apply 400/500 | 400：内容未通过 JSON 或 `xray run -test` 校验，live 未改动；500 + `rolled_back=true`：重载/探测失败已回滚，看 `panel-history/audit.jsonl` |
| 面板启动失败"auth.enabled=true 时必须配置 auth.file" | 先按上文生成用户文件并填写 `auth.file` 绝对路径（0600） |

## 安全

- `sources.yaml` 含 sub-id，`overlay.yaml` 含 controller `secret`：权限 0600、目录 0700，不要提交到版本库。
- 日志与错误信息对 URL/sub-id 做脱敏，`state.json` 不保存 secret。
- 建议为服务端单独创建 3x-ui client/sub，不与手机等设备复用。
- 面板：默认只监听 `127.0.0.1`；对外暴露必须启用 `auth`、走 HTTPS 反代并置 `cookie_secure: true`；panel 用户文件同样 0600，密码只存 argon2id 哈希。

## 面板（阶段二）

`mirage serve` 是自研轻量面板（SolidJS 前端内嵌在 Go 单二进制里，SSE 单上游流）。**构建时必须先 `make web-build` 再 `make build`**，否则二进制内嵌的是占位页。

```bash
make web-build                 # 构建前端（Node 仅构建期需要）
make build                     # 重新链接，把 web/dist 嵌入二进制

# 安装面板 unit（会播种 /etc/mirage/panel.yaml 示例，0600）
sudo scripts/install.sh --panel --enable
# Xray 能力变体（先 make build-xray BIN=mirage-xray）：安装 mirage-xray 为面板/同步器二进制
sudo scripts/install.sh --xray --panel --enable
sudo vi /etc/mirage/panel.yaml # 填 core.controller/secret、config.live_path 等

# 开启鉴权（面板对外暴露前必须；默认只监听 127.0.0.1:8081）
echo 'your-password' | sudo /opt/mirage/mirage serve --hash-password
sudo vi /etc/mirage/panel-users.yaml   # 0600：users: [{username: admin, password_hash: "<上一步输出>"}]
# 把 panel.yaml 的 auth.enabled 改为 true（可选 auth.totp: true + totp_secret）
sudo systemctl restart mirage-panel.service
curl -s http://127.0.0.1:8081/api/v1/auth/session   # 未登录返回 401 即正常
```

- 能力：mihomo 总览/连接/流量/代理/规则/日志/配置（校验+diff+原子写+重载+回滚+审计）；Xray 统计/标签流量/配置校验+应用+重启（注意：Xray-core v26.11.9 起需在核心配置开启 `policy.system.stats*` 四项开关，否则统计恒为 0）；交互操作只改内核运行态。
- 性能（P7）：5k 连接 + 10 SSE 实测 RSS 约 23–41MB、CPU ~8%、连接接口 p95 <10ms；首屏 JS gzip ≈42KB；`make perf` 可复现，详见 [docs/perf-report.md](docs/perf-report.md)。
- 截图（真实 Chromium 无头 + CDP，1440×1000）：[总览](docs/screenshots/panel-overview.png)、[连接](docs/screenshots/panel-connections.png)、[流量](docs/screenshots/panel-traffic.png)、[代理](docs/screenshots/panel-proxies.png)、[日志](docs/screenshots/panel-logs.png)、[配置](docs/screenshots/panel-config.png)、[登录页](docs/screenshots/panel-login.png)。
- 发布：最新版见 [docs/release-notes-v0.3.0.md](docs/release-notes-v0.3.0.md) 与 [docs/release-checklist-v0.3.0.md](docs/release-checklist-v0.3.0.md)（历史版本 v0.2.2/v0.2.1/v0.2.0）；`make release RELVER=0.3.0` 产出 `dist/`（不入库）。
- 订阅管理（P9–P12）：订阅档案（远程 URL / 手动内容）、内置订阅链接 `GET /sub/{token}`（无鉴权、token 即凭据）、节点管理与导入/导出、订阅用量与到期条（`Subscription-Userinfo`）、整包备份/恢复（仅档案，不含面板密钥/用户；merge/replace 两种导入模式）。
- 设置与运维工具（P13/P14/O5）：外观与语言、备份与恢复、DNS 查询测试（经内核 `/dns/query`，Xray 降级提示）、操作审计（O4）、关于/面板信息（`GET /api/v1/panel`）；运维步骤见 [docs/ops-runbook.md](docs/ops-runbook.md)（部署布局、健康检查、升级/回滚演练、故障处理、凭据轮换）。
- 安全（P6）：`auth.enabled=true` 后 API/SSE 全部需要登录；argon2id 密码、`HttpOnly; SameSite=Lax` 会话 Cookie、`X-CSRF-Token` 双校验、可选 TOTP、登录限流与 5 次失败锁定；未配置 `auth.file` 时拒绝启动（不静默降级）。默认仅监听本机，**对外请走 HTTPS 反代并置 `auth.cookie_secure: true`**。
- 开发模式：`./mirage serve --mock-core --listen 127.0.0.1:8081`（假内核，不需要 mihomo/panel.yaml）；`--hash-password` 从 stdin 读密码生成哈希。
- 预算与边界见 [docs/design.md §16](docs/design.md)、[docs/plan.md §11](docs/plan.md)。

- 同步器联动（O1）：`panel.yaml` 配 `sync.state_dir`（生产 `/home/Mirage/state`）后，总览显示最近一次 `mirage sync` 的结果、节点数、配置 SHA、待重载与错误；配 `sync.run_command`（固定 argv，首元素绝对路径）后可在总览手动「立即同步」。另提供免鉴权 `GET /healthz`（仅版本/时间）供反代或监控探活。
- 优化排期：见 [docs/optimization-roadmap.md](docs/optimization-roadmap.md)（UI/交互/功能/实用性四维，O1–O5）。
- 可修改能力（P8.6）：运行时设置（模式/日志级别/端口/监听地址/allow-lan/ipv6/TCP 并发/统一延迟，即改即生效、不落盘）、缓存清理、规则临时启停与 Provider 更新、分组/单节点测速、连接排序与批量关闭、配置安全下发与审计。
- 外观（P13/O2）：主题跟随系统/浅色/深色、4 种强调色（橙/蓝/绿/紫）、中/英文界面；偏好保存在浏览器 localStorage；设置页还提供备份恢复、DNS 查询测试与面板/内核信息。
- 订阅与审计（O4）：订阅卡片可「复制」（新 ID/内置订阅链接、名称加 ` (副本)`）；可「导出全部节点」（YAML/JSON，仅节点，不含订阅 URL/token/用量）；设置页「操作审计」列出最近写操作（连接关闭、切换节点、规则启停、运行时设置、订阅/配置/备份/同步等），不含请求体与凭据。
- 交互（O3）：tab 与地址栏联动（`#/connections` 等可直达/收藏/刷新保留）；连接/规则/代理/日志的筛选排序按浏览器记忆；配置编辑器有未保存修改时切换/刷新会确认，`Ctrl/Cmd+S` 触发校验，「应用并热重载」前展示 diff 预览；`/` 聚焦当前页搜索框；连接与日志可导出 CSV（UTF-8 BOM）。

## 卸载

```bash
sudo systemctl disable --now mirage-sync.timer mihomo.service
sudo scripts/install.sh --uninstall      # 删除 units 与 /opt/mirage 二进制；保留配置与状态
# 如不再需要：sudo rm -rf /etc/mirage /var/lib/mirage
```

## 开发与测试

```bash
make check     # build + vet + test + gofmt，提交前必须全绿
make web-check # 前端构建 + 首屏体积门禁
make build     # 生成 ./mirage（-ldflags 注入 version/commit/date；含内嵌前端时先 make web-build）
make release   # 发布产物：linux amd64/arm64 常规 + xray 变体 + SHA256SUMS（dist/ 不入库）
scripts/e2e-real.sh --url '<订阅URL>' --mihomo /path/to/mihomo   # 手动真机 E2E
```

测试只用合成数据与 `httptest`/stub 二进制，不访问真实面板、不启动真实 mihomo、不写 `/etc`（见 [AGENTS.md](AGENTS.md)）。
发布清单与真机验收步骤见 [docs/release-checklist.md](docs/release-checklist.md)；阶段二发布清单见 [docs/release-checklist-v0.3.0.md](docs/release-checklist-v0.3.0.md)（历史 v0.2.2/v0.2.1/v0.2.0）；运维手册见 [docs/ops-runbook.md](docs/ops-runbook.md)。

## 反馈与贡献

- Bug/需求：GitHub Issues <https://github.com/cmsolcn/Mirage/issues>
- 提交前请阅读 [AGENTS.md](AGENTS.md)（协作公约，含 CI 与安全红线），并保证 `make check` 全绿。

## 许可证

本项目采用 [MIT License](LICENSE)，Copyright (c) 2026 [cmsolcn](https://github.com/cmsolcn)。

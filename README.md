# Mirage

[![CI](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml/badge.svg)](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml)

**Mirage 是一个「面板 + 同步器」统一项目**：`mirage sync` 把 3x-ui 订阅安全同步成本机 mihomo 配置；`mirage serve` 提供自研轻量管理面板（支持 mihomo 与 Xray）。同一个静态二进制、同一套安全下发流水线；同步器仍是 oneshot，面板是唯一可选的常驻服务。

> 仓库：<https://github.com/cmsolcn/Mirage> · 许可证：[MIT](LICENSE) · 目标平台：Linux + systemd（amd64 / arm64）

## 版本与当前状态（2026-12-15）

| 项 | 当前事实 |
|---|---|
| 最新正式 tag | **`v0.2.2`**（2026-12-14，annotated tag；含同步器与面板 P0–P8.7） |
| 发布候选 | **`v0.3.0`**：v0.2.2 之后的 P9–P14 + O1–O5，**2026-12-15 收尾校验后的发布候选**；annotated tag 与 GitHub Release **待用户确认，尚未创建/发布** |
| 生产运行 | `/home/Mirage` 运行 `0.3.4-dev`（commit `ec5e061`，2026-12-15 升级并验证）；同 commit 的 `make release RELVER=0.3.0` 验证构建版本为 `0.3.0` |
| 回滚备份 | `/home/Mirage/bin/mirage-0.3.3.bak` = `0.3.3-dev`（commit `c5fe4bb`，上一运行版本） |
| `v0.1.0` | 未单独打 tag；同步器内容随 `v0.2.0` 一并交付 |
| 版本号约定 | `Makefile` 默认 `VERSION=0.3.4-dev`、`RELVER=0.3.0`；通过 `-ldflags -X` 注入。生产使用 main 上的开发版本号；发布产物用 `RELVER` 覆盖为 `0.3.0` |
| 发布文档 | [v0.3.0 发布说明](docs/release-notes-v0.3.0.md) · [v0.3.0 发布清单](docs/release-checklist-v0.3.0.md) · [CHANGELOG](CHANGELOG.md) |

- **`v0.3.0` 候选内容**：订阅档案与节点管理（P9）、全页面 UI 统一（P10）、订阅用量与到期（P11）、整包备份/恢复（P12）、设置页与面板信息（P13）、DNS 查询测试（P14）；同步器联动（O1）、主题与 UI 一致性（O2）、交互体验（O3）、功能补齐与写操作审计（O4）、运维手册与发布文档（O5）；以及 2026-12-15 收尾的登录页/图标/TLS 诊断/订阅间隔修复、xray 标签测试与 CI、OpenAPI 全量契约、文档与截图重写。
- **待用户确认 / 目标环境**：`v0.3.0` tag 与 GitHub Release；Debian 12 arm64 真机验收；24h soak；浏览器 JS 堆@5000 复测；生产初始管理员密码轮换/清理。详见 [AGENTS.md](AGENTS.md) 与 [发布清单](docs/release-checklist-v0.3.0.md)。
- **生产同步现状（2026-12-15）**：上游 3x-ui 面板的 TLS 证书已过期，定时同步以退出码 `69` 失败；Mirage 的 live 与 `last-good` 均未改动（`last_result=source-unavailable`、`reload_pending=false`），待上游续期后下一轮 timer 或手动同步自动恢复。这是上游证书问题，不是 Mirage 缺陷；处理见下文「故障排查」。

## 能力总览

### 同步器（Mirage Sync，`mirage sync`）

`mirage sync` 是 oneshot CLI，由 systemd timer 周期触发（固定 30 分钟），流水线固定：

```
3x-ui 订阅 → overlay 深合并 → 节点补丁 → 本地 L1 校验 → mihomo -t 内核校验
          → 原子写入 → controller 热重载 → 探测 → 失败自动回滚 last-good
```

- **失败不炸线**：未通过 `mihomo -t` 的配置绝不落到 live；重载/探测失败自动回滚 `last-good`；回滚也失败时退出码 `70` 并要求人工介入。
- **幂等与确定性**：同输入两次渲染字节一致；配置 sha 相同且 controller 健康时为 no-op（不重载、不更新 `last-good`）。
- **跟随上游**：订阅输出原样透传，字段缺失才用 `patches.yaml` 补齐（Reality 等）；不重写订阅转换器、内核协议栈与节点协议生成。
- **sync 零常驻**：`init/sync/status/rollback` 不监听端口、不建数据库、不开守护循环。
- **TLS 诊断（2026-12-15）**：证书过期 / 尚未生效 / 不受信任 / 主机名不匹配 / 其它无效分别给出可操作提示，全部按永久失败（`69`、不重试）处理，URL 仍脱敏。
- 支持 `--dry-run`、`--output`、`--no-reload`、`--force`、`--verbose`；完整退出码见下文。

### 面板（Mirage Panel，`mirage serve`，P0–P14 / O1–O5）

SolidJS + Vite + uPlot 前端内嵌进 Go 单二进制；SSE 单上游流、低内存预算；**不再依赖 metacubexd / zashboard**。

| 能力域 | 内容 | 里程碑 |
|---|---|---|
| 页签与体验 | 总览、连接、流量、代理、订阅、规则、日志、配置、设置 9 个页签 + 登录页；明/暗/跟随系统、4 种强调色、中/英文、移动端断点、键盘与读屏可访问性、加载骨架；hash 路由、筛选排序持久化、配置未保存守卫与应用前 diff 预览、`/` 与 `Ctrl/Cmd+S` 快捷键、连接/日志 CSV 导出 | P0–P2、P5、P10、O2、O3 |
| mihomo 运行态 | 总览指标与趋势、连接（搜索/排序/虚拟列表/详情/单条与批量关闭/CSV）、代理（分组与节点切换、单节点/分组测速、Provider 列表/详情/更新/健康检查）、规则（命中统计/排序/临时启停/Provider 更新）、日志（级别过滤/搜索/暂停/清空/自动滚动/CSV）、运行时设置（模式/日志级别/混合端口/监听地址/allow-lan/IPv6/TCP 并发/统一延迟，即时生效、不落盘）、FakeIP/DNS 缓存清理 | P2、P8.6、P8.7、O3 |
| 配置安全下发 | live 原文编辑 → L1 + 内核原生校验（`mihomo -t` / `xray run -test`）→ diff → 原子写 → 热重载/重启 → 探测 → 失败回滚 `last-good` + 审计；配置备份/历史。运行时设置表单（模式/日志级别/端口等）即时生效、不落盘、不走 D15；live 的结构化表单编辑未实现（见 design D15/§16.5） | P3 |
| Xray 适配 | gRPC 统计（inbound/outbound/user 标签聚合、内存、版本）、标签流量表、配置校验/下发/重启/回滚；连接/代理/规则/日志等无 API 能力以 `501` 明确降级；新版 Xray 需在核心配置开启 `policy.system.stats*` 才有统计 | P4、P8.7 |
| 鉴权与安全 | 单管理员 + 可选 TOTP、argon2id 密码、`HttpOnly; SameSite=Lax` 会话 Cookie、`X-CSRF-Token` + Origin 双校验、登录限流（10 次/分钟）与 5 次失败锁定 5 分钟；默认仅监听 `127.0.0.1` | P6 |
| 订阅档案与节点 | 远程/手动档案、节点增删与导入/导出、内置订阅链接 `GET /sub/{token}`、订阅复制、全局节点导出（仅节点）、用量/到期条（`Subscription-Userinfo`）、`Profile-Update-Interval` 落库、整包备份/恢复（仅档案；merge/replace） | P9、P11、P12、O4 |
| 设置与运维工具 | 主题/强调色/语言、备份与恢复、DNS 查询测试（经内核 `/dns/query`，Xray `501` 降级）、操作审计、关于/面板信息（`GET /api/v1/panel`） | P13、P14、O4、O5 |
| 同步器联动 | 总览「同步器状态」卡片、免鉴权 `GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`（固定 argv、不经 shell、带超时与并发锁）、`panel.yaml sync.*` | O1 |
| 写操作审计 | 17 类写操作的成功/失败记录（连接关闭、切节点、规则启停、运行时设置、Provider 更新/健康检查、缓存清理、订阅/节点变更、备份导入、配置应用、手动同步等）；内存 200 条 + `history_dir/actions.jsonl`，不含请求体与凭据 | O4 |
| 契约与运维 | `api/openapi.yaml` 全量 v0.3.0 契约（56 个操作 / 50 个 path / 69 个 schema）、[运维手册](docs/ops-runbook.md)、升级→回滚→再升级演练、发布说明与清单 | O5、2026-12-15 收尾 |

**能力边界**（按实际实现）：

- 面板中的交互操作（关连接、切节点、测速、规则临时启停、运行时设置等）只改内核运行态，内核重启后回到 live 配置；落盘改动必须走安全下发。
- 「配置」页编辑的是**当前 live 配置**；下一次 `mirage sync` 会按 `sources/overlay/patches` 重新渲染并覆盖 live。长期改动应写回输入层（或停用 sync）。
- Xray 模式仅开放「总览 / 流量 / 订阅 / 配置 / 设置」；连接、代理、规则、日志不可用（`501`），DNS 查询不可用（`501`），运行时设置与缓存清理不展示。
- 订阅管理（P9–P12）是独立的数据档案能力，不直接改 live；内置订阅链接可填入 `sources.yaml`，由 sync 流水线统一写入内核。
- 审计为单机轻量实现（无自动轮转/远程汇聚）；全局节点导出不提供一键回灌（用单档案导入或备份导入）。

## 环境要求

- Linux + systemd（amd64 / arm64）。目标 VPS 为 **Debian 12 arm64**（用户确认，真机验收待执行）；开发与沙箱验收在 Debian 13 amd64 完成，生产部署运行 linux/amd64。**真机验收结论不得由沙箱代替**，仍待用户执行。
- 标准安装需要 root；仅从源码构建时需要 Go 1.24+，构建前端时需要 Node（本机 Node v24 / npm 11，CI 使用 Node 22）。
- [mihomo](https://github.com/MetaCubeX/mihomo)（`mihomo -t` 与 `PUT /configs` 可用；已验证 v1.19.34）。Xray 能力需自行安装 xray-core 并使用 `-tags xray` 构建；本机未安装 xray-core，Xray 仅做过沙盒验证（Xray-core v26.11.9）。
- 3x-ui 面板与 Clash 订阅地址（形如 `https://panel.example.com:2096/mihomo/<sub-id>`，需在面板开启 Clash 订阅）。
- 截图复现需要 Chromium（CDP 模式）；Linux 无头环境可直接使用。

## 安装

### 标准安装（推荐：`/opt/mirage` + `/etc/mirage`）

```bash
git clone https://github.com/cmsolcn/Mirage.git Mirage && cd Mirage
make web-build && make build                    # 前端内嵌 + 静态二进制；Xray 变体用 make build-xray BIN=mirage-xray
sudo scripts/install.sh --init --url 'https://panel.example.com:2096/mihomo/SUBID' --panel
# 按需编辑 /etc/mirage/sources.yaml、overlay.yaml、panel.yaml（controller/secret、auth 等）
sudo scripts/install.sh --panel --enable        # 启用 mirage-panel.service 与 mirage-sync.timer
```

`scripts/install.sh` 会：安装二进制到 `/opt/mirage/mirage` 并创建 `/usr/local/bin/mirage` 软链；创建 `/etc/mirage`（0700）、`/var/lib/mirage`（0700）、`/etc/mihomo`（0750）；安装 `mirage-sync.service` / `.timer` 与 `mirage-panel.service` 模板（`--panel` 时播种 `/etc/mirage/panel.yaml`，0600）；`--init` 由 `mirage init` 生成三个输入文件（0600）；`--enable` 启用 timer 与面板。仓库模板默认以 root 运行；生产布局使用 `www` 用户与 `/home/Mirage` 路径（见下节）。

标准布局一览：

| 路径 | 内容 |
|---|---|
| `/opt/mirage/mirage` | 单二进制（sync + serve，含内嵌前端） |
| `/etc/mirage/{sources,overlay,patches}.yaml` | 同步输入（0600；`sources` 含 sub-id，`overlay` 含 controller secret） |
| `/etc/mirage/panel.yaml`、`panel-users.yaml` | 面板配置与用户（0600；用户文件仅存 argon2id 哈希与可选 TOTP 密钥） |
| `/etc/mihomo/config.yaml` | live 配置（0640 root:mihomo，位于 mihomo `-d` 工作目录内） |
| `/var/lib/mirage/` | `state.json`、`last-good.yaml`、`lock`（0700，0600） |
| `/var/lib/mirage/panel-history/`、`panel-profiles/` | 配置备份/审计（`audit.jsonl`、`actions.jsonl`）与订阅档案 |
| `deploy/` | systemd 模板（`mirage-sync.service/.timer`、`mirage-panel.service`、`mihomo.service.example`）与示例 YAML |

**启用面板鉴权（面板对外暴露前必须）**：

```bash
echo 'your-strong-password' | sudo /opt/mirage/mirage serve --hash-password
# 将输出写入 /etc/mirage/panel-users.yaml（0600）：
# users:
#   - username: admin
#     password_hash: "$argon2id$v=19$m=65536,t=3,p=2$..."
sudo vi /etc/mirage/panel.yaml     # auth.enabled: true；auth.file: /etc/mirage/panel-users.yaml；HTTPS 反代时 auth.cookie_secure: true
sudo systemctl restart mirage-panel.service
curl -s -o /dev/null -w '%{http_code}
' http://127.0.0.1:8081/api/v1/meta   # 401 即鉴权生效
```

- 默认只监听 `127.0.0.1:8081`；对外必须经 HTTPS 反代（nginx/Caddy 等）并启用 `auth` 与 `cookie_secure: true`。反代需对 `/api/v1/events` 关闭缓冲、透传 `Host`（含端口，否则 CSRF Origin 校验会 403）。
- 开启 TOTP 见 [docs/security-totp.md](docs/security-totp.md)。
- 也可以只装同步器（不装面板）：`make build` 后 `sudo scripts/install.sh --init --url '...' --enable`。不构建前端直接 `make build` 时内嵌的是占位页，仅影响面板 UI。

**手动安装**（不用脚本）：按上表创建目录与权限，`sudo install -D -m 0755 ./mirage /opt/mirage/mirage` 并软链到 `/usr/local/bin/mirage`；`sudo mirage init --url ...`；将 `deploy/mirage-sync.service`、`deploy/mirage-sync.timer`（以及面板用 `deploy/mirage-panel.service`）安装到 `/etc/systemd/system/` 并 `daemon-reload`；内核 unit 按 [deploy/mihomo.service.example](deploy/mihomo.service.example) 配置（TUN 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `DeviceAllow=/dev/net/tun`）。

### 生产布局（`/home/Mirage`，2026-12-15 现状）

生产实例是一个 **自定义布局**（`www` 用户），不使用 `/opt/mirage` 路径；仓库里的 `deploy/` 模板是标准安装模板。两者行为一致，但路径、unit 名与运行用户不同，排障时以生产实际为准：

| 项 | 生产位置 / 值 |
|---|---|
| 程序 | `/home/Mirage/bin/mirage`（0755，`www:www`）；内核 `/home/Mirage/bin/mihomo`（mihomo v1.19.34）；回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak` |
| 配置 | `/home/Mirage/config/{sources,overlay,patches,panel,panel-users}.yaml`（0600，`www:www`） |
| live 配置 | `/home/Mirage/mihomo/config.yaml`（0640）；`last-good` 在 `/home/Mirage/state/last-good.yaml` |
| 状态目录 | `/home/Mirage/state/`（`state.json`、`last-good.yaml`、`lock`） |
| 历史与档案 | `/home/Mirage/panel-history/`（`audit.jsonl`、`actions.jsonl`、备份）；`/home/Mirage/panel-profiles/`（当前为空） |
| 日志 | `/home/Mirage/logs/{mirage,mihomo,panel}.log` + journald |
| systemd units | `mirage-kernel.service`（内核，`Restart=always`）、`mirage-sync.service`（oneshot，`Requires=mirage-kernel.service`，`SuccessExitStatus=0 75`）、`mirage-sync.timer`（`OnBootSec=45s`、`OnUnitActiveSec=30min`、`Persistent=true`）、`mirage-panel.service`（`ExecStart=/home/Mirage/bin/mirage serve --panel-config /home/Mirage/config/panel.yaml`，**已移除 `--pprof`**）、`mirage-dashboard.service`（nginx TLS 反代） |
| 监听端口 | `127.0.0.1:7891`（mihomo mixed）、`127.0.0.1:9091`（controller）、`127.0.0.1:8081`（面板）、`0.0.0.0:8443`（nginx TLS）；**6060 不再监听**（生产未启用 pprof）；80/443 属其它站点，不属于 Mirage |
| TLS 入口 | `/home/Mirage/tls/mirage.{crt,key}`（自签）→ nginx `:8443` → 面板 `:8081`；`/ui` 与 `/ui/` 302 到 `/`（旧 MetaCubeXD 已下线） |
| 运行版本 | `mirage 0.3.4-dev`（commit `ec5e061`，built 2026-12-15T02:55:38Z，linux/amd64，plain 构建含内嵌前端）；`mihomo v1.19.34`；`nginx 1.30.6` |
| 已验证项 | 四服务 active（panel/kernel/dashboard/timer）；`/healthz` 200；`/` 经 8443 返回 200；未登录 `/api/v1/meta` 401；真实 Chromium 登录成功、9 个 tab 可切换、无错误横幅 |

- 生产 `panel.yaml` 关键项（不含密钥）：`listen=127.0.0.1:8081`、`core.kind=mihomo`、`config.live_path=/home/Mirage/mihomo/config.yaml`、`config.history_dir=/home/Mirage/panel-history`、`profiles.dir=/home/Mirage/panel-profiles`、`auth.enabled=true`（单用户 `admin`，TOTP 关闭，`cookie_secure=true`）、`sync.state_dir=/home/Mirage/state`、`sync.run_command`（固定 argv 手动同步）、`sync.timeout=120s`。
- 生产机的 `README-DEPLOY.md`、`README-PANEL.md`、`CHANGELOG.md` 等是**非 git 部署文档**，不在本仓库范围内、本轮未修改；systemd 化后部分内容可能滞后，以本仓库 [docs/ops-runbook.md](docs/ops-runbook.md) 与 [docs/runtime-architecture.md](docs/runtime-architecture.md) 为准。
- 升级/回滚与生产命令见 [docs/ops-runbook.md](docs/ops-runbook.md)、[v0.3.0 发布说明](docs/release-notes-v0.3.0.md) 与 [发布清单](docs/release-checklist-v0.3.0.md)。

### Debian 12 arm64 提示

- mihomo 选择 `mihomo-linux-arm64-compatible` 发布包（≥ v1.19），放到 `/usr/local/bin/mihomo` 并 `chmod +x`；或按生产布局放到 `/home/Mirage/bin/mihomo`。
- TUN 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `/dev/net/tun`，见 [deploy/mihomo.service.example](deploy/mihomo.service.example)。
- 精简系统先装常用工具（`apt-get install -y curl ca-certificates make tar`）；`scripts/e2e-real.sh` 需要 `curl` 与 `make`，`make release` 需要 Go 与 Node。
- 规则含 `GEOIP` 时依赖 geodata（`Country.mmdb`/`geoip.metadb`）：在线环境首次运行会自动下载，离线请预置，或先删除 GEOIP 规则（`scripts/e2e-real.sh` 支持 `--geodata`）。
- timer 在开机 45s 后首次触发，之后每 30 分钟一次；`Persistent=true` 会补跑错过的触发。
- 真机验收由用户执行并回填；本地 2026-12-15 的真实内核 E2E 是沙箱演练（TUN 未启用），不等同于真机验收。

### 卸载

```bash
sudo systemctl disable --now mirage-sync.timer mirage-panel.service mirage-kernel.service mirage-dashboard.service
sudo scripts/install.sh --uninstall      # 删除 units 与 /opt/mirage 二进制；保留 /etc/mirage、/var/lib/mirage、/etc/mihomo
# 如不再需要配置与状态：sudo rm -rf /etc/mirage /var/lib/mirage
```

生产布局请按实际 unit 名停止服务，并人工确认 `/home/Mirage` 下配置、状态与备份的处置。

## 配置说明

### 同步器输入（`/etc/mirage/` 或 `/home/Mirage/config/`）

三个文件均由 `mirage init` 生成（0600）；严格解析，未知字段会报错。

| 文件 | 作用 | 关键点 |
|---|---|---|
| `sources.yaml` | 订阅来源与运行时设置 | `version: 1`；`source.url` 或 `source.panel_url` + `sub_id`；`http://` 仅回环地址或显式 `allow_insecure_http`；`mihomo.binary`/`config_path`、`validate.timeout`、`reload.mode`、`probe`、`state.dir` |
| `overlay.yaml` | 覆盖层（运行配置/分组/规则） | map 递归合并、数组整体替换；禁止写 `proxies`/`proxy-providers`；支持 `prepend-rules`/`append-rules` 等指令与 `"*"`/`$ALL`/`[]` 占位展开；至少包含 `mixed-port`、`external-controller`、`secret` 与运行配置 |
| `patches.yaml` | 节点字段补丁（可选） | `match`（点路径 + 正则/精确值，AND）+ `set`/`delete`；3x-ui 输出齐全时可留空 |

- live config 必须位于 mihomo `-d <dir>` 目录内（默认 `/etc/mihomo/config.yaml`），否则 `PUT /configs` 会因 SAFE_PATHS 拒绝。
- 示例见 [deploy/sources.example.yaml](deploy/sources.example.yaml)、[deploy/overlay.example.yaml](deploy/overlay.example.yaml)、[deploy/patches.example.yaml](deploy/patches.example.yaml)。
- `state.json` 只保存 sha、结果、订阅摘要与 controller 信息，不含 secret；`sources.yaml`、`overlay.yaml` 与 `panel.yaml` 含凭据，权限 0600、目录 0700，**不要提交到版本库**。

### 面板配置（`panel.yaml`，0600）

| 字段 | 说明 |
|---|---|
| `listen` | 监听地址，默认 `127.0.0.1:8081` |
| `title` | 面板标题 |
| `core.kind` / `core.controller` / `core.secret` / `core.api` / `core.timeout` | `mock` / `mihomo` / `xray`；mihomo 的 controller 地址与 secret；Xray gRPC API 地址（默认 `127.0.0.1:10085`） |
| `config.live_path` / `binary` / `workdir` / `group` / `history_dir` / `validate_timeout` | 配置下发：live 路径、校验二进制、mihomo `-d` 工作目录、属组、备份/审计目录；`live_path` 为空则写接口 501 |
| `config.restart_argv` / `restart_timeout` | Xray 配置下发后的重启命令（默认 `["systemctl","restart","xray"]`，参数数组、不经 shell）与超时 |
| `auth.enabled` / `file` / `session_ttl` / `cookie_secure` / `totp` | 鉴权开关、用户文件（0600）、会话有效期（默认 12h）、HTTPS 反代时置 `cookie_secure: true`、TOTP 开关 |
| `profiles.dir` / `profiles.disabled` | 订阅档案目录（默认 `/var/lib/mirage/panel-profiles`）与开关 |
| `sync.state_dir` / `run_command` / `timeout` | 同步联动：只读 `state.json` 的目录（默认 `/var/lib/mirage`）、手动触发同步的固定 argv（首元素绝对路径、不经 shell、留空则不可手动触发）、超时（默认 120s） |

用户文件 `panel-users.yaml` 仅存 PHC 格式 argon2id 哈希与可选 `totp_secret`（base32）；用 `serve --hash-password` 从 stdin 生成哈希。示例见 [deploy/panel.example.yaml](deploy/panel.example.yaml)，TOTP 步骤见 [docs/security-totp.md](docs/security-totp.md)。

> **配置修改边界**：面板「配置」页与安全下发修改的是当前 live 配置；下一次 `mirage sync` 会按输入重新渲染并覆盖 live。需要长期生效的改动应写入 `overlay.yaml`/`patches.yaml`/`sources.yaml`（或停用 sync）；面板运行时设置不落盘。

## 快速开始

```bash
# 同步器
sudo vi /etc/mirage/sources.yaml /etc/mirage/overlay.yaml
mirage sync --dir /etc/mirage --dry-run        # 预览候选：不写 live、不重载
sudo systemctl start mihomo                    # 或生产：systemctl start mirage-kernel
sudo mirage sync --dir /etc/mirage             # 首次写入并热重载
mirage status --dir /etc/mirage                # 查看状态与 controller 健康
sudo systemctl enable --now mirage-sync.timer  # 每 30 分钟同步

# 面板（需已 make web-build 并安装）
# 默认只监听 127.0.0.1:8081；本机可通过 SSH 隧道访问，或配置 HTTPS 反代
curl -s http://127.0.0.1:8081/healthz          # {"status":"ok","version":"...","commit":"...","time":"..."}
```

生产布局的命令需要带路径参数（环境变量/路径与标准布局不同）：

```bash
/home/Mirage/bin/mirage status --dir /home/Mirage/config \
  --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
systemctl status mirage-panel mirage-kernel mirage-dashboard
systemctl list-timers mirage-sync.timer
```

完整生产运维命令以 [docs/ops-runbook.md](docs/ops-runbook.md) 与 [docs/runtime-architecture.md](docs/runtime-architecture.md) 为准。

## 日常运维

| 命令 | 用途 |
|---|---|
| `mirage sync --dir /etc/mirage` | 手动同步（timer 调用的同一条命令） |
| `mirage sync --dry-run [--output FILE]` | 预览候选配置，不写 live、不重载 |
| `mirage sync --no-reload` | 只写 live 不重载（适合 mihomo 停止/首装；成功会置 `reload_pending`） |
| `mirage sync --force` | 跳过 no-op，强制校验+重载 |
| `mirage status [--json]` | 最近状态、controller 在线情况、订阅节点数 |
| `mirage rollback` | 手工恢复 `last-good` 并重载 |
| `mirage serve --panel-config /etc/mirage/panel.yaml` | 启动面板（常驻；标准安装由 systemd 管理） |
| `echo 'pw' \| mirage serve --hash-password` | 从 stdin 读取密码并输出 argon2id 哈希 |
| `mirage serve --mock-core --listen 127.0.0.1:18099` | 开发/演示用假内核（不连真实 mihomo） |
| `journalctl -u mirage-sync.service` | 同步日志（固定摘要行 `sync ok: N proxies, sha=…, reloaded`） |
| `journalctl -u mirage-panel` | 面板日志（生产同时写 `/home/Mirage/logs/panel.log`） |

**退出码**：

| 码 | 含义 | unit 视为成功？ |
|---|---|---|
| `0` | 成功，或 no-op | ✅ |
| `64` | 参数/用法错误 | ❌ |
| `65` | 本地输入（sources/overlay/patches）不合法 | ❌ |
| `69` | 订阅源不可用 / 认证失败 / 上游内容不可解析 / TLS 证书校验失败 | ❌ |
| `70` | 内部错误，或回滚也失败需人工介入 | ❌ |
| `71` | 环境问题（mihomo 缺失、目录不可读等） | ❌ |
| `74` | 本地读写 / rename / fsync 失败 | ❌ |
| `75` | 临时失败（网络/controller 不可达/重载失败已回滚/锁占用） | ✅（`SuccessExitStatus=0 75`） |
| `78` | 候选配置被本地检查或 `mihomo -t` 拒绝；live 未被替换 | ❌ |

`--no-reload` 特殊语义：live 已存在且可读时，任何失败都保持原样并退出 0（避免开机因上游/面板故障起不来）；live 不存在（首装）时按失败类型返回 `65/69/71/74/78`。`--no-reload` 写入成功会置 `reload_pending=true`，不更新 `last-good`；下次正常 sync 自动补重载并更新 `last-good`。

**面板日常操作**（入口为面板页面或对应 API，均需登录；写操作需要 CSRF）：

- 健康检查：`GET /healthz`（免鉴权，仅版本/时间）；总览「同步器状态」卡片只读 `state.json`；面板「设置 → 关于」显示版本/内核/运行时长/认证状态。
- 手动同步：总览「立即同步」→ `POST /api/v1/sync/run`（受 `sync.run_command`、`sync.timeout` 与文件锁约束；忙 409、超时 504）。
- 配置变更：配置页编辑 → 校验 → diff → 应用（安全下发）→ 查看配置历史/审计；不要直接写 live。
- 订阅管理：订阅页新建/刷新/复制/节点管理/导入导出/全局导出；设置页备份与恢复。
- 改密码：`echo '新密码' | mirage serve --hash-password` → 更新 `panel-users.yaml` → 重启面板；旧会话在面板重启后失效。
- 审计：设置页「操作审计」或 `GET /api/v1/audit/actions?limit=50`（`actions.jsonl`）；配置下发审计 `GET /api/v1/config/history`（`audit.jsonl`）。
- 审计归档：`actions.jsonl`/`audit.jsonl` 只追加、无自动轮转；按需归档旧文件并重启面板。
- 备份：订阅档案整包备份（含节点凭据，按密钥保管）；另建议备份配置目录、`state/`、live 与 `panel-history/`。
- pprof：生产未启用（6060 已关闭）；需要压测时使用 `scripts/perf.sh` 的临时 mock 实例（自带 `--pprof`），或临时加 `--pprof` 仅绑定 `127.0.0.1:6060`。
- 升级/回滚：见 [docs/ops-runbook.md](docs/ops-runbook.md) 与 [v0.3.0 发布说明](docs/release-notes-v0.3.0.md)；不要用 `cp` 覆盖运行中的二进制（ETXTBSY），用 `install` 或 `mv`。

## 同步器联动

面板与同步器是两个进程；联动通过只读 `state.json` 与固定 argv 的命令触发实现：

- `panel.yaml` 配 `sync.state_dir`（生产 `/home/Mirage/state`，标准 `/var/lib/mirage`）后，总览显示最近一次 `mirage sync` 的结果、最近成功时间、节点数、配置 SHA、`last-good` SHA、待重载与错误；状态文件缺失/损坏时卡片降级为不可用，不影响其他功能。
- 配 `sync.run_command`（固定 argv 数组、首元素绝对路径、不经 shell）后，可在总览「立即同步」；`sync.timeout` 默认 120s；与 timer 并发时依赖 sync 自身文件锁（`ErrLocked` → 退出 75，面板按临时失败提示）。
- 手动同步以面板进程用户运行（生产为 `www`），需对 `--dir`、`--state-dir`、`--config` 有写权限；同步仍走完整的校验/回滚流水线，面板不绕过安全下发。
- 内置订阅链接（`GET /sub/{token}`）可直接填进 `sources.yaml` 的 `source.url`，由 sync 统一写入内核（`/sub/{token}` 无鉴权、token 即凭据）。
- 免鉴权 `GET /healthz` 只返回 `status/version/commit/time`，供反代或监控探活，不含路径、节点或凭据。

生产配置示例（不含密钥，`panel.yaml`）：

```yaml
sync:
  state_dir: /home/Mirage/state
  run_command: ["/home/Mirage/bin/mirage", "sync", "--dir", "/home/Mirage/config", "--config", "/home/Mirage/mihomo/config.yaml", "--state-dir", "/home/Mirage/state", "--mihomo", "/home/Mirage/bin/mihomo"]
  timeout: 120s
```

## 面板能力与截图

当前 UI 截图全部来自 **mock 内核 + 合成数据**（`*.example.com`、全零 UUID、临时 `state.json`），采集日期 2026-12-15，基于包含登录页/图标修复的构建；不包含真实订阅、节点凭据或生产数据。旧的分阶段验收截图已清理，只保留以下 19 张与索引说明：[docs/screenshots/README.md](docs/screenshots/README.md)（含复现方法与演示数据写入方式）。

![面板总览（浅色中文）](docs/screenshots/panel-overview.png)

![连接页（浅色中文）](docs/screenshots/panel-connections.png)

![设置页（浅色中文）](docs/screenshots/panel-settings.png)

| 页面 | 浅色 · 中文 | 深色 · 中文 | 移动端 · 中文 | 英文 · 浅色 |
|---|---|---|---|---|
| 总览 | [panel-overview.png](docs/screenshots/panel-overview.png) | [panel-dark-overview.png](docs/screenshots/panel-dark-overview.png) | [panel-mobile-overview.png](docs/screenshots/panel-mobile-overview.png) | [panel-en-overview.png](docs/screenshots/panel-en-overview.png) |
| 连接 | [panel-connections.png](docs/screenshots/panel-connections.png) | [panel-dark-connections.png](docs/screenshots/panel-dark-connections.png) | [panel-mobile-connections.png](docs/screenshots/panel-mobile-connections.png) | — |
| 流量 | [panel-traffic.png](docs/screenshots/panel-traffic.png) | — | — | — |
| 代理 | [panel-proxies.png](docs/screenshots/panel-proxies.png) | — | — | — |
| 订阅 | [panel-subscriptions.png](docs/screenshots/panel-subscriptions.png) | — | — | — |
| 规则 | [panel-rules.png](docs/screenshots/panel-rules.png) | — | — | — |
| 日志 | [panel-logs.png](docs/screenshots/panel-logs.png) | — | — | — |
| 配置 | [panel-config.png](docs/screenshots/panel-config.png) | [panel-dark-config.png](docs/screenshots/panel-dark-config.png) | — | — |
| 设置 | [panel-settings.png](docs/screenshots/panel-settings.png) | [panel-dark-settings.png](docs/screenshots/panel-dark-settings.png) | [panel-mobile-settings.png](docs/screenshots/panel-mobile-settings.png) | [panel-en-settings.png](docs/screenshots/panel-en-settings.png) |
| 登录 | [panel-login.png](docs/screenshots/panel-login.png) | — | — | — |

- 截图采集时浏览器 JS 堆约 **2.4–4.2 MiB**（24 连接演示数据），用于 UI 视觉回归与回归抓图；**不等于** 500/5000 连接压测结果。浏览器 JS 堆@5000 复测仍待目标环境（预算 25MB）。
- 交互特性：主题跟随系统/浅色/深色 + 4 种强调色（橙/蓝/绿/紫）；中/英文；移动端断点；`#/connections` 等 hash 直达与刷新保留；筛选排序按浏览器记忆；配置未保存守卫与 diff 预览；`/` 聚焦搜索、`Ctrl/Cmd+S` 校验；连接/日志 CSV 导出（UTF-8 BOM）。
- 写操作审计与「操作审计」卡片、DNS 查询测试、订阅复制、全局节点导出、备份恢复等均可在对应页面完成，截图索引中有逐页说明。

复现命令与演示数据写入步骤见 [docs/screenshots/README.md](docs/screenshots/README.md)；UI 规范与验收记录见 [docs/panel-ui.md](docs/panel-ui.md)，MetaCubeXD 功能对照见 [docs/panel-parity.md](docs/panel-parity.md)，性能与预算证据见 [docs/perf-report.md](docs/perf-report.md)。

## 安全

- **凭据**：`sources.yaml` 含 sub-id、`overlay.yaml` 与 `panel.yaml` 含 controller secret、`panel-users.yaml` 含密码哈希/TOTP、订阅档案与备份含节点凭据。全部 0600、目录 0700，不入库、不入日志、不进审计；备份按密钥保管。
- **日志与状态脱敏**：URL 只输出 scheme+host+路径前段（sub-id 打码）；`state.json` 不含 secret；审计不含请求体/凭据/配置正文；全局节点导出不含订阅 URL/token/用量。
- **TLS 校验不跳过**：订阅拉取始终校验证书；不提供跳过校验或自定义 CA 配置项（系统信任库或 `SSL_CERT_FILE` 可影响 Go 根证书）。证书过期/不受信任由上游续期或修复信任链解决。
- **面板认证**：`auth.enabled=true` 后所有 `/api/v1/*`（登录/会话端点除外）需要登录，非 GET 还需 `X-CSRF-Token` 与同源 Origin；argon2id 密码（登录校验有 64MiB 瞬时内存峰值，不是常驻泄漏）；`mirage_session` Cookie 为 `HttpOnly; SameSite=Lax`（HTTPS 时 `Secure`）；可选 TOTP；登录限流 10 次/分钟、5 次失败锁定 5 分钟（内存态，重启复位）。`auth.enabled=true` 但缺 `auth.file` 时启动即失败（65），不静默降级。
- **默认最小暴露**：面板默认仅监听 `127.0.0.1`；`/healthz` 免鉴权仅版本/时间；`/sub/{token}` 免鉴权、token 即凭据，请按密码同等保护。对外必须 HTTPS 反代 + 鉴权 + `cookie_secure: true`，并限制来源。
- **生产运维**：初始管理员密码文件若仍存在，请在确认登录成功后轮换并删除；不要保留默认口令。生产未启用 pprof；故障排查时按需临时启用并仅绑定本机。
- **发布前扫描**：检查 `journalctl`、`state.json`、`ps`、git 历史与文档/截图中无真实凭据、上游 IP/路径、密码哈希。

## 测试、构建与发布

```bash
# 后端（提交前必须全绿）
make check                                   # CGO_ENABLED=0 build + vet + test + gofmt 检查
go test -tags xray ./... -count=1            # xray 构建标签测试（serve 测试已按标签拆分）
go vet -tags xray ./...
go test -race ./... -count=1                 # 并发相关改动/发布前
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /tmp/mirage-arm64 ./cmd/mirage

# 前端（Node 仅构建期）
make web-build                               # 构建并生成内嵌资源（先 web-build 再 build）
cd web && npm test                           # vitest（7 个文件）
make web-check                               # 前端构建 + 首屏 gzip 体积门禁

# 发布、性能、E2E、截图
make release RELVER=0.3.0                    # 自动先 web-build；产出 dist/ 4 二进制 + SHA256SUMS（不入库）
make perf                                    # 5000 连接 + 10s mock 内核压测
scripts/e2e-real.sh --url '<订阅URL>' --mihomo /path/to/mihomo   # 真实 mihomo 沙箱/真机，手动执行，不进 CI
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100  # 截图/浏览器堆（需 Chromium CDP）
```

- **CI**（[.github/workflows/ci.yml](.github/workflows/ci.yml)）：`check` job 跑 `make check`、`go build/vet -tags xray ./...`、`go test -tags xray ./... -count=1`、linux/arm64 交叉构建；`web` job 跑 `npm ci`、`npm test`、`make web-check`。
- **测试分层**：单元（merge/patch/config/state/fsutil/log、panel 各包）；集成（`httptest` 假面板/假 controller + stub mihomo + `t.TempDir()`；mock 内核/真实内核沙箱）；真实内核 E2E（手动，不进 CI）。测试只用合成数据，不访问真实面板、不启动生产 mihomo、不写 `/etc`。
- **2026-12-15 收尾基线**：`make check`、`go test -tags xray ./...`、`go test -race ./...`、`go vet -tags xray`、xray 构建与 arm64 交叉构建全绿；vitest 7 文件 33 passed；`make web-check` JS gzip **75.0KB**（≤120）、CSS gzip **12.6KB**（≤15）；`scripts/e2e-real.sh` 沙箱 **PASS=13 FAIL=0**（本项目合成订阅 + 真实 mihomo v1.19.34，TUN 未启用）；`make perf` 5000 连接/10s：connections p50 6.58ms / p95 9.77ms、overview p50 1.45ms / p95 2.29ms、RSS 基线与负载约 23.6–25.3MB、goroutine 15、CPU 8.2%；生产 `0.3.4-dev`（`ec5e061`）四服务、healthz、UI、登录与 9 个 tab 真实浏览器验证通过；生产当前同步 69 为上游证书过期（见上）。
- **发布状态**：最新正式 tag `v0.2.2`；`v0.3.0` 是发布候选，tag 与 GitHub Release 待用户确认。`make release RELVER=0.3.0` 已于 2026-12-15 从 `ec5e061` 验证构建成功（4 二进制 + `SHA256SUMS`，版本 `0.3.0`）；收尾后构建产物（`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、内嵌前端资产）会清理且不入库；**tag 确认后需在最终 tag 提交上重新执行 `make release RELVER=0.3.0` 重建**。详见 [发布说明](docs/release-notes-v0.3.0.md) 与 [发布清单](docs/release-checklist-v0.3.0.md)。
- **真机/长稳**：Debian 12 arm64 真机验收、24h soak、浏览器 JS 堆@5000 复测仍待用户目标环境，保持 ⏳，不虚构结果。复现方式见 [docs/ops-runbook.md](docs/ops-runbook.md) 与 [docs/perf-report.md](docs/perf-report.md)。

## 故障排查

### 同步器（`mirage sync`）

| 现象 | 处理 |
|---|---|
| 退出 69，日志含 `401/403` | 检查 `sub-id` 是否有效、面板是否开启 Clash 订阅；不要与手机复用同一个 sub（HWID 超限可能返回「能连但不可用」的配置） |
| 退出 69，日志含 **TLS 证书已过期** | 上游证书已过期（`NotAfter` 已过）。请在上游 3x-ui 面板续期证书（或检查其 ACME/反代），并确认本机系统时间正确；Mirage **不会**跳过校验。上游续期后下一轮 timer 或手动 `mirage sync` 会自动恢复，无需改 live。2026-12-15 生产实例即遇到此情况：`last_result=source-unavailable`，live 与 `last-good` 保持不变，`reload_pending=false`。 |
| 退出 69，日志含 **TLS 证书尚未生效** | `NotBefore` 未到：检查本机系统时间与上游证书有效期；Mirage 已兼容 Go 1.24 将「尚未生效」报为 `Expired` 的情况 |
| 退出 69，日志含 **TLS 证书不受信任** | 自建面板/私有 CA：把 CA 加入系统信任库，或通过 `SSL_CERT_FILE` 指定；当前没有自定义 CA 配置项。不要关闭 TLS 校验 |
| 退出 69，日志含 **TLS 证书与主机名不匹配** | 检查订阅 URL 主机名与证书 SAN 是否一致（不要用 IP 访问只签了域名的证书，反之亦然） |
| 退出 69，其它 TLS 无效 / 返回非 YAML / HTML 错误页 / `proxies` 为空 | 检查上游证书配置、订阅路径（3x-ui `subClashPath`）与面板状态；`source-unavailable` 属永久失败，不重试 |
| 退出 75，日志「controller 不可达」 | 确认内核在跑、`external-controller` 地址与 `overlay.yaml` 一致、`secret` 正确；live 已被回滚到 `last-good` |
| 退出 78，日志含 `test failed` | 候选配置被 `mihomo -t` 拒绝；按日志修正 overlay/patches；live 未改动 |
| `mihomo -t` 超时，日志含 `Can't find MMDB, start download` | 规则含 `GEOIP` 但缺 geodata，mihomo 正尝试联网下载：在 mihomo `-d` 目录放置 `Country.mmdb`/`geoip.metadb`（或 `--geodata` 给 `scripts/e2e-real.sh`），离线环境可删掉 GEOIP 规则 |
| 退出 71 | 找不到 mihomo 或目录不可读：设置 `mihomo.binary` 或 `--mihomo /usr/local/bin/mihomo` |
| 日志「属组 mihomo 不存在」 | 未安装 mihomo 用户/组，属组设置被跳过；可创建组或忽略（文件仍为 0640） |
| 退出 70，日志「回滚失败，需要人工介入」 | `mirage status`、检查 `<state.dir>/last-good.yaml`，必要时手工恢复 live 后 `systemctl restart` 内核 |
| TUN 不生效 | 内核 unit 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW`（或 root）与 `DeviceAllow=/dev/net/tun`；示例见 [deploy/mihomo.service.example](deploy/mihomo.service.example) |
| `--no-reload` 失败但退出 0 | 预期行为：live 已存在时保开机；查看 `mirage status`/日志确认失败原因，修复后下一次正常 sync 补齐 |

### 面板（`mirage serve`）

| 现象 | 处理 |
|---|---|
| 面板 502 / 打不开 | `systemctl status mirage-panel`、`journalctl -u mirage-panel`（生产 `/home/Mirage/logs/panel.log`）；确认 `/healthz`、反代 upstream 为 `127.0.0.1:8081`；生产还要看 `mirage-dashboard.service` |
| 登录页不出现 / 页面 401 | 2026-12-15 已修复登录页回归（`parseSessionResponse` 区分 401 与会话）；若仍遇到，强制刷新以加载新 bundle；检查 `auth.enabled`、Cookie `mirage_session` 与系统时间 |
| 面板 401 / 403 | 401：未登录或会话过期（检查 `auth.enabled`、Cookie、系统时间）；403：缺 `X-CSRF-Token` 或 Origin 不匹配（写操作须由面板页面发起；反代透传 `Host` 含端口与 `X-Forwarded-Proto`） |
| 面板 429 | 登录限流（10 次/分钟）或 5 次失败锁定 5 分钟；等待窗口结束，或重启面板复位内存态 |
| 面板 501 | Xray 模式不支持的能力（连接/代理/规则/日志/DNS 等）；或未配置 `config.live_path`/`profiles.dir`/`sync.run_command`；或功能被禁用（如 `profiles.disabled`） |
| 配置 apply 返回 400 | 内容为空、JSON/YAML 非法或未通过 L1/`xray run -test`/`mihomo -t`；live 未改动；按返回的可读错误修正 |
| 配置 apply 返回 500 且 **`rolled_back=true`** | 重载/重启或探测失败，但已成功回滚到备份（live 不变）；查看 `panel-history/audit.jsonl` 与面板日志，修正 live/配置后重试 |
| 配置 apply 返回 500 且 **`rolled_back=false`** | 回滚也失败，**需人工介入**：按返回的 `error`/日志提示恢复 live 并重启内核，检查 `panel-history/backup-*.yaml`；不要反复重试。实际语义以返回字段为准（旧稿若写「回滚失败仍为 true」不正确） |
| `PATCH /api/v1/configs` 返回 400 / 500 | 仅支持热更新 `log-level`；其它键或非字符串类型 → 400；值由内核校验，非法 `log-level` 由内核拒绝 → 500（可读错误），不落盘 |
| `PATCH /api/v1/rules/disable` 返回 400 / 500 | 非数字/负下标 → 400；越界或空集合由内核/mock 拒绝 → 500（文案可读，如「规则下标 9 越界」）；规则未被改动 |
| `GET /api/v1/providers/{name}` 返回 500 | 未知 provider 由 adapter 返回错误，未映射 404（可读文案）；Provider 更新/健康检查失败同样按 500 返回并写审计 |
| Xray 配置应用进度停在 `validating` | `XrayStore` 未实现分阶段进度上报（`SetOnStage`），进度可能保持 `validating` 直到 done/failed；以 apply 最终响应为准 |
| 同步器状态卡片不可用 / `available:false` | `panel.yaml` 未配 `sync.state_dir`（或目录/`state.json` 权限不可读）；配置后无需重启即可读取（以实际刷新为准）；`state.json` 损坏会降级为不可用 |
| 手动同步 409 / 504 | 已有同步在进行（文件锁）或超过 `sync.timeout`；看 `journalctl -u mirage-sync.service`；同步失败仍保 live |
| 登录后页面空白 / 图标缺失 | 2026-12-15 已修复图标回归（Icon 节点工厂化）；确认 bundle 与 `healthz` commit 对应，强刷或重启面板 |
| SSE 不更新 / 数据静止 | 反代需对 `/api/v1/events` 关闭缓冲（`proxy_buffering off`）并设足够 `proxy_read_timeout`；确认内核/controller 在线；面板会自动重连上游 |
| 面板启动失败「auth.enabled=true 时必须配置 auth.file」 | 先生成用户文件并填 `auth.file` 绝对路径（0600）；未启用鉴权时 `/api/v1/auth/*` 不挂载（落到 SPA 回退），仅建议本机使用 |
| 生产 6060 / pprof 访问失败 | 预期：生产 `mirage-panel.service` 已移除 `--pprof`，6060 不再监听；需要诊断时临时启用或使用 `scripts/perf.sh` 的 mock 实例 |
| 图表/列表空白或样式错乱 | 多为浏览器缓存旧 bundle：强刷；或 `curl /` 确认 `index-*.js` 与 `healthz` commit 对应 |

## 文档索引

**当前文档（与 2026-12-15 状态一致）**：

| 文档 | 内容 |
|---|---|
| [README.md](README.md) | 本文件：使用者入口（安装、配置、运维、截图、排障、测试/发布） |
| [AGENTS.md](AGENTS.md) | 协作公约：红线、仓库结构、构建/测试、Git/发布规则、Agent Teams、待确认事项、DoD |
| [docs/design.md](docs/design.md) | 事实来源：架构、D1–D16、行为规范、TLS 分类、退出码、§16 统一面板 |
| [docs/plan.md](docs/plan.md) | 里程碑与验收证据（M0–M8、P0–P14、O1–O5） |
| [docs/ops-runbook.md](docs/ops-runbook.md) | 运维手册：部署布局、健康检查、升级/回滚、故障处理、凭据轮换 |
| [docs/runtime-architecture.md](docs/runtime-architecture.md) | 运行态：进程/端口/模块/文件权限与当前生产实例状态 |
| [docs/panel-ui.md](docs/panel-ui.md) | 面板 UI 规范、页面设计与验收记录 |
| [docs/optimization-roadmap.md](docs/optimization-roadmap.md) | O1–O5 收口与后续优化建议 |
| [docs/panel-parity.md](docs/panel-parity.md) | 与 MetaCubeXD 的功能对照账本 |
| [docs/perf-report.md](docs/perf-report.md) | 性能/内存预算证据与复现方法 |
| [docs/security-totp.md](docs/security-totp.md) | 面板 TOTP 启用指南 |
| [docs/screenshots/README.md](docs/screenshots/README.md) | 当前 19 张 UI 截图索引、合成数据说明与复现命令 |
| [api/openapi.yaml](api/openapi.yaml) | v0.3.0 全量面板 HTTP/SSE 契约（56 ops / 50 paths / 69 schemas；鉴权与 CSRF） |
| [CHANGELOG.md](CHANGELOG.md) | 版本变更记录（当前 `[Unreleased]` 收尾 + 历史版本） |
| [v0.3.0 发布说明](docs/release-notes-v0.3.0.md)、[v0.3.0 发布清单](docs/release-checklist-v0.3.0.md) | 发布候选（tag 待确认）的升级/回滚、验证证据与逐项状态 |
| [LICENSE](LICENSE) | MIT |

**历史发布记录（保留，仅用于追溯；不代表当前状态）**：

- [docs/release-notes-v0.1.0.md](docs/release-notes-v0.1.0.md)（未单独发布；内容并入 v0.2.0）、[docs/release-checklist.md](docs/release-checklist.md)（v0.1 时代清单）
- [docs/release-notes-v0.2.0.md](docs/release-notes-v0.2.0.md)、[docs/release-checklist-v0.2.0.md](docs/release-checklist-v0.2.0.md)
- [docs/release-notes-v0.2.1.md](docs/release-notes-v0.2.1.md)、[docs/release-checklist-v0.2.1.md](docs/release-checklist-v0.2.1.md)
- [docs/release-notes-v0.2.2.md](docs/release-notes-v0.2.2.md)、[docs/release-checklist-v0.2.2.md](docs/release-checklist-v0.2.2.md)
- 调研/参考记录：[docs/panel-v2-proposal.md](docs/panel-v2-proposal.md)（已采纳的调研记录）、[docs/kumo-reference.md](docs/kumo-reference.md)（UI 参考记录）

> 版本关系：`v0.1.0` 未单独打 tag；`v0.2.0` 为首个正式发布（同步器 + 面板 P0–P8）；`v0.2.1`（P8.5/P8.6）、`v0.2.2`（P8.7）已发布；`v0.3.0` 为当前发布候选，尚未打 tag。历史发布说明/清单中的「待办」「验证结果」均为当时记录，最新状态以本文件、[AGENTS.md](AGENTS.md)、[发布清单](docs/release-checklist-v0.3.0.md) 为准。
> 生产机上 `/home/Mirage` 的非 git 部署文档（`README-DEPLOY.md`、`README-PANEL.md` 等）与 `/root` 下的临时文档不在本仓库维护范围，本轮未修改。

## 反馈与贡献

- Bug/需求：GitHub Issues <https://github.com/cmsolcn/Mirage/issues>
- 提交前请阅读 [AGENTS.md](AGENTS.md)（协作公约，含 CI 与安全红线），并保证相关检查全绿：`make check`、涉及 Xray/并发时补 `go test -tags xray ./...` / `go test -race ./...`、前端改动补 `cd web && npm test` 与 `make web-check`。

## 许可证

本项目采用 [MIT License](LICENSE)，Copyright (c) 2026 [cmsolcn](https://github.com/cmsolcn)。

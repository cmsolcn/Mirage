# Mirage 运行时架构与模块说明

> 状态日期：**2026-12-15**；对应生产部署：`/home/Mirage`（mirage `0.3.4-dev` commit `ec5e061`、mihomo `v1.19.34`、nginx `1.30.6`）。
> 本文回答三个问题：**现在跑着什么**、**各模块怎么协作**、**当前状态与限制是什么**。运维步骤见 [ops-runbook.md](ops-runbook.md)，TOTP 启用见 [security-totp.md](security-totp.md)，设计与决策事实来源仍是 [design.md](design.md)（D1–D16、§16）。
> 本文不记录真实上游地址/端口、订阅路径、controller secret、面板密码哈希或节点凭据；示例均为占位符。运行态以 2026-12-15 实测与代码为准，冲突以 [design.md](design.md) 为准。

---

## 1. 总览

```
                 上游订阅面板（HTTPS；地址与 sub-id 只在 sources.yaml，不入库）
                              │  GET 订阅（Clash YAML；TLS 证书校验）
                              ▼
  ┌───────────────────────────────────────────────────────────────────────┐
  │ mirage-sync.service（oneshot；mirage-sync.timer 开机 45s 后每 30min）  │
  │  fetch → merge(overlay) → patch → L1 → mihomo -t → 原子写 live        │
  │        → PUT /configs 热重载 → GET /version 探测 → last-good/state    │
  └───────────────────────────────┬───────────────────────────────────────┘
                                  │ 写 /home/Mirage/mihomo/config.yaml（0640 www:www）
                                  ▼
  ┌───────────────────────────────────────────────────────────────────────┐
  │ mirage-kernel.service（mihomo v1.19.34，常驻）                        │
  │  127.0.0.1:7891 mixed-port · 127.0.0.1:9091 external-controller       │
  └───────────────────────────────┬───────────────────────────────────────┘
                                  │ REST + HTTP 流（/traffic /memory /connections /logs）
                                  ▼
  ┌───────────────────────────────────────────────────────────────────────┐
  │ mirage-panel.service（mirage serve，常驻；0.3.4-dev 无 --pprof）       │
  │  127.0.0.1:8081：REST/SSE + 内嵌前端 + 配置安全下发 + 订阅档案          │
  │  + 同步器状态/手动触发；/sub/{token} 内置订阅；/healthz 免鉴权探活      │
  └───────────────────────────────┬───────────────────────────────────────┘
                                  │ nginx :8443 TLS（独立实例；/home/Mirage/tls 自签证书）
                                  ▼
                    浏览器 https://<host>:8443/（9 个 tab；admin 登录，TOTP 可选）
```

- **同步器**与**面板**共享同一个 mihomo 实例与同一份 live 配置，但职责分离：同步器按输入渲染配置并负责写 live；面板的配置下发复用同一套安全流水线（校验 → diff → 备份 → 原子写 → 重载 → 探测 → 失败回滚）。
- **生产是 4 个服务单元 + 1 个 timer**：`mirage-kernel`、`mirage-sync`、`mirage-sync.timer`、`mirage-panel`、`mirage-dashboard`。2026-12-15 升级后 `mirage-panel` 已移除 `--pprof`，**6060 不再监听**。
- 面板以只读为主；内核运行态操作（关连接、切节点、测速、规则临时启停、日志级别/运行时设置）走 controller API；**任何落盘配置变更都走 D15 安全下发**，面板不直接写 live。
- 当前同步受**上游 HTTPS 证书过期**影响，每轮退出 69、live 不变；详见 [§5.3](#53-当前同步失败事件2026-12-14-起)。这是上游证书问题，不是 Mirage 缺陷。

---

## 2. 部署拓扑与 systemd 单元

### 2.1 生产单元（`/etc/systemd/system/`，2026-12-15 实测）

| unit 文件 | 作用 | 运行身份 | 关键配置 | 日志 |
|---|---|---|---|---|
| `mirage-kernel.service` | mihomo 内核（唯一实例） | `www:www` | `ExecStart=/home/Mirage/bin/mihomo -d /home/Mirage/mihomo`；`Type=simple`；`Restart=always`（3s）；`After/Wants=network-online.target`；`AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`；`ProtectSystem=strict`、`ProtectHome=no`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/logs`；`LimitNOFILE=1000000` | `append:/home/Mirage/logs/mihomo.log` |
| `mirage-sync.service` | 一次同步（oneshot），由 timer 触发 | `www:www` | `ExecStart=/home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo`；`Type=oneshot`；`Requires=mirage-kernel.service`；`After=network-online.target mirage-kernel.service`；`SuccessExitStatus=0 75`；`TimeoutStartSec=300`；static（无 `[Install]`） | journald（`journalctl -u mirage-sync.service`） |
| `mirage-sync.timer` | 周期同步：`OnBootSec=45s`、`OnUnitActiveSec=30min`、`Persistent=true` | — | 2026-12-15 由 60s 对齐仓库 `deploy/` 模板为 45s；`WantedBy=timers.target`；enabled，active（waiting） | — |
| `mirage-panel.service` | 面板 `mirage serve` | `www:www` | `ExecStartPre=/bin/test -f /home/Mirage/config/panel.yaml`；`ExecStart=/home/Mirage/bin/mirage serve --panel-config /home/Mirage/config/panel.yaml`；`Type=simple`；`Restart=always`（2s）；`After/Wants=mirage-kernel.service`；`ProtectSystem=strict`、`ProtectHome=no`；`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/panel-history /home/Mirage/panel-profiles /home/Mirage/logs`；`ReadOnlyPaths=/home/Mirage/config /home/Mirage/bin`；`LimitNOFILE=65536`。**无 `--pprof`**；Description 已更新为「Mirage 自研面板（mihomo/Xray 管理面板）」 | `append:/home/Mirage/logs/panel.log` |
| `mirage-dashboard.service` | nginx TLS 反代 `:8443 → 127.0.0.1:8081` | `root`（nginx master） | 独立 nginx 实例：`/opt/ace/server/nginx/sbin/nginx -c /home/Mirage/nginx/nginx.conf`；`Type=forking`；`Restart=on-failure`（2s）；`PIDFile=/home/Mirage/nginx/nginx.pid`；`ExecStartPre` 执行 `nginx -t`；`/ui` 与 `/ui/` 302 到 `/`；对 `/api/v1/events` 关闭缓冲并放宽读超时 | `/home/Mirage/nginx/access.log`、`error.log` |

说明：

- `mirage-sync.service` 是 oneshot：成功时结束为 inactive；退出码 69/78 等非 `SuccessExitStatus` 码会让 unit 变为 `failed`（设计上让配置/凭证问题被看见）。**当前上游证书过期期间它保持 failed 是预期效果**，`mirage-sync.timer` 仍按时触发，见 §5.3。
- `mirage-kernel.service` 与 `mirage-dashboard.service` 是生产定制 unit；仓库 `scripts/install.sh` 只安装 `mirage-sync.service`/`mirage-sync.timer`/`mirage-panel.service`（内核/反代模板见 `deploy/mihomo.service.example`，nginx 不在仓库内）。标准布局与生产布局的差异见 §10.2。
- 面板 unit 未显式把 `/home/Mirage/state` 列入 `ReadWritePaths`；生产 `/home` 是独立可写挂载且 `ProtectHome=no`，因此 `state` 可写（2026-12-15 11:02 面板「立即同步」实测可更新 state 并记录审计）。若收紧挂载或改用标准布局，需把状态目录加入 `ReadWritePaths`（`deploy/mirage-panel.service` 已包含 `/var/lib/mirage`）。
- 2026-12-15 升级后 `mirage-panel.service` 不再传 `--pprof`，`ss -ltnp` 无 6060；`--pprof` 仍是 `mirage serve` 的可选开发/压测开关（绑定 `127.0.0.1:6060`，见 §8）。

### 2.2 端口表（2026-12-15 实测监听）

| 端口 | 监听地址 | 归属 | 用途 | 对外暴露 |
|---|---|---|---|---|
| 7891 | `127.0.0.1` | mihomo | mixed-port（HTTP/SOCKS 代理） | 仅本机 |
| 9091 | `127.0.0.1` | mihomo | external-controller REST（面板数据源） | 仅本机 |
| 8081 | `127.0.0.1` | mirage serve | 面板 API + SSE + 内嵌前端 | 仅本机 |
| 8443 | `0.0.0.0` | nginx（`mirage-dashboard`） | 面板 HTTPS 入口（TLS 1.2/1.3、HTTP/2） | 唯一对外入口（建议防火墙限制来源） |
| 6060 | `127.0.0.1` | mirage serve（仅 `--pprof`） | net/http/pprof 诊断/压测；**生产未启用、当前不监听** | 仅本机；临时排障才启用 |

- nginx 的 80/443 由主机上其它站点使用，不属于 Mirage；Mirage 只占 8443。
- 生产 `mihomo` live 配置：`mixed-port: 7891`、`allow-lan: false`、`external-controller: 127.0.0.1:9091`、`mode: rule`、`log-level: warning`、`tun.enable: false`、fake-ip DNS；1 个订阅节点（当前无需 patch）。
- 启动顺序：`network-online` → `mirage-kernel` →（`mirage-sync.timer` 45s 后首次同步 / `mirage-panel` 连接内核）→ `mirage-dashboard`。面板与同步器可独立重启，不互相阻塞。

---

## 3. 当前版本与验证（2026-12-15）

| 项 | 值 |
|---|---|
| 生产运行版本 | `mirage 0.3.4-dev (commit ec5e061, built 2026-12-15T02:55:38Z, go1.24.4 linux/amd64)` |
| 回滚备份 | `/home/Mirage/bin/mirage-0.3.3.bak` = `0.3.3-dev (commit c5fe4bb, built 2026-12-14T15:14:12Z)`（上一运行版本） |
| 内核 / 反代 | mihomo `v1.19.34`（`with_gvisor`）；nginx `1.30.6` |
| 最新正式 tag | `v0.2.2`；`v0.3.0` 为发布候选（tag 待用户确认）；`v0.1.0` 未单独发布（并入 v0.2.0） |
| 构建入口 | `make web-build && make build VERSION=...`；发布产物 `make release RELVER=0.3.0`（4 二进制 + `SHA256SUMS`，不入库） |
| 工作树 HEAD（收尾时） | `ec5e061`；文档/截图重写由 lead 统一提交 |

### 3.1 2026-12-15 升级与验证（0.3.3-dev → 0.3.4-dev）

- 升级：构建 `0.3.4-dev`（`ec5e061`）→ 保留 `mirage-0.3.3.bak` → `install` 原子替换 `/home/Mirage/bin/mirage` → 更新 unit（`--pprof` 移除、timer 45s、面板 Description）→ `daemon-reload` → `systemctl restart mirage-panel`。详细步骤见 [ops-runbook.md §4](ops-runbook.md#4-升级与回滚)。
- 健康检查：`GET /healthz`（直连 8081 与经 8443）返回 `{"status":"ok","version":"0.3.4-dev","commit":"ec5e061","time":"..."}`；`https://<host>:8443/` 返回 200；未登录 `GET /api/v1/meta`、`/api/v1/sync`、`/api/v1/auth/session` 均 401；`/ui` 302 到 `/`。
- 真实浏览器（Chromium，忽略自签证书）：未登录访问 8443 显示登录表单；用 `admin` + 初始密码文件登录成功；**9 个 tab 全部可切换、无错误横幅**；会话 Cookie 为 HttpOnly。登录页回归（`authAPI.session()` 把 401 JSON 当会话）与图标回归已在 `715400b` 修复；截图见 [screenshots/README.md](screenshots/README.md)。
- 端口/单元：`7891/9091/8081/8443` 正常监听；6060 无监听；`systemctl is-active`：`mirage-kernel`/`mirage-panel`/`mirage-dashboard`/`mirage-sync.timer` 为 active，`mirage-sync.service` 因上游证书过期退出 69 为 failed（预期，见 §5.3）；timer 已按 `OnBootSec=45s`、`OnUnitActiveSec=30min` 调度。
- live 配置未被本次升级改动：`/home/Mirage/mihomo/config.yaml` 与 `/home/Mirage/state/last-good.yaml` 的 sha256 均为 `579bb8bd…`；`reload_pending=false`；`last_success_at=2026-12-14T23:10:09+08:00`。
- 同步验证：升级后手动 sync（2026-12-15 10:56 CLI、11:02 面板「立即同步」）与 11:05:22 timer 自动同步均因上游 TLS 证书过期退出 69；live/last-good 未变；state 写入新文案（见 §5.3）。
- 工具链验证：`make check` 全绿、`go test -tags xray ./...` 全绿、`go test -race ./...` 全绿、xray build/vet 与 linux/arm64 交叉构建通过；`make web-check` JS gzip **75.0KB**（≤120）、CSS gzip **12.6KB**（≤15）；vitest 7 文件 33 passed；Go 测试函数 361+；`make release RELVER=0.3.0` 生成 4 个二进制 + `SHA256SUMS`（0.3.0、commit `ec5e061`）。
- 真实内核 E2E（2026-12-15，本地合成订阅 + 真实 mihomo v1.19.34 沙箱，未触碰生产）：`scripts/e2e-real.sh` **PASS=13 FAIL=0**（dry-run/`-t`、首写、热重载、no-op、面板不可达 75、`--no-reload` 失败 0、恢复、无 secret 泄露；TUN 未启用）。
- 性能（2026-12-15，`scripts/perf.sh --connections 5000 --duration 10`，mock 内核）：connections p50 6.58ms / p95 9.77ms / body 1.78MB；overview p50 1.45ms / p95 2.29ms；filtered p50 3.90ms；RSS 基线 25.3MB / 负载 23.6MB（波动）；goroutines 15；CPU 8.2%。历史 P7 数据与复现见 [perf-report.md](perf-report.md)。
- 资源观测（2026-12-15 10:59）：`mirage-panel` RSS ≈14.8MB（重启后完成一次浏览器登录；登录校验 argon2id 有 64MiB 瞬时峰值，不代表常驻）；`mihomo` RSS ≈109MB（内核自身，不计入面板后端预算）。面板后端 RSS ≤80MB@5k 连接预算口径见 [design.md §16.4](design.md)。

---

## 4. 配置与文件权限（`/home/Mirage` 实际布局）

> 下表权限/属主为 2026-12-15 实测；**以文件系统实际为准**。与旧文档或标准布局的差异：live 为 `0640 www:www`（不是 root:mihomo）；`last-good.yaml` 为 `0600`；`config/` 下文件归 `www` 而非 root；`tls/` 目录为 `0755 root:root`；`logs/` 目录为 `0700`；同步日志不进 `logs/mirage.log`（该文件已清理），走 journald；`panel.log`/`mihomo.log` 仍在 `logs/` 且无自动轮转。

| 路径 | 权限 / 属主 | 说明 |
|---|---|---|
| `/home/Mirage` | `0755 www:www` | 部署根目录 |
| `bin/mirage` | `0755 www:www` | 当前单二进制（同步器 + 面板 + 内嵌前端），0.3.4-dev |
| `bin/mirage-0.3.3.bak` | `0755 www:www` | 回滚备份（0.3.3-dev）；保留一个 |
| `bin/mihomo` | `0755 www:www` | mihomo v1.19.34 内核二进制 |
| `config/` | `0700 www:www` | 输入配置与面板配置目录 |
| `config/sources.yaml` | `0600 www:www` | 订阅地址/超时/重试/UA、mihomo 路径、state.dir 等；**含 sub-id，不入库** |
| `config/overlay.yaml` | `0600 www:www` | 端口/controller/DNS/TUN/分组/规则；**含 controller secret** |
| `config/patches.yaml` | `0600 www:www` | 节点补丁（当前为空） |
| `config/panel.yaml` | `0600 www:www` | 面板配置（监听/内核/配置下发/档案/鉴权/同步联动）；**含 controller secret** |
| `config/panel-users.yaml` | `0600 www:www` | 面板用户（argon2id 哈希；当前仅 admin、无 TOTP 密钥）；**不入库** |
| `mihomo/` | `0700 www:www` | mihomo `-d` 工作目录 |
| `mihomo/config.yaml` | `0640 www:www` | live 配置（同步器/面板写入口，校验后原子替换）；sha `579bb8bd…` |
| `mihomo/country.mmdb` | `0644 www:www` | GeoIP 数据（GEOIP 规则依赖） |
| `mihomo/cache.db` | `0664 www:www` | mihomo 本地缓存 |
| `state/` | `0700 www:www` | 同步状态目录 |
| `state/state.json` | `0600 www:www` | 同步状态（结果/错误/sha/订阅元数据；错误中的 URL 已脱敏）；**不含 secret** |
| `state/last-good.yaml` | `0600 www:www` | 最近一次被内核接受并成功重载的配置（回滚源）；sha `579bb8bd…` |
| `state/lock` | `0600 www:www` | `flock` 互斥锁文件 |
| `panel-history/` | `0700 www:www` | 配置下发备份与审计 |
| `panel-history/audit.jsonl` | `0600 www:www` | 配置 apply 审计（不含配置正文/凭据） |
| `panel-history/actions.jsonl` | `0600 www:www` | 写操作审计（O4；不含请求体/凭据） |
| `panel-history/backup-*.yaml` | `0600 www:www` | apply 前的 live 备份（**含节点凭据**；当前尚无，首次 apply 时生成；不自动清理） |
| `panel-profiles/` | `0700 www:www` | 订阅档案 JSON（单档案 0600）；**含订阅 URL/节点/内置 token**；当前为空目录 |
| `logs/` | `0700 www:www` | 运行日志目录（已无 `mirage.log`） |
| `logs/mihomo.log` | `0664 www:www` | 内核 stdout/stderr（append，无自动轮转） |
| `logs/panel.log` | `0644 www:www` | 面板日志（append，无自动轮转；含登录/审计事件摘要，不含凭据） |
| `nginx/` | `0755 root:root` | 独立 nginx 配置/日志/pid；`nginx.conf` `0644`；`access.log`/`error.log` `0644 root:root` |
| `tls/` | `0755 root:root` | 自签证书目录；`mirage.crt` `0644 root:root`，`mirage.key` `0600 root:root` |
| `scripts/` | `0755 www:www` | `start.sh`/`stop.sh`/`run-once.sh` 为历史脚本（当前由 systemd 运行，不再使用）；`e2e-real.sh`/`install.sh` 为仓库脚本副本 |
| `deploy/` | `0755 www:www` | 旧模板副本（以仓库 `deploy/` 为准） |
| `/etc/systemd/system/mirage-*` | `0644 root:root` | 5 个 unit 文件（见 §2.1） |
| `/root/.mirage-panel-initial-password` | `0600 root:root` | 初始密码文件（**仍存在且有效**；改密后应删除，见 [ops-runbook.md §6](ops-runbook.md#6-安全运维)） |
| `/root/README-DEPLOY.md.bak-202612141643` | `0600 www:www` | 非 git 部署文档备份（保留未动） |

### 4.1 配置摘要（不写密钥）

- **`panel.yaml`**：`listen: 127.0.0.1:8081`；`core.kind: mihomo`、`controller: http://127.0.0.1:9091`、`secret: <redacted>`、`timeout: 10s`；`config.live_path: /home/Mirage/mihomo/config.yaml`、`binary: /home/Mirage/bin/mihomo`、`workdir: /home/Mirage/mihomo`、`group: www`、`history_dir: /home/Mirage/panel-history`、`validate_timeout: 15s`；`profiles.dir: /home/Mirage/panel-profiles`；`auth.enabled: true`、`file: /home/Mirage/config/panel-users.yaml`、`session_ttl: 12h`、`cookie_secure: true`、`totp: false`；`sync.state_dir: /home/Mirage/state`、`sync.run_command` 为固定 argv（`/home/Mirage/bin/mirage sync --dir ... --config ... --state-dir ... --mihomo ...`）、`sync.timeout: 120s`。
- **`sources.yaml`**：`source.type: subscription`、订阅 URL（<redacted>）、`timeout: 20s`、`retries: 2`、`user_agent: mirage/0.1.0`、`allow_insecure_http: false`；`mihomo.binary: /home/Mirage/bin/mihomo`、`config_path: /home/Mirage/mihomo/config.yaml`、`group: mihomo`（系统中无 `mihomo` 组：属组设置被跳过并有警告，live 实际属主 `www:www`，0640）；`reload.mode: controller`、`probe.controller: true`、`probe.connectivity.enabled: false`；`state.dir: /home/Mirage/state`。
- **`overlay.yaml`（当前 live 摘要）**：`mixed-port: 7891`、`allow-lan: false`、`bind-address: '*' `、`ipv6: false`、`mode: rule`、`log-level: warning`、`external-controller: 127.0.0.1:9091`、controller `secret`（<redacted>）、`unified-delay: true`、`tcp-concurrent: true`；`tun.enable: false`（保留 TUN 配置但未启用）；DNS `enhanced-mode: fake-ip`；分组 `PROXY`（select：`自动`、`DIRECT`、`*`）与 `自动`（url-test）；规则 `GEOIP,CN,DIRECT`、`IP-CIDR,127.0.0.0/8,DIRECT`、`MATCH,PROXY`；1 个 Reality 节点随订阅下发，四字段齐全，无需 patch。
- **nginx/TLS**：`listen 8443 ssl`、`http2 on`、`ssl_protocols TLSv1.2 TLSv1.3`、自签证书 `/home/Mirage/tls/mirage.{crt,key}`；`/ui` 与 `/ui/` 302 → `/`；`/api/v1/events` 关闭 `proxy_buffering`/`proxy_cache` 并设 3600s 读写超时；普通 location 透传 `Host $http_host`、`X-Forwarded-Proto https`，读写超时 120s。
- **初始密码**：当前仍可用 `/root/.mirage-panel-initial-password`（0600）登录 `admin`；该文件未删除，改密后请按 [ops-runbook.md §6](ops-runbook.md#6-安全运维) 处理。

---

## 5. 同步流水线与失败语义

### 5.1 流水线（`mirage sync`，12 步）

| # | 步骤 | 关键动作 | 失败时 |
|---|---|---|---|
| 0 | 加载输入 | 严格解析 `sources/overlay/patches`；检查路径/权限；获取状态目录排它 `flock`（非阻塞） | 输入错误 65；路径/权限 71；锁被占 75 |
| 1 | 拉取订阅 | GET，超时/重试（仅网络错误/5xx）；记录状态码与响应头；大小上限 3 MiB；TLS 证书校验失败不重试 | 见 §5.2 分类 |
| 2 | 解析上游 | YAML→树；要求 `proxies` 非空数组 | 69 |
| 3 | 合并 | overlay 深合并 + 指令 + 分组占位 + 默认分组 + 悬空检查 | 78 |
| 4 | 补丁 | 应用 `patches.yaml` | 65（加载期正则错误）/ 78（运行时冲突） |
| 5 | L1 + 渲染 | 结构检查 → 确定性渲染 candidate bytes | 78 |
| 6 | 幂等判定 | sha256 相同且 `reload_pending=false` 且 controller 健康 → no-op；controller 不可达则继续（需重载） | — |
| 7 | 写临时文件 | 同目录 `CreateTemp`，写入、chmod/chown、fsync | 74 |
| 8 | 内核校验 | `mihomo -t -f <tmp>`（超时 10s；截断 stderr） | 删 tmp，78，live 不变 |
| 9 | 原子替换 | `rename(tmp, live)`；fsync 目录（`0640`、属组按配置） | 74；保留 tmp 供排查 |
| 10 | 热重载 | `PUT /configs?force=true`，body `{"path":"<live 绝对路径>"}`；期望 204 | 回滚到 last-good；回滚成功 75，回滚失败 70 |
| 11 | 探测 | `GET /version` 200；可选连通性探测（当前关闭） | 回滚 |
| 12 | 提交 | 写 `state.json`；成功后 `last-good.yaml` ← 新配置 | — |

- **幂等**：配置 sha 相同且 live 一致时 no-op，不写不重载。
- **`--no-reload`**：只写到第 9 步，置 `reload_pending=true`；live 已存在时失败退出 0（保开机），live 不存在按错误类型退出；不更新 last-good（除非尚不存在，用候选做种子）。
- **失败不炸线**：任何失败路径要么不动 live，要么回滚到 last-good；回滚也失败退出 70 并提示人工恢复。`last-good` 仅在重载/探测成功后更新。

### 5.2 退出码与 unit 语义

| 码 | 名称 | 含义 | `mirage-sync.service` 视为成功？ |
|---|---|---|---|
| 0 | OK | 成功或 no-op | ✅ |
| 64 | EX_USAGE | 参数/用法错误 | ❌ |
| 65 | EX_DATAERR | 本地输入（sources/overlay/patches）不合法 | ❌ |
| 69 | EX_UNAVAILABLE | 订阅源不可用/认证失败/上游内容不可解析/TLS 证书校验失败 | ❌（unit failed，促介入） |
| 70 | EX_SOFTWARE | 内部错误，或回滚也失败需人工介入 | ❌ |
| 71 | EX_OSERR | 环境问题（mihomo 缺失、目录不可读等） | ❌ |
| 74 | EX_IOERR | 本地读写/rename/fsync 失败 | ❌ |
| 75 | EX_TEMPFAIL | 临时失败（网络/controller 不可达/重载失败已回滚/锁占用） | ✅（`SuccessExitStatus=0 75`） |
| 78 | EX_CONFIG | 候选被 L1 或 `mihomo -t` 拒绝；live 未替换 | ❌ |

详见 [design.md §7](design.md) 与 [design.md §13](design.md)。`state.json` 记录 `last_attempt_at`、`last_success_at`、`last_result`、`last_error`、`last_config_sha256`、`last_good_sha256`、`reload_pending`、`source`（http_status、interval、userinfo 原文、proxy_count）、`controller`、`mihomo`；不含 secret，错误中的 URL 经脱敏。

### 5.3 当前同步失败事件（2026-12-14 起）

**现象**

- 自 2026-12-14 23:19（+08:00）起，`mirage-sync` 每 30 分钟失败一次，退出码 **69**（`source-unavailable`）；journald 每轮一条 ERROR；`mirage-sync.service` 保持 `failed`，`mirage-sync.timer` 保持 active 并按 30 分钟继续触发。
- 截至 2026-12-15 11:05，最近一次尝试为 `source-unavailable`（11:05:22 timer 自动运行；此前 10:56 CLI 手动、11:02 面板「立即同步」同样退出 69；之后每 30 分钟继续，`last_attempt_at` 会变化）。
- `last_success_at` 保持 `2026-12-14T23:10:09+08:00`；`live` 与 `last-good` 的 sha256 均为 `579bb8bd…`，**未变**；`reload_pending=false`；`mihomo.validate_ok=true`；controller `127.0.0.1:9091` online（`v1.19.34`）；订阅元数据仍为上轮结果（1 节点、interval 12h）。
- 已验证失败路径与新文案：state 的 `last_error` 为「拉取订阅 https://<上游主机>:<端口>/… 失败：**TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）**: tls: failed to verify certificate: x509: certificate has expired or is not yet valid: …」。旧二进制（0.3.3-dev）使用通用文案「TLS 证书校验失败（自建面板请配置受信任证书）」；0.3.4-dev 起按五类细分（见下）。

**根因**

- 上游 3x-ui 面板的 HTTPS 证书（Let's Encrypt，IP 证书）已于 **2026-12-14T15:19:02Z（北京时间 2026-12-14 23:19:02）过期**；本机系统时间正确；不是 Mirage 缺陷，也不是本机时钟错误。上游地址/路径不入库。

**TLS 证书五类文案（0.3.4-dev，`internal/fetch`）**

| 类别 | 文案 | 处理 |
|---|---|---|
| 已过期 | `TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）` | 永久失败，退出 69、不重试 |
| 尚未生效 | `TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）` | 永久失败，退出 69、不重试 |
| 不受信任 | `TLS 证书不受信任（自建面板请把 CA 加入系统信任库，或通过 SSL_CERT_FILE 指定）` | 永久失败，退出 69、不重试 |
| 主机名不匹配 | `TLS 证书与主机名不匹配（检查订阅 URL 主机名与证书 SAN）` | 永久失败，退出 69、不重试 |
| 其它无效 | `TLS 证书无效（请检查上游证书配置）` | 永久失败，退出 69、不重试 |

> 说明：Go 1.24/1.25 对「尚未生效」也可能报 `Expired`，Mirage 结合证书有效期窗口与错误 Detail 区分；错误链经 `errors.As` 穿透 `*url.Error`/`*tls.CertificateVerificationError`，日志与 state 中的 URL 仍做脱敏。非证书网络错误（连接超时/DNS/5xx/非证书 TLS 握手错误）仍按临时失败重试并映射 75。

**处置与恢复**

1. 在上游面板续期证书（或修复其 ACME/反代配置）；本机无需改 Mirage 配置或 live。
2. 证书恢复后，下一轮 timer（最迟 30 分钟）或手动 sync 会自动恢复：`last_result=ok`、live/last-good 更新、`mirage-sync.service` 不再 failed。
3. **不要**在 Mirage 中跳过 TLS 校验；当前没有「自定义 CA」配置项。若上游为自建 CA，可把 CA 加入本机系统信任库，或通过 `SSL_CERT_FILE` 指定（Go 根证书加载规则；需在运行 sync 的环境/unit 中生效）。主机名不匹配则修正订阅 URL 主机名或证书 SAN。
4. 排查命令（用占位符，勿在工单贴真实 URL/sub-id）见 [ops-runbook.md §5.1](ops-runbook.md#51-tls-证书问题退出-69)。

---

## 6. 面板数据流、鉴权与安全下发

### 6.1 数据流与 SSE

- **REST 快照**：`/api/v1/{meta,overview,connections,proxies,rules,providers,config,logs,...}` 实时调用 mihomo controller（或 Xray gRPC），返回 JSON；写操作（关连接/切节点/测速/规则临时启停/Provider 更新/运行时设置/缓存清理）只改内核运行态；`/api/v1/config/*` 走 configstore。
- **SSE 推送**：`GET /api/v1/events`。每个数据源只有**一条上游流**（`/traffic`、`/memory`、`/connections?interval=1s`、`/logs`），`hub` 负责 fan-out：慢订阅者丢最旧帧、不阻塞发布端；`connections` 在发布端一次性序列化为 `[]byte` 共享给所有订阅者（5k 连接约 1.78MB，避免每客户端重复 marshal）；连接通道缓冲 1；SSE 15s 心跳；日志内存环 500 条，`/api/v1/logs` 可按级别/条数查询回填。
- **上游断线与重连**：内核/controller 重启时，面板 pump 每 **2s** 重连（日志流 30s 降噪；明确不支持时退出）；无需重启面板，SSE 客户端重连间隔 3s。内核重启期间面板请求报错/502 类错误，恢复后自动转好。
- **鉴权**：登录成功签发 `mirage_session` Cookie（`HttpOnly; SameSite=Lax; Path=/; Secure=<cookie_secure>`）+ CSRF token；除 `/healthz`、`/sub/{token}`、静态资源与 `/api/v1/auth/{login,session,logout}` 外，`/api/v1/*` 均需会话；非 GET/HEAD 还需 `X-CSRF-Token` 且 Origin 同源。会话为**内存表**（默认 12h），面板重启后全部失效。密码校验 argon2id（m=64MiB, t=3, p=2）；未知用户用 dummy hash 常量时间兜底。
- **登录限流**：按来源 IP，每分钟 10 次尝试；连续失败 5 次锁定 5 分钟（内存计数，重启复位）；TOTP 校验失败计入失败；超限返回 429。成功登录清零失败计数。
- **TOTP**：仅当 `auth.totp=true` **且**用户配置了 `totp_secret` 时要求登录 JSON 的 `totp` 字段；生产当前 `auth.totp=false`、用户无 `totp_secret`（off）。详见 [security-totp.md](security-totp.md)。
- **鉴权关闭时**：`auth.enabled=false` 不挂载中间件，`/api/v1/auth/*` 不注册并落入 SPA 回退；仅建议本机监听。生产 `auth.enabled=true`。

### 6.2 配置安全下发（D15）

```
编辑（表单/原文）→ L1 校验 → mihomo -t（或 xray run -test）
   → diff 展示 → 备份当前 live 到 panel-history/backup-*.yaml（0600）
   → 0640 原子写 live → PUT /configs 热重载（Xray：重启）→ GET /version 探测
   → 成功：写 audit.jsonl / actions.jsonl；失败：用备份回滚并再次重载
```

- 面板**不允许**绕过该流程直接写 live；`config.live_path` 未配置时写接口返回 501。
- 审计：`panel-history/audit.jsonl` 记录每次 apply（时间/actor/结果/sha 前后/diff hash/摘要，不写配置正文）；`actions.jsonl` 记录 17 类写操作（act/or/action/target/result/detail，≤200 字符，不写请求体/凭据）。均只追加、**无自动轮转**。
- **实际错误语义**（与旧稿不同处以代码为准）：
  - 内容与 live 相同：200，`applied=false`、`rolled_back=false`，`message=内容未变化（no-op），未重载`。
  - L1/`mihomo -t`/`xray run -test` 拒绝：**400**，`invalid=true`，live 字节不变。
  - 重载/探测/重启失败、但回滚成功：**500**，`rolled_back=true`，live 已恢复为应用前版本。
  - 回滚也失败，或写 live/备份失败：**500**，`rolled_back=false`（需人工介入；回滚失败时 message 含「回滚失败，需要人工介入」）。**不要**把 `rolled_back=false` 当成「已回滚」。
  - 未启用配置编辑：**501**。
  - `GET /api/v1/config/apply/progress` 返回 `{stage,finished,started_at,error?}`；XrayStore 未实现 `SetOnStage`，Xray apply 进度可能停在 `validating` 直到结束。
  - 面板 apply 的是**当前 live**，不是订阅输入层；下一次 `mirage sync` 会按输入重新渲染覆盖（预期边界）。需要长期保留的改动应改输入配置（`overlay.yaml`/`patches.yaml`）或订阅档案。
- **写操作审计**：`internal/panel/audit` 内存环 200 条 + 追加 `actions.jsonl`；覆盖连接关闭、切节点、Provider 更新/健康检查、规则启停、runtime patch、rule-provider 更新、缓存清理、订阅 CRUD/刷新/导入/复制、备份导入、配置 apply、手动同步等；成功/失败都记录，失败 detail 追加错误原因；`GET /api/v1/audit/actions?limit=50`（鉴权；最大 200；新→旧）。

### 6.3 同步器状态与手动触发（O1）

- `GET /api/v1/sync`（鉴权）：读 `sync.state_dir/state.json`，投影安全子集（不含 `subscription_userinfo_raw` 原文）；返回 `{available,state_dir,can_run,running,state?,last_run?,error?}`。state 不存在 → `available=false` 且无错误（尚未运行过）；目录/文件不可读或损坏 → `available=false` + `error`。
- `POST /api/v1/sync/run`（鉴权 + CSRF；忽略请求体）：执行 `sync.run_command` 固定 argv（不经 shell、不接受请求参数、首元素必须绝对路径、超时默认 120s）；**只要命令被执行（含非零退出码）就返回 200 + `{result:{exit_code,output,duration_ms,at,error?}, status}`**；未配置/未启用 501；并发锁冲突 409；超过 timeout 504。`output` 截断至 4KB。
- 退出码语义与 CLI 一致：0/no-op、69、75、78 等由前端按码提示；非零退出码会写一条 `action=sync.run result=error detail="exit=NN duration_ms=…"` 的审计（`actions.jsonl`）。
- 运行身份：`run_command` 以面板进程用户（生产 `www`）运行，需能写 `state_dir` 与 live。生产 `/home` 可写，实测面板触发可更新 state；标准布局 unit 已把 `/var/lib/mirage`、`/etc/mihomo` 列入 `ReadWritePaths`。与 timer 并发时依赖 sync 自身文件锁（另一进程拿到锁 → 退出 75，面板按临时失败提示；面板自身并发为 409）。
- 总览卡片展示结果、最近尝试/成功、节点数、配置/last-good SHA、待重载、错误、最近手动运行；15s 轮询。
- 2026-12-15 11:02 面板「立即同步」实测返回 `exit_code=69`（duration 183ms），`actions.jsonl` 记录 `sync.run|error|exit=69`；state 更新为新文案，live 未变。

### 6.4 订阅档案、内置订阅与备份（P9–P12）

- 档案：`remote`（远程 URL 拉取）或 `manual`（直接内容）；`profiles.dir` 0700、单档案 JSON 0600、原子写；内容 ≤5 MiB、节点数 ≤5000、`proxies` 非空、节点需有 name/type 且唯一；URL 仅 http(s)；远程拉取 20s 超时、拒绝 HTML、失败保留旧快照（HTTP 502）。
- 内置订阅：`GET /sub/{token}`（**不鉴权，token 即凭证**；32 位小写 hex；`Cache-Control: no-store`；`Content-Disposition: attachment`），可直接填入 `sources.yaml`（本机/反代）或外部客户端；token 泄露等于订阅泄露。`GET /api/v1/profiles/{id}/subscription` 为需鉴权的 YAML 预览（inline）。
- 用量：解析 `Subscription-Userinfo`（upload/download/total/expire）与 `Profile-Update-Interval` → `interval_hours`；缺失保留原值；只展示，不参与 sync/配额。
- 备份/恢复：`GET /api/v1/backup/export` 导出整包 JSON（仅档案：名称/类型/URL/UA/间隔/token/用量/内容快照；**不含**面板密钥、用户哈希、controller secret、live、审计）；`POST /api/v1/backup/import?mode=merge|replace`（默认 merge 同名跳过；replace 先清空；请求体上限 64MiB；导入前整包预校验，非法零变更；token 非法/冲突回退新生成）。备份含节点凭据，按敏感文件保管。
- `/api/v1/profiles/export?format=yaml|json` 只导出全部节点（不含 URL/token/用量）；`POST /api/v1/profiles/{id}/duplicate` 复制档案（新 ID/token、名称加「 (副本)」）。重名节点默认 409，可 `replace=true`。

---

## 7. 模块职责

### 7.1 同步器与基础设施（`cmd/mirage` + `internal/*`）

| 包 | 职责 |
|---|---|
| `internal/cli` | 子命令（init/sync/serve/status/rollback/version）、flag 解析、退出码映射；`serve` 装配面板（面板配置、core/configstore/profiles/auth/syncview/audit、优雅退出） |
| `internal/app` | 编排同步流水线、失败策略、状态提交、last-good 维护；init/status/rollback |
| `internal/config` | 三个输入 YAML 严格解析/校验（sources/overlay/patches） |
| `internal/fetch` | 订阅 HTTP 拉取（超时/重试/大小上限/HTML 检测/TLS 证书五类诊断）；返回数据+元数据 |
| `internal/merge` | 深合并、指令、占位、默认分组、悬空检查（纯函数） |
| `internal/patch` | 节点字段补丁（纯函数；运行期冲突 78） |
| `internal/validate` | L1 结构检查 + `mihomo -t`（超时/stderr 截断/环境错误） |
| `internal/deploy` | 原子写、controller 重载、探测、last-good 回滚 |
| `internal/state` | `state.json` 原子读写、`flock` 锁、幂等判定 |
| `internal/fsutil` / `internal/log` / `internal/version` | 临时文件/权限/fsync、脱敏日志、版本注入 |

### 7.2 面板（`internal/panel/*` + `web/` + `api/`）

| 包/目录 | 职责 |
|---|---|
| `internal/panel`（`panel.go`） | 面板生命周期（监听、HTTP server、信号关闭） |
| `internal/panel/panelcfg` | `panel.yaml` 严格解析与默认值/校验（listen/core/config/auth/profiles/sync） |
| `internal/panel/server` | 路由、JSON/SSE、config 脱敏、上游 pump 重连、apply 进度、同步联动、备份/订阅/审计/DNS/runtime/config 处理器 |
| `internal/panel/hub` | 泛型发布/订阅（慢订阅者丢最旧帧；连接快照共享字节） |
| `internal/panel/core` | 统一内核接口（Meta/Overview/Connections/Proxies/Rules/Streams/Controller/ProviderReader/ProviderDetailReader/TagReader/DNSTester/RuleProviderReader 等能力探测） |
| `internal/panel/adapters/mihomo` | mihomo REST + HTTP 流实现（只读 + 运行态操作；provider/runtime/DNS/缓存） |
| `internal/panel/adapters/xray` | Xray gRPC 统计/Tag、配置校验/重启/探测（`xray` build tag；无 tag 时 stub 降级 501） |
| `internal/panel/configstore` | 配置读取/L1/内核校验/diff/备份/安全下发/回滚/审计（FileStore + MockStore + XrayStore；apply 阶段回调） |
| `internal/panel/audit` | 写操作审计：`Entry{Time,Actor,Action,Target,Result,Detail}`；内存环 200 + `actions.jsonl`（0600，无轮转） |
| `internal/panel/auth` | 用户文件（0600 强校验）、argon2id、内存会话、CSRF、TOTP、登录限流/锁定、登录审计日志 |
| `internal/panel/profiles` | 订阅档案仓库（FileStore/Mock）、远程拉取、节点导入/导出/复制、内置 token、用量解析、整包备份/恢复 |
| `internal/panel/syncview` | 只读 `state.json` 投影 + 固定 argv 手动同步（超时/并发锁/输出截断） |
| `internal/panel/mock` | `--mock-core` 假内核（演示/压测/截图，不连真实 mihomo） |
| `internal/panel/webui` | `go:embed` 前端产物 + SPA 回退 |
| `web/` | SolidJS + Vite + uPlot 前端源码（9 tab：总览/连接/流量/代理/订阅/规则/日志/配置/设置）；`make web-build` 产物 embed 进二进制，不入库 |
| `api/openapi.yaml` | 面板 HTTP/SSE 全量契约：**v0.3.0，56 operations / 50 paths / 69 schemas**（`servers=[/]`、`cookieAuth` + `csrfToken`；`9521b86` 重写，覆盖 P0–P14 与 O1–O4；YAML 解析与路由差集校验通过） |
| `api/xray/stats/` | 手写最小 wire-compatible Xray Stats proto（仅 `xray` build tag） |
| `deploy/`、`scripts/` | systemd/示例配置模板；`install.sh`、`e2e-real.sh`、`perf.sh`、`ui-shots.mjs` |
| `scripts/ui-shots.mjs` | CDP 截图/浏览器堆测量（当前 19 张截图与 README 的复现入口） |

依赖方向：`cmd/mirage → internal/cli → internal/panel → {server, hub, core, adapters, configstore, auth, profiles, syncview, audit} → internal/model`；同步流水线不得反向依赖面板。`web/` 仅在构建期参与，运行期由 Go embed 提供。

---

## 8. 当前实例快照（2026-12-15 11:05 左右）

- **服务**：`mirage-kernel` active、`mirage-panel` active、`mirage-dashboard` active、`mirage-sync.timer` active（waiting）、`mirage-sync.service` failed（最近一次退出 69；预期，见 §5.3）。timer 下次触发为每 30 分钟；开机首次 45s。
- **监听**：`127.0.0.1:7891`、`127.0.0.1:9091`、`127.0.0.1:8081`、`0.0.0.0:8443`；**6060 无监听**。
- **版本**：mirage `0.3.4-dev`/`ec5e061`；mihomo `v1.19.34`；nginx `1.30.6`。
- **同步状态**：`last_result=source-unavailable`（截至 2026-12-15 11:05 最近一次尝试；`last_attempt_at` 每 30 分钟变化）；`last_success_at=2026-12-14T23:10:09+08:00`；`last_config_sha256=last_good_sha256=579bb8bd…`；`reload_pending=false`；controller online；订阅 1 节点、interval 12h。
- **面板**：`auth.enabled=true`（admin 单用户、TOTP off、cookie_secure=true、session 12h）；配置编辑/订阅档案/写审计/同步联动/内置订阅均启用；pprof 关闭。
- **入口**：`https://<host>:8443/`（nginx 自签证书）→ 面板；`/ui`、`/ui/` 302 到 `/`；`GET /healthz` 免鉴权；`GET /sub/{token}` 凭证即鉴权。
- **审计**：`actions.jsonl` 含 `configs.patch|ok|admin`（2026-12-14）与 `sync.run|error|exit=69`（2026-12-15 11:02）；`audit.jsonl` 两条 no-op apply（2026-12-14）。均不含凭据/配置正文。
- **资源**：面板 RSS ≈14.8MB（重启后登录一次；登录瞬时 argon2id 64MiB）；mihomo ≈109MB；5k 连接压测数据见 §3.1 与 [perf-report.md](perf-report.md)。

---

## 9. 清理记录（2026-12-14 至 2026-12-15）

### 9.1 生产 `/home/Mirage`：260MB → 85MB（`du -sh` 实测 85M）

**删除**

- 22 个旧版本/临时二进制：`0.1.0–0.3.2` 各版本 `.bak`、`mirage-linux-arm64`、`mirage.bak-*` 等；保留当前 `mirage`、`mihomo`、回滚备份 `mirage-0.3.3.bak`。
- 目录/文件：`test-artifacts-20261210/`、`screenshots-2026-12-14/`、`config/overlay.yaml.bak-*`（2 个）、`config/panel.yaml.bak-o1`、`logs/mirage.log`、`logs/start.log`、`scripts/patch-metacubexd.py`、`bootstrap.yaml`、`VERSION`、`SHA256SUMS`。

**保留**

- 当前配置（`sources/overlay/patches/panel/panel-users`）、`state/`（state.json、last-good.yaml、lock）、`mihomo/`（config.yaml、country.mmdb、cache.db）、`panel-history/`（audit.jsonl、actions.jsonl）、`panel-profiles/`、`logs/{panel,mihomo}.log`、`nginx/`（配置与日志）、`tls/`、`scripts/{start,stop,run-once,e2e-real,install}.sh`、`deploy/`、`LICENSE`。
- **所有非 git MD 未修改/未删除**：`README-DEPLOY.md`、`README-PANEL.md`、`README.md`、`CHANGELOG.md`、`TEST-REPORT-2026-12-10.md`、`RELEASE-v0.2.*-PASTE.md`、`README-DEPLOY.md.bak-*`、`docs/*`（旧版本快照）等；`/root/README-DEPLOY.md.bak-202612141643` 也保留。其中 `README-DEPLOY.md`/`README-PANEL.md` 为历史部署文档，部分内容已过时（如 `bootstrap.yaml`、live 0600、`MIRAGE_SYNC_INTERVAL`、旧 `mirage.service`/`PartOf`），**以本仓库 `docs/` 为准**。
- 安全残留：`/root/.mirage-panel-initial-password`（0600）仍存在且为有效初始密码；改密后请删除（见 [ops-runbook.md §6](ops-runbook.md#6-安全运维)）。

### 9.2 仓库侧清理

- 旧的分阶段验收截图 **97 张**（sprint-a/b/c、kumo-fidelity、p8-6/p8-7/p8-8/p8-9、p9–p14、o1–o4、旧 panel-*.png、xray-*.png）全部删除；替换为 **19 张当前 UI 截图 + [docs/screenshots/README.md](screenshots/README.md)**（浅色/深色/移动端/英文，1440×1100 与 390×844；mock 内核 + 合成数据：`*.example.com`、全零 UUID、临时 state；不含真实凭据）。浏览器 JS 堆约 2.4–4.2MiB（演示 24 连接）。
- 当前截图：`panel-{overview,connections,traffic,proxies,subscriptions,rules,logs,config,settings,login}.png`（login 为 1440×1000）、`panel-dark-*` 4 张、`panel-mobile-*` 3 张、`panel-en-*` 2 张 + `README.md`。
- 构建产物：根目录 `mirage`/`mirage-xray`、`web/dist`、`internal/panel/webui/dist`、`dist/` 均不入库；收尾时由 lead 统一清理。收尾构建已生成 `dist/`（`make release RELVER=0.3.0`：4 二进制 + `SHA256SUMS`，0.3.0 / `ec5e061`），收尾后按发布流程清理、可随时用同一命令重建；`web/node_modules` 保留供开发构建。
- 验证：`make check`、`go test -tags xray ./...`、`go test -race ./...`、xray build/vet、linux/arm64 交叉构建、`make web-check`、`make release RELVER=0.3.0` 均通过；真实内核 E2E 与 5k 压测结果见 §3.1。

---

## 10. 已知限制、历史变更与文档关系

### 10.1 已知限制与待办

1. **`v0.3.0` 待打 tag**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` 为发布候选（`ec5e061`，与生产 `0.3.4-dev` 同 commit），tag 待用户确认；`v0.1.0` 未单独发布。生产运行的是 `0.3.4-dev`，不是正式发布版本号。
2. **目标 VPS / 24h soak / 浏览器堆@5000 待回填**：Debian 12 arm64 真机验收（含 TUN 冒烟）、`scripts/perf.sh --connections 5000 --soak 86400`、Chrome CDP 5k 连接堆测量尚未在目标环境完成；当前数据来自本地/mock 与开发环境。回填项见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md) 与 [design.md §12.7](design.md)。
3. **Xray 未安装/未启用**：生产 `core.kind=mihomo`，未安装 xray-core；Xray 能力需 `make build-xray` 变体 + `core.kind: xray`。Xray 模式仅统计/Tag/配置安全下发，连接列表、代理、规则、日志推送返回 501，DNS 查询 501；统计需在 Xray 配置开启 `policy.system.stats*`；`XrayStore` 未实现 `SetOnStage`（进度阶段可能不更新）；重启命令默认 `systemctl restart xray`（`config.restart_argv` 可配）；双核同时管理未启用。
4. **单管理员**：仅单用户 `admin`；无只读账号/多用户/角色，无 TOTP 恢复码/备用管理员；忘记 TOTP 只能 SSH 改文件并重启（见 [security-totp.md](security-totp.md)）。
5. **审计与备份无轮转**：`actions.jsonl`/`audit.jsonl` 只追加不自动轮转；`panel-history/backup-*.yaml` 无保留周期；`panel.log`/`mihomo.log`/`nginx/*.log` 无内置 logrotate。需按 [ops-runbook.md §7](ops-runbook.md#7-清理与保留策略) 手工归档/轮转。
6. **TLS 自定义 CA 未支持**：无 `custom CA` 配置项；自建上游 CA 依赖系统信任库或 `SSL_CERT_FILE`；不提供跳过校验开关。
7. **pprof 仅可选**：生产已移除 `--pprof`（6060 关闭）；需排障/压测时临时启用或使用 `scripts/perf.sh` 的 mock 实例；不要长期暴露，即使只在 127.0.0.1。
8. **当前同步失败事件**：上游证书过期导致持续 69，属外部依赖；恢复后自动恢复，见 §5.3。
9. **已解决/不再成立的历史限制**：OpenAPI 契约已在 `9521b86` 补全为 v0.3.0 全量（56 ops/50 paths/69 schemas）；旧的分阶段截图与过期部署描述已清理；6060 常驻已取消。
10. **已知行为细节**（排查时避免误判）：
    - `PATCH /api/v1/configs`：非 `log-level` 键或类型错 → 400；非法 `log-level` 值由内核拒绝 → 500。
    - `PATCH /api/v1/rules/disable`：非数字/负下标 → 400；越界/空集合由内核/mock 返回错误 → 500（文案可读，如「规则下标 9 越界」）。
    - `GET /api/v1/providers/{name}` 未知 provider → 500（adapter 普通 error，未映射 404）。
    - `auth.enabled=false` 时 `/api/v1/auth/*` 不挂载，落入 SPA 回退；生产已启用鉴权。
    - 订阅默认 UA 为 `mirage/<version>`（档案可逐条覆盖）；个别按 Clash UA 分发的机场请在新建远程订阅时填 `clash.meta`。
    - `mirage-sync.service` 退出 69 时保持 failed 是设计行为；`mirage-sync.timer` 仍继续调度。
    - 面板 apply 的 live 改动会被下一轮 sync 覆盖（输入层是渲染源），属预期边界。
    - 同步日志只在 journald；`logs/mirage.log` 已清理；不要把旧文档中的路径当现状。
11. **非 git 部署文档**：`/home/Mirage/*.md` 与 `/root/README-DEPLOY.md.bak-*` 为历史记录，按用户约束未修改；其中部分命令/路径已过时，不要照抄。

### 10.2 与标准布局（`/opt/mirage`）的关系

仓库的标准安装布局（`scripts/install.sh`、`docs/design.md §6.1`）是：

| 角色 | 标准布局 | 生产 `/home/Mirage` |
|---|---|---|
| 二进制 | `/opt/mirage/mirage`（+ `/usr/local/bin/mirage` 软链） | `/home/Mirage/bin/mirage`（+ `bin/mihomo`） |
| 输入/面板配置 | `/etc/mirage/{sources,overlay,patches,panel,panel-users}.yaml`（0700/0600） | `/home/Mirage/config/*.yaml`（0600 www:www） |
| live 配置 | `/etc/mihomo/config.yaml`（`080` 目录、0640） | `/home/Mirage/mihomo/config.yaml`（0700/0640 www:www） |
| 状态 | `/var/lib/mirage/{state.json,last-good.yaml,lock}`、`panel-profiles/`、`panel-history/` | `/home/Mirage/state/`、`/home/Mirage/panel-profiles/`、`/home/Mirage/panel-history/` |
| 运行用户 | 模板未指定 `User=`（默认 root）；`install.sh` 不创建用户 | kernel/sync/panel 为 `www:www`；nginx 反代（dashboard）为 root |
| 内核/反代 | 内核示例 `deploy/mihomo.service.example`（含 `ExecStartPre=mirage sync --no-reload`）；反代由用户自备，不在仓库 | 生产定制 `mirage-kernel.service`（无 ExecStartPre）与 `mirage-dashboard.service`（独立 nginx，`/opt/ace/server/nginx/sbin/nginx`，配置 `/home/Mirage/nginx/nginx.conf`） |
| 安装脚本 | `scripts/install.sh` 安装 `mirage-sync.service`+`timer`，`--panel` 额外安装 `mirage-panel.service`；不安装内核/反代 unit，不创建用户，`--uninstall` 保留配置/状态 | 手工部署；unit 与路径为本机定制；`scripts/` 与 `deploy/` 为副本/历史 |

- 不要混用两套布局：若走 `install.sh`，按标准布局配置并在 `deploy/mirage-panel.service` 沙盒下运行；若沿用生产 `/home/Mirage`，保持现有 unit/属主/路径。
- 生产布局的 `www` 属主、`www:www` 0640 live、`/home/Mirage/config` 0700 与标准布局的 root/mihomo 组设计不同；迁移时需同步调整 unit、目录权限与 `panel.yaml` 的 `config.group`。
- 仓库 `deploy/` 模板与生产 unit 的已知差异：`deploy/mirage-panel.service` 用 `ExecStart=/opt/mirage/mirage serve`（依赖默认 `/etc/mirage/panel.yaml`）且无 `User=`；`deploy/mirage-sync.service` 用默认路径、无 `--dir/--config/--state-dir/--mihomo` 显式参数；`deploy/mirage-sync.timer` 已与生产一致（45s/30min/Persistent）。生产 unit 为准，模板用于新部署参考。

### 10.3 历史变更

| 日期 | 变更 |
|---|---|
| 2026-12-14 | 生产迁移到 5 个 systemd unit（kernel/sync/timer/panel/dashboard）；mihomo 不再由 `scripts/start.sh` 拉起；controller 收紧到 `127.0.0.1:9091`；旧外置 UI 下线，`/ui`、`/ui/` 302 到新面板、`external-ui` 移除；`0.3.3-dev` 部署；配置/鉴权/订阅/审计等 P3–P14、O1–O4 能力上线 |
| 2026-12-15 | 升级 `0.3.3-dev → 0.3.4-dev`（`ec5e061`）；回滚备份 `mirage-0.3.3.bak`；timer `OnBootSec` 60s → 45s；面板移除 `--pprof`（6060 关闭）；TLS 证书五类诊断（`cb4bc6c`）；登录页/图标回归修复（`715400b`）；OpenAPI 全量契约（`9521b86`）；清理 260MB→85MB；截图 97→19；文档按 0.3.4-dev 现状重写 |
| 发布轨迹 | `v0.1.0` 未单独打 tag（内容并入 `v0.2.0`）；`v0.2.0`、`v0.2.1`、`v0.2.2` 已打 tag；`v0.3.0` 候选待确认；24h soak/VPS 真机/浏览器堆@5000 仍待回填 |

### 10.4 文档关系

- 设计与决策事实来源：[design.md](design.md)（D1–D16、§16）；实施里程碑与验收证据：[plan.md](plan.md)；优化排期：[optimization-roadmap.md](optimization-roadmap.md)。
- 运维操作：[ops-runbook.md](ops-runbook.md)；TOTP：[security-totp.md](security-totp.md)；面板功能对照：[panel-parity.md](panel-parity.md)；性能：[perf-report.md](perf-report.md)；UI 记录：[panel-ui.md](panel-ui.md)、[panel-v2-proposal.md](panel-v2-proposal.md)、[kumo-reference.md](kumo-reference.md)。
- 发布：[release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)（候选）；历史版本 [release-notes-v0.2.2.md](release-notes-v0.2.2.md)、[release-notes-v0.2.1.md](release-notes-v0.2.1.md)、[release-notes-v0.2.0.md](release-notes-v0.2.0.md)、[release-checklist.md](release-checklist.md)（v0.1 历史清单，保留为历史记录）。
- 截图索引：[screenshots/README.md](screenshots/README.md)；用户文档：[../README.md](../README.md)；变更日志：[../CHANGELOG.md](../CHANGELOG.md)；协作公约：[../AGENTS.md](../AGENTS.md)。
- 生产机上的 `/home/Mirage/*.md`、`/home/Mirage/docs/*`、`/root/README-DEPLOY.md.bak-*` 为非 git 历史文档，本次未改动；与本文冲突时以仓库文档与 2026-12-15 实测为准。

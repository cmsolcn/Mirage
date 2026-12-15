# Mirage 运行时架构与模块说明

> 适用版本：**v0.3.0 发布候选（2026-12-15 第四轮）**；当前生产运行 `mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，linux/amd64；第四轮重部署）。
> 本文描述**当前标准布局生产**的运行态；旧 `/home/Mirage`（www + nginx + timer）已停用归档，仅在第 10 节与 [ops-runbook.md](ops-runbook.md) 中作为回滚/追溯记录保留。
> 相关：[design.md](design.md)（事实来源）、[ops-runbook.md](ops-runbook.md)（操作手册）、[README.md](../README.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)。

---

## 1. 总览

Mirage 是「面板 + 同步器」统一项目：同一个静态二进制 `mirage` 提供 `sync/init/status/rollback/serve/version`。当前生产只运行**两个常驻服务**：

```
                    ┌──────────────────────────── 订阅来源（0600 配置）────────────────────────────┐
                    │ HTTP 订阅（Clash YAML / base64 URI / 明文 URI 列表）或 source.nodes / 节点 URI │
                    └───────────────────────────────────┬─────────────────────────────────────────┘
                                                        │ ① 拉取/读取 → ② subconv 规范化（D17）
┌───────────────────────────────────────────────────────▼─────────────────────────────────────────┐
│ mirage-panel.service（/opt/mirage/mirage serve，root，systemd 沙箱）                            │
│  · 原生 HTTPS 0.0.0.0:8443（自签证书；TLS1.2+/HTTP2；auth + CSRF + TOTP + 限流）                │
│  · 9 tab v3 自研前端（内嵌；左侧分组导航+顶栏/⌘K） + /api/v1/* + SSE + /healthz + /sub/{token} │
│  · 配置安全下发（L1 → mihomo -t → diff → 原子写 → 重载 → 探测 → 回滚 → 审计）                   │
│  · 订阅档案（写路径经 subconv 规范化） / 备份恢复 / 操作审计 / DNS 查询                          │
│  · 内置定时同步调度器：每 30m 以固定 argv 子进程执行 /opt/mirage/mirage sync（D18）              │
│  · 只读 /var/lib/mirage/state.json 展示同步状态；手动触发 POST /api/v1/sync/run                   │
└───────────────┬──────────────────────────────────────────────────────────────┬──────────────────┘
                │ ② 手动/定时 sync 子进程（同一固定 argv、超时/互斥/文件锁）        │ dashboard HTTP（loopback）
                │ ③ 写 live /etc/mihomo/config.yaml + /var/lib/mirage/last-good     ▼
                │ ④ controller 热重载 + 探测                                 ┌─────────────────┐
┌───────────────▼─────────────────────────────────────────────────────┐    │ mihomo controller │
│ mirage-kernel.service（root + CAP_CHOWN/NET_ADMIN/NET_RAW/BIND）     │◄───│ 127.0.0.1:9091    │
│  ExecStartPre=/opt/mirage/mirage sync --no-reload                    │    └─────────────────┘
│  ExecStart=/usr/local/bin/mihomo -d /etc/mihomo                     │
│  · mixed-port 127.0.0.1:7891（--no-tun，TUN 关闭）                   │
│  · 读取 /etc/mihomo/{config.yaml,Country.mmdb}；日志 journald        │
└──────────────────────────────────────────────────────────────────────┘
```

- **同步流水线不依赖面板**：`mirage sync` 是独立命令/进程；面板只是触发者之一（内置调度/手动触发）。面板停止时内核继续运行；面板部署模式下内置调度随面板停止（需要无面板定时同步时用 sync-only 的 `mirage-sync.timer`）。
- **失败不炸线**：候选未通过 L1/`mihomo -t` 绝不替换 live；重载/探测失败自动回滚 `last-good`；回滚失败退出 70（同步）或 500 `rolled_back=false`（面板）。
- **默认最小暴露**：只有 8443 对外（原生 HTTPS + 鉴权）；7891/9091 仅 loopback；无 nginx、无 8081、无 6060（pprof 关闭）；生产 TUN 关闭。

---

## 2. 部署拓扑与 systemd 单元（2026-12-15 第二轮迁移后）

| 单元 | 状态 | 关键配置 |
|---|---|---|
| `mirage-kernel.service` | **active** | `ExecStartPre=/opt/mirage/mirage sync --no-reload`；`ExecStart=/usr/local/bin/mihomo -d /etc/mihomo`；root；`AmbientCapabilities/CapabilityBoundingSet = CAP_CHOWN CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`（`CAP_CHOWN` 为 2026-12-15 迁移修复 `3c439d8`，用于把 live 属组 chown 为 `mihomo`）；`DeviceAllow=/dev/net/tun rw`（保留，生产 `--no-tun`）；`LimitNOFILE=1000000`；`NoNewPrivileges=yes`、`ProtectSystem=strict`、`ProtectHome=yes`、`PrivateTmp=yes`、`ReadOnlyPaths=/etc/mirage`、`ReadWritePaths=/etc/mihomo /var/lib/mirage`；`Restart=on-failure`；`Wants/After=network-online.target` |
| `mirage-panel.service` | **active** | `ExecStartPre=/bin/test -f /etc/mirage/panel.yaml`；`ExecStart=/opt/mirage/mirage serve`；`After/Wants=mirage-kernel.service`；`Restart=always`；`NoNewPrivileges=yes`、`ProtectSystem=strict`、`ProtectHome=yes`、`PrivateTmp=yes`、`ReadOnlyPaths=/etc/mirage`、`ReadWritePaths=/etc/mihomo /var/lib/mirage`；`LimitNOFILE=65536` |
| `mirage-dashboard.service（旧，nginx）` | **已停用并移除** | 原 8443 nginx TLS 反代 → 127.0.0.1:8081；旧 unit 文件在迁移前备份 tar 中可恢复；旧 nginx 配置/证书留在 `/home/Mirage/nginx`、`/home/Mirage/tls` 归档 |
| `mirage-sync.service/.timer（旧）` | **已停用并移除** | 仅 sync-only 安装使用（`OnBootSec=45s`/`OnUnitActiveSec=30min`/`Persistent=true`）；面板模式由内置 `sync.auto_interval` 取代 |

- **启动顺序**：`mirage-kernel` 先执行 `ExecStartPre` 预同步（`--no-reload`；live 已存在时的可恢复失败不阻止启动），再启动 mihomo；`mirage-panel` 在 kernel 之后启动，加载 TLS 证书与用户文件，启动内置调度器（首次 30m 后触发）。
- **systemd 沙箱与 CAP_CHOWN**：`mirage-kernel` 以 root 但受 `NoNewPrivileges` + `CapabilityBoundingSet` 约束；`ExecStartPre` 的 sync 需把 `/etc/mihomo/config.yaml` chown 为 `root:mihomo`（`config.group`）。缺少 `CAP_CHOWN` 时生产迁移首轮失败（退出 74/IOERR），`3c439d8` 补齐后成功；若修改 unit 能力集，务必保留 `CAP_CHOWN`。
- 旧 `/home/Mirage` 归档：旧 `www` 用户、`mirage-kernel/panel/sync/dashboard` 四服务与 nginx 均不再运行；旧目录/二进制/配置/证书/非 git 文档保留；旧初始密码文件已删除；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（含旧 units、旧 config、TLS、nginx、mihomo config）。

---

## 3. 端口与监听（实测）

| 地址 | 进程 | 用途 | 暴露 |
|---|---|---|---|
| `0.0.0.0:8443` | `mirage`（`mirage-panel`） | 面板原生 HTTPS（TLS 1.2+、HTTP/2；自签证书） | 对外（建议防火墙限制来源） |
| `127.0.0.1:7891` | `mihomo`（`mirage-kernel`） | mixed 代理端口（`--mixed-port 7891`） | 仅本机 |
| `127.0.0.1:9091` | `mihomo`（`mirage-kernel`） | external-controller（secret 鉴权；`--controller-port 9091`） | 仅本机 |
| 无 | — | `8081`（旧面板 loopback）、`6060`（pprof 未启用）、nginx 8443 | — |

- 2026-12-15 第二轮迁移后实测：仅上述三个监听；`mirage-dashboard`/`mirage-sync.timer` 不在 active 列表；系统 nginx 其它站点不受影响。
- 旧布局端口（已归档）：7891/9091/8081/nginx 8443；`mirage-panel` 仅 127.0.0.1:8081。

---

## 4. 当前版本与验证（2026-12-15 第四轮）

| 项 | 值 |
|---|---|
| 生产二进制 | `/opt/mirage/mirage` = `mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，go1.24.4，linux/amd64；plain 构建含内嵌前端；第四轮重部署）；同目录仅 `mirage-b543ef6.bak` 一个回滚备份 |
| 内核 | `/usr/local/bin/mihomo` = v1.19.34 |
| 代码 HEAD | `d5a1d23`（第四轮：`e5f1ca5` Proxy.all + `95e5469` 一条命令安装/卸载 + `d5a1d23` UI 修复/代理页/内核内存/截图 v3.1）；第三轮 `b543ef6`、第二轮 `3c439d8` 为历史；文档回填由 lead 另提交（docs-only） |
| 服务 | `mirage-kernel` + `mirage-panel` 均 active；无 `mirage-dashboard`/`mirage-sync.timer` |
| 入口 | `/healthz` 200（`version=0.3.4-dev`、`commit=d5a1d23`）；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；登录 200；无 CSRF 写 403；带 CSRF 同步 run 200（exit 0）；登录后 `debug.FreeOSMemory()` 归还 argon2id 临时内存 |
| 真实订阅 | 通用格式 base64 URI（6 节点：1 SS + 5 VLESS Reality；响应头 `text/html`、正文 base64，无 `Subscription-Userinfo`）；真实凭据仅置于 `/etc/mirage/sources.yaml`（0600），不入库/文档/截图 |
| 同步状态 | `state.json`：首次完整同步 `reloaded`，当前 `last_result=no-op`；`source.proxy_count=6`、`http_status=200`；`controller=v1.19.34`；`mihomo.validate_ok=true`；`reload_pending=false`；`last_error` 空；live 与 `last-good` sha 均 `22079a39292ca5e627ba0e2e8e88e4ec92f292880c4558da97caebc14e4265f1`（live 3612 字节）；`last_success_at=2026-12-15T13:06:22+08:00` |
| 节点/代理 | controller `/proxies` 含 6 节点 + 分组 `PROXY`/`自动`；6/6 节点 delay 通过，**102–192ms**（临时沙箱早期 346–1735ms 仅参考）；经 `127.0.0.1:7891` 访问 `generate_204` → **204，约 48ms** |
| 浏览器 | Chromium CDP（生产 HTTPS，自签；`b543ef6`）：登录 200；9 tab 全部存在且可切换；总览/代理/订阅/规则正常渲染；console error/warning 0；横向溢出 0；`⌘K` 命令面板在 mock 浏览器验证筛选/Enter 跳转；第二轮页面内存约 52MB（浏览器/页面侧，非面板后端 RSS） |
| 面板 RSS | 登录后约 15–18MB（生产 CDP 实测约 17.8MB）；旧面板 ≈20.5MB；修复前（argon2id 临时 64MiB 未归还）曾 ≈98MB；mihomo ≈62.5MB（当前 65.6MB 波动）属内核进程、不计入面板预算 |
| 真实 E2E | `scripts/e2e-real.sh`（真实订阅 + 真实 mihomo v1.19.34，临时目录，TUN 关闭）**PASS=13 / FAIL=0** |
| 测试/预算 | 前端（第三轮）：vitest 8 文件 37 passed；JS gzip 89.4KB / CSS gzip 14.3KB；浏览器 JS 堆（mock 5000 连接，CDP GC 后）各页 2.15–4.15MiB（v2 基线 4.08–4.51MiB）、500 连接 2.15–3.16MiB、24 连接 3.5–4.7MiB；DOM 213–469。后端：第三轮仅 `b543ef6` 4 行；Go 测试基线沿用第二轮（425 函数：默认 412 / xray 423；最终树已由 lead 复核通过）；perf 5000/10s 未重跑；@5000 目标机复测与 24h soak ⏳ |

---

## 5. 配置与文件权限（标准布局）

| 路径 | 属主/权限 | 内容 |
|---|---|---|
| `/opt/mirage/mirage` | root:root 0755 | 单二进制；`/usr/local/bin/mirage` 软链 |
| `/usr/local/bin/mihomo` | root:root 0755 | 内核 |
| `/etc/mirage/` | root:root 0700 | 配置目录 |
| `/etc/mirage/{sources,overlay,patches,panel,panel-users}.yaml` | root:root 0600 | 输入/面板/用户（哈希/TOTP）；`sources.yaml` 含真实订阅凭据；`overlay.yaml`/`panel.yaml` 含 controller secret |
| `/etc/mirage/tls/` | root:root 0700 | `panel.crt` 0644、`panel.key` 0600（迁移时复用旧自签证书） |
| `/etc/mihomo/` | root:mihomo 0750 | 内核工作目录 |
| `/etc/mihomo/config.yaml` | root:mihomo 0640 | live（6 proxies；`mihomo -t` 通过） |
| `/etc/mihomo/Country.mmdb` | root:root 0644 | 有效 geodata（小写 `country.mmdb` 规范为 `Country.mmdb`；旧归档中的无效文件未复用） |
| `/var/lib/mirage/` | root:root 0700 | `state.json`、`last-good.yaml`、`lock`、`panel-history/`（`audit.jsonl`、`actions.jsonl`、`backup-*.yaml`）、`panel-profiles/` |
| `/etc/systemd/system/mirage-{kernel,panel}.service` | root:root 0644 | 两服务模板（见 §2） |

**`/etc/mirage/panel.yaml` 关键项（不含密钥）**：`listen: 0.0.0.0:8443`；`tls.cert_file/key_file=/etc/mirage/tls/panel.{crt,key}`；`core.kind=mihomo`、`core.controller=http://127.0.0.1:9091`；`config.live_path=/etc/mihomo/config.yaml`、`config.binary=/usr/local/bin/mihomo`、`config.workdir=/etc/mihomo`、`config.history_dir=/var/lib/mirage/panel-history`、`config.group=mihomo`；`profiles.dir=/var/lib/mirage/panel-profiles`；`auth.enabled=true`、`auth.file=/etc/mirage/panel-users.yaml`、`auth.cookie_secure=true`、`auth.totp=false`（单用户 `admin`；口令由部署者设置，不入库）；`sync.state_dir=/var/lib/mirage`、`sync.run_command=[...固定 argv...]`、`sync.timeout=120s`、`sync.auto_interval: 30m`。
**`/etc/mirage/sources.yaml`**：真实订阅 URL（或节点 URI / `source.nodes`）；`mihomo.binary=/usr/local/bin/mihomo`、`config_path=/etc/mihomo/config.yaml`、`state.dir=/var/lib/mirage`；生产 `--no-tun` 写为 `tun.enable: false`（overlay）。
**`/etc/mirage/overlay.yaml`**：`mixed-port: 7891`、`external-controller: 127.0.0.1:9091`、随机 secret、`tun.enable: false`、DNS/分组/规则；`--geodata` 安装有效 `Country.mmdb`。
**`/etc/mirage/patches.yaml`**：当前可留空/默认模板（真实样本字段齐全，由规范化生成）。
**旧布局配置**（归档）：`/home/Mirage/config/`（0600 `www:www`）、`/home/Mirage/mihomo/`、`/home/Mirage/state/`、`/home/Mirage/tls/mirage.{crt,key}`、`/home/Mirage/nginx/` 保留未删。

---

## 6. 同步流水线、格式与失败语义

### 6.1 流水线（`mirage sync`）

```
sources.yaml + overlay.yaml + patches.yaml（严格解析）
 → 排它文件锁（flock，非阻塞；被占退出 75）
 → prepareSource：HTTP 拉取（url 为 http(s)）或内联（url 为节点 URI / 仅 source.nodes）
      → subconv.Normalize（Clash YAML 原字节透传 / base64 URI / 明文 URI 列表/单 URI）
      → 如配置 source.nodes：解析后追加进 proxies（重名去重）
 → merge overlay（深合并/指令/占位/默认分组）
 → apply patches
 → L1 本地校验 + 确定性渲染 → candidate
 → 幂等判定（sha 相同且无 pending → no-op）
 → 写临时文件 + mihomo -t 内核校验（失败 78，live 不变）
 → 原子 rename 替换 live
 → PUT /configs?force=true 热重载 → GET /version（+可选连通性探测）
 → 失败回滚 last-good 并重载；回滚失败退出 70
 → 更新 state 与 last-good
```

- `prepareSource`（`internal/app/source.go`）：`source.url` 为 http(s) 时走 `fetch.Fetch`（超时/重试/TLS 分类/元数据不变）；为节点 URI 或仅 `source.nodes` 时跳过 HTTP（`Metadata.ReceivedBytes` 为内联文本字节数，warnings 提示「已跳过 HTTP 拉取」/「仅配置 source.nodes」）；HTTP 拉取失败按原 69/75 分类，**不退化**为只用 nodes。
- `subconv`（`internal/subconv`，D17）：纯函数、无 I/O、无新依赖；Clash YAML 原字节透传（仅追加 `source.nodes` 时重新渲染）；base64（标准/raw/URL-safe、有无 padding、空白换行）与明文 URI 列表/单 URI → proxies + 默认分组/规则；支持 ss/vless/vmess/trojan/hysteria2/hy2/tuic/socks5；命名/去重确定性；上限 5000 节点/8MiB；错误只含行号/协议/字段名（不回显 URI/凭据）；warnings（allowInsecure、未知参数、spx、reality 缺 fp 等）经 `SyncResult.Warnings` 透出。
- 面板写路径（`internal/panel/profiles`）：`FetchSubscription` 拉取即规范化（Clash 原字节/URI 转 YAML），Create/ReplaceContent/AddNodes/备份导入统一规范化后存储；`/sub/{token}`、导出、用量、`Profile-Update-Interval` 不变；错误映射 400/502 不变。
- **HTML 判定**：`internal/fetch` 与 `profiles/fetch.go` 以 **body** 为准（trim 后以 `<` 开头才拒绝）；仅 `Content-Type: text/html` 但正文为 base64/URI/YAML 时放行（真实订阅即如此）；真 HTML 仍拒绝。
- **失败语义**：配置期非法节点 URI/`source.nodes` → 65；拉取内容无法识别/非法/超限/TLS → 69；L1/`mihomo -t` → 78；重载失败已回滚 → 75；回滚失败 → 70；live 不变或回滚到 `last-good`。
- **确定性与幂等**：同输入两次渲染字节一致；`state.last_config_sha256` 相同且无 pending 且 controller 健康 → no-op。

### 6.2 调度：内置调度（面板）与 timer（sync-only）

- **面板模式（当前生产）**：`syncview.StartScheduler` 在 `serve` 启动后按 `sync.auto_interval=30m` 定时；首次在 interval 后触发；固定 argv（`sync.run_command`，绝对路径、不经 shell）、`sync.timeout=120s`、进程内互斥 + sync 自身文件锁；与手动/上一轮并发时跳过（`ErrBusy`）；ctx 取消即停止；**不写 actions 审计、不更新 `last_run`**；日志只记退出码/耗时（`journalctl -u mirage-panel`），失败原因看 `state.json`/`mirage status`。
- **首次/开机同步**：`mirage-kernel` 的 `ExecStartPre` 执行 `mirage sync --no-reload`；live 已存在时可恢复失败保持原配置并退出 0；成功写入置 `reload_pending=true` 等下一次正常同步清除。
- **sync-only**：`mirage-sync.service` + `mirage-sync.timer`（45s 后首次、每 30min、`Persistent=true`，`SuccessExitStatus=0 75`）；内核由 `mirage-kernel.service`（手动安装）或外部管理。
- **手动触发**：面板「立即同步」→ `POST /api/v1/sync/run`（鉴权 + CSRF；固定 argv；与定时互斥）；返回 200 + `result.exit_code`（非零退出码不算 HTTP 错误）、`result.output`（≤4KB）与 `last_run`；409 并发、504 超时、501 未配置。

### 6.3 当前同步事件与迁移修复

- 2026-12-15 第二轮起生产使用**通用格式真实订阅**（6 节点：1 SS + 5 VLESS Reality；无 userinfo 头；interval 缺省按 12h 仅面板档案元数据使用，sync 固定 30m）；首次完整同步 `reloaded`，当前 `no-op`；live 与 `last-good` 同 sha；6/6 延迟 102–192ms；代理 204（约 48ms）。
- 迁移实测问题：① 内核 unit 缺 `CAP_CHOWN` → `ExecStartPre` sync chown live 属组失败退出 74，`3c439d8` 修复；② 旧 `/home/Mirage/mihomo/country.mmdb` 无效（MMDB invalid）→ 安装有效 `Country.mmdb`；③ E2E 脚本适配小写 geodata 与 `mihomo -t -d HOME_DIR`（`52c0fe5`）；④ 真实订阅响应头 `text/html` 但正文 base64 → HTML 判定改 body-first（`7bd6ed4`）。
- 旧 3x-ui 上游证书过期（2026-12-14/15，退出 69、失败不炸线、live 不变）为历史事件（detail 见 design §16.19.4）；旧布局已归档。TLS 失败分类（过期/尚未生效/不受信任/主机名不匹配/其它无效，均永久失败 69 不重试、URL 脱敏）保留。

---

## 7. 面板数据流、鉴权、TLS 与安全下发

### 7.1 数据流与 SSE

- mihomo 上游：`/traffic`、`/connections?interval`、`/memory`、`/logs` 各一条流（loopback controller 9091，secret 鉴权）；`hub` 解析、环形缓冲、**发布端单次序列化**后经 SSE fan-out 给客户端；`/api/v1/events` 单条上游流（traffic/connections/logs/state），15s 心跳，客户端 3s 重连；面板连接断开后自动重连内核。
- 面板进程 `core.kind=mihomo`；Xray 适配仅 `-tags xray` 变体（生产未启用，Xray 缺 API 能力以 501 降级）；`--mock-core` 仅开发/压测/截图。
- 前端资源 `embed` 进二进制；`/ui`、`/ui/` 由 server 302 到 `/`；其余路径走 SPA 回退（API 除外）。

### 7.2 鉴权、CSRF 与原生 HTTPS（D18）

- `auth.enabled=true`（生产）：`/api/v1/auth/*` 挂载并保护全部 `/api/v1/*`（login/session 除外）；`/healthz`、静态资源、`/sub/{token}` 免鉴权；未启用鉴权时 `/api/v1/auth/*` 落 SPA 回退，`--no-auth` 仅 loopback。
- 会话：argon2id 密码（登录校验约 64MiB 瞬时内存）、内存 session、`mirage_session` Cookie（`HttpOnly; SameSite=Lax`，HTTPS 下带 `Secure`）；登录限流 10/min、5 次失败锁 5 分钟（内存态）；可选 TOTP（当前 off）。
- CSRF：登录返回 `csrf_token`；非 GET 需 `X-CSRF-Token` 且同源（Origin/Host 校验）；生产实测无 CSRF 的 `POST sync/run` → 403，带 CSRF → 200。
- 原生 HTTPS：`panel.yaml tls.*`（成对、绝对路径）；启动加载证书失败退出 78；TLS 1.2+、HTTP/2；`tls.*` + `auth.enabled` 强制 `cookie_secure=true`；启动日志 `原生 HTTPS 已启用`、`面板启动 listen=0.0.0.0:8443 core=mihomo scheme=https`。
- 生产实测：`/healthz` 200；`/` 200；`/ui` 302；未登录 `/api/v1/meta` 401；`POST /api/v1/auth/login` 200；`GET /api/v1/auth/session` 200；CSRF 403/200；自签证书 SAN 含生产主机名/局域网 IP/127.0.0.1/localhost（真实值不入库）。

### 7.3 配置安全下发（D15）

live 原文编辑 → L1 校验 → 内核原生校验（`mihomo -t` / `xray run -test`）→ diff → 备份 `panel-history/backup-*.yaml` → 原子写 → 重载/重启 → 探测 → 失败回滚 `last-good` → 审计 `audit.jsonl`。`rolled_back=true` = 已回滚（live 安全）；`rolled_back=false` = 回滚失败需人工。运行时设置（`PATCH /api/v1/configs/runtime` 等）只改内核运行态、不落盘、不走 D15；写操作审计 17 类写 `actions.jsonl`。

### 7.4 订阅档案、备份与入库边界

- `profiles.dir=/var/lib/mirage/panel-profiles`（0600 JSON）：远程/手动档案、节点、内置订阅 token、用量/到期、`Profile-Update-Interval` 落库；写路径经 `subconv` 规范化（Clash/URI/base64 均落为 Clash YAML）；节点导入接受 `proxies` 映射/裸数组/URI 列表。
- 备份/恢复：`GET /api/v1/backup/export`、`POST /api/v1/backup/import?mode=merge|replace`，仅订阅档案（含节点凭据），不含面板密钥/用户；导入时同样规范化；导出/导入需鉴权。
- 公开端点：内置订阅 token 输出规范化 Clash YAML（token 即凭据，no-store）；`/healthz` 仅版本/时间/commit。
- 凭据边界：面板/内核日志脱敏；审计不含请求体/凭据/配置正文；`source.url` 节点 URI/`source.nodes` 错误不回显；真实订阅/节点/口令/哈希/TLS 私钥不入库。

---

## 8. 模块职责

### 8.1 同步器与基础设施（`cmd/mirage` + `internal/*`）

| 包 | 职责 | 本轮变化 |
|---|---|---|
| `cmd/mirage` | 入口（main） | — |
| `internal/cli` | 子命令与退出码；`serve` 启动（配置加载、TLS 证书加载、适配器、auth、调度器生命周期） | 原生 HTTPS 加载与退出 78；`syncView.StartScheduler` 启动/停止等待 |
| `internal/app` | 流水线编排、失败策略、状态提交 | 新增 `source.go`（`prepareSource`）：拉取/内联 → 规范化 → nodes 追加；warnings 合并 |
| `internal/config` | 三份 YAML 严格解析 | `source.url` 节点 URI 与 `source.nodes` 校验、上限、错误脱敏（`sources_nodes_test.go`） |
| `internal/subconv` | **新增**：通用格式识别与规范化 | subconv.go / uri.go（约 2000 行）+ 表驱动测试；AppendNodes；限制/警告/脱敏 |
| `internal/fetch` | HTTP 拉取、重试、响应头、TLS 分类 | HTML 判定改 body-first（`html_body_test.go`） |
| `internal/merge`、`patch`、`validate`、`deploy`、`state` | 合并/补丁/校验/下发/状态 | 无行为变化（回归测试保护） |
| `internal/model` | 共享模型 | `Source.Nodes`（`NodeURIList` 严格解码，错误不回显原值） |
| `internal/fsutil`、`log`、`version` | 原子文件/脱敏/版本 | 无变化 |

### 8.2 面板（`internal/panel/*` + `web/` + `api/`）

| 模块 | 职责 | 本轮变化 |
|---|---|---|
| `panel.go` / `cli/serve.go` | 面板 App、监听、TLS Server、Ready/Addr/Scheme | 原生 HTTPS（`TLSConfig` TLS1.2+、`ServeTLS` HTTP/2）、证书失败 78、启动日志 scheme |
| `panelcfg` | `panel.yaml` 严格解析 | `tls`（成对绝对路径）、`sync.auto_interval`（0 或正 duration；>0 需 `run_command`）、TLS+auth 强制 `cookie_secure` |
| `server` | 路由/中间件/静态资源/SSE/API | `GET /ui`、`GET /ui/` → 302 `/`（替代 nginx redirect）；其余不变 |
| `syncview` | 同步状态投影 + 手动触发 | `StartScheduler`（定时/互斥/跳过/不写审计/不更新 last_run/ctx 停止）；`last_run` 语义不变 |
| `profiles` | 订阅档案/内置订阅/备份 | `convert.go`（Normalize/parseClashContent/parseNodeList 支持 URI）；`fetch.go` 拉取即规范化；`store.go` 写路径规范化；server 集成测试（text/html + base64 远程/刷新、内置订阅、节点导入、备份、错误映射） |
| `audit`、`auth`、`configstore`、`hub`、`core`、`adapters/mihomo`、`adapters/xray`、`mock` | 既有能力 | 无行为变化（auth/configstore 测试保护） |
| `web/` | SolidJS + Vite + uPlot 前端 | **第三轮 UI v3**：Cloudflare 风格壳层（`App.tsx` + `styles/shell.css`：左侧分组导航/顶栏面包屑/⌘K 命令面板/移动抽屉）；代理/订阅/规则增强；`summary.ts` 纯函数聚合 + 连接/日志按 tab 活跃持有/离开释放 + `virtualRange` 长列表虚拟化；Kumo 图表沿用；19 张截图重拍（`screenshots/README.md`、`kumo-reference.md` §8）；JS 89.4KB/CSS 14.3KB；5000 连接堆 2.15–4.15MiB |
| `internal/panel/adapters/mihomo` | mihomo REST/流适配 | **第四轮**：分组新增可选成员 `all` 透传（OpenAPI 字段）；mock 对齐 GLOBAL + 6 内置伪节点 |
| `scripts/install.sh` | 安装/升级/卸载 | **第四轮**：一条命令安装（`--url` 触发；自动构建/发现/下载校验 mihomo v1.19.34 + geodata、自签 TLS、随机密码、healthz）与彻底卸载（默认清理；`--keep-data`/`--purge-legacy`）；兼容旧旗标/sync-only |
| `internal/panel/auth` | 鉴权/会话/CSRF/TOTP/限流 | 第三轮 `b543ef6`：登录校验后 `debug.FreeOSMemory()` 归还 argon2id 临时内存（约 64MiB），登录后 RSS 15–17MB；不改变哈希/会话/CSRF 语义 |
| `api/openapi.yaml` | 契约（56 ops / 50 paths / 69 schemas） | 通用格式/规范化描述（profiles 内容/节点导入/备份/远程拉取/内置订阅） |

---

## 9. 当前实例快照（2026-12-15 15:58 左右实测，只读；第四轮重部署后）

| 项 | 值 |
|---|---|
| 服务 | `mirage-kernel` active；`mirage-panel` active；`mirage-dashboard`/`mirage-sync.timer` inactive/已移除 |
| 监听 | `*:8443`（mirage）、`127.0.0.1:7891`（mihomo）、`127.0.0.1:9091`（mihomo）；无 8081/6060 |
| 版本 | `mirage 0.3.4-dev`（`d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08；第四轮重部署）；mihomo v1.19.34 |
| `/healthz` | `{"commit":"d5a1d23","status":"ok","time":"...","version":"0.3.4-dev"}` |
| `state.json` | `last_result=no-op`（首次 `reloaded`）、`reload_pending=false`、`last_error` 空；`source={http_status:200,proxy_count:6}`；`controller={address:"127.0.0.1:9091",version:"v1.19.34"}`；`mihomo={binary:"/usr/local/bin/mihomo",validate_ok:true}`；`last_success_at=2026-12-15T14:35:43+08:00` |
| live / last-good | sha 均 `22079a39292ca5e627ba0e2e8e88e4ec92f292880c4558da97caebc14e4265f1`；live 3612 字节；6 proxies；分组 `PROXY`/`自动` |
| 节点延迟 | 6/6 通过，102–192ms（第二轮生产复测；第三轮未重测，配置未变） |
| 代理 | `curl -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204` → 204，约 48ms（第二轮） |
| 浏览器 | **生产 CDP（`d5a1d23`）**：登录 200；9 tab 全部存在且可切换；console error/warning 0；横向溢出 0；表单/搜索逐字符 0 失焦；单节点导入创建→1 节点→删除恢复；代理页分组 2/真实节点 6/无 GLOBAL 等/PROXY 下拉 `all` 8 项/自动组无下拉；总览「内核内存」新文案（旧“内存占用”不存在） |
| 面板/内核 RSS | 面板 15–21MB（当前 ≈20.9MB）；mihomo 内核 62–71MB（当前 ≈71.1MB；RssAnon≈33MB、RssFile≈37.6MB），内核进程、不计入面板预算 |
| 同步触发 | 内置调度已启用（30m）；手动触发路径沿用第二轮验证（带 CSRF → 200、`exit_code=0`、no-op、约 0.9s） |
| 归档 | `/home/Mirage` 停用保留（旧二进制/配置/证书/nginx/非 git MD）；`/root/mirage-prod-backup-20261215.tar.gz`（0600）；旧初始密码文件已删除 |
| 日志 | `journalctl -u mirage-panel`、`journalctl -u mirage-kernel`（含「原生 HTTPS 已启用」「内置定时同步已启用 interval=30m0s」「面板鉴权已启用 users=1 totp=false」「login ok」「手动同步完成 exit_code=0」） |

---

## 10. 清理与归档记录

- **旧布局归档（2026-12-15 第二轮）**：旧 `mirage-dashboard.service` 与 `mirage-sync.service/.timer` 已停用并从 `/etc/systemd/system` 移除；旧 `/home/Mirage`（含 `bin/`、`config/`、`mihomo/`、`state/`、`panel-history/`、`panel-profiles/`、`tls/`、`nginx/`、非 git MD）保留未删；旧 unit 文件在迁移前备份 tar 中；旧初始密码文件已删除。
- **第一轮清理（历史）**：仓库旧分阶段截图 97 张 → 当前 19 张 + README；`/home/Mirage` 曾从 260MB 清到 85MB（保留当前二进制、mihomo、旧回滚备份、配置/状态/审计/非 git 文档）；本轮迁移后旧目录仍保留为归档。
- **构建产物**：`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、内嵌前端资产不入库，收尾清理；`web/node_modules` 保留作开发依赖（不入库）。

---

## 11. 已知限制、历史变更与文档关系

### 11.1 已知限制与待办（⏳）

- `v0.3.0` tag/GitHub Release 未创建（最新正式 tag `v0.2.2`）；发布构建在最终 tag 提交上重建。
- Debian 12 arm64 VPS 真机验收（安装/重启/内置调度/POC-4 TUN/POC-5）与 TUN 真机路径未执行；本机参考验收（Debian 13 amd64，TUN 关闭）不等同。
- 24h soak 未跑；perf 5000/10s 本轮未重跑（沿用第一轮数据）；浏览器 JS 堆@5000 未复测（@500 与 @24 已测）。
- Xray 未装/未在生产启用（仅沙盒 v26.11.9）；`mirage-xray` 发布形态待定。
- 审计无自动轮转/远程汇聚；自适应同步周期、节点自动分组、多用户/只读账号、live 结构化表单未实现；TOTP 当前 off。
- 新布局未保留旧二进制回滚备份（升级前自留；旧布局回滚用归档 + 迁移前备份）；回滚演练待用户确认。
- 真实订阅无 `Subscription-Userinfo` 头，用量条不展示；`interval_hours` 缺省 12h 仅档案元数据，sync 固定 30m。
- 旧 `/home/Mirage` 归档、非 git 文档、迁移前备份 tar 的保留/处置待用户确认。

### 11.2 历史变更（必要节点）

- 2026-12-14：统一项目 P0–P14 / O1–O5；v0.3.0 候选基线；旧生产 systemd 化（kernel/panel/sync timer + nginx dashboard）。
- 2026-12-15 第一轮：登录页/图标/TLS 诊断/订阅间隔修复、xray 标签测试与 CI、OpenAPI 全量、文档/截图重写；旧生产 0.3.4-dev（`ec5e061`）+ 回滚备份 `mirage-0.3.3.bak`。
- 2026-12-15 第二轮：D17 通用订阅格式、D18 原生 HTTPS/内置调度/两服务/一条命令安装、Kumo 风格图表/布局、本机真机验收、迁移标准布局（`3c439d8` 修 CAP_CHOWN）、发布验证构建（`make release RELVER=0.3.0` 于 `3c439d8` 产出 4 二进制，最终 tag 提交重建）。
- 2026-12-15 第四轮（15:56）：`e5f1ca5` 代理分组 `all` + mock 内置策略；`95e5469` 一条命令安装/彻底卸载（自动下载校验 mihomo v1.19.34/geodata）；`d5a1d23` 表单失焦/单节点导入/代理页重构/内核内存说明/19 截图 v3.1；生产重部署 `d5a1d23`；面板 RSS ≈20.9MB、mihomo ≈71.1MB；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`。**发布验证构建尚未包含第三/四轮，最终 tag 提交上重建**。
- 2026-12-15 第三轮（14:51）：`b3ff71f` UI v3（Cloudflare 风格壳层、代理/订阅/规则增强、浏览器内存优化、19 张截图）；`b543ef6` 登录后 `debug.FreeOSMemory()` 归还 argon2id 临时内存；生产重部署 `b543ef6`；生产 CDP 复核 9 tab/console 0/溢出 0、RSS ≈17.8MB；浏览器 5000 连接堆 2.15–4.15MiB。**发布验证构建尚未包含第三轮，最终 tag 提交上重建**。

### 11.3 文档关系

- 事实来源：[design.md](design.md)（D1–D18、§6、§7.2/§7.5/§7.6、§11、§12、§13、§16.20（含 §16.20.8 第三轮 UI v3/内存））。
- 操作：[ops-runbook.md](ops-runbook.md)（布局/健康/升级/回滚/故障/安全/速查）；用户入口：[README.md](../README.md)。
- UI：[panel-ui.md](panel-ui.md)、[kumo-reference.md](kumo-reference.md)、[panel-parity.md](panel-parity.md)、[screenshots/README.md](screenshots/README.md)；性能：[perf-report.md](perf-report.md)；计划：[plan.md](plan.md)；发布：[release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)。
- 历史记录（v0.1/v0.2.x 发布说明/清单、旧布局）仅用于追溯；以本文与当前文档为准。

# Mirage 运行时架构与模块说明

> 状态日期：2026-12-14；对应部署：`/home/Mirage`（mirage `0.2.1-dev`、mihomo `v1.19.34`、nginx `1.30.6`）。
> 本文回答三个问题：**现在跑着什么**、**各模块怎么协作**、**出问题怎么查/怎么恢复**。
> 设计与决策事实来源仍是 [design.md](design.md)（D1–D16、§16）；本文只描述运行态与模块边界，冲突以 design 为准。

---

## 1. 总览

```
                 3x-ui 订阅面板（HTTPS，凭据在 sources.yaml，不入库）
                              │  GET 订阅（Clash YAML）
                              ▼
  ┌─────────────────────────────────────────────────────────────┐
  │ mirage-sync.service（oneshot，由 timer 每 30min 触发）        │
  │  fetch → merge(overlay) → patch → L1 → mihomo -t → 原子写    │
  │        → PUT /configs 热重载 → 探测 → 更新 last-good/state   │
  └───────────────┬─────────────────────────────────────────────┘
                  │ 写 /home/Mirage/mihomo/config.yaml（0640）
                  ▼
  ┌─────────────────────────────────────────────────────────────┐
  │ mirage-kernel.service（mihomo，常驻）                         │
  │  mixed-port 127.0.0.1:7891 · controller 127.0.0.1:9091       │
  └───────────────┬─────────────────────────────────────────────┘
                  │ REST + HTTP 流（/traffic /memory /connections /logs）
                  ▼
  ┌─────────────────────────────────────────────────────────────┐
  │ mirage-panel.service（mirage serve，常驻）                    │
  │  REST/SSE 面板后端 + 内嵌前端；listen 127.0.0.1:8081          │
  └───────────────┬─────────────────────────────────────────────┘
                  │ 反代（nginx :8443 TLS）
                  ▼
              浏览器（https://<host>:8443/）
```

- **同步器**与**面板**共享同一个 mihomo 实例与同一份 live 配置，但职责分离：同步器是唯一的「写配置」入口（面板的配置下发也复用同一套安全流水线）。
- 面板是只读为主：内核运行态操作（关连接/切节点/测速/规则临时启停/日志级别）通过 controller API 完成；**任何落盘配置变更都走 P3 的安全下发**（校验→diff→备份→原子写→重载→探测→失败回滚）。

---

## 2. 进程与服务

| systemd unit | 作用 | 运行身份 | 启动/自愈 | 日志 |
|---|---|---|---|---|
| `mirage-kernel.service` | mihomo 内核（唯一实例） | `www` | 开机自启；`Restart=always`（3s） | `append:/home/Mirage/logs/mihomo.log` |
| `mirage-sync.service` | 一次同步（oneshot），由 timer 触发 | `www` | `Requires=mirage-kernel.service`；成功退出码 0/75 | journald + `/home/Mirage/logs/mirage.log` |
| `mirage-sync.timer` | 周期同步：`OnBootSec=60s`、`OnUnitActiveSec=30min`、`Persistent=true` | — | 开机自启 | — |
| `mirage-panel.service` | 面板 `mirage serve` | `www` | 开机自启；`Restart=always`（2s） | `append:/home/Mirage/logs/panel.log` |
| `mirage-dashboard.service` | nginx TLS 反代 `:8443 → 127.0.0.1:8081` | `root`（nginx master） | 开机自启 | journald |

端口与监听地址：

| 端口 | 监听 | 归属 | 用途 | 对外 |
|---|---|---|---|---|
| 7891 | 127.0.0.1 | mihomo | mixed-port（HTTP/SOCKS） | 仅本机 |
| 9091 | 127.0.0.1 | mihomo | external-controller REST | 仅本机 |
| 8081 | 127.0.0.1 | mirage serve | 面板 API + 内嵌前端 | 仅本机 |
| 6060 | 127.0.0.1 | mirage serve | `--pprof` 诊断（heap/goroutine） | 仅本机 |
| 8443 | 0.0.0.0 | nginx | 面板 HTTPS 入口 | 局域网 |

启动顺序：`mirage-kernel` →（`mirage-sync` 首次/周期）→ `mirage-panel`；面板与同步器均可独立重启，不互相阻塞。

---

## 3. 关键流程

### 3.1 同步流程（`mirage sync`，12 步）

1. 加载 `/home/Mirage/config/{sources,overlay,patches}.yaml`（严格 schema）。
2. 拉取订阅（超时/重试；4xx 与空 proxies → 退出码 69，5xx/超时 → 75）。
3. 解析为 `map[string]any`，校验 `proxies` 非空。
4. 深合并 overlay（数组默认替换；`prepend-*/append-*` 指令；占位 `[]`/`*`/`$ALL`；默认分组/规则；悬空引用检查）。
5. 应用 `patches.yaml` 节点字段补丁（当前订阅无需补丁，引擎保留）。
6. 确定性渲染 YAML；L1 校验（可重新解析、名称唯一、规则引用存在等）。
7. 写同目录临时文件（0600）并 `fsync`。
8. `mihomo -t -f <tmp>` 内核校验（失败 → 78，live 不变）。
9. 原子 `rename` 到 live，`fsync` 目录（失败 → 74，保留临时文件供排查）。
10. `PUT /configs?force=true` 热重载（失败 → 回滚到 last-good → 75）。
11. 探测：`GET /version`（可选连通性探测默认关闭）；失败 → 回滚。
12. 提交状态：`state.json` + `last-good.yaml`（sha、时间、订阅元数据、controller 版本）。

幂等：配置 sha 相同且 live 一致时 no-op（`last_result=no-op`），不重载。`--no-reload`：只写到第 9 步，置 `reload_pending=true`；live 已存在时失败退出 0（保开机），live 不存在按错误类型退出。

失败语义（红线「失败不炸线」）：**任何失败路径要么不动 live，要么回滚到 last-good**；回滚也失败时退出码 70 并在日志给出人工恢复步骤。

### 3.2 面板数据流

- **REST 代理/快照**：`/api/v1/{meta,overview,connections,proxies,rules,providers,logs,config,xray/tags}` → 面板实时调用 mihomo controller（或 Xray gRPC）→ 返回 JSON；`/api/v1/config/*` 走 configstore。
- **SSE 推送**：`/api/v1/events`。每个数据源只有**一条上游流**（`/traffic`、`/memory`、`/connections?interval=1s`、`/logs`），`hub` 负责 fan-out：慢客户端丢帧、不阻塞；`connections` 由发布端一次性序列化为 `[]byte` 共享给所有订阅者（避免每客户端重复 marshal）。
- **鉴权**：登录成功后发 `mirage_session` HttpOnly Cookie + CSRF token；除 `/api/v1/auth/*` 与静态资源外均需会话，非 GET 还需 `X-CSRF-Token` 且 Origin 同源。密码校验使用 argon2id（m=64MiB，见 §8.3 内存说明）。
- **上游断线**：内核/controller 重启时，面板 pump 每 2s 重连（日志流 30s 降噪），无需重启面板；SSE 客户端保持连接。

### 3.3 配置安全下发（面板 P3）

```
编辑（表单/原文） → L1 校验 → mihomo -t（真实内核校验）
   → diff 展示 → 备份 config 到 panel-history/backup-*.yaml
   → 0640 原子写 live → PUT /configs 重载 → GET /version 探测
   → 成功：写 last-good + audit.jsonl；失败：用备份回滚并再次重载
```

- 面板**不允许**绕过该流程直接写 live；`config.live_path` 未配置时写接口返回 501。
- 审计落盘 `panel-history/audit.jsonl`（时间/用户/动作/结果/sha 前后/diff 摘要，不写配置正文）。

### 3.4 重启联动

- 内核重启：面板自动重连（§3.2）；同步 timer 下一轮照常。
- 同步器写入并热重载：面板无需感知（读到的是内核新状态）。
- 面板重启：不影响内核与同步；浏览器重新登录。

---

## 4. 模块职责

### 4.1 同步器（v0.1 能力，`cmd/mirage` + `internal/*`）

| 包 | 职责 |
|---|---|
| `internal/cli` | 参数解析、子命令（sync/init/status/rollback/serve/version）、退出码映射 |
| `internal/app` | 编排同步流水线、失败策略、状态提交；面板 init/status/rollback 辅助 |
| `internal/config` | 三个输入 YAML 严格解析/校验（`sources`/`overlay`/`patches`） |
| `internal/fetch` | 订阅 HTTP 拉取（超时/重试/大小上限/HTML 检测，返回数据+元数据） |
| `internal/merge` | 深合并、指令、占位、默认分组、悬空检查（纯函数） |
| `internal/patch` | 节点字段补丁（纯函数，匹配/设置/删除，运行期冲突 78） |
| `internal/validate` | L1 结构检查 + `mihomo -t`（超时/stderr 截断/环境错误 71） |
| `internal/deploy` | 原子写、controller 重载、探测、last-good 回滚 |
| `internal/state` | `state.json` 原子读写、文件锁、幂等判定 |
| `internal/fsutil` / `log` / `version` | 临时文件/权限/fsync、脱敏日志、版本注入 |

### 4.2 面板（v0.2 能力，`internal/panel/*` + `web/`）

| 包/目录 | 职责 |
|---|---|
| `internal/cli/serve.go` | `mirage serve`：加载 panel 配置、装配 core/configstore/auth、优雅退出 |
| `internal/panel`（panel.go） | 面板生命周期（监听、Serve、信号关闭） |
| `internal/panel/server` | HTTP 路由、JSON/SSE、config 脱敏、上游 pump 重连 |
| `internal/panel/hub` | 泛型发布/订阅（慢订阅者丢最旧帧） |
| `internal/panel/core` | 统一内核接口（Meta/Overview/Connections/Proxies/Rules/Streams/Controller/ProviderReader/TagReader） |
| `internal/panel/adapters/mihomo` | mihomo REST + HTTP 流实现（只读 + 运行态操作） |
| `internal/panel/adapters/xray` | Xray gRPC Stats 只读 + 配置校验/重启/探测（`xray` build tag；默认 stub 降级） |
| `internal/panel/configstore` | 配置读取/校验/diff/安全下发/回滚/审计（FileStore + MockStore + XrayStore） |
| `internal/panel/auth` | 用户文件、argon2id、会话、CSRF、TOTP、登录限流、审计 |
| `internal/panel/webui` | `go:embed` 前端产物 + SPA 回退 |
| `web/` | SolidJS + Vite + uPlot 前端源码；`make web-build` 产物 embed 进二进制 |
| `api/openapi.yaml` | 面板 HTTP 契约 |
| `deploy/`、`scripts/` | systemd unit 模板、示例配置、安装与验收脚本 |

依赖方向：`cli → panel → {server, hub, core, adapters, configstore, auth} → model`；同步流水线不得反向依赖面板。

---

## 5. 文件与权限（本机部署）

| 路径 | 权限/属主 | 说明 | 是否入库 |
|---|---|---|---|
| `/home/Mirage/bin/mirage` | 0755 `www:www` | 面板+同步器单二进制（含内嵌前端） | 否 |
| `/home/Mirage/bin/mihomo` | 0755 `www:www` | 内核二进制 | 否 |
| `/home/Mirage/config/sources.yaml` | 0600 `www:www` | 订阅地址/超时/UA/controller 等 | **否（含凭据）** |
| `/home/Mirage/config/overlay.yaml` | 0600 `www:www` | 运行配置合并层（端口/DNS/TUN/分组/规则） | 否（部署定制） |
| `/home/Mirage/config/patches.yaml` | 0600 `www:www` | 节点补丁（当前为空） | 否 |
| `/home/Mirage/config/panel.yaml` | 0600 `www:www` | 面板配置（监听/内核连接/配置下发/鉴权） | 否（含 secret） |
| `/home/Mirage/config/panel-users.yaml` | 0600 `www:www` | 面板用户（argon2id 哈希，可含 TOTP） | **否** |
| `/home/Mirage/mihomo/config.yaml` | 0640 `www:www` | live 内核配置（同步器/面板写入口） | 否（生成物） |
| `/home/Mirage/mihomo/last-good.yaml` | 0640 `www:www` | 最近一次成功配置（回滚源） | 否 |
| `/home/Mirage/state/state.json` | 0600 `www:www` | 同步状态（sha/结果/订阅元数据） | 否 |
| `/home/Mirage/panel-history/` | 0700 `www:www` | 配置备份 + `audit.jsonl` | 否 |
| `/home/Mirage/logs/{mirage,mihomo,panel}.log` | 0644 `www:www` | 运行日志（脱敏后） | 否 |
| `/home/Mirage/tls/` | 0700 `root:root` | nginx TLS 证书/私钥 | **否** |
| `/etc/systemd/system/mirage-*.service`、`mirage-sync.timer` | 0644 `root:root` | 运行单元 | 否（模板在 `deploy/`） |
| `/home/Mirage/nginx/nginx.conf` | 0644 | nginx 配置 | 否 |
| `/home/Mirage/*.md` | 0600 | 本机运维文档（README-DEPLOY / README-PANEL 等） | 否 |

---

## 6. 当前实例状态（2026-12-14 16:45）

- 版本：`mirage 0.2.1-dev (commit 905e60e, built 2026-12-14T08:14:01Z, go1.24.4 linux/amd64)`；`mihomo v1.19.34`；`nginx 1.30.6`。
- 服务：`mirage-kernel` active/enabled、`mirage-sync` oneshot（最近 16:35:46 成功，下次 17:05）、`mirage-panel` active/enabled、`mirage-dashboard` active/enabled。
- 监听：7891/9091/8081/6060 均 `127.0.0.1`；8443 `0.0.0.0`（TLS）。
- 资源：mihomo RSS ≈47MB；面板 RSS：启动约 29MB，**登录后约 95MB**（argon2id 64MiB 内存开销，见 §8.3）；面板 goroutine ≈21。
- 同步状态（`state.json`）：`last_result=ok`（16:37:08），`sha=579bb8bd…`；订阅 HTTP 200、`proxy_count=1`、`profile_update_interval_hours=12`、`expire=0`；controller `127.0.0.1:9091` `v1.19.34`；`validate_ok=true`。
- live 配置摘要：`mode=rule`、`mixed-port=7891`、`allow-lan=false`、`external-controller=127.0.0.1:9091`（已收紧，原为 0.0.0.0）、`tun.enable=false`、`dns.enhanced-mode=fake-ip`、`log-level=warning`；proxy-groups `PROXY`/`自动`；rules `GEOIP,CN,DIRECT` + `MATCH,PROXY`；1 个订阅节点（Reality 四字段齐全，无需 patch）。
- 面板配置摘要：`listen=127.0.0.1:8081`、`core.kind=mihomo`、`config.live_path=/home/Mirage/mihomo/config.yaml`、`history_dir=/home/Mirage/panel-history`、`validate_timeout=15s`；`auth.enabled=true`（单用户、TOTP off、session 12h、`cookie_secure=true`）；`--pprof` 绑定 127.0.0.1:6060。
- 入口：`https://<host>:8443/`（nginx TLS）→ 面板；`/ui` 302 → `/`（旧 MetaCubeXD 已下线，文件已删除）；旧 metacubexd 不再由 mihomo `external-ui` 托管。

---

## 7. 运维手册

```bash
# 状态总览
systemctl status mirage-kernel mirage-panel mirage-dashboard
systemctl list-timers mirage-sync.timer
/home/Mirage/bin/mirage status --dir /home/Mirage/config \
  --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo

# 手动同步（--no-reload 只写文件不重载）
su -s /bin/sh www -c '/home/Mirage/bin/mirage sync --dir /home/Mirage/config \
  --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state \
  --mihomo /home/Mirage/bin/mihomo'

# 日志
tail -f /home/Mirage/logs/mirage.log     # 同步
tail -f /home/Mirage/logs/mihomo.log     # 内核
tail -f /home/Mirage/logs/panel.log      # 面板
journalctl -u mirage-sync -n 50 --no-pager

# 重启（内核重启后面板会自动重连）
systemctl restart mirage-kernel
systemctl restart mirage-panel

# 面板密码（改密码后重启面板）
/home/Mirage/bin/mirage serve --hash-password   # 交互输入新密码，输出 PHC 哈希
# 将哈希写入 /home/Mirage/config/panel-users.yaml 对应 user 的 password_hash
systemctl restart mirage-panel

# 回滚 live 配置到 last-good（内核在线时用 controller；内核停机时用 --no-reload）
su -s /bin/sh www -c '/home/Mirage/bin/mirage rollback --dir /home/Mirage/config \
  --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state \
  --mihomo /home/Mirage/bin/mihomo'

# 诊断（仅本机）：goroutine / heap
curl -s 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=1' | head -3
curl -s 'http://127.0.0.1:6060/debug/pprof/heap?debug=1' | head -12

# 更新二进制（保留备份）
cp -a /home/Mirage/bin/mirage /home/Mirage/bin/mirage-$(date +%Y%m%d).bak
install -m 0755 -o www -g www ./dist/mirage-linux-amd64 /home/Mirage/bin/mirage
systemctl restart mirage-panel
```

---

## 8. 故障模式与处置

| 现象 | 可能原因 | 处置 |
|---|---|---|
| 面板 502/打不开 | 面板进程退出、nginx 反代异常 | `systemctl status mirage-panel mirage-dashboard`；看 `logs/panel.log`；`systemctl restart mirage-panel` |
| 面板能开但无数据/一直"连接中" | controller 不可达（内核重启/未启动） | 看 `logs/panel.log` 的 pump 重试日志；`systemctl status mirage-kernel`；内核恢复后面板自动重连 |
| 同步失败 | 订阅不可达（4xx=69、5xx/超时=75）、配置不合法（78）、写盘失败（74） | `mirage status`、`logs/mirage.log`；失败时 live 不变；按退出码排查 |
| live 配置被新配置破坏 | 极少数内核行为差异 | `mirage rollback` 恢复 last-good；内核停机时加 `--no-reload` |
| 面板登录 429 | 触发登录限流（10/min 或 5 次失败锁 5min） | 等待窗口结束；用本机 SSH 改密码或重启面板清空内存态 |
| 面板内存偏高 | argon2id 登录校验 64MiB（正常）或流量/连接快照突发 | 正常登录后 RSS≈95MB；持续增长用 pprof heap 对照 `docs/perf-report.md` |
| 旧 MetaCubeXD 残留 | 浏览器缓存/旧书签 | `/ui` 已 302 到 `/`；清理浏览器缓存 |

### 8.1 旧进程与历史遗留（本次已处理）

- 原先 mihomo 由 `/home/Mirage/scripts/start.sh`（AcePanel 会话内启动，非 systemd 管理）拉起；`mirage.service` 是 AcePanel 侧临时单元，已不存在。
- 现已改为 §2 的 4 个 systemd 单元；`scripts/start.sh` 保留仅作参考，**不再使用**。
- 若 AcePanel 控制台仍有名为 `Mirage` 的项目条目，请删除，避免它再次拉起游离进程造成端口冲突。
- `external-controller` 已从 `0.0.0.0:9091` 收紧为 `127.0.0.1:9091`（需重启内核生效）。

### 8.2 退出码速查

`0` 成功/no-op/`--no-reload` 成功；`64` 用法错误；`65` 配置错误；`69` 上游不可用；`70` 内部/回滚失败；`71` 环境错误（找不到 mihomo/目录不可读）；`74` IO 错误；`75` 临时失败（含回滚成功）；`78` 配置语义/内核校验失败。详见 design §13。

### 8.3 内存说明（面板 RSS）

- 启动约 29MB（含 Go runtime）。
- **登录一次后约 95MB**：argon2id 校验按设计使用 64MiB 内存（m=65536 KiB），Go 运行时不会立即归还 OS，属预期行为，不是泄漏。
- 5k 连接压测数据与预算见 `docs/perf-report.md`（RSS 23–41MB@5k、浏览器堆 2.4MiB@500）。

---

## 9. 已知限制与待办

1. **Xray 未启用**：本机未安装 xray-core，`core.kind=mihomo`；如需 Xray，用 `make build-xray` 构建变体，安装 xray-core 并在 `panel.yaml` 设 `core.kind: xray`、`core.api`；注意新版 Xray 需在配置开启 `policy.system.stats*` 才有统计。
2. **v0.2.1 未发版**：生产运行 `0.2.1-dev`（commit 905e60e）；v0.2.0 tag 仍是最新正式发布。
3. **真机验收/24h soak 待用户环境**：v0.1.0 tag 与 VPS 真机 POC-4/POC-5 未完成（见 release checklist）。
4. **面板 pprof 暴露**：当前启用 `--pprof`（仅 127.0.0.1:6060）；排障完成后可去掉该参数。
5. **单管理员认证**：多用户/只读角色未实现（design §10 待确认项）。

---

## 10. 变更记录

| 日期 | 变更 |
|---|---|
| 2026-12-14 | 本文首版：统一「面板 + 同步器」运行拓扑；mihomo 从游离 start.sh 迁移到 systemd（kernel/sync/timer）；controller 收紧到 127.0.0.1；旧 MetaCubeXD 下线；面板启用 pprof 诊断 |
| 2026-12-14 | 新版面板（Kumo 风格 UI、Sprint A/B/C）部署到生产；配置安全下发、鉴权/CSRF/TOTP 已在位 |

---

## 附：与仓库文档的关系

- 设计与决策：[design.md](design.md)（D1–D16、§16 统一面板）。
- 里程碑与验收证据：[plan.md](plan.md)（M0–M8、P0–P8、§11）。
- 面板调研记录：[panel-v2-proposal.md](panel-v2-proposal.md)。
- 性能数据与复现：[perf-report.md](perf-report.md)。
- 发布与回填：[release-checklist-v0.2.0.md](release-checklist-v0.2.0.md)、[release-notes-v0.2.0.md](release-notes-v0.2.0.md)。

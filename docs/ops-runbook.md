# Mirage 运维手册（Ops Runbook）

> 适用版本：**v0.3.0 发布候选（2026-12-15 第四轮）**，生产运行 `mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08）。
> 本文以**当前生产实际**为准：标准布局（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）+ **两服务**（`mirage-kernel`、`mirage-panel`）+ 面板**原生 HTTPS `:8443`** + 内置 30m 调度 + `--no-tun`。旧 `/home/Mirage`（www + nginx + timer）已停用归档，仅用于追溯/回滚。第四轮（`d5a1d23`，含第三轮 `b543ef6`）为纯二进制/内嵌前端更新，无配置/API/schema 变更；安装/卸载脚本 `95e5469` 支持一条命令安装与彻底卸载。
> 相关文档：[README](../README.md)、[design.md](design.md)、[runtime-architecture.md](runtime-architecture.md)、[release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)。
> **安全约定**：本文不包含真实主机名/IP、订阅 URL、节点信息、controller secret、面板口令/哈希或 TLS 私钥；命令中 `<host>`、`<密码>`、`<路径>` 请替换为实际值，且不要把含凭据的输出贴到公开渠道。所有变更遵循「先备份、后操作、再验证」。

---

## 1. 部署布局与拓扑

### 1.1 当前生产（标准布局，2026-12-15 第二轮迁移后）

| 路径/对象 | 内容与权限 |
|---|---|
| `/opt/mirage/mirage` | 单二进制（sync + serve，含内嵌前端；`0.3.4-dev`，commit `d5a1d23`；UI v3.1 + 登录内存归还）；同目录仅保留 `mirage-b543ef6.bak` 一个回滚备份 |
| `/usr/local/bin/mirage` | 软链 → `/opt/mirage/mirage` |
| `/usr/local/bin/mihomo` | 内核二进制（v1.19.34） |
| `/etc/mirage/`（0700 root:root） | `sources.yaml`、`overlay.yaml`、`patches.yaml`、`panel.yaml`、`panel-users.yaml`（均 0600）；`tls/panel.crt`（0644）、`tls/panel.key`（0600） |
| `/etc/mihomo/`（0750 root:mihomo） | `config.yaml`（live，0640 root:mihomo；当前 6 proxies）、`Country.mmdb`（有效 geodata）与 mihomo 工作目录 |
| `/var/lib/mirage/`（0700 root:root） | `state.json`、`last-good.yaml`、`lock`、`panel-history/`（`audit.jsonl`、`actions.jsonl`、`backup-*.yaml`）、`panel-profiles/` |
| `/etc/systemd/system/` | `mirage-kernel.service`、`mirage-panel.service`（旧 `mirage-dashboard.service`、`mirage-sync.service/.timer` 已停用并移除） |
| 系统组 | `mihomo`（live 属组；内核 unit 含 `CAP_CHOWN` 以在 `ExecStartPre` 中 chown 为 `root:mihomo`） |
| 日志 | journald：`journalctl -u mirage-panel`、`journalctl -u mirage-kernel`（无独立日志文件、无 nginx 日志） |

**两服务与端口（实测）**：

| 服务 / 端口 | 说明 |
|---|---|
| `mirage-kernel.service` | `active`；`ExecStartPre=/opt/mirage/mirage sync --no-reload` → `/usr/local/bin/mihomo -d /etc/mihomo`；root + `CAP_CHOWN CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`；`DeviceAllow=/dev/net/tun`（生产 `--no-tun`，TUN 关闭）；`ProtectSystem=strict`、只读 `/etc/mirage`、可写 `/etc/mihomo`/`/var/lib/mirage` |
| `mirage-panel.service` | `active`；`/opt/mirage/mirage serve`（读取 `/etc/mirage/panel.yaml`，0600）；`After/Wants=mirage-kernel`；`Restart=always`；`ProtectSystem=strict`、只读 `/etc/mirage`、可写 `/etc/mihomo`/`/var/lib/mirage`；内置 `sync.auto_interval: 30m` |
| `0.0.0.0:8443` | 面板**原生 HTTPS**（TLS 1.2+、HTTP/2；自签证书）；`auth.enabled=true`、`cookie_secure=true`；无 nginx 反代 |
| `127.0.0.1:7891` | mihomo mixed 代理（loopback） |
| `127.0.0.1:9091` | mihomo external-controller（loopback，secret 鉴权） |
| 已不存在 | `8081`（旧面板 loopback）、`6060`（pprof 未启用）、nginx 8443、`mirage-sync.timer`；系统 nginx 的其它站点不受影响 |

**面板配置（`/etc/mirage/panel.yaml`，不含密钥）**：`listen: 0.0.0.0:8443`、`tls.cert_file/key_file = /etc/mirage/tls/panel.{crt,key}`、`core.kind=mihomo`、`core.controller=http://127.0.0.1:9091`、`config.live_path=/etc/mihomo/config.yaml`、`config.binary=/usr/local/bin/mihomo`、`config.workdir=/etc/mihomo`、`config.history_dir=/var/lib/mirage/panel-history`、`profiles.dir=/var/lib/mirage/panel-profiles`、`auth.enabled=true`（单用户 `admin`；口令由部署者设置；TOTP off）、`sync.state_dir=/var/lib/mirage`、`sync.run_command`（固定 argv，供手动触发与内置调度）、`sync.auto_interval: 30m`。`sources.yaml` 含真实订阅（0600，不入库）；真实节点信息不写入本文档。

### 1.2 旧布局（`/home/Mirage`，已停用归档，仅回滚/追溯）

| 对象 | 归档状态 |
|---|---|
| `/home/Mirage/` | 目录、`bin/`（旧 `mirage`、`mihomo`、`mirage-0.3.3.bak`）、`config/`、`mihomo/`、`state/`、`panel-history/`、`panel-profiles/`、`tls/mirage.{crt,key}`、`nginx/`、非 git 部署文档均**保留未删**；旧服务已停用，不再对外服务 |
| 旧 units | 原 `mirage-kernel`/`mirage-panel`（www/nginx 时代）已从 `/etc/systemd/system` 被新标准 unit 覆盖；`mirage-dashboard.service`、`mirage-sync.service/.timer` 已停用移除；**旧 unit 文件保存在迁移前备份 tar 中** |
| 迁移前备份 | `/root/mirage-prod-backup-20261215.tar.gz`（0600，仓库外，仅本机）：含旧 units（kernel/panel/dashboard/sync/timer）、旧 `home/Mirage/config/`、`tls/`、`nginx/`、`mihomo/config.yaml` |
| 旧初始密码文件 | `/root/.mirage-panel-initial-password` **已删除**（确认新口令可登录后按用户要求清理） |
| 旧目录文件处置 | `/home/Mirage/*.md`、`/root/*.md` 等非 git 文档未修改；是否清理由用户决定（勿在排查时按旧文档操作） |

> 迁移要点回顾：迁移实测发现旧内核对 live 属组 `mihomo` 的 chown 受 `CapabilityBoundingSet` 限制（缺 `CAP_CHOWN`，退出 74），已由 `3c439d8` 修复（内核 unit 增加 `CAP_CHOWN`）；旧 `/home/Mirage/mihomo/country.mmdb` 实测无效（mihomo 报 MMDB invalid），现使用有效 `Country.mmdb` 安装到 `/etc/mihomo/Country.mmdb`。详见 §4.2、§5.1。

### 1.3 仅同步器（sync-only）模式

不使用面板时仍可只装同步器：`sudo scripts/install.sh --init --url '<订阅URL或节点URI>' --mihomo-bin /path/to/mihomo --enable` 安装 `mirage-sync.service` + `mirage-sync.timer`（`OnBootSec=45s`、`OnUnitActiveSec=30min`、`Persistent=true`；`SuccessExitStatus=0 75`）。内核可另装 `deploy/mirage-kernel.service` 或由外部管理。sync-only 与面板模式共用同一同步流水线；**面板部署不安装/启用 timer**。

---

## 2. 健康检查

### 2.1 一条命令体检

```bash
# 1) 服务：应仅 mirage-kernel + mirage-panel 两个 active
systemctl is-active mirage-kernel mirage-panel
systemctl --no-pager status mirage-kernel mirage-panel | sed -n '1,40p'

# 2) 端口：应为 8443（mirage，0.0.0.0）、7891/9091（mihomo，127.0.0.1）；无 8081/6060
ss -ltnp | grep -E ':(8443|7891|9091|8081|6060)\b'

# 3) 探活与入口（自签证书用 -k；仅本机排查）
curl -sk https://127.0.0.1:8443/healthz; echo
curl -sk -o /dev/null -w 'root=%{http_code}\n' https://127.0.0.1:8443/
curl -sk -o /dev/null -w 'ui=%{http_code} -> %{redirect_url}\n' https://127.0.0.1:8443/ui
curl -sk -o /dev/null -w 'meta_unauth=%{http_code}\n' https://127.0.0.1:8443/api/v1/meta   # 期望 401

# 4) 同步状态（只读安全字段）
python3 - <<'PY'
import json
d = json.load(open('/var/lib/mirage/state.json'))
print({k: d.get(k) for k in ('last_result', 'reload_pending', 'last_attempt_at', 'last_success_at')})
print('source', d.get('source'), 'controller', d.get('controller'), 'mihomo', d.get('mihomo'))
PY
sha256sum /etc/mihomo/config.yaml /var/lib/mirage/last-good.yaml   # 正常应一致

# 5) 代理连通性（经 mixed-port；期望 204）
curl -sS -o /dev/null -w 'proxy=%{http_code} time=%{time_total}s\n' -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204

# 6) 内核校验与 controller（只读）
/usr/local/bin/mihomo -t -d /etc/mihomo -f /etc/mihomo/config.yaml
journalctl -u mirage-kernel -u mirage-panel -n 30 --no-pager
```

**2026-12-15 第二轮迁移、第四轮 15:56 重部署后生产基线（实测）**：两服务 active；`/healthz` 200（`version=0.3.4-dev`、`commit=d5a1d23`；第四轮 UI v3.1/安装卸载已部署）；面板 RSS 约 15–21MB（当前约 20.9MB）；mihomo 内核 RSS 62–71MB（当前约 71.1MB，内核进程另计；RssAnon≈33MB、RssFile≈37.6MB）；浏览器 CDP：登录 200、9 tab、console error/warning 0、横向溢出 0；代理页分组 2/真实节点 6/无 GLOBAL 等内置项/PROXY 下拉恰为 `all` 8 项/自动组无下拉；订阅「导入节点」创建合成单节点→1 节点→删除恢复；总览「内核内存」新文案；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；`state.json` `last_result=no-op`（首次完整同步为 `reloaded`）、`source.proxy_count=6`、`source.http_status=200`、`controller v1.19.34`、`mihomo.validate_ok=true`、`reload_pending=false`、`last_error` 空；live 与 `last-good` 同 sha（`22079a39…`，live 3612 字节）；6/6 节点延迟 **102–192ms**；经 7891 访问 `generate_204` 返回 204（约 48ms）；`/etc/mihomo/config.yaml` 6 proxies，controller `/proxies` 含 6 节点与分组 `PROXY`/`自动`。

### 2.2 浏览器检查（登录页 + 9 tab）

- 访问 `https://<host>:8443/`（自签证书首次需信任/继续访问；生产证书 SAN 含生产主机名、局域网 IP、`127.0.0.1`、`localhost`；真实主机名/IP 不写文档）。
- 登录页出现 → 用 `admin` 与部署者设置的口令登录（TOTP off）→ 9 个 tab（overview/connections/traffic/proxies/subscriptions/rules/logs/config/settings）均可切换；无错误横幅、无 console error（仅登录前预期 401 `/api/v1/auth/session`）、无横向溢出；总览 uPlot 图表正常渲染。
- 2026-12-15 第二轮生产实测：上述检查通过（Chromium CDP，自签 HTTPS，英文 locale；页面内存约 52MB）。

### 2.3 日志位置

| 日志 | 命令 / 位置 |
|---|---|
| 面板日志（含内置定时同步的退出码/耗时、认证、手动同步摘要） | `journalctl -u mirage-panel -f` |
| 内核与开机预同步 | `journalctl -u mirage-kernel -f`（`ExecStartPre` 输出 + mihomo 日志） |
| sync-only 同步 | `journalctl -u mirage-sync.service -n 50 --no-pager` |
| 审计/配置历史 | `/var/lib/mirage/panel-history/actions.jsonl`、`audit.jsonl`（面板设置页/API 也可看） |
| 同步状态 | `/var/lib/mirage/state.json`；`mirage status --dir /etc/mirage` |
| 旧归档日志 | `/home/Mirage/logs/`、`/home/Mirage/nginx/`（仅归档，不再写入） |

- 内置/手动同步日志只记录 `exit_code`、耗时（手动另含 `duration_ms` 与截断输出），**不记录完整命令输出**；失败原因看 `mirage status`/`state.json` 的 `last_error`（已脱敏）或手动执行 `mirage sync --dry-run` 复现。
- journald 由系统管理，可用 `journalctl --disk-usage`、`journalctl --vacuum-time=14d` 清理（保留排查所需）。

### 2.4 证书检查

```bash
openssl x509 -in /etc/mirage/tls/panel.crt -noout -subject -issuer -dates -ext subjectAltName
# 本机握手视角（自签证书自校验通过即可；-servername 用实际访问主机名）
openssl s_client -connect 127.0.0.1:8443 -servername <host> </dev/null 2>/dev/null \
  | openssl x509 -noout -dates -ext subjectAltName
stat -c '%U:%G %a %n' /etc/mirage/tls/panel.crt /etc/mirage/tls/panel.key   # 期望 root:root 644 / 600
```

---

## 3. 日常运维

### 3.1 修改面板密码

```bash
# 方式 A：直接更新用户文件（推荐，不重建 panel.yaml）
read -rs NEWPW; printf '%s\n' "$NEWPW" | /opt/mirage/mirage serve --hash-password
# 将输出哈希替换 /etc/mirage/panel-users.yaml 中 admin 的 password_hash（保持 0600；TOTP 字段如有则保留）
# 注意：该文件由 install.sh 写入；如含额外用户/TOTP，请先备份再手工编辑
sudo systemctl restart mirage-panel
```

- 方式 B：重跑 `scripts/install.sh --panel --admin-password '<新密码>' ...`（会备份旧用户文件并重写为 `admin` 单用户；**需同时带上当前 `--listen/--tls` 等参数**，见 §4.1）。
- 改密后旧会话在面板重启后失效；确认新口令可登录；旧初始密码文件已删除，若发现其它明文口令残留请删除。
- 用户文件权限必须 0600；`auth.enabled=true` 但文件缺失/格式错误/权限异常会导致面板启动失败（退出 78）。

### 3.2 TLS 证书轮换 / 自签

```bash
# 1) 备份当前证书/私钥（0600 目录）
sudo install -d -m 0700 /root/mirage-tls-backup-$(date +%F)
sudo cp -a /etc/mirage/tls/panel.crt /etc/mirage/tls/panel.key /root/mirage-tls-backup-$(date +%F)/

# 2A) 替换为已有证书（受信任证书或内网 CA）
sudo install -m 0644 /path/to/panel.crt /etc/mirage/tls/panel.crt
sudo install -m 0600 /path/to/panel.key /etc/mirage/tls/panel.key
sudo systemctl restart mirage-panel
curl -sk https://127.0.0.1:8443/healthz; echo
# 或者用安装脚本复制（同样要带齐 --listen/--tls 相关参数）：
# sudo scripts/install.sh --panel --enable --listen 0.0.0.0:8443 --tls-cert /path/to/panel.crt --tls-key /path/to/panel.key --auto-interval 30m --no-tun --mixed-port 7891 --controller-port 9091

# 2B) 重新自签（10 年；SAN 默认含主机名、本机 IPv4、127.0.0.1、localhost；可追加 --tls-san）
sudo mv /etc/mirage/tls/panel.crt /etc/mirage/tls/panel.crt.old
sudo mv /etc/mirage/tls/panel.key /etc/mirage/tls/panel.key.old
sudo scripts/install.sh --panel --enable --listen 0.0.0.0:8443 --tls --tls-san 'mirage.example.com,192.0.2.10' \
  --auto-interval 30m --no-tun --mixed-port 7891 --controller-port 9091
```

- `--tls` 在 `/etc/mirage/tls/panel.crt|key` 已存在时会**复用、不重新生成**；要重新生成须先移走旧文件。
- 证书/私钥权限保持 `0644`/`0600` root:root；SAN 必须覆盖实际访问用的主机名/IP；自签证书需浏览器手动信任或导入内网 CA。
- TLS 证书加载失败、`tls.*` 不成对/非绝对路径 → `mirage-panel` 启动失败退出 **78**；不要降级为明文 HTTP 绕过。
- 旧 `/home/Mirage/tls/mirage.{crt,key}` 仅归档；新布局复用旧证书时已复制到 `/etc/mirage/tls/panel.*`，轮换后不再引用旧文件。

### 3.3 内置调度与手动同步

- 标准安装 `panel.yaml` 写 `sync.auto_interval: 30m`；`mirage serve` 启动后**首次在 30m 后触发**，此后每 30 分钟一次；随面板停止而停止；与手动触发/上一轮并发时**跳过**（日志「定时同步跳过」）；不写 actions 审计、不更新 `last_run`。
- 首次/开机同步由 `mirage-kernel` 的 `ExecStartPre=/opt/mirage/mirage sync --no-reload` 完成；之后 `systemctl restart mirage-kernel` 也会再跑一次预同步并重启内核（会短暂中断代理）。
- 面板「总览 → 立即同步」→ `POST /api/v1/sync/run`（固定 argv、`sync.timeout=120s`、CSRF、互斥）；非零退出码仍返回 200，需看 `result.exit_code`；失败不会绕过文件锁与安全流水线。
- 临时关闭内置调度：`panel.yaml` 设 `sync.auto_interval: 0`（或 `"0s"`）→ `systemctl restart mirage-panel`；关闭后仍需手动/预同步。
- 调大/调小周期：改 `sync.auto_interval`（Go duration，如 `1h`、`15m`）；>0 时 `sync.run_command` 不能为空；重启面板生效。
- 手动执行一次完整同步（与调度同一条命令；会写 live 并热重载）：

```bash
sudo /opt/mirage/mirage sync --dir /etc/mirage --config /etc/mihomo/config.yaml \
  --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo --verbose
echo "exit=$?"
sudo /opt/mirage/mirage status --dir /etc/mirage --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo
```

### 3.4 配置下发、审计与备份

- 面板「配置」页编辑 live → 校验（L1 + `mihomo -t`）→ diff → apply（D15：备份 → 原子写 → 重载 → 探测 → 失败回滚 `last-good` → 审计）；`rolled_back=true` 表示已回滚（live 安全），`false` 表示回滚失败需人工介入。运行时设置表单（模式/日志级别/端口等）即时生效、不落盘、不走 D15。
- 审计：`/var/lib/mirage/panel-history/{audit,actions}.jsonl`（0600、追加、无自动轮转）；设置页「操作审计」/API 查看。归档可在线移动旧文件（下一条记录自动新建）。
- 备份：`/etc/mirage`（含用户/证书/密钥）、`/etc/mihomo/config.yaml`、`/var/lib/mirage`（state/last-good/panel-history/panel-profiles）与设置页导出的订阅档案 JSON（含节点凭据）；按密钥保管、控制份数、不入库。
- 恢复：配置恢复用 `mirage rollback` 或面板「配置 → 恢复」；订阅档案用设置页「导入备份」（merge/replace）；恢复后重启对应服务并验证。

### 3.5 升级内核/geodata

- 内核升级：安装新 mihomo 到 `/usr/local/bin/mihomo`（建议先备份旧二进制）→ `systemctl restart mirage-kernel` → 查 `journalctl -u mirage-kernel` 与 `mihomo -v`、controller、代理。
- geodata：`Country.mmdb` 需为有效文件（旧 `country.mmdb` 可能无效并被 mihomo 报 `MMDB invalid`）；用 `install.sh --geodata /path/to/Country.mmdb` 安装（小写 `country.mmdb` 会规范为 `Country.mmdb`），然后 `systemctl restart mirage-kernel`。`GEOIP` 规则缺 geodata 时 mihomo 会尝试联网下载，离线/受限网络会超时。

---

## 4. 升级与回滚

### 4.1 升级标准布局（面板部署）

> **第四轮升级提示**：UI v3.1/内核内存说明/安装卸载（`d5a1d23`，含第三轮 `b543ef6`）为纯二进制/内嵌前端更新，无配置/API/schema 变更：备份当前 `/opt/mirage/mirage`（生产当前保留 `mirage-b543ef6.bak` 一个回滚备份）→ 替换二进制 → `systemctl restart mirage-panel`（或两服务）→ 查 `/healthz` commit、登录与页面；**无需重跑 `install.sh`**。从干净机器部署推荐一条命令：`sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<pw>']`（自动构建/下载校验/自签/启用）；仅同步器用 `--sync-only`。只有从旧 `/home/Mirage` 迁移或改配置/端口/TLS 时才走下面的完整安装步骤。
>
> **关键注意点**：`scripts/install.sh` 会**按本次参数重建 `panel.yaml`**，不会从现有 `panel.yaml` 推断 TLS/监听等设置。升级重跑时**必须显式带齐当前生产参数**（至少 `--panel --enable --listen 0.0.0.0:8443 --tls` 或 `--tls-cert/--tls-key`、`--auto-interval 30m`、`--no-tun`、`--mixed-port 7891 --controller-port 9091`）；不带 TLS 参数会把 `panel.yaml` 重建为 loopback 明文 HTTP 并重启面板，导致 8443 入口中断。升级前务必备份 `/etc/mirage/panel.yaml` 与当前二进制。

```bash
# 0) 预检：当前版本/服务/端口/证书/配置备份
/opt/mirage/mirage version
systemctl is-active mirage-kernel mirage-panel
sudo cp -a /etc/mirage/panel.yaml /etc/mirage/panel.yaml.pre-upgrade-$(date +%F-%H%M)
sudo cp -a /opt/mirage/mirage /opt/mirage/mirage-$(/opt/mirage/mirage version | awk '{print $2}').bak
sudo tar -czf /root/mirage-newlayout-backup-$(date +%F-%H%M).tar.gz -C / \
  etc/mirage etc/systemd/system/mirage-kernel.service etc/systemd/system/mirage-panel.service \
  var/lib/mirage/state.json var/lib/mirage/last-good.yaml

# 1) 构建（先 web-build 再 build；发布产物可用 make release RELVER=0.3.0）
cd /code/tools/Mirage
make web-build && make build VERSION=0.3.4-dev
#   或直接使用发布产物：dist/mirage-linux-amd64（arm64 用 mirage-linux-arm64）

# 2) 重跑安装脚本（幂等）：带齐生产参数；不带 --init/--url 保留输入配置，不带 --admin-password 保留用户文件
sudo scripts/install.sh --panel --enable --listen 0.0.0.0:8443 --tls \
  --auto-interval 30m --no-tun --mixed-port 7891 --controller-port 9091
#   如需同时升级内核/geodata：追加 --mihomo-bin /path/to/mihomo [--geodata /path/to/Country.mmdb]
#   若原证书不是 /etc/mirage/tls/panel.*：改用 --tls-cert /path --tls-key /path

# 3) 验证（必须全部通过）
systemctl is-active mirage-kernel mirage-panel
curl -sk https://127.0.0.1:8443/healthz; echo             # version/commit 应为新版本
curl -sk -o /dev/null -w '%{http_code}\n' https://127.0.0.1:8443/
ss -ltnp | grep -E ':(8443|7891|9091|8081|6060)\b'
sudo /opt/mirage/mirage status --dir /etc/mirage --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo
curl -sS -o /dev/null -w 'proxy=%{http_code}\n' -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204
# 浏览器：登录 → 9 tab → 无错误横幅
```

- 安装脚本为幂等设计（2026-12-15 生产迁移后第二次重跑 exit 0，保留 users/配置并重启 active 服务）；每次内容变化前会备份 `panel.yaml.bak-*`、`panel-users.yaml.bak-*`。
- 若只跑 `make release RELVER=0.3.0`：先 `make web-build`；产出 `dist/` 4 二进制 + `SHA256SUMS`（**不入库**，收尾清理）；最终 v0.3.0 发布须在最终 tag 提交上重建（见 §4.4）。
- 升级后回滚：见 §4.3。**不要用 `cp` 覆盖运行中的二进制**（ETXTBSY）；脚本使用「临时名 + mv」原子替换。

### 4.2 2026-12-15 第二轮迁移记录（`/home/Mirage` → 标准布局）

1. 迁移前准备：确认旧服务/配置/证书/备份；创建迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（含旧 units、旧 config、tls、nginx、mihomo config）；创建系统组 `mihomo`；准备有效 `Country.mmdb`。
2. 构建 `0.3.4-dev` 并按「一条命令安装」执行：`--panel --enable --init --url '<真实订阅>' --mihomo-bin /path/to/mihomo --geodata <有效 Country.mmdb> --mixed-port 7891 --controller-port 9091 --listen 0.0.0.0:8443 --tls-cert /home/Mirage/tls/mirage.crt --tls-key /home/Mirage/tls/mirage.key --admin-password '<部署者设置>' --auto-interval 30m --no-tun`。
3. 脚本停用并移除旧 `mirage-sync.*` 与 `mirage-dashboard.service`（nginx 反代），覆盖旧 `mirage-kernel`/`mirage-panel` unit 并重启；旧 `/home/Mirage` 文件保留；旧 nginx 配置/证书/非 git MD 未删；系统 nginx 其它站点未动。
4. **迁移中问题与修复**：首轮 `mirage-kernel` 启动失败——`CapabilityBoundingSet` 缺 `CAP_CHOWN`，`ExecStartPre` 的 sync 无法把 live 属组设为 `mihomo`（退出 74/IOERR）；修复内核 unit（`AmbientCapabilities`/`CapabilityBoundingSet` 增加 `CAP_CHOWN`，提交 `3c439d8`）后重启成功。
5. 幂等重跑 `install.sh`（exit 0，保留 users/配置、重启 active 服务）确认生产运行 `3c439d8`（当时；后续第四轮已升级到 `d5a1d23`）；验证两服务、8443/7891/9091、真实同步、6/6 节点延迟、代理 204、面板登录/9 tab/API。
6. 旧初始管理员密码文件在确认新口令可登录后删除；旧 `mirage-dashboard`/`mirage-sync.*` 已不在 `/etc/systemd/system`（备份 tar 可恢复）。

### 4.3 回滚

**A. 标准布局内回滚（二进制/配置/订阅档案）**：

```bash
# 二进制回滚（使用 §4.1 备份的副本；不要 cp 覆盖运行中的文件）
sudo install -m 0755 /opt/mirage/mirage-<旧版本>.bak /opt/mirage/.mirage.rollback.$$
sudo mv -f /opt/mirage/.mirage.rollback.$$ /opt/mirage/mirage
sudo systemctl restart mirage-kernel mirage-panel
sleep 1
curl -sk https://127.0.0.1:8443/healthz; echo      # 应回到旧版本/commit
systemctl is-active mirage-kernel mirage-panel
```

- 若升级时改了 `panel.yaml`/`sources.yaml` 等：恢复 `panel.yaml.pre-upgrade-*` 或从备份恢复后重启面板；内核/配置回滚：`sudo /opt/mirage/mirage rollback --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo`（或面板「配置 → 恢复」）；订阅档案用设置页导入备份。
- 兼容性：当前状态/档案/审计无 schema 迁移；同版本回滚只换二进制/配置并重启。`mirage 0.3.4-dev → 0.3.3-dev` 历史演练（2026-12-14，旧布局）见发布说明；本轮迁移后未做新布局二进制回滚演练（新布局二进制备份需升级前自留）。

**B. 回滚到旧 `/home/Mirage` 布局（仅在需要恢复旧 www/nginx/timer 时；谨慎）**：

旧布局与旧 unit 仍可从归档 + 迁移前备份恢复（旧 `/home/Mirage/bin/mirage`、`state/`、`panel-history/`、`tls/`、`nginx/` 保留）：

```bash
# 1) 备份当前标准布局（先留退路）
sudo tar -czf /root/mirage-newlayout-before-rollback-$(date +%F-%H%M).tar.gz -C / \
  etc/mirage etc/mihomo etc/systemd/system/mirage-kernel.service etc/systemd/system/mirage-panel.service var/lib/mirage
# 2) 停用新服务
sudo systemctl disable --now mirage-panel mirage-kernel
# 3) 从迁移前备份恢复旧 units（含 mirage-dashboard/mirage-sync.*）与旧配置/live/nginx/TLS
sudo tar -xzf /root/mirage-prod-backup-20261215.tar.gz -C /
sudo systemctl daemon-reload
# 4) 启用旧服务（旧 kernel 用 /home/Mirage/bin/mihomo，旧面板 127.0.0.1:8081，nginx 8443）
sudo systemctl enable --now mirage-kernel mirage-panel mirage-sync.timer mirage-dashboard
# 5) 验证旧入口
curl -s http://127.0.0.1:8081/healthz; echo
curl -sk -o /dev/null -w '%{http_code}\n' https://127.0.0.1:8443/
systemctl is-active mirage-kernel mirage-panel mirage-dashboard mirage-sync.timer
```

- 迁移前备份 tar **不含旧 `/home/Mirage/bin`、`state/`、`panel-history/`、`panel-profiles/`**（这些仍在 `/home/Mirage` 归档中，未删）；不要清理旧目录即可恢复。旧 `/home/Mirage` 的旧 `mirage` 为 `0.3.4-dev`（`ec5e061`），回滚备份 `mirage-0.3.3.bak` 仍在。
- 回滚到旧布局会把 8443 重新交给 nginx；新布局的 `/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage` 保留为未使用（确认稳定后再决定是否清理）。回滚后新布局 `mirage-panel` 不再运行，内置调度停止，旧 timer 接管。
- 旧布局使用 nginx 自签证书与 `www` 用户；若旧 nginx 证书/配置在备份中恢复失败，旧 8443 入口不可用；旧面板仍可经 8081（仅本机）访问。
- 回滚后如需再升级到新布局：按 §4.1/§4.2 重新执行 `install.sh`（会再次停用/移除旧 timer 与 dashboard）。
- 回滚演练由用户确认后执行；演练前保留当前新布局备份与 `/home/Mirage` 归档。

### 4.4 发布构建（v0.3.0 tag 确认后）

```bash
# 1) 确认 HEAD/CI（最终 tag 提交：docs-only，不改代码/二进制）
git status --short && git log --oneline -5
# 2) 在最终 tag 提交上重新构建发布产物（自动先 web-build）
make release RELVER=0.3.0
ls -l dist/ && cat dist/SHA256SUMS
# 3) 打 annotated tag 并推送（仅用户确认后）
git tag -a v0.3.0 -m "Mirage v0.3.0：统一项目（同步器 + 面板）P9–P14 + O1–O5 + 2026-12-15 第二/三轮"
git push origin v0.3.0
# 4) GitHub Release（网页）：粘贴 docs/release-notes-v0.3.0.md 正文；上传 4 二进制 + SHA256SUMS
# 5) 清理 dist/ 与根产物（不入库）
```

- 2026-12-15 曾在第二轮代码 HEAD `3c439d8` 上验证 `make release RELVER=0.3.0`：产出 4 二进制 + `SHA256SUMS`；**该验证早于第三/四轮（`b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`），不可作为最终产物**。最终发布须在最终 tag 提交上重建（包含 UI v3.1、内核内存说明、安装/卸载）并验证，不记录旧验证构建的 hash 作为最终产物；`dist/` 收尾清理、不入库。
- 最新正式 tag 仍为 `v0.2.2`；未确认前不得声称 v0.3.0 已发布；打 tag 后禁止改写历史。

---

### 4.5 一条命令卸载（`95e5469`）

```bash
sudo ./scripts/install.sh --uninstall                # 默认彻底清理安装器管理的资产（幂等）
sudo ./scripts/install.sh --uninstall --keep-data    # 保留配置/状态/mihomo
sudo ./scripts/install.sh --uninstall --purge-legacy # 额外删除旧 /home/Mirage 归档（默认不删）
```

| 模式 | 删除 | 保留 |
|---|---|---|
| 默认 | stop/disable/reset-failed 并删除 `mirage-kernel/panel/sync/dashboard` units 与 enable 软链 → `daemon-reload` → `/opt/mirage`（含备份二进制）、`/etc/mirage`、`/var/lib/mirage`、`/etc/mihomo`、`/usr/local/bin/mihomo`、`/usr/local/bin/mirage` 软链 | 旧 `/home/Mirage` 归档、`/root` 备份、nginx 系统配置 |
| `--keep-data` | 程序/units/软链 | `/etc/mirage`、`/var/lib/mirage`、`/etc/mihomo`、`/usr/local/bin/mihomo` |
| `--purge-legacy` | 默认清理 + 旧 `/home/Mirage`（`MIRAGE_ROOT` 隔离时只删其 root 内路径） | `/root` 备份、nginx 系统配置 |

- **注意**：默认会删除 `/usr/local/bin/mihomo`（即使安装 Mirage 前已存在）；升级/回滚场景不要用 `--uninstall`；卸载前如需保留数据用 `--keep-data`，彻底清理旧归档才用 `--purge-legacy`。生产**未执行**卸载（保留现状）；隔离 smoke 已验证清理/保留/幂等。

## 5. 故障处理

### 5.1 迁移/升级后内核启动失败（退出 74 / CAP_CHOWN / geodata）

| 现象 | 原因与处理 |
|---|---|
| `mirage-kernel` 启动失败；`journalctl -u mirage-kernel` 显示 `ExecStartPre` 的 sync 退出 **74/IOERR**，错误含 chown/live 属组设置失败 | 内核 unit 的 `CapabilityBoundingSet` 缺 `CAP_CHOWN`（`NoNewPrivileges` + 能力约束下无法 chown 为 `mihomo`）。确认 unit 含 `CAP_CHOWN`（`3c439d8` 已修复）：`grep -n 'CAP_CHOWN' /etc/systemd/system/mirage-kernel.service` → `systemctl daemon-reload && systemctl restart mirage-kernel`；确认 `getent group mihomo` 存在、`/etc/mihomo/config.yaml` 属组为 `mihomo`（`stat -c '%U:%G %a' /etc/mihomo/config.yaml` 应为 `root:mihomo 640`） |
| `mihomo` 报 `MMDB invalid` 或 `-t` 卡在 `Can't find MMDB, start download` | `/etc/mihomo/Country.mmdb` 缺失/无效/大小写不对；用有效文件：`install.sh --geodata /path/to/Country.mmdb`（小写 `country.mmdb` 规范为 `Country.mmdb`）或手工 `install -m 0644 ... /etc/mihomo/Country.mmdb` → `systemctl restart mirage-kernel`；旧 `/home/Mirage/mihomo/country.mmdb` 已实测无效，勿复用 |
| 只改了 unit/配置后不生效 | `systemctl daemon-reload` 后再 `systemctl restart mirage-kernel mirage-panel`；`systemd-analyze verify` 可用于检查 unit 语法（若环境提供） |
| 迁移后仍有 8081/nginx 访问 | 旧 `mirage-dashboard`/`mirage-sync.*` 应已停用移除：`systemctl is-active mirage-dashboard mirage-sync.timer`、`ss -ltnp | grep -E ':(8081|8443|7891|9091)'`；旧 `/home/Mirage` 仅归档，不要再启用；系统 nginx 其它站点不属于 Mirage |

### 5.2 TLS 证书问题（订阅拉取退出 69；面板 TLS 失败 78）

**订阅拉取 TLS（退出 69、永久失败、不重试、live 不变）**：

```bash
journalctl -u mirage-panel -n 30 --no-pager        # 内置/手动同步：exit_code=69（不记录输出）
sudo /opt/mirage/mirage status --dir /etc/mirage --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo   # last_error（脱敏）
# 只读复现（不写 live）：
sudo /opt/mirage/mirage sync --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo --dry-run --verbose
# 本机时间/上游证书（占位符替换；勿在工单贴真实地址/订阅）
date -u; timedatectl status 2>/dev/null | head -5
openssl s_client -connect <upstream-host>:<upstream-port> -servername <upstream-host> </dev/null 2>/dev/null \
  | openssl x509 -noout -subject -issuer -dates -ext subjectAltName
```

| 类别 | 文案关键字 | 排查/处理 |
|---|---|---|
| 已过期 | `TLS 证书已过期` | 上游续期（ACME/反代/手动）；核对本机时间与 `NotAfter`；续期后下一轮调度/手动 sync 自动恢复，无需改 live。旧 3x-ui 生产事件（2026-12-14/15）已随旧布局归档成为历史 |
| 尚未生效 | `TLS 证书尚未生效` | 检查本机时间/时区与上游 `NotBefore`；等待生效 |
| 不受信任 | `TLS 证书不受信任` | 自建 CA：加入系统信任库或 `SSL_CERT_FILE`；不要关闭校验；当前无自定义 CA 配置项 |
| 主机名不匹配 | `TLS 证书与主机名不匹配` | 核对订阅 URL 主机名与证书 SAN；修正 URL 或上游证书 |
| 其它无效 | `TLS 证书无效` | 检查证书链/用途/配置；必要时用 openssl 复现 |

- 订阅拉取 **始终校验证书**、没有跳过开关。节点 URI 里的 `allowInsecure` 只影响 mihomo 对该节点的校验并打印警告，不会改变订阅拉取校验；不建议使用。
- 恢复验证：手动 sync exit 0；`state.json` `last_result=ok`/`no-op`、`last_success_at` 更新、live 与 `last-good` 一致；必要时 `systemctl restart mirage-kernel` 让内核加载。

**面板原生 TLS（`mirage-panel` 启动失败退出 78）**：

- 常见原因：`tls.cert_file/key_file` 不成对/非绝对路径、证书或私钥不可读、证书与私钥不匹配、文件损坏。`journalctl -u mirage-panel -n 50 --no-pager` 会打印「加载 TLS 证书失败」；核对 `stat`、`openssl x509 -in ... -noout -dates` 与私钥匹配性（`openssl x509 -noout -pubkey -in cert` 与 `openssl pkey -pubout -in key` 对比）。
- 检查 `panel.yaml`：`auth.enabled=true` 且启用 `tls.*` 时必须 `cookie_secure: true`；缺 `auth.file` 也退出 78。
- 浏览器证书不受信任/主机名不匹配：确认 SAN 覆盖访问用主机名/IP，或改用受信任证书；自签需客户端信任。

### 5.3 退出码 65 / 69 / 70 / 71 / 74 / 75 / 78

| 码 | 典型原因 | 处理 |
|---|---|---|
| 65 | 本地输入非法：sources/overlay/patches 语法/语义错误；`source.url` 节点 URI 或 `source.nodes` 字段非法/协议不支持；`panel.yaml` 校验错误（`serve` 为 78） | 按错误提示修正（节点错误只报协议/字段名/索引，不回显 URI）；`mirage sync --dry-run --verbose` 复现；错误不触碰 live |
| 69 | 上游不可用/认证失败/内容无法规范化/TLS 证书/TLS 校验失败 | §5.2；格式错误（HTML/空内容/base64 解码失败/非法 URI/超 5000 节点或 8MiB）按 §5.4/§7.2 处理 |
| 70 | 回滚也失败（`last-good` 缺失/恢复失败/再次重载失败）或内部错误 | **人工介入**：`mirage status`、journal；保留现场（state、日志、last-good 副本）；检查 `/etc/mihomo/config.yaml` 与 `/var/lib/mirage/last-good.yaml`；恢复 live 后 `systemctl restart mirage-kernel`；确认内核可控后 `mirage rollback` |
| 71 | 找不到 mihomo/目录不可读/环境问题 | 检查 `sources.yaml` `mihomo.binary`、`--mihomo`、`/usr/local/bin/mihomo`、目录权限；修正后手动 sync |
| 74 | 写临时文件/rename/fsync/权限/磁盘满/chown（CAP_CHOWN 缺失见 §5.1） | `df -h`、`df -i`、目录属主/权限、只读挂载、unit 能力；释放空间/修权限后重试；确认 live 未被破坏 |
| 75 | 临时失败：网络超时/DNS/5xx、controller 不可达、重载失败已回滚、锁占用 | 看 journal/state；确认 `mirage-kernel` 与 9091 在线、`overlay.yaml` controller/secret 正确；锁占用时等另一轮结束（内置调度/手动互斥）；反复 75 查网络/内核 |
| 78 | L1 或 `mihomo -t` 拒绝候选（live 未动）；`mirage serve` 启动配置错误（`panel.yaml`/auth/TLS/`cookie_secure`） | 配置错误按日志修正；候选错误用 `--dry-run --verbose` 复现并修正 overlay/patches；不要用跳过校验绕过 |

- 失败先确认「失败不炸线」：`sha256sum /etc/mihomo/config.yaml /var/lib/mirage/last-good.yaml` 是否一致、`reload_pending` 是否为 false。
- `--no-reload` 特殊映射：live 已存在时多数失败退出 0 并保留原配置（用于开机预同步）；首装（live 不存在）按原类型退出；手工不要用 `--no-reload` 替代正常同步。

### 5.4 通用订阅格式错误（D17）

| 日志/现象 | 原因 | 处理 |
|---|---|---|
| `无法识别的订阅内容` / `内容为空` / `内容看起来是 HTML 页面` | 地址错误、需要登录、返回网页，或正文既非 Clash YAML、base64 也非节点 URI 列表 | 核对订阅 URL/UA/路径/输出格式；**`Content-Type: text/html` 不单独触发拒绝**（以 body 是否以 `<` 开头为准；若正文是 base64/URI 会放行）；真 HTML 页面仍拒绝 |
| `第 N 行：不支持的协议 "..."` / `第 N 行 vless：sni 字段无效` 等 | URI 列表含不支持协议或字段非法；错误只含行号/协议/字段名（不回显 URI/凭据） | 修正/替换对应节点；支持协议见 README 与 design §7.5；`source.url` 只能放单个节点 URI，多节点用 `source.nodes` 或 URI 列表订阅 |
| base64 解码失败 / 内容不合法 | 订阅正文损坏或不是 URI 列表（**不支持 base64(Clash YAML)**） | 确认订阅输出类型；Clash YAML 直接给原文，不要 base64 |
| `source.nodes[0]` / `source.url` 配置错误（退出 65） | `sources.yaml` 中节点 URI 非法、协议不支持、类型错误、超上限 | 按索引/协议/字段名修正；仅 nodes 或 url 为节点 URI 时跳过 HTTP 拉取（warning 提示）；HTTP 拉取失败不会退化为只用 nodes |
| 节点级 `allowInsecure=1` 警告 | 节点跳过 mihomo TLS 校验（中间人风险） | 优先修证书/SNI；生产/验收样本不使用；订阅拉取仍严格校验 |
| `mihomo -t` 失败与节点字段相关 | 协议字段映射后不被内核接受（如不支持的传输/参数） | 看 journal 与 `mihomo -t` 输出；vless xhttp/kcp、vmess kcp/quic 等传输会报错；hysteria2 `ports`/`mport` 等未知参数警告并忽略；TUIC 需 uuid:password |

### 5.5 面板与部署问题（无 nginx）

| 现象 | 处理 |
|---|---|
| 面板打不开/连接被拒绝 | `systemctl status mirage-kernel mirage-panel`；`journalctl -u mirage-panel -n 80 --no-pager`；`ss -ltnp | grep -E ':(8443|7891|9091)'`；确认访问的是 `https://<host>:8443/`（旧 8081/nginx 入口已停用） |
| 登录页不出现/页面 401 | 确认 `auth.enabled=true`、`panel-users.yaml` 有 admin 哈希、Cookie/系统时间；强刷加载新 bundle |
| 登录后面板 RSS 偏高 | 第三轮修复前 argon2id 校验约 64MiB 临时分配可能未归还 OS，登录后 RSS 曾 ≈98MB；`b543ef6` 起登录后 `debug.FreeOSMemory()`，当前面板 RSS 15–21MB（第四轮约 20.9MB；旧面板 ≈20.5MB）。用 `ps -o pid,rss,comm -C mirage -C mihomo` 区分：mihomo 62–71MB 属内核进程、不计入面板预算（见下）；确认 `/healthz` commit 为 `d5a1d23` 或更新；RSS 单次采样不作长稳结论（24h soak ⏳） |
| 总览「内核内存」60–70MB 是否异常 | **正常**：该值是 mihomo 内核进程 RSS（第四轮实测 62.5–71MB，当前 71.1MB；RssAnon≈33MB + RssFile≈37.6MB 二进制/geodata 映射）；同机最小合成配置（1 节点、无 GEOIP）≈45.9MB、加 GEOIP+Country.mmdb≈46.9MB；旧归档 mihomo 曾≈109MB。面板进程另计 15–21MB。不是面板泄漏/UI 造成；不建议随意调 `GOGC/GOMEMLIMIT`（`GOMEMLIMIT` 可限制但增加 GC/CPU，当前未改）。 |
| 一条命令安装失败（下载 mihomo/geodata/构建） | mihomo 下载为致命错误：查网络/代理/`curl`/磁盘，或 `--mihomo-bin /path/to/mihomo --no-download` 离线安装；geodata 失败仅警告，可 `--geodata` 指定。脚本固定 mihomo v1.19.34 并校验 SHA256/gzip/版本；镜像/测试用 `MIRAGE_MIHOMO_URL/SHA256`、`MIRAGE_GEODATA_URL/SHA256`。找不到 mirage 二进制时默认自动构建（需 Make/Go），可 `--no-build` 显式报错。 |
| 卸载后 mihomo/配置被删 | 默认 `--uninstall` 彻底清理（含 `/usr/local/bin/mihomo`、`/etc/mihomo`、`/etc/mirage`、`/var/lib/mirage`、units/软链）；只想删程序用 `--keep-data`。旧 `/home/Mirage` 与 `/root` 备份默认保留；彻底清理旧归档用 `--purge-legacy` 或手动 `rm -rf /home/Mirage`。重装直接再跑一条命令安装。 |
| 表单逐字失焦/单节点添加失败 | 第四轮已修复（请确认 `/healthz` commit 为 `d5a1d23` 或更新）；新建订阅用来源「手动导入·节点 URI」或工具栏「导入节点」，内容支持 `vless://`、`ss://` 等；URL 为空但内容非空会自动按手动导入；空 URL/空内容有明确错误。若仍复现，强刷清缓存并核对 bundle/commit。 |
| 代理页节点/分组异常 | 预期：隐藏 GLOBAL 与 DIRECT/REJECT/PASS/COMPATIBLE 等内置伪节点；分组下拉来自内核 `all`，自动组只读并显示最终出口；「使用/切换」仅对 selector 组且节点在该组 `all` 中生效。查 `GET /api/v1/proxies` 的 `group/all` 是否返回；旧后端会缺少 `all`（升级到含 `e5f1ca5` 的版本）。 |
| 页面仍是旧壳层/旧布局 | 第三轮为左侧分组导航 + 顶栏面包屑/⌘K/移动抽屉；若仍看到旧版顶部 tab 或旧交互，先强刷清浏览器缓存并核对 `/healthz` commit 与静态资源；`⌘K` 命令面板只含客户端命令（页面/主题/语言），不是后端全量搜索；移动端用菜单打开抽屉，导航后自动关闭，Esc/遮罩可关 |
| 401 / 403 | 401：未登录/会话过期/密码或 TOTP 错（未登录时 `/api/v1/auth/session`、`/api/v1/meta`、`/api/v1/sync` 返回 401 属正常）；403：非 GET 缺 `X-CSRF-Token` 或 Origin 与 Host 不同源（原生 HTTPS 下正常由页面发起即可；若走反代须透传 `Host` 含端口与 `X-Forwarded-Proto`） |
| 429 | 登录限流（10 次/分钟）或 5 次失败锁定 5 分钟；等窗口结束；不要暴力重试；重启面板会清空内存计数但踢掉所有会话 |
| 500 | 通用内核/上游错误；配置 apply 失败：`rolled_back=true` = 已成功回滚（live 安全），`rolled_back=false` = 回滚失败或写 live/备份失败（**需人工**）；看响应 `rolled_back`/`error`、`panel-history/audit.jsonl`、journald |
| 501 | 功能未启用/不支持：Xray 模式不支持的能力、未配置 `live_path`/`profiles.dir`/`sync.run_command`、`profiles.disabled` 等；按 `panel.yaml` 补齐并重启面板 |
| 502 | 面板拉取远程订阅失败（新建/刷新）；旧快照保留；检查 URL/UA/网络/上游/内容格式；看 journald |
| 409 / 504 | 409：已有同步在进行（手动触发与内置调度/文件锁）；504：手动同步超过 `sync.timeout`（默认 120s）；看 `GET /api/v1/sync`、journald；超时不会绕过文件锁 |
| 内置定时同步没有跑 | 查 `journalctl -u mirage-panel` 是否有「内置定时同步已启用 interval=30m0s」；确认 `sync.auto_interval>0` 且 `run_command` 非空；首次在 30m 后；与手动并发会「跳过」；面板重启会重置计时 |
| 手动同步返回 200 但失败 | 非零退出码仍返回 200，看 `result.exit_code`（69/75/78 等）与 `result.output`（≤4KB）；完整原因看 `state.json`/`mirage status` |
| 同步器卡片不可用/`available:false` | `panel.yaml` 的 `sync.state_dir` 未配/路径错/权限不可读；应为 `/var/lib/mirage`；`state.json` 损坏会降级；修改后重启面板 |
| 配置 apply 400/500、`PATCH /configs`、`PATCH /rules/disable`、`GET /providers/{name}` 状态码 | 400：JSON 非法/内容为空/未过 L1 或内核校验/非 `log-level` 键/非数字规则下标；500：内核拒绝（非法 log-level、规则越界/空集合）、未知 provider、apply 回滚失败等；按返回 `error` 修正，live 未动或已回滚 |
| Xray 配置应用进度停在 `validating` | `XrayStore` 未实现分阶段进度上报（`SetOnStage`）；以 apply 最终响应为准 |
| SSE 不更新 | 原生 HTTPS 直连无需反代；若走反代需对 `/api/v1/events` 关闭缓冲并放宽读超时；确认内核/controller 在线；面板会自动重连上游 |
| 浏览器缓存旧 UI | 强刷；`curl -sk https://127.0.0.1:8443/` 核对 bundle 与 `/healthz` commit 对应 |
| 6060 / pprof 访问失败 | 预期：生产未启用，6060 不监听；临时排障可加 `--pprof`（仅 `127.0.0.1:6060`），用完移除；或使用 `scripts/perf.sh` mock 实例 |

### 5.6 Xray 限制（当前生产未安装/未启用）

- 生产 `core.kind=mihomo`，未安装 xray-core；Xray 需 `make build-xray` 变体 + `core.kind: xray`、`core.api`、`config.live_path` 等，并另装/管理 xray 服务（重启命令默认 `systemctl restart xray`，可用 `config.restart_argv` 覆盖）。
- Xray 模式降级：连接列表/流、代理分组、规则、日志推送、DNS 查询返回 **501**；`/api/v1/xray/tags` 提供 Tag 聚合流量（需开启 Xray `policy.system.stats*` 四项，否则为 0）。
- 配置下发：`xray run -test -c <tmp>` → 备份 `backup-*.json` → 原子写 → 重启 → 探测 → 失败回滚；回滚失败同样 500 `rolled_back=false`；`XrayStore` 未实现 `SetOnStage`。
- 不启用双核并存；切换前备份 live 与配置，确认 xray 配置校验通过再 apply。

### 5.7 磁盘、日志与轮转

```bash
df -h /; df -i /
du -sh /etc/mirage /etc/mihomo /var/lib/mirage /var/lib/mirage/* 2>/dev/null
journalctl --disk-usage
ls -lh /var/lib/mirage/panel-history
```

- 日志全部走 journald（面板/内核/同步）：由 systemd 管理，可用 `journalctl --vacuum-size=200M`/`--vacuum-time=14d` 清理（保留排查所需）。
- **审计**：`actions.jsonl`/`audit.jsonl` 可在线移动归档（下一条记录自动新建）；`backup-*.yaml` 每次 apply 生成，按事故保留必要份数后清理旧文件（0600）。
- **磁盘满**：sync 退出 74/写状态失败；面板写 live/备份/档案 500/502；先清 journal/旧备份/旧 .bak（不要删 live/last-good/state/审计/配置），处理后手动 sync 验证。
- **profile 备份/导出**：JSON 备份含节点凭据，放 0600 目录，定期归档并控制份数。

---

## 6. 安全运维

### 6.1 凭据与敏感文件清单（标准布局）

| 文件/位置 | 敏感内容 | 权限/属主 | 备注 |
|---|---|---|---|
| `/etc/mirage/sources.yaml` | 真实订阅 URL/节点 URI/节点凭据、可选 probe URL | 0600 root:root | 不入库、不进工单/文档；错误只回显协议/字段名 |
| `/etc/mirage/overlay.yaml` | controller secret、DNS/分组/规则 | 0600 root:root | secret 与 `panel.yaml` 必须一致 |
| `/etc/mirage/panel.yaml` | controller secret、路径、auth 配置 | 0600 root:root | 重启面板生效 |
| `/etc/mirage/panel-users.yaml` | argon2id 哈希、可选 TOTP 密钥 | 0600 root:root | 权限宽松/缺失会导致面板拒启（78） |
| `/etc/mirage/tls/panel.key` | 原生 HTTPS 私钥 | 0600 root:root | 泄露可被中间人；轮换见 §3.2；`panel.crt` 0644 |
| `/etc/mihomo/config.yaml`、`/var/lib/mirage/last-good.yaml` | 节点凭据（UUID/密码/Reality 参数） | 0640 root:mihomo / 0600 root | 生成物；回滚源；不进仓库 |
| `/var/lib/mirage/panel-history/backup-*.yaml` | apply 前 live 全文（节点凭据） | 0600 root | 不自动清理 |
| `/var/lib/mirage/panel-profiles/*.json` | 订阅 URL、节点、内置 token、用量 | 0600 root | 备份含节点凭据 |
| `/var/lib/mirage/panel-history/{audit,actions}.jsonl` | 操作者/动作/目标/摘要（不含凭据/正文） | 0600 root | 无自动轮转 |
| `/var/lib/mirage/state.json`、journald | 状态/错误摘要；错误 URL 路径已脱敏但可能含上游主机名 | 0600/日志 | **不要公开粘贴**；按内部资料对待 |
| 迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz` | 旧 units/配置/TLS/nginx/live | 0600 root | 仓库外敏感备份；按密钥保管，控制保留 |
| 旧 `/home/Mirage/`（归档） | 旧配置/live/节点/旧证书/非 git MD | 原权限 | 停用归档；不对外服务；处置由用户决定 |
| 设置页导出的订阅备份 JSON | 档案 URL/token/节点 | 用户下载位置 | 含节点凭据；加密保管、控制份数 |

### 6.2 初始密码与遗留文件

- 旧初始管理员密码文件 `/root/.mirage-panel-initial-password` 已在确认新口令可登录后**删除**；如发现其它明文口令/旧密码备忘，请一并清理。
- 新管理员口令仅由部署者掌握；不要在仓库、文档、工单、聊天或截图中写出口令/哈希。怀疑泄露时按 §3.1 立即轮换并检查 journald（登录日志含 `login ok`/`login failed` 与来源 IP，按内部资料保护）。
- 旧非 git 部署文档（`/home/Mirage/*.md`、`/root/*.md` 等）可能含旧地址/凭据与过时描述；**未修改**，按敏感内部资料保管，勿外传；以本仓库文档为准。

### 6.3 审计、备份与非 git 部署文档

- **审计无自动轮转**：`actions.jsonl`/`audit.jsonl` 只追加；按 §5.7 归档并控制保留周期。审计不含请求体/凭据/配置正文，但含操作者、目标名/节点名与错误摘要，按内部资料保护。
- **备份敏感**：`panel-history/backup-*.yaml`、`panel-profiles/*.json`、设置页导出 JSON、`/etc/mirage/*`（含 TLS）与迁移前备份均含凭据/密钥；目录 0700、文件 0600、传输加密；恢复前校验来源与权限，恢复后重启面板/内核验证。
- **非 git 部署文档**：旧 `/home/Mirage` 下的部署/测试/发布文档与 `/root` 临时文档未修改、未删除；其中旧路径/nginx/timer/旧版本描述已过时，**不要按它们排障/升级**。
- **不要泄露**：文档、截图、工单、聊天中不写真实上游 IP/端口/订阅路径/sub-id、真实节点 URI/节点名/域名、controller secret、面板口令/TOTP 密钥/哈希、TLS 私钥、真实主机名/IP；示例只用 `example.com`、`127.0.0.1`、文档保留段、`<占位符>`。

### 6.4 访问控制与 TLS

- 对外仅 8443（建议防火墙/安全组限制来源）；7891/9091 仅 127.0.0.1；不要将 7891/9091 暴露到公网；`--pprof` 只在 127.0.0.1 且排障后关闭。
- `auth.enabled=true`、`cookie_secure=true`、单管理员 `admin`；当前 TOTP **off**——建议按 [security-totp.md](security-totp.md) 开启；TOTP 开启后仍应保留强密码。`--no-auth` 仅允许 loopback，不建议使用。
- 8443 使用自签证书：浏览器首次需手动信任；如对公网/多用户开放，建议换成受信任证书（更换后 `systemctl restart mirage-panel`），并保持私钥 0600 root。
- 面板重启会清空内存会话/限流计数；不要用「重启面板」作为常规解锁手段（先等待锁定窗口），频繁重启会踢掉所有登录用户。
- 旧 `/home/Mirage` 归档不在监听端口上；确认旧 `mirage-dashboard`/`mirage-sync.*` 未重新启用。

### 6.5 轮换与变更

| 凭据 | 轮换步骤 |
|---|---|
| 面板密码 | §3.1：`--hash-password` → 改 `panel-users.yaml`（或 install.sh `--admin-password`，带齐参数）→ 重启面板 → 验证；旧会话失效 |
| TOTP | 生成新 secret → 替换用户 `totp_secret`（或先关闭 `auth.totp`）→ 重启 → 验证；见 [security-totp.md](security-totp.md) |
| controller secret | 同步更新 `overlay.yaml` 与 `panel.yaml`（必须一致）→ 手动 sync 写 live → 重启面板；验证 `mirage status` controller online 与面板数据 |
| 订阅 URL/节点 URI | 更新 `sources.yaml` → 手动 sync 或等内置调度；如上游 HWID 受限，为服务器单独建 sub，不复用手机；替换后清理旧订阅备份（含凭据） |
| 内置订阅 token | 删除/重建档案或恢复备份（备份会尽量保留 token）；旧 token 立即失效；检查/审计访问记录 |
| TLS 证书/私钥 | §3.2：替换 `/etc/mirage/tls/panel.{crt,key}`（key 0600）→ `systemctl restart mirage-panel`；或 install.sh `--tls-cert/--tls-key`/`--tls`；验证 SAN/有效期/浏览器与 `/healthz` |
| 备份/导出的凭据文件 | 轮换后重新导出/备份；旧备份按保留策略销毁（安全擦除/加密存储） |
| mihomo 内核/geodata | §3.5：替换二进制/有效 `Country.mmdb` → 重启 `mirage-kernel` → 校验 `-t`/代理/延迟 |

---

## 7. 清理与保留策略

### 7.1 保留基线（标准布局）

| 对象 | 保留策略 |
|---|---|
| `/opt/mirage/mirage`、`/usr/local/bin/mihomo` | 当前运行版本（`d5a1d23` / mihomo v1.19.34）；同目录保留 `mirage-b543ef6.bak` 一个回滚备份（升级前手工保留旧二进制副本；脚本不自动保留二进制备份；第四轮回滚即换回该备份并重启 `mirage-panel`） |
| `/etc/mirage/*`（含 `tls/`） | 长期保留；变更前备份 `*.bak-*`/手工副本；不清理证书/私钥 |
| `/etc/mihomo/config.yaml`、`/var/lib/mirage/{state.json,last-good.yaml,lock}` | 保留；不要删 live/last-good/state |
| `/var/lib/mirage/panel-history/{audit,actions}.jsonl` | 长期保留（可归档旧文件）；`backup-*.yaml` 按需保留最近若干份（0600） |
| `/var/lib/mirage/panel-profiles/` | 保留（当前为空或含档案）；含节点凭据，备份加密 |
| 旧 `/home/Mirage` 归档 + 迁移前备份 tar + 非 git MD | 保留未改，处置由用户决定（回滚依赖）；清理前确认不再需要回滚 |
| 构建产物 `dist/`、根 `mirage`/`mirage-xray`、`web/dist`、内嵌前端资产 | 不入库；发布/收尾后清理（可按需重建） |
| `web/node_modules` | 可保留作开发依赖；不入库 |

- **不要清理**：`state/*`、`last-good.yaml`、`/etc/mihomo/config.yaml`、`/etc/mirage/*`、`panel-history/{audit,actions}.jsonl`（可归档移动）、`panel-profiles/`、`tls/`、旧 `/home/Mirage` 归档/备份 tar（除非用户明确同意）。
- 删除前先确认路径与内容（`ls`/`du`）；遵循「先备份、后操作、再验证」。

### 7.2 2026-12-15 第二轮迁移/清理结果

- 旧 `mirage-dashboard.service`（nginx 反代）与 `mirage-sync.service/.timer` 已停用并从 `/etc/systemd/system` 移除；旧 unit 文件在 `/root/mirage-prod-backup-20261215.tar.gz` 中可恢复；旧 `/home/Mirage` 文件、旧 nginx 配置/证书、非 git MD 未删。
- 旧初始密码文件已删除；新布局配置/权限按 §1.1 设置；旧 live 与 last-good 留在 `/home/Mirage` 归档，新 live 为 `/etc/mihomo/config.yaml`（6 节点）。
- 构建产物（`dist/`、根二进制、`web/dist`、内嵌前端资产）由 lead 在收尾时清理、不入库；仓库 19 张当前截图 + `README` 与 `kumo-reference.md` 已更新（旧分阶段截图已清理）。

---

## 8. 发布后回填清单

- [ ] **`v0.3.0` tag 与 GitHub Release**：待用户确认后创建 annotated tag（最新正式 tag 仍为 `v0.2.2`）；在最终 tag 提交（docs-only）上重建 `make release RELVER=0.3.0` 并上传 4 二进制 + `SHA256SUMS`；打 tag 后禁止改写历史；发布说明/清单见 [release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)。
- [ ] **24h soak（目标机）**：`bash scripts/perf.sh --connections 5000 --soak 86400`（mock 内核，自带 `--pprof` 与临时实例，不影响生产）；结果回填 [perf-report.md](perf-report.md) 与 [plan.md](plan.md)。当前 perf 5000/10s 沿用 2026-12-15 第一轮数据（第二轮未重跑）。
- [ ] **Debian 12 arm64 VPS 真机验收**：安装/重启/内置调度/POC-4 TUN/POC-5；`scripts/e2e-real.sh --url '<测试订阅>' --mihomo <mihomo路径> [--geodata Country.mmdb]`（TUN 需 `--with-tun` 且仅在目标 VPS）；回填 [design.md](design.md) §12.5/§12.7 与发布清单。本机参考验收（Debian 13 amd64，TUN 关闭）已完成，不等同 VPS/TUN 验收。
- [ ] **浏览器 JS 堆@5000 复测**：目标机 Chrome CDP `Runtime.getHeapUsage`（预算 25MB@500/5k；当前 500 连接 ≈4.8/4.3MiB、24 连接 3.4–4.4MiB；历史 5k 约 5.2MiB）；回填 perf/design。
- [ ] **旧 `/home/Mirage` 归档与备份 tar 处置**：回滚窗口结束后由用户决定是否清理；非 git MD 是否更新/清理由用户决定；旧初始密码文件已删除。
- [ ] **新布局升级回滚演练/二进制备份策略**：本轮迁移后未再次演练；下次升级前保留旧二进制副本并确认回滚步骤（§4.3）。
- [ ] 更新 [CHANGELOG.md](../CHANGELOG.md)/发布说明（由 lead 统一提交）；确认文档链接/代码围栏/敏感信息自检通过。

---

## 9. 命令速查

```bash
# 状态/健康（标准布局）
systemctl status mirage-kernel mirage-panel --no-pager
ss -ltnp | grep -E ':(8443|7891|9091|8081|6060)\b'
curl -sk https://127.0.0.1:8443/healthz; echo
curl -sk -o /dev/null -w '%{http_code}\n' https://127.0.0.1:8443/
curl -sk -o /dev/null -w '%{http_code} %{redirect_url}\n' https://127.0.0.1:8443/ui
curl -sk -o /dev/null -w '%{http_code}\n' https://127.0.0.1:8443/api/v1/meta     # 401
curl -sS -o /dev/null -w '%{http_code} %{time_total}s\n' -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204

# 同步/内核
sudo /opt/mirage/mirage status --dir /etc/mirage --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo
sudo /opt/mirage/mirage sync --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo
sudo /opt/mirage/mirage sync --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo --dry-run --output /tmp/candidate.yaml
sudo /opt/mirage/mirage rollback --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo
sudo /usr/local/bin/mihomo -t -d /etc/mihomo -f /etc/mihomo/config.yaml
systemctl restart mirage-kernel                     # 触发 ExecStartPre 预同步 + 重启内核（短暂中断代理）
systemctl restart mirage-panel                      # 面板重启（会话失效；内置调度重新计时）
sha256sum /etc/mihomo/config.yaml /var/lib/mirage/last-good.yaml

# 密码/证书/用户
read -rs NEWPW; printf '%s\n' "$NEWPW" | /opt/mirage/mirage serve --hash-password
openssl x509 -in /etc/mirage/tls/panel.crt -noout -subject -issuer -dates -ext subjectAltName
stat -c '%U:%G %a %n' /etc/mirage/tls/panel.crt /etc/mirage/tls/panel.key /etc/mirage/panel-users.yaml

# 日志/审计/磁盘
journalctl -u mirage-panel -n 50 --no-pager
journalctl -u mirage-kernel -n 50 --no-pager
tail -n 20 /var/lib/mirage/panel-history/actions.jsonl
df -h /; du -sh /etc/mirage /etc/mihomo /var/lib/mirage

# 构建/检查/发布/压测/E2E（仓库根）
make check && make web-check
make web-build && make build VERSION=0.3.4-dev
make release RELVER=0.3.0
bash scripts/perf.sh --connections 5000 --duration 10
sudo scripts/e2e-real.sh --url '<测试订阅或节点URI>' --mihomo /usr/local/bin/mihomo --geodata /etc/mihomo/Country.mmdb
```

- 版本：`/opt/mirage/mirage version`；`/healthz`；设置 → 关于。
- 退出码：`0` 成功/no-op；`64` 用法；`65` 输入错误；`69` 上游不可用（含 TLS 证书/格式）；`70` 回滚失败/内部；`71` 环境；`74` IO（含 CAP_CHOWN）；`75` 临时失败/已回滚（unit 视为成功）；`78` 配置校验拒绝（含 serve 启动配置错误）。
- 相关文档：[runtime-architecture.md](runtime-architecture.md)、[security-totp.md](security-totp.md)、[design.md](design.md)、[plan.md](plan.md)、[optimization-roadmap.md](optimization-roadmap.md)、[screenshots/README.md](screenshots/README.md)、[../README.md](../README.md)。

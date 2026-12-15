# Mirage 运维手册（Ops Runbook）

> 适用：**生产 `/home/Mirage` 布局**（2026-12-15：mirage `0.3.4-dev` commit `ec5e061`、mihomo `v1.19.34`、nginx `1.30.6`）与仓库标准布局（`/opt/mirage` + `/etc/mirage` + `/var/lib/mirage`，由 `scripts/install.sh` 安装）。
> 事实来源：[design.md](design.md)、[plan.md](plan.md)、[optimization-roadmap.md](optimization-roadmap.md)；运行拓扑与模块见 [runtime-architecture.md](runtime-architecture.md)；TOTP 见 [security-totp.md](security-totp.md)。
> 本文不写真实上游 IP/端口、订阅路径、controller secret、密码哈希或节点凭据；命令中的 `<...>` 为占位符，执行前替换。**不要**直接在工单/聊天中粘贴真实 URL 或凭据。

---

## 1. 部署布局与差异

### 1.1 生产布局（当前实际：`/home/Mirage`）

| 路径 | 内容 | 实际权限/属主 |
|---|---|---|
| `/home/Mirage/bin/mirage` | 当前二进制（sync + serve + 内嵌前端） | `0755 www:www` |
| `/home/Mirage/bin/mirage-0.3.3.bak` | 回滚备份（0.3.3-dev，`c5fe4bb`） | `0755 www:www` |
| `/home/Mirage/bin/mihomo` | mihomo v1.19.34 | `0755 www:www` |
| `/home/Mirage/config/` | `sources/overlay/patches/panel/panel-users.yaml` | 目录 `0700 www:www`；文件 `0600 www:www` |
| `/home/Mirage/mihomo/` | `config.yaml`（live）、`country.mmdb`、`cache.db` | 目录 `0700 www:www`；live `0640 www:www`；mmdb `0644`；cache `0664` |
| `/home/Mirage/state/` | `state.json`、`last-good.yaml`、`lock` | `0700 www:www`；文件 `0600` |
| `/home/Mirage/panel-history/` | `audit.jsonl`、`actions.jsonl`、`backup-*.yaml` | `0700 www:www`；文件 `0600` |
| `/home/Mirage/panel-profiles/` | 订阅档案 JSON（当前空） | `0700 www:www`；文件 `0600` |
| `/home/Mirage/logs/` | `panel.log`、`mihomo.log`（无 `mirage.log`） | 目录 `0700 www:www`；`panel.log 0644`、`mihomo.log 0664` |
| `/home/Mirage/nginx/` | 独立 nginx 配置/日志/pid | `0755 root:root`；`nginx.conf 0644`、日志 `0644 root` |
| `/home/Mirage/tls/` | 自签证书 `mirage.crt`/`mirage.key` | 目录 `0755 root:root`；crt `0644`、key `0600 root` |
| `/home/Mirage/scripts/`、`deploy/` | 历史脚本与旧模板副本 | `0755 www:www` |
| `/root/.mirage-panel-initial-password` | 仍有效的初始密码 | `0600 root:root`；**改密后删除** |
| `/home/Mirage/*.md`、`/home/Mirage/docs/`、`/root/README-DEPLOY.md.bak-*` | 非 git 历史文档 | **未修改；部分已过时，以本仓库 docs 为准** |

生产服务（4 个服务单元 + 1 个 timer，详见 [runtime-architecture.md](runtime-architecture.md)）：

| unit | 运行方式 | 当前状态（2026-12-15 11:05） |
|---|---|---|
| `mirage-kernel.service` | mihomo 常驻，`www`，`Restart=always` | active |
| `mirage-sync.service` | oneshot，`www`，`SuccessExitStatus=0 75`，`Requires=mirage-kernel` | **failed**（最近退出 69；上游证书过期，见 §5.1） |
| `mirage-sync.timer` | `OnBootSec=45s`、`OnUnitActiveSec=30min`、`Persistent=true` | active（waiting） |
| `mirage-panel.service` | `mirage serve` 常驻，`www`，`Restart=always`；**无 `--pprof`** | active |
| `mirage-dashboard.service` | 独立 nginx :8443 TLS 反代，root，`Restart=on-failure` | active |

- 同步日志**只进 journald**（`journalctl -u mirage-sync.service`）；`logs/mirage.log` 已清理，不要按旧文档找它。
- `mirage-sync.service` 退出 69 时保持 `failed` 是预期设计（让配置/凭证问题被看见）；timer 仍继续触发。恢复后 unit 回到 inactive（oneshot 成功），timer 保持 active。
- 监听：`127.0.0.1:7891`（mixed）、`127.0.0.1:9091`（controller）、`127.0.0.1:8081`（面板）、`0.0.0.0:8443`（nginx TLS）；**6060 不监听**（`--pprof` 已移除）。nginx 的 80/443 属于主机其它站点，不是 Mirage。

### 1.2 标准布局（`/opt/mirage`，`scripts/install.sh`）

| 角色 | 标准布局 | 与生产的差异 |
|---|---|---|
| 二进制 | `/opt/mirage/mirage`，软链 `/usr/local/bin/mirage` | 生产在 `/home/Mirage/bin/mirage` |
| 输入/面板配置 | `/etc/mirage/{sources,overlay,patches,panel,panel-users}.yaml`（`0700`/`0600`） | 生产在 `/home/Mirage/config/` |
| live 配置 | `/etc/mihomo/config.yaml`（`/etc/mihomo` 0750，属组 mihomo） | 生产在 `/home/Mirage/mihomo/config.yaml`（`www:www`） |
| 状态 | `/var/lib/mirage/{state.json,last-good.yaml,lock}`、`panel-profiles/`、`panel-history/` | 生产在 `/home/Mirage/state/` 等 |
| 用户 | `install.sh` 不创建用户；unit 模板未指定 `User=`（默认 root） | 生产 kernel/sync/panel 以 `www:www` 运行；nginx 反代（dashboard）以 root 运行 |
| unit | `install.sh` 安装 `mirage-sync.service`+`mirage-sync.timer`；`--panel` 加装 `mirage-panel.service`（模板 `deploy/`） | 生产另有定制 `mirage-kernel.service` 与 `mirage-dashboard.service`（nginx 不在仓库） |
| 内核 | `deploy/mihomo.service.example`（含 `ExecStartPre=/opt/mirage/mirage sync --no-reload`） | 生产 `mirage-kernel` 无 ExecStartPre；定时同步独立 |
| 卸载 | `scripts/install.sh --uninstall` 删除 units 与 `/opt/mirage`，**保留** `/etc/mirage`、`/var/lib/mirage`、`/etc/mihomo` | 生产清理需另行确认，见 §7 |

`scripts/install.sh` 常用选项：`--panel`（安装面板 unit 并播种 `panel.yaml` 示例）、`--enable`（启用 timer/面板）、`--init ...`（透传 `mirage init`）、`--xray`（安装 xray 能力变体）、`--uninstall`。`deploy/panel.example.yaml` 默认 `auth.enabled: false`，对外前必须按 [security-totp.md](security-totp.md) 开启认证并设置 `cookie_secure: true`。

**不要混用两套布局**：生产沿用 `/home/Mirage` + 现有 unit；新机器建议走标准布局并按 `deploy/` 模板调整 `User=`/权限。迁移或收紧沙盒时，确认面板运行用户对 `state/`、`mihomo/`（live）、`panel-history/`、`panel-profiles/`、`logs/` 可写（标准 `deploy/mirage-panel.service` 的 `ReadWritePaths=/etc/mihomo /var/lib/mirage`；生产 unit 未显式列 `/home/Mirage/state`，依赖 `/home` 独立可写挂载）。

---

## 2. 健康检查

### 2.1 一条命令体检

```bash
# 1) 单元：kernel/panel/dashboard/timer 应为 active；sync 在证书过期期间为 failed（见 §5.1）
systemctl is-active mirage-kernel mirage-panel mirage-dashboard mirage-sync.timer
systemctl is-active mirage-sync.service || true
systemctl list-timers mirage-sync.timer --no-pager

# 2) 探活（免鉴权；直连与经 nginx 各一次）
curl -s http://127.0.0.1:8081/healthz; echo
curl -sk https://127.0.0.1:8443/healthz; echo
curl -sk -o /dev/null -w 'UI %{http_code}\n' https://127.0.0.1:8443/
curl -sk -o /dev/null -w '/ui %{http_code} -> %{redirect_url}\n' https://127.0.0.1:8443/ui

# 3) 鉴权边界：未登录应为 401
curl -s -o /dev/null -w 'meta(no auth) %{http_code}\n' http://127.0.0.1:8081/api/v1/meta
curl -s -o /dev/null -w 'session(no auth) %{http_code}\n' http://127.0.0.1:8081/api/v1/auth/session

# 4) 端口：应有 7891/9091/8081/8443，无 6060
ss -ltnp | grep -E ':(7891|9091|8081|8443|6060)\b' || true

# 5) 同步状态与 live
runuser -u www -- /home/Mirage/bin/mirage status \
  --dir /home/Mirage/config --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
sha256sum /home/Mirage/mihomo/config.yaml /home/Mirage/state/last-good.yaml
```

期望（2026-12-15 快照）：

- `/healthz` → `{"status":"ok","version":"0.3.4-dev","commit":"ec5e061","time":"..."}`；`/` → 200；`/ui` → 302 到 `/`。
- `meta/session(no auth)` → 401；`sync` 未登录也为 401（登录后 `GET /api/v1/sync` 应返回 `available:true`）。
- 端口：7891/9091/8081 监听 `127.0.0.1`；8443 监听 `0.0.0.0`；**无 6060**。
- 当前同步：`last_result=source-unavailable`；`last_success_at=2026-12-14T23:10:09+08:00`；live 与 last-good sha 均为 `579bb8bd…`；`reload_pending=false`；controller online（v1.19.34）。
- 2026-12-15 11:05 状态：`mirage-kernel/panel/dashboard/timer` active，`mirage-sync.service` failed（退出 69，预期）。

### 2.2 浏览器检查（登录页 + 9 tab）

1. 打开 `https://<host>:8443/`（自签证书首次需手动信任/继续访问）。
2. **未登录**应看到登录表单（用户名/密码/可选 TOTP 输入框）；若空白或只显示旧页面，先强刷（Ctrl/Cmd+Shift+R），再核对 `/healthz` commit 与 `systemctl status mirage-panel`。登录页不出现的老回归已在 `715400b` 修复；仍异常时看 `logs/panel.log` 与浏览器 Network 的 `/api/v1/auth/session` 是否为 401。
3. 用 `admin` + 当前密码登录（初始密码文件为 `/root/.mirage-panel-initial-password`，0600；**登录后请按 §6 改密并删除该文件**）。
4. 依次切换 9 个 tab：**总览、连接、流量、代理、订阅、规则、日志、配置、设置**；确认无错误横幅、无空白页；总览「同步器状态」卡片显示当前 69 错误（正常，见 §5.1）；设置 → 关于显示版本 `0.3.4-dev`/`ec5e061`、TOTP 未启用。
5. 会话 Cookie 应为 `mirage_session`，HttpOnly、Secure（HTTPS 下）；刷新页面仍保持登录，12h 后过期，面板重启会使会话失效需重新登录。
6. 截图与复现见 [screenshots/README.md](screenshots/README.md)（当前 19 张；mock 合成数据）。

### 2.3 日志位置

| 来源 | 命令/路径 | 说明 |
|---|---|---|
| 同步 | `journalctl -u mirage-sync.service -n 50 --no-pager`；`journalctl -u mirage-sync.service -f` | 每轮一条摘要/错误；**不再写 logs/mirage.log** |
| 面板 | `tail -n 100 /home/Mirage/logs/panel.log`；`journalctl -u mirage-panel -n 50 --no-pager` | 登录/限流/手动同步完成等；无自动轮转 |
| 内核 | `tail -n 100 /home/Mirage/logs/mihomo.log` | append；无自动轮转 |
| 反代 | `/home/Mirage/nginx/access.log`、`error.log`；`journalctl -u mirage-dashboard` | nginx 独立实例 |
| 配置/写审计 | `/home/Mirage/panel-history/audit.jsonl`、`actions.jsonl` | 0600；面板「配置 → 下发审计」「设置 → 操作审计」也可查看 |
| 状态 | `/home/Mirage/state/state.json`（或 `mirage status --json`） | 含最近一次错误（URL 路径已脱敏，仍可能含上游主机名，勿外传） |

---

## 3. 日常运维

> 生产路径以 `/home/Mirage` 为准；标准布局把 `--dir` 换 `/etc/mirage`、`--state-dir` 换 `/var/lib/mirage`、`--config` 换 `/etc/mihomo/config.yaml`、`--mihomo` 换内核路径，并按运行用户（root）执行。生产以 `www` 运行，**不要用 root 直接手工 sync/rollback**（会把 state/live 写成 root 属主）。

| 场景 | 操作 |
|---|---|
| 手动同步（CLI） | `runuser -u www -- /home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo`；或 `systemctl start mirage-sync.service`（oneshot，等价于 timer 的一次触发；失败会标 failed） |
| 手动同步（面板） | 总览 →「同步器状态」→「立即同步」（`POST /api/v1/sync/run`，固定 argv、超时 120s；结果返回 `exit_code`，69/75/78 仍为 HTTP 200，见 §5.4） |
| 预览不落盘 | `runuser -u www -- /home/Mirage/bin/mirage sync ... --dry-run --output /tmp/candidate.yaml`（不写 live、不重载；无需 restart）；`--dry-run` 不带 `--output` 时输出到 stdout |
| 查看状态 | `runuser -u www -- /home/Mirage/bin/mirage status --dir ... --state-dir ... --mihomo ...`；加 `--json` 输出与 state.json 对齐；或面板总览卡片 |
| 查看定时器 | `systemctl list-timers mirage-sync.timer --no-pager`；`systemctl cat mirage-sync.timer`（45s/30min/Persistent） |
| 回滚 live 配置 | `runuser -u www -- /home/Mirage/bin/mirage rollback --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo`；或面板「配置 → 恢复/应用」；详见 §4.3 |
| 修改配置（推荐） | 面板「配置」页：运行时设置表单（不落盘）或 live 原文编辑 → 校验 → 查看 diff → 应用（L1 + `mihomo -t` → 备份 → 原子写 → 热重载 → 探测 → 失败回滚）；**不要直接编辑 live** |
| 修改长期配置 | 改 `/home/Mirage/config/overlay.yaml`（或 `patches.yaml`）后手动 sync；面板 apply 的是 live，下一轮 sync 会按输入覆盖（预期） |
| 订阅档案 | 面板「订阅」页：新建（远程 URL / 手动内容）、刷新、节点导入/删除、复制、导出全部节点、用量/到期展示；内置订阅 `/sub/{token}` 可填入 `sources.yaml` 或给外部客户端（token 即凭证，勿泄露） |
| 改面板密码 | 见 §3.1；改完重启面板并验证登录；会清空现有会话 |
| 开启/关闭 TOTP | 见 [security-totp.md](security-totp.md)；生产当前 off；改动需重启面板（会清空会话） |
| 操作审计 | 设置 →「操作审计」（最近 30 条）或 `GET /api/v1/audit/actions?limit=50`（需登录）；文件 `panel-history/actions.jsonl`；配置下发用「配置 → 下发审计」或 `GET /api/v1/config/history` |
| 清缓存 | 面板「配置 → 运行时 → 清理 FakeIP / DNS 缓存」（`POST /api/v1/cache/fakeip/flush`、`/api/v1/cache/dns/flush`） |
| 备份订阅档案 | 设置 →「备份与恢复」→ 导出 JSON（仅档案：名称/类型/URL/UA/间隔/token/用量/快照）；**不含**面板密钥/用户/live/审计；文件含节点凭据，按敏感文件保管 |
| 恢复订阅档案 | 设置 →「导入备份」：`merge`（同名跳过）或 `replace`（清空后导入）；先导出当前备份；导入前整包预校验，非法零变更 |
| 备份运行环境 | 另备份 `sources/overlay/patches/panel/panel-users.yaml`、`state/`、`mihomo/{config.yaml,last-good.yaml,country.mmdb}`、`panel-history/`、`panel-profiles/`、`nginx/`、`tls/`；**均含敏感信息**（见 §6） |
| 看 SSE/反代 | 见 §5.5；nginx 配置在 `/home/Mirage/nginx/nginx.conf`，改后 `systemctl reload mirage-dashboard`（或 `nginx -t -c ...` 先校验） |
| 重启服务 | 面板：`systemctl restart mirage-panel`（约 1s，断会话）；内核：`systemctl restart mirage-kernel`（面板自动重连，见 §5）；nginx：`systemctl reload mirage-dashboard`；同步：等 timer 或手动触发 |

### 3.1 修改面板密码（生产）

```bash
# 1) 生成 argon2id PHC 哈希（从 stdin 读一行密码；不要用命令行参数传密码）
#    建议用交互方式避免进入 shell history：read -rs NEWPW; printf '%s\n' "$NEWPW" | ...
printf '%s\n' '<新密码>' | /home/Mirage/bin/mirage serve --hash-password
# 2) 用输出的 $argon2id$... 替换 /home/Mirage/config/panel-users.yaml 中 admin 的 password_hash
#    保持文件属主/权限：www:www 0600；totp_secret 等其他字段保留
# 3) 重启面板（内存会话全部失效）并验证
systemctl restart mirage-panel
curl -s http://127.0.0.1:8081/healthz; echo
# 浏览器用新密码登录；确认后删除初始密码文件：
rm -f /root/.mirage-panel-initial-password
```

- `--hash-password` 只从 stdin 读一行，输出 PHC 哈希后退出；空密码返回用法错误（64）。
- 若 `panel-users.yaml` 权限不是 0600（或含组/其他用户权限位），面板启动会报「权限过宽」并拒绝启动（65）。
- 改完先另开一个浏览器会话验证新密码可登录，再关闭旧会话/删除初始密码文件。

### 3.2 审计、缓存与配置下发

- **写操作审计**（`actions.jsonl`）：覆盖连接关闭、切节点、Provider 更新/健康检查、规则启停、runtime patch、rule-provider 更新、缓存清理、订阅 CRUD/刷新/导入/删除/复制、备份导入、配置 apply、手动同步；成功/失败都记录，`detail` ≤200 字符；无请求体/凭据/配置正文。通过 `GET /api/v1/audit/actions?limit=50`（最大 200，新→旧）或设置页查看。
- **配置下发审计**（`audit.jsonl`）：记录每次 apply 的 actor/result（`applied|no-op|invalid|rolled-back|rollback-failed`）/sha/diff hash/message；通过 `GET /api/v1/config/history`（默认 20，最大 200）或配置页查看。
- **轮转**：两者均只追加、不自动轮转；可在线归档（`mv actions.jsonl actions-$(date +%F).jsonl`，下一条记录会自动新建文件；若需重启也不影响）。归档文件 0600 保存，见 §7。
- **缓存**：FakeIP/DNS 缓存清理只影响内核运行态，不改 live；操作会记 `cache.flush` 审计。配置页「运行时设置」只改运行态（不落盘），重启内核/同步后可能被 live 覆盖。

---

## 4. 升级与回滚

> 原则：**先 `make web-build` 再 `make build`**（否则二进制内嵌旧前端）；**不要用 `cp` 覆盖运行中的二进制**（ETXTBSY，文本文件忙）；用 `install` 或写临时文件后 `mv` 原子替换；升级只重启面板，不动内核/timer；保留**一个**回滚备份；改完先验证再删旧备份。

### 4.1 升级步骤（生产 `/home/Mirage`）

```bash
# 0) 预检：当前服务/版本/备份/工作树
cd /code/tools/Mirage
git log --oneline -1 && git status --short
systemctl is-active mirage-kernel mirage-panel mirage-dashboard mirage-sync.timer
/home/Mirage/bin/mirage version
ls -l /home/Mirage/bin/mirage*

# 1) 构建（当前仓库默认 VERSION=0.3.4-dev；发布候选用 RELVER=0.3.0）
make web-build
make build VERSION=0.3.4-dev
./mirage version                    # 确认 version/commit/内置前端为新构建

# 2) 保留回滚备份（当前已有 mirage-0.3.3.bak；后续升级时把当前版本另存，并保留一个备份）
cp -a /home/Mirage/bin/mirage /home/Mirage/bin/mirage-<旧版本>.bak

# 3) 原子替换二进制（不要 cp 覆盖运行中的 mirage）
install -o www -g www -m 0755 ./mirage /home/Mirage/bin/mirage
/home/Mirage/bin/mirage version

# 4) 如 unit 有变化（如 2026-12-15 移除 --pprof、timer 改 45s）：
#    编辑 /etc/systemd/system/mirage-*.service|timer 后：
systemctl daemon-reload

# 5) 只重启面板（内核/同步不受影响；面板重启约 1s，会话失效）
systemctl restart mirage-panel
sleep 1.5

# 6) 验证（必须全部通过）
curl -s http://127.0.0.1:8081/healthz; echo                  # version/commit 为新值
curl -sk -o /dev/null -w 'UI %{http_code}\n' https://127.0.0.1:8443/
curl -sk -o /dev/null -w '/ui %{http_code}\n' https://127.0.0.1:8443/ui
ss -ltnp | grep -E ':(7891|9091|8081|8443|6060)\b' || true # 确认 6060 关闭
systemctl cat mirage-sync.timer | grep -E 'OnBootSec|OnUnitActiveSec|Persistent'
systemctl is-active mirage-kernel mirage-panel mirage-dashboard mirage-sync.timer
sha256sum /home/Mirage/mihomo/config.yaml /home/Mirage/state/last-good.yaml  # 未触发 sync 时应不变
tail -n 20 /home/Mirage/logs/panel.log
# 浏览器：登录页 → 登录 → 9 tab 无错误；设置→关于显示新版本/commit
```

- 若本次包含 **sync 侧改动**：下一轮 timer 自动使用新二进制；也可手动触发一次（`systemctl start mirage-sync.service` 或 UI「立即同步」），并看 `mirage status` 与 `journalctl -u mirage-sync.service`。
- 若本次包含 **前端改动**：检查 `curl -sk https://<host>:8443/` 返回的 `index-*.js`/CSS 与 `healthz` commit 对应；浏览器硬刷新避免旧 bundle。
- 面板重启后旧会话失效属预期；改 unit 后要 `daemon-reload`；不要改 `mirage-kernel` 的 `ExecStart` 参数而不 reload。

### 4.2 2026-12-15 升级记录（`0.3.3-dev` → `0.3.4-dev`）

| 项 | 内容 |
|---|---|
| 升级前 | `0.3.3-dev`（`c5fe4bb`，built 2026-12-14T15:14:12Z）；`healthz` ok；timer `OnBootSec=60s`；面板带 `--pprof`（6060 监听） |
| 构建 | `0.3.4-dev`（`ec5e061`，built 2026-12-15T02:55:38Z，go1.24.4 linux/amd64，含内嵌前端）；`make web-build` + `make build VERSION=0.3.4-dev`（发布候选同 commit 用 `make release RELVER=0.3.0`） |
| 回滚备份 | `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`/`c5fe4bb`，0755 www:www），**当前保留** |
| 安装 | `install -o www -g www -m 0755 ./mirage /home/Mirage/bin/mirage`（原子替换；未用 cp 覆盖运行中二进制）；unit 更新：面板移除 `--pprof`、Description 更新；timer `OnBootSec` 60s→45s；`daemon-reload`；`restart mirage-panel`（约 10:55:41 完成） |
| 健康/入口 | `/healthz` 返回 `0.3.4-dev`/`ec5e061`；`/` 200；`/ui` 302；未登录 `/api/v1/meta` 401 |
| 浏览器 | 未登录显示登录表单（修复 `715400b`）；`admin` + 初始密码文件登录成功；9 tab 可切换、无错误；会话 Cookie HttpOnly；图标正常 |
| 端口/单元 | 6060 无监听（`--pprof` 移除）；`mirage-kernel/panel/dashboard/timer` active；timer 已按 45s/30min 调度；`mirage-sync.service` 因上游证书过期退出 69 为 failed（预期） |
| live 校验 | 升级与手动/定时 sync 后 `live`、`last-good` sha 仍为 `579bb8bd…`（未变）；`reload_pending=false`；controller online（v1.19.34）；`last_success_at=2026-12-14T23:10:09+08:00` |
| 同步验证 | 10:56 CLI 手动、11:02 面板「立即同步」、11:05:22 timer 自动均退出 69（新文案：TLS 证书已过期）；`actions.jsonl` 记录 `sync.run|error|exit=69` |
| 结果 | 升级成功；**未回滚**，保留 `mirage-0.3.3.bak` 作为回滚点 |

> 历史演练（2026-12-14）：`0.3.2-dev` ↔ `0.3.3-dev` 二进制回滚+再升级，`healthz`/bundle/登录/四服务全部恢复，面板重启约 1s，内核/同步不中断；教训：`cp` 覆盖运行中二进制报 ETXTBSY，改用 `install`/原子替换。

### 4.3 回滚步骤

**A. 二进制回滚（面板功能回退；内核/同步不受影响）**

```bash
systemctl is-active mirage-kernel mirage-dashboard mirage-sync.timer
install -o www -g www -m 0755 /home/Mirage/bin/mirage-0.3.3.bak /home/Mirage/bin/mirage
/home/Mirage/bin/mirage version               # 应为 0.3.3-dev / c5fe4bb
systemctl restart mirage-panel
sleep 1.5
curl -s http://127.0.0.1:8081/healthz; echo   # version=0.3.3-dev, commit=c5fe4bb
curl -sk -o /dev/null -w 'UI %{http_code}\n' https://127.0.0.1:8443/
systemctl is-active mirage-kernel mirage-panel mirage-dashboard mirage-sync.timer
# 浏览器验证登录与 9 tab；确认后保留该备份（作为下一次升级的回滚点）
```

- 回滚面板二进制不会改动 live 配置、state 或内核；当前 unit 已移除 `--pprof`，回滚到 0.3.3-dev 后 6060 仍不监听（无需恢复旧参数）。
- 配置 schema 无迁移；`panel.yaml` 的 `sync.*` 在 0.3.3-dev 已存在，可直接回退。若回滚跨到更早版本（如 0.2.x），先确认 `panel.yaml` 字段兼容，必要时用对应版本二进制和备份的 `panel.yaml`。

**B. live 配置回滚（`last-good`）**

```bash
runuser -u www -- /home/Mirage/bin/mirage rollback \
  --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml \
  --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
systemctl is-active mirage-kernel
sha256sum /home/Mirage/mihomo/config.yaml /home/Mirage/state/last-good.yaml
```

- `mirage rollback` 会校验/写回 `last-good` 并热重载；退出 70 表示回滚后重载仍失败，需人工介入（见 §5.2）。
- 若内核已停机/无法热重载：先 `systemctl start mirage-kernel` 再执行 rollback；或离线恢复：先备份当前 live，`install -o www -g www -m 0640 /home/Mirage/state/last-good.yaml /home/Mirage/mihomo/config.yaml`（确保 `www:www`、0640），再 `systemctl restart mirage-kernel`。不要 root 手写 live。
- 面板配置回滚：用配置页的备份历史/恢复功能，或 `mirage rollback`；订阅档案回滚用设置页「导入备份」（先导出当前）。

**C. 升级后异常的回滚决策**

- 面板 502/登录页异常/UI 回归 → 回滚二进制（A），保留日志与 `healthz` 证据。
- 同步失败/配置被拒 → 先看退出码与 journald；若新 sync 写了坏配置，rollback（B）；不要直接回滚二进制来修配置问题。
- 回滚后若还要再升级：回到 §4.1，重新 `make web-build && make build VERSION=...` 并验证。

### 4.4 发布构建（tag 确认后）

```bash
cd /code/tools/Mirage
git status --short && git log --oneline -1
make release RELVER=0.3.0        # 自动先 web-build；产出 dist/ 4 二进制 + SHA256SUMS
cat dist/SHA256SUMS
```

- 当前 `v0.3.0` 候选（`ec5e061`）与生产 `0.3.4-dev` 同 commit；`dist/` 不入库，可重建。
- 发布前确认 `make check`、`go test -tags xray ./...`、CI 全绿；打 tag 后禁止改写历史；tag 与 GitHub Release 待用户确认（最新正式 tag 仍为 `v0.2.2`）。

---

## 5. 故障处理

### 5.1 TLS 证书问题（退出 69）

**症状**：`mirage-sync` 每轮失败，退出 69；journald ERROR 含「拉取订阅 https://<上游主机>:<端口>/… 失败：TLS 证书…」；`mirage-sync.service` failed、timer 仍 active；`state.json` `last_result=source-unavailable`；**live/last-good 未变**（失败不炸线）。当前生产事件即属此类：上游证书于 **2026-12-14T15:19:02Z（北京时间 23:19:02）过期**（Let's Encrypt IP 证书）；本机时间正确；不是 Mirage 缺陷（详见 [runtime-architecture.md](runtime-architecture.md) §5.3）。

**先确认是 TLS 证书问题（用占位符替换，勿在工单贴真实 URL/sub-id）**：

```bash
# 1) 同步错误摘要（journald）
journalctl -u mirage-sync.service -n 20 --no-pager
# 2) 本机时间是否正确
date -u; timedatectl status 2>/dev/null | head -5
# 3) 上游证书有效期/SAN（只读探测；不加 -k 跳过校验）
openssl s_client -connect <upstream-host>:<upstream-port> -servername <upstream-host> </dev/null 2>/dev/null \
  | openssl x509 -noout -subject -issuer -dates -ext subjectAltName
# 4) 可选：本机视角的握手/证书链
openssl s_client -connect <upstream-host>:<upstream-port> -servername <upstream-host> -showcerts </dev/null 2>&1 | head -40
```

**按文案/类别处理（0.3.4-dev 五类；均永久失败、退出 69、不重试）**：

| 类别 | 文案关键字 | 排查/处理 |
|---|---|---|
| 已过期 | `TLS 证书已过期` | 上游面板续期证书（ACME/反代/手动）；本机时间对比 `NotAfter`。当前生产即此：`current time ... is after 2026-12-14T15:19:02Z`；续期后下一轮 timer 或手动 sync 自动恢复，**无需改 Mirage/live** |
| 尚未生效 | `TLS 证书尚未生效` | 检查本机系统时间/时区、上游证书 `NotBefore`；上游刚签发的证书若时钟偏差，等待生效 |
| 不受信任 | `TLS 证书不受信任` | 上游为自建 CA：把 CA 加入系统信任库，或通过 `SSL_CERT_FILE`（Go 根证书环境变量）指定；确认 unit/环境已生效；**不要关闭校验** |
| 主机名不匹配 | `TLS 证书与主机名不匹配` | 核对订阅 URL 主机名与证书 SAN（IP 证书需用 IP 访问或换匹配域名）；修正 `sources.yaml` URL 或上游证书 |
| 其它无效 | `TLS 证书无效` | 检查上游证书配置/证书链/用途；必要时抓包/openssl 复现 |

**恢复验证**：

```bash
runuser -u www -- /home/Mirage/bin/mirage sync --dir /home/Mirage/config \
  --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
echo "exit=$?"                                  # 期望 0
runuser -u www -- /home/Mirage/bin/mirage status --dir /home/Mirage/config \
  --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
# last_result=ok / no-op；last_success_at 更新；live 与 last-good sha 更新（或 no-op 时保持）
systemctl is-active mirage-sync.service || true  # 成功后不再 failed
```

**注意**：`--dry-run` 也会做 TLS 校验，适合只读复现（不写 live）；错误信息中 URL 路径会被脱敏，但可能保留上游主机名，**不要**把 journald/state 原文贴到公开渠道。没有「跳过 TLS 校验」开关，也没有自定义 CA 配置项（系统信任库/SSL_CERT_FILE）。

### 5.2 退出码 70 / 71 / 74 / 75 / 78

| 码 | 典型原因 | 处理 |
|---|---|---|
| 70 | 回滚也失败（last-good 缺失/恢复失败/再次重载失败），或内部错误 | **人工介入**：`mirage status`、`journalctl -u mirage-sync.service`；检查 `state/last-good.yaml` 与 live；按 §4.3 回滚 live 或离线恢复；确认 mihomo 可控后 `mirage rollback`；保留现场（state、日志、last-good 副本） |
| 71 | 找不到 mihomo/目录不可读/环境问题 | 检查 `sources.yaml` 的 `mihomo.binary`、`--mihomo`、`config/` 权限（www 可读）、`mihomo/` 目录存在；修正后手动 sync |
| 74 | 写临时文件/rename/fsync/权限/磁盘满 | `df -h`、`df -i`、目录属主/权限（www 可写 `mihomo/`、`state/`）、只读挂载；释放空间后重试；确认 live 未被破坏 |
| 75 | 临时失败：网络超时/DNS/5xx、controller 不可达、重载失败已回滚、锁被占用 | 看 journald/log；确认 `mirage-kernel` 与 9091 在线、`overlay.yaml` 的 controller/secret 正确；锁占用时等另一轮结束再试（手工触发常见，最多 30 分钟一轮）；unit 视为成功不告警，但 `mirage status` 可见；反复 75 需查网络/内核 |
| 78 | L1 或 `mihomo -t` 拒绝候选；live 未动 | 按日志修正 overlay/patches（占位、引用、YAML）；先用 `mirage sync --dry-run --verbose` 本地复现；`mihomo -t` 超时/缺 MMDB 时把 `country.mmdb` 放入 `mihomo/` 或调整 GEOIP 规则 |

- 同步失败时先确认「失败不炸线」：`sha256sum live last-good` 是否仍一致、`reload_pending` 是否为 false；若一致说明未破坏。
- `--no-reload` 下的特殊映射：live 已存在时多数失败退出 0 并置 `reload_pending`；首次安装（live 不存在）失败按原类型退出。手工不要用 `--no-reload` 替代正常同步。

### 5.3 面板 HTTP 状态

| 状态 | 实际触发（代码/实测） | 排查与处理 |
|---|---|---|
| 400 | 请求 JSON 非法；配置为空；配置未过 L1/`mihomo -t`（`invalid=true`）；`PATCH /configs` 非 `log-level` 键或类型错；`PATCH /rules/disable` 非数字/负下标；runtime 字段值非法；DNS 参数非法；订阅内容/URL 非法；节点重名冲突是 409 | 看响应 `error` 文案与审计；修正后重试；live 未改动 |
| 401 | 未登录/会话过期/密码错/TOTP 错（未登录时 `/api/v1/auth/session`、`/api/v1/meta`、`/api/v1/sync` 均返回 401 属正常；面板重启后内存会话失效；错误密码/TOTP 返回 401，文案不泄漏用户是否存在） | 重新登录；确认 `auth.enabled=true`、Cookie `mirage_session`、系统时间、`cookie_secure=true` 且经 HTTPS 访问；TOTP 用户检查 `totp` 字段（不是 `code`）与时间同步，见 [security-totp.md](security-totp.md) |
| 403 | 非 GET/HEAD 缺 `X-CSRF-Token` 或与 session 不匹配；`Origin` 与 `Host` 不同源（反代需透传 `Host $http_host` 含端口、`X-Forwarded-Proto https`）；登录限流不是 403 | 从面板页面操作；用 API 时先登录取 `csrf_token` 并带 `X-CSRF-Token`；检查 nginx 配置与浏览器 Origin；重启面板后 CSRF 随会话失效需重登 |
| 429 | 登录限流（10 次/分钟）或连续失败 5 次锁 5 分钟；TOTP 失败也计数 | 等待窗口/锁定结束；**不要**暴力重试；重启 `mirage-panel` 可清空内存计数但会清空所有会话；确认不是脚本/监控反复登录 |
| 500 | 通用内核/上游错误（如 `PATCH /configs` 非法 log-level 由内核拒绝、规则下标越界/空集合、未知 provider 的 `GET /providers/{name}`）；配置 apply 失败：**`rolled_back=true` = 重载/探测失败但已成功回滚，live 安全**；**`rolled_back=false` = 回滚失败或写 live/备份失败，需人工**；也会出现在 adapter 普通 error | 先看响应 JSON 的 `error`/`invalid`/`rolled_back` 与 HTTP 状态；查 `logs/panel.log`、`journalctl -u mirage-panel`、`panel-history/audit.jsonl`/`actions.jsonl`；`rolled_back=true` 时确认 live 与 last-good 一致即可；`rolled_back=false` 按 §4.3/§5.2 人工恢复；`apply/progress` 可看阶段。**不要把 rolled_back=false 当作已回滚** |
| 501 | 功能未启用/内核不支持：未配置 `config.live_path`（配置编辑）、`profiles.disabled`/未配置档案（订阅）、未配置 `sync.run_command`（手动同步）、Xray 模式不支持的能力（连接/代理/规则/日志/DNS 等）、mock 模式未实现的能力 | 属预期降级；按 `panel.yaml` 补齐配置并重启面板，或确认当前 `core.kind`。生产 mihomo 模式仅 `sync.run_command`/profiles 路径配置相关会 501 |
| 502 | 面板拉取远程订阅失败（订阅页新建/刷新）；旧快照保留 | 检查远程 URL/UA/网络/上游状态；看 `logs/panel.log` 与审计；修正后重试刷新 |
| 409 | 手动同步并发冲突（`POST /sync/run` 已在运行）；订阅节点重名（可 `replace=true`） | 等当前同步结束再点；或查 `GET /api/v1/sync` 的 `running`；与 timer 并发时依赖 sync 文件锁（可能返回 75 而非 409） |
| 504 | 手动同步超过 `sync.timeout`（默认 120s） | 看 `logs/panel.log` 与 journald；网络慢/上游挂起时调大 `sync.timeout` 或稍后重试；超时不会绕过文件锁，下一轮 timer 仍会运行 |
| 502/打不开 UI | 面板进程退出、nginx 反代异常、upstream 错误 | `systemctl status mirage-panel mirage-dashboard`；`/healthz`；`nginx -t`；`systemctl restart mirage-panel`；看 `nginx/error.log` |

> 补充：`PATCH /api/v1/configs` 非法 `log-level` 是 **500**（内核拒绝），非 log-level 键/类型错才是 400；`PATCH /rules/disable` 越界/空集合是 **500**（可读文案），非数字/负下标是 400；`GET /providers/{name}` 未知 provider 是 **500**（未映射 404）。这些与旧 README 的简写不同，以代码为准。

### 5.4 同步器卡片不可用与手动同步（409/504/501）

- **卡片不显示/不可用**：`GET /api/v1/sync` 返回 `available=false`：
  - 尚未运行过同步（无 `state.json`）：`available=false` 且无 `error`；先运行一次 sync。
  - `panel.yaml` 的 `sync.state_dir` 未配置/路径错：`error` 为读取/解析失败；生产应为 `/home/Mirage/state`；默认值 `/var/lib/mirage`。
  - 权限：面板以 `www` 运行，需可读 `state/` 与 `state.json`（目录 0700 www、文件 0600 www）；确认没被 root 手工 sync 改成 root 属主。
  - 修改 `panel.yaml` 后需 `systemctl restart mirage-panel` 生效。
- **「立即同步」不可用**：`sync.run_command` 为空 → 卡片 `can_run=false`、`POST /api/v1/sync/run` 返回 501；补齐固定 argv（首元素绝对路径、不经 shell）并重启面板。
- **手动同步返回 409/504**：409 = 面板内已有一次运行；504 = 超过 `sync.timeout`；看 `logs/panel.log` 的「手动同步完成」与审计。**注意**：命令执行但退出码非 0 时 `POST /api/v1/sync/run` 仍返回 200，需看 `result.exit_code`（69/75/78）；当前 69 即证书问题。
- **运行输出**：`result.output` 截断至 4KB；完整日志仍看 journald（timer 触发）或面板日志（手动完成摘要）；手动同步子进程输出不会自动进 journald。
- **沙盒**：面板 unit 的 `ReadWritePaths`/只读挂载限制子进程；生产 `/home` 可写，状态目录可写；标准布局 unit 已含 `/var/lib/mirage`。若从面板触发 sync 报写 state/live 失败，先核对 unit 的 `ReadWritePaths` 与目录属主。

### 5.5 SSE 与反向代理

- `GET /api/v1/events` 走 Cookie 鉴权（GET 不要求 CSRF），事件名：`traffic`、`memory`、`connections`、`log`；15s 心跳（`: ping`）；客户端断线 3s 重连。
- 反代必须对 `/api/v1/events` 关闭缓冲并放宽超时：生产 nginx 已配置 `proxy_buffering off; proxy_cache off; proxy_read_timeout 3600s; proxy_send_timeout 3600s; proxy_http_version 1.1; proxy_set_header Connection "";`；面板响应也带 `X-Accel-Buffering: no`。
- **CSRF/Origin**：普通 location 必须透传 `Host $http_host`（含端口）与 `X-Forwarded-Proto https`；否则非 GET 写操作会被判 Origin 不匹配（403），或浏览器登录后写操作失败。
- **SSE 不更新/图表不动**：确认浏览器 Network 中 `/api/v1/events` 为 `text/event-stream` 且持续接收；检查反代是否缓冲、上游 9091 是否在线、`logs/panel.log` 的 pump 重连日志（面板启动时内核未就绪会有 2s 重连告警，属正常）；强刷旧 bundle；用 `curl -skN -b "mirage_session=<会话Cookie>" https://<host>:8443/api/v1/events` 验证（Cookie 值从浏览器 DevTools 获取，勿泄露）。
- **登录后立即 401/403**：确认访问的是 HTTPS（`cookie_secure=true` 时 HTTP 下 Cookie 不生效）、穿过 nginx 且 Host 含端口；面板重启会让会话/CSRF 失效，需要重新登录。

### 5.6 Xray 限制（当前生产未安装/未启用）

- 生产 `core.kind=mihomo`，未安装 xray-core；Xray 需 `make build-xray` 变体 + `core.kind: xray`、`core.api`、`config.live_path` 等，并另装/管理 xray 服务（重启命令默认 `systemctl restart xray`，可用 `config.restart_argv` 覆盖）。
- Xray 模式降级：连接列表/连接流、代理分组、规则、日志推送、DNS 查询返回 **501**（前端仅保留允许页面并提示）；`/api/v1/xray/tags` 提供 Tag 聚合流量（需开启 Xray `policy.system.stats*` 四项，否则为 0）。
- 配置下发：`xray run -test -c <tmp>` → 备份 `backup-*.json` → 原子写 → 重启 → 探测 → 失败回滚；回滚失败同样返回 500 `rolled_back=false`（需人工）；`XrayStore` 未实现 `SetOnStage`，`apply/progress` 可能停在 `validating`。
- 不启用双核并存（mihomo 与 Xray 同时在线管理）；切换前备份 live 与配置，确认 xray 配置校验通过再 apply。

### 5.7 磁盘、日志与轮转

```bash
df -h / /home; df -i /home
du -sh /home/Mirage /home/Mirage/{bin,config,mihomo,state,panel-history,panel-profiles,logs,nginx,tls} 2>/dev/null
journalctl --disk-usage
ls -lh /home/Mirage/logs /home/Mirage/nginx/*.log /home/Mirage/panel-history
```

- **journald**（同步/单元日志）：由 systemd-journald 管理；可用 `journalctl --vacuum-size=200M` 或 `--vacuum-time=14d` 清理（会删除历史日志，保留排查所需）。
- **`panel.log`/`mihomo.log`**：systemd `append:` 持有文件句柄，无内置轮转。手工轮转用 copytruncate 思路：`cp -a panel.log panel-$(date +%F).log && truncate -s 0 panel.log`（或 `systemctl restart` 后移动）；若用 logrotate，配置 `copytruncate` 与 `create 0644 www www`/`0664`，并保持属主。
- **nginx 日志**：`/home/Mirage/nginx/{access,error}.log`；移动后 `systemctl reload mirage-dashboard`（reload 会重开日志；先 `nginx -t`）。
- **审计**：`actions.jsonl`/`audit.jsonl` 可在线移动归档（下一条记录自动新建）；`backup-*.yaml` 每次 apply 生成（当前无），按事故保留必要份数后清理旧文件（0600）。
- **磁盘满**：sync 会退出 74/写状态失败；面板写 live/备份/档案会 500/502；先清日志/journal/旧备份/旧 .bak，不要删 live/last-good/state/审计；处理后手动 sync 验证。
- **profile 备份/导出**：JSON 备份文件含节点凭据，放 0600 目录，定期归档并控制保留份数。

---

## 6. 安全运维

### 6.1 凭据与敏感文件清单

| 文件/位置 | 敏感内容 | 权限/属主 | 备注 |
|---|---|---|---|
| `/home/Mirage/config/sources.yaml` | 订阅 URL + sub-id（等同密码）、可选 probe URL | 0600 www:www | 不入库、不进工单 |
| `/home/Mirage/config/overlay.yaml` | controller secret、DNS/分组/规则（可能含自定义上游） | 0600 www:www | secret 与 panel.yaml 必须一致 |
| `/home/Mirage/config/panel.yaml` | controller secret、配置路径、auth 文件路径 | 0600 www:www | 重启面板生效 |
| `/home/Mirage/config/panel-users.yaml` | 密码 argon2id 哈希、可选 TOTP 密钥 | 0600 www:www | 权限位宽松会导致面板拒启 |
| `/home/Mirage/mihomo/config.yaml`、`state/last-good.yaml` | 节点凭据（UUID/密码/Reality 参数） | 0640/0600 www:www | 生成物；回滚源 |
| `/home/Mirage/panel-history/backup-*.yaml` | apply 前的 live 全文（节点凭据） | 0600 www:www | 首次 apply 后出现；不自动清理 |
| `/home/Mirage/panel-profiles/*.json` | 订阅 URL、节点、内置 token、用量 | 0600 www:www | 备份含节点凭据 |
| `/home/Mirage/panel-history/{audit,actions}.jsonl` | 操作者/动作/摘要（不含凭据/正文） | 0600 www:www | 无自动轮转 |
| `/home/Mirage/state/state.json`、journald、`logs/panel.log` | 状态/错误/审计摘要；错误 URL 路径已脱敏但可能含上游主机名；用量 | 0600/0644/日志 | **不要公开粘贴**；日志脱敏后仍按内部资料对待 |
| `/home/Mirage/tls/mirage.key` | 8443 自签私钥 | 0600 root:root | 泄露可被中间人；替换后 reload nginx |
| `/root/.mirage-panel-initial-password` | 初始密码明文 | 0600 root:root | **仍有效**；改密后删除 |
| `/root/README-DEPLOY.md.bak-*`、`/home/Mirage/*.md` | 历史部署文档（可能含旧凭据/地址） | 各见 §1.1 | 非 git，未改；按敏感内部资料保管，勿外传 |
| 订阅备份 JSON（设置页导出） | 档案 URL/token/节点 | 用户下载位置 | 含节点凭据；加密保管、控制份数 |
| nginx access/error 日志 | 客户端 IP、请求路径（含 `/sub/{token}` 路径） | 0644 root | 注意 `/sub/{token}` 会出现在访问日志；限制日志访问 |
| 证书/私钥、CI/GitHub 凭据 | 主机级 | — | 不在 Mirage 配置内；按主机安全策略 |

### 6.2 初始密码文件提醒

- `/root/.mirage-panel-initial-password`（0600）当前**仍存在且有效**，且本轮清理未删除（按用户要求未动非 git 文件与历史资料）。请尽快按 §3.1 修改 `admin` 密码并删除该文件。
- 同时检查 `/root/README-DEPLOY.md.bak-202612141643` 等历史文档是否包含不应保留的地址/凭据；本次未修改，由用户确认后处理。

### 6.3 审计、备份与非 git 部署文档

- **审计无自动轮转**：`actions.jsonl`/`audit.jsonl` 只追加；需按 §5.7/§7 归档并控制保留周期。审计不含请求体/凭据/配置正文，但含操作者、目标名/节点名与错误摘要，按内部资料保护。
- **备份敏感**：`panel-history/backup-*.yaml`、`panel-profiles/*.json`、设置页导出 JSON、`sources/overlay/panel/panel-users.yaml`、`tls/*` 均含凭据/密钥；备份目录 0700、文件 0600、传输加密；恢复前校验来源与权限，恢复后重启面板/内核验证。
- **非 git 部署文档**：`/home/Mirage/README-DEPLOY.md`、`README-PANEL.md`、`README.md`、`CHANGELOG.md`、`docs/*`（旧快照）、`TEST-REPORT-2026-12-10.md`、`RELEASE-v0.2.*-PASTE.md`、`README-DEPLOY.md.bak-*` 等**未修改**；其中 `README-DEPLOY.md` 含 `bootstrap.yaml`/live 0600/`MIRAGE_SYNC_INTERVAL`/旧 `mirage.service` 等过时内容，`README-PANEL.md` 仍是 `PartOf=mirage.service` 时代描述；**以本仓库 `docs/` 与实测为准**，不要按它们排障/升级。
- **不要泄露**：文档、截图、工单、聊天中不写真实上游 IP/端口/订阅路径/sub-id、controller secret、面板密码/TOTP 密钥/哈希、节点 UUID/密码、真实节点名；示例只用 `example.com`、`127.0.0.1`、`<占位符>`。

### 6.4 访问控制与 TLS

- 对外仅 8443（建议防火墙限制来源）；7891/9091/8081 仅 127.0.0.1；不要将 8081 暴露到公网；`--pprof` 只在 127.0.0.1 且排障后关闭。
- `auth.enabled=true`、`cookie_secure=true`、单管理员 `admin`；当前 TOTP **off**——建议按 [security-totp.md](security-totp.md) 开启；TOTP 开启后仍应保留强密码。
- 8443 使用自签证书：浏览器首次需手动信任；若对公网/多用户开放，建议换成受信任证书（更新 `/home/Mirage/tls/` 后 `systemctl reload mirage-dashboard`），并保持私钥 0600 root。
- 面板重启会清空内存会话/限流计数；不要用「重启面板」作为常规解锁手段（应先等待锁定窗口），频繁重启会踢掉所有登录用户。

### 6.5 轮换与变更

| 凭据 | 轮换步骤 |
|---|---|
| 面板密码 | §3.1：`--hash-password` → 改 `panel-users.yaml` → 重启面板 → 验证 → 删除初始密码文件；旧会话失效 |
| TOTP | 生成新 secret → 替换用户 `totp_secret`（或先关闭 `auth.totp`）→ 重启 → 验证；见 [security-totp.md](security-totp.md) |
| controller secret | 同步更新 `overlay.yaml` 与 `panel.yaml`（必须一致）→ 手动 sync 写 live → 重启面板；验证 `mirage status` controller online 与面板数据 |
| 订阅 sub-id/URL | 更新 `sources.yaml` → 手动 sync；如上游 HWID 受限，为服务器单独建 sub，不复用手机 |
| 内置订阅 token | 删除/重建档案或恢复备份（备份会尽量保留 token）；旧 token 立即失效；检查 `/sub/{token}` 访问日志 |
| TLS 证书/私钥 | 替换 `/home/Mirage/tls/mirage.{crt,key}`（key 0600 root）→ `nginx -t` → `systemctl reload mirage-dashboard` |
| 备份/导出的凭据文件 | 轮换后重新导出/备份；旧备份按保留策略销毁（安全擦除/加密存储） |

---

## 7. 清理与保留策略

### 7.1 保留基线

| 对象 | 保留 | 清理时机 |
|---|---|---|
| 二进制 | 当前 `bin/mirage` + `bin/mihomo` + **一个**回滚备份 `mirage-0.3.3.bak` | 下次升级并验证稳定后，用新备份替换旧备份；不保留 0.1.0–0.3.2 等历史 .bak |
| live / last-good / state | 始终保留（`mihomo/config.yaml`、`state/last-good.yaml`、`state/state.json`、`state/lock`） | 不手工删除；由 sync/rollback 维护 |
| 输入与面板配置 | `config/*.yaml` 始终保留；变更前留一份带日期备份（0600） | 新配置验证稳定后删除旧备份；本次清理已删旧 `overlay.yaml.bak-*`/`panel.yaml.bak-o1` |
| 审计 | `audit.jsonl`/`actions.jsonl` 至少保留最近 90 天/按合规要求 | 归档压缩（0600）后从活动文件移走；保留周期由运维定 |
| 配置备份 `backup-*.yaml` | 保留最近若干次/事故相关 | 定期清理最旧；注意含节点凭据 |
| 订阅档案/备份 JSON | 当前档案 + 必要的历史备份（加密） | 清理旧导出；保留最近 7–30 天 |
| 日志 | `panel.log`/`mihomo.log`/`nginx/*.log` 按大小/天数轮转；journald 按容量/时间 | 归档后 truncate/rotate；保留排查窗口 |
| 非 git MD | **保留未动**（用户要求） | 不删除、不修改；如需清理先获用户确认 |
| 截图 | 当前 19 张 + `docs/screenshots/README.md` | 旧分阶段截图已删；新截图由 `scripts/ui-shots.mjs` 可复现 |
| 构建产物 | 不入库；`dist/` 发布候选产物可重建 | 收尾时由 lead 统一清理根二进制/web/dist/embed 产物与 `dist/`；`web/node_modules` 可保留供开发 |

### 7.2 本次清理结果（2026-12-14 ~ 2026-12-15）

- **`/home/Mirage`：260MB → 85MB**（`du -sh` 实测 85M）。
  - 删除 22 个旧/临时二进制（`0.1.0–0.3.2` 的 .bak、`mirage-linux-arm64`、`mirage.bak-*` 等）；保留当前 `mirage`、`mihomo`、回滚备份 `mirage-0.3.3.bak`。
  - 删除 `test-artifacts-20261210/`、`screenshots-2026-12-14/`、`config/overlay.yaml.bak-*`（2 个）、`config/panel.yaml.bak-o1`、`logs/mirage.log`、`logs/start.log`、`scripts/patch-metacubexd.py`、`bootstrap.yaml`、`VERSION`、`SHA256SUMS`。
  - 保留当前配置/状态/live/last-good、`panel-history`、`panel-profiles`、`logs/{panel,mihomo}.log`、`nginx/`、`tls/`、`scripts/`、`deploy/`、`LICENSE` 与所有非 git MD（含 `README-DEPLOY.md.bak-*`）；`/root/.mirage-panel-initial-password` 与 `/root/README-DEPLOY.md.bak-*` 未动。
- **仓库**：旧分阶段验收截图 97 张删除，替换为 19 张当前 UI 截图 + [docs/screenshots/README.md](screenshots/README.md)（合成数据，无真实凭据）；当前工作树保留截图更新待 lead 提交。
- **证据**：`du -sh /home/Mirage` = 85M；`ls /home/Mirage/bin` 仅 `mirage`、`mihomo`、`mirage-0.3.3.bak`；`ls /home/Mirage/logs` 仅 `mihomo.log`、`panel.log`；`docs/screenshots/*.png` = 19 张。

### 7.3 清理命令参考（按需执行，先确认再删）

```bash
# 查看可清理候选（只读）
find /home/Mirage/bin -maxdepth 1 -type f -name 'mirage*.bak*' -printf '%TY-%Tm-%Td %s %p\n'
find /home/Mirage -maxdepth 2 -type f \( -name '*.bak' -o -name '*.bak-*' \) -printf '%TY-%Tm-%Td %s %p\n'
du -sh /home/Mirage/panel-history /home/Mirage/panel-profiles /home/Mirage/logs /home/Mirage/nginx
journalctl --disk-usage

# 归档审计（在线安全；下一条记录自动新建文件）
cd /home/Mirage/panel-history
mv actions.jsonl "actions-$(date +%F).jsonl" 2>/dev/null || true
chmod 0600 actions-*.jsonl 2>/dev/null || true
# 旧备份归档/清理（确认后）：保留最近 5 份，其余移出或删除
ls -1t backup-*.yaml 2>/dev/null | tail -n +6

# 日志轮转（示例，按需）：先复制再截断，保持属主
cp -a /home/Mirage/logs/panel.log "/home/Mirage/logs/panel-$(date +%F).log"
truncate -s 0 /home/Mirage/logs/panel.log
# mihomo.log 同理；nginx 日志移动后 systemctl reload mirage-dashboard

# 构建产物清理（在仓库根；确认不需要后再执行；dist 可重建）
# rm -f ./mirage ./mirage-xray; rm -rf web/dist dist internal/panel/webui/dist/assets
```

- **保留一个回滚备份**：当前保留 `mirage-0.3.3.bak`；下一次升级成功并验证后，把新版本作为当前、旧当前另存为新备份，再删除更早备份（按时间确认，不要误删正在运行的 `mirage`）。
- **不要清理**：`state/{state.json,last-good.yaml,lock}`、`mihomo/config.yaml`、`config/`、`panel-history/{audit,actions}.jsonl`（如需归档可移动）、`panel-profiles/`、`tls/`、`nginx/nginx.conf`、非 git MD（除非用户明确同意）。
- 删除前先确认路径与内容（`ls`/`du`）；生产变更遵循「先备份、后操作、再验证」。

---

## 8. 发布后回填清单

- [ ] **`v0.3.0` tag 与 GitHub Release**：待用户确认后创建 annotated tag（最新正式 tag 仍为 `v0.2.2`；`v0.3.0` 候选 commit `ec5e061`，与生产 `0.3.4-dev` 同 commit）；打 tag 后禁止改写历史；发布说明/清单见 [release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)。
- [ ] **24h soak（目标机）**：`make perf` 或 `bash scripts/perf.sh --connections 5000 --soak 86400`（mock 内核，自带 `--pprof` 与临时实例，不影响生产）；结果回填 [perf-report.md](perf-report.md) 与 [plan.md](plan.md)。
- [ ] **Debian 12 arm64 真机验收**：`scripts/e2e-real.sh --url '<测试订阅URL>' --mihomo <mihomo路径>`（含安装/重启/timer/POC-4/POC-5；TUN 需 `--with-tun` 且仅在目标 VPS）；结果回填 [design.md](design.md) §12.5/§12.7 与发布清单。
- [ ] **浏览器 JS 堆@5000 复测**：Chrome CDP `Runtime.getHeapUsage`（预算 ≤25MB@500/5k 口径见 [design.md](design.md) §16.4；上次 5k 约 5.2MiB；当前 24 连接演示约 2.4–4.2MiB）；回填 perf/design。
- [ ] **生产当前 TLS 事件闭环**：上游续期后确认下一轮 sync 自动恢复（退出 0、`last_result=ok`、unit 不再 failed、live/last-good 更新）；如 24h 未恢复，按 §5.1 升级处理。
- [ ] **初始密码与遗留文件**：改密并删除 `/root/.mirage-panel-initial-password`；确认 `/root/README-DEPLOY.md.bak-*` 等非 git 文档去留（本次未动）。
- [ ] 更新 [CHANGELOG.md](../CHANGELOG.md)/发布说明（由 lead 统一提交）；确认文档链接/代码围栏自检通过。

---

## 9. 命令速查

```bash
# 状态/健康
systemctl status mirage-kernel mirage-panel mirage-dashboard mirage-sync.timer mirage-sync.service --no-pager
systemctl list-timers mirage-sync.timer --no-pager
curl -s http://127.0.0.1:8081/healthz; echo
curl -sk -o /dev/null -w '%{http_code}\n' https://127.0.0.1:8443/
ss -ltnp | grep -E ':(7891|9091|8081|8443|6060)\b'

# 同步
runuser -u www -- /home/Mirage/bin/mirage status --dir /home/Mirage/config --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
runuser -u www -- /home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
runuser -u www -- /home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo --dry-run --output /tmp/candidate.yaml
runuser -u www -- /home/Mirage/bin/mirage rollback --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
systemctl start mirage-sync.service              # 手动触发一次 timer 同款 oneshot

# 面板/内核/反代
systemctl restart mirage-panel                  # 面板重启（会话失效）
systemctl restart mirage-kernel                 # 内核重启（面板自动重连）
systemctl reload mirage-dashboard               # nginx reload（先 nginx -t）
/opt/ace/server/nginx/sbin/nginx -t -c /home/Mirage/nginx/nginx.conf
printf '%s\n' '<新密码>' | /home/Mirage/bin/mirage serve --hash-password
/home/Mirage/bin/mirage serve --help

# 日志/审计/磁盘
journalctl -u mirage-sync.service -n 50 --no-pager
journalctl -u mirage-panel -n 50 --no-pager
tail -f /home/Mirage/logs/panel.log
tail -f /home/Mirage/logs/mihomo.log
tail -n 20 /home/Mirage/panel-history/actions.jsonl
df -h / /home; du -sh /home/Mirage /home/Mirage/* 2>/dev/null

# 构建/检查/发布/压测/E2E（仓库根）
make check && make web-check
make web-build && make build VERSION=0.3.4-dev
make release RELVER=0.3.0
bash scripts/perf.sh --connections 5000 --duration 10
sudo scripts/e2e-real.sh --url '<测试订阅URL>' --mihomo <mihomo路径>
```

- 版本：`mirage version`；`/healthz`；设置 → 关于。
- 退出码：`0` 成功/no-op；`64` 用法；`65` 输入错误；`69` 上游不可用（含 TLS 证书）；`70` 回滚失败/内部；`71` 环境；`74` IO；`75` 临时失败/已回滚（unit 视为成功）；`78` 配置校验拒绝。
- 相关文档：[runtime-architecture.md](runtime-architecture.md)、[security-totp.md](security-totp.md)、[design.md](design.md)、[plan.md](plan.md)、[optimization-roadmap.md](optimization-roadmap.md)、[screenshots/README.md](screenshots/README.md)、[../README.md](../README.md)。

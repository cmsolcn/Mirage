# Mirage 运维手册（Ops Runbook）

> 适用：`mirage serve`（面板）+ `mirage sync`（同步器）统一项目，v0.3.x。
> 事实来源：[design.md](design.md)、[plan.md](plan.md)、[optimization-roadmap.md](optimization-roadmap.md)；部署拓扑与运行态见 [runtime-architecture.md](runtime-architecture.md)。

## 1. 部署布局速查

| 路径 | 内容 | 权限 | 说明 |
|---|---|---|---|
| `/opt/mirage/mirage`（或 `/home/Mirage/bin/mirage`） | 单二进制（sync + serve） | 0755 | 生产使用 `/home/Mirage` 布局时由 `www` 运行 |
| `/etc/mirage/sources.yaml` | 订阅来源/运行时设置 | 0600 | 含 sub-id；`state.dir` 指向状态目录 |
| `/etc/mirage/overlay.yaml` | 合并覆盖层（TUN/DNS/分组/规则） | 0600 | 含 controller `secret` |
| `/etc/mirage/patches.yaml` | 节点补丁（可空） | 0600 | Reality 等字段补齐 |
| `/etc/mirage/panel.yaml` | 面板配置（`core.*`/`config.*`/`profiles.*`/`sync.*`/`auth.*`） | 0600 | `config.live_path` 开启配置下发 |
| `/etc/mirage/panel-users.yaml` | 面板用户（argon2id 哈希，可选 `totp_secret`） | 0600 | `auth.enabled=true` 时必需 |
| `<live>`（如 `/etc/mihomo/config.yaml`） | 内核 live 配置 | 0640 root:mihomo 或 www | 必须位于 mihomo `-d` 工作目录内 |
| `<state.dir>`（如 `/var/lib/mirage` 或 `/home/Mirage/state`） | `state.json`、`last-good.yaml`、`lock` | 0700 | 不含密钥；面板只读展示 |
| `<profiles.dir>`（如 `/var/lib/mirage/panel-profiles`） | 订阅档案 JSON（0600） | 0700 | 订阅管理；内置 `/sub/{token}` 的输出源 |
| `<config.history_dir>`（如 `/home/Mirage/panel-history`） | `backup-*.json`、`audit.jsonl`、`actions.jsonl` | 0700 | 配置备份、下发审计、写操作审计 |
| 日志 | `journalctl -u mirage-panel`/`mirage-sync` 或 `logs/panel.log` | — | 摘要行固定：`sync ok: N proxies, sha=…, reloaded|no-op` |

systemd 单元（生产 `/home/Mirage` 布局以实际 unit 为准；仓库模板见 `deploy/`）：

- `mirage-panel.service`（`Restart=always`；`ExecStart=/opt/mirage/mirage serve --panel-config /etc/mirage/panel.yaml`）
- `mihomo.service`（`ExecStartPre=/opt/mirage/mirage sync --no-reload`；内核）
- `mirage-sync.service`（oneshot）+ `mirage-sync.timer`（OnBootSec=45s、OnUnitActiveSec=30min、Persistent=true）

## 2. 健康检查

```bash
systemctl is-active mirage-panel mihomo mirage-sync.timer
curl -s http://127.0.0.1:8081/healthz                # {"status":"ok","version":"0.3.3-dev","commit":"c5fe4bb","time":...}
curl -s -o /dev/null -w '%{http_code}\n' https://<host>:<port>/   # 反代后 UI 200
journalctl -u mirage-panel -n 50 --no-pager
journalctl -u mirage-sync.service -n 20 --no-pager
```

- `/healthz` 免鉴权，仅返回版本/commit/时间，适合反代与监控探活。
- 面板内「设置 → 关于」显示面板版本/commit、内核版本、运行时长、认证/TOTP 状态；`GET /api/v1/panel` 同数据（需登录）。
- 总览「同步器状态」卡片只读 `state.json`：结果、最近成功、节点数、配置 SHA、`last-good` SHA、待重载、错误。

## 3. 日常运维

| 场景 | 操作 |
|---|---|
| 手动同步 | `mirage sync --dir /etc/mirage` 或面板总览「立即同步」（`POST /api/v1/sync/run`；`panel.yaml` 配 `sync.run_command`） |
| 查看同步状态 | `mirage status --dir /etc/mirage` / `mirage status --json` / 面板总览卡片 |
| 回滚配置 | `mirage rollback --dir /etc/mirage`（恢复 `last-good` 并重载）或面板「配置 → 应用/恢复」 |
| 配置修改 | 面板「配置」页：编辑 → 校验 → diff → 应用（L1 + 内核 `-t` → 原子写 → 重载/重启 → 探测 → 失败回滚 last-good）；**不要直接写 live** |
| 订阅管理 | 面板「订阅」页：新建（远程/手动）、刷新、节点管理、复制、导出全部节点、备份/恢复（设置页） |
| 改面板密码 | `echo '新密码' \| mirage serve --hash-password` → 更新 `panel-users.yaml` 的 `password_hash` → `systemctl restart mirage-panel` |
| 开启/关闭 TOTP | `panel.yaml` `auth.totp` + 用户 `totp_secret`（见 [security-totp.md](security-totp.md)）→ 重启面板 |
| 操作审计 | 设置页「操作审计」或 `GET /api/v1/audit/actions?limit=50`（`<history_dir>/actions.jsonl`）；配置下发审计 `GET /api/v1/config/history`（`audit.jsonl`） |
| 清缓存 | 面板「配置 → 运行时」：FakeIP / DNS 缓存清理（`POST /api/v1/cache/fakeip/flush`、`/cache/dns/flush`） |
| 备份 | 设置页「导出备份」（订阅档案整包 JSON）；另建议备份 `/etc/mirage/`、`/home/Mirage/config/`、`/home/Mirage/state/`、live 配置；**备份含节点/订阅凭据，按密钥保管** |
| 恢复 | 设置页「导入备份」：merge（同名跳过）/ replace（清空后导入）；先导出当前备份 |
| 轮转审计 | `actions.jsonl`/`audit.jsonl` 只追加不轮转：按需归档（如 `mv actions.jsonl actions-$(date +%F).jsonl && systemctl restart mirage-panel`，重启后内存环重新计数、文件重建） |
| 看 SSE 是否阻塞 | 反代需对 `/api/v1/events` 关闭缓冲（`proxy_buffering off`、`proxy_read_timeout` ≥ 长连接）并透传 `Host` 端口（否则 CSRF Origin 校验 403） |

## 4. 升级与回滚

**升级步骤**（以 `/home/Mirage` 布局为例；标准布局把路径换成 `/opt/mirage`、`/etc/mirage`、`/var/lib/mirage`）：

```bash
cd /code/tools/Mirage
make web-build && make build VERSION=0.3.4-dev   # 必须先 web-build 再 build（否则内嵌旧 dist）
./mirage version
cp -a /home/Mirage/bin/mirage /home/Mirage/bin/mirage-<旧版本>.bak
install -o www -g www -m 0755 ./mirage /home/Mirage/bin/mirage   # 不要用 cp 覆盖运行中的二进制：会报 ETXTBSY（文本文件忙）
systemctl restart mirage-panel
sleep 1.5
curl -s http://127.0.0.1:8081/healthz            # version/commit 应为新值
curl -sk -o /dev/null -w '%{http_code}\n' https://<host>:<port>/  # 200；bundle 名变化
systemctl is-active mirage-panel mihomo mirage-sync.timer
```

**回滚步骤**（二进制回滚或配置回滚）：

```bash
# A. 二进制回滚（面板功能回退；内核/同步不受影响）
install -o www -g www -m 0755 /home/Mirage/bin/mirage-<旧版本>.bak /home/Mirage/bin/mirage
systemctl restart mirage-panel
curl -s http://127.0.0.1:8081/healthz            # commit 回到旧值
# B. 配置回滚（live 配置）
mirage rollback --dir /etc/mirage                # 恢复 state.dir/last-good.yaml 并热重载
# 或面板「配置 → 恢复」；或设置页导入备份（订阅档案）
```

**升级/回滚演练记录（2026-12-14，生产 `/home/Mirage`）**：

| 步骤 | 操作 | 结果 |
|---|---|---|
| 升级前 | 0.3.3-dev（`c5fe4bb`），bundle `index-DSKHuha_.js` | `healthz` ok |
| 回滚 | `install … mirage-0.3.2.bak → /home/Mirage/bin/mirage` + `restart mirage-panel` | `healthz` = 0.3.2-dev（`e7b5a66`），bundle `index-DJzH3QkM.js`，登录 200，四服务 active |
| 再升级 | `install ./mirage`（0.3.3-dev）+ `restart` | `healthz` = 0.3.3-dev（`c5fe4bb`），bundle `index-DSKHuha_.js`，登录 200，审计接口 200，UI 200，四服务 active |
| 教训 | 热覆盖运行中的二进制用 `cp` 会失败（ETXTBSY，`文本文件忙`） | 用 `install`（或写临时文件后 `mv` 原子替换）；面板重启约 1s，内核/同步不中断 |

**发布构建**（tag 确认后）：`make release RELVER=0.3.0` → `dist/` 4 个二进制 + `SHA256SUMS`（不入库）；`make release` 已自动先构建前端。

## 5. 故障处理

| 现象 | 排查与处理 |
|---|---|
| 面板 502/无法访问 | `systemctl status mirage-panel`；看 `journalctl -u mirage-panel`；`/healthz` 是否 200；反代 upstream 是否 `127.0.0.1:8081` |
| 面板登录 401/403 | 401：会话过期/`auth.enabled`/Cookie `mirage_session`/系统时间；403：缺 `X-CSRF-Token` 或 Origin 不匹配（反代需透传 `Host` 含端口、`X-Forwarded-Proto`） |
| 面板 429 | 登录限流/锁定（10 次/分钟；5 次失败锁 5 分钟）；重启 `mirage-panel` 可复位 |
| 面板写操作 400 | 配置未过 L1/`mihomo -t`；规则下标越界；校验错误文案可直接定位；live 未改动 |
| 面板写操作 500 `rolled_back=true` | 重载/探测/重启失败已回滚；看 `panel-history/audit.jsonl` 与面板日志 |
| `501` | Xray 模式不支持的能力（连接/代理/规则等）；或未配置 `config.live_path`/`profiles.dir`/`sync.run_command` |
| 总览同步卡片不显示/`available:false` | `panel.yaml` 未配 `sync.state_dir`，或目录/`state.json` 权限不匹配（运行用户需可读） |
| 手动同步 409/504 | 已有同步在进行（`mirage` 文件锁）或超过 `sync.timeout`；看 `journalctl -u mirage-sync.service` |
| 配置应用显示"校验失败"但面板正常 | 正常保护：live 未动；修正 YAML 后重试；diff 预览可先确认 |
| 订阅 69/75 | 面板不可达/凭据失效（69）；超时/5xx（75）；`mirage sync` 同语义 |
| 磁盘满 | `actions.jsonl`/`audit.jsonl`/备份累积：归档旧文件；`panel-profiles` 检查重复档案；`/tmp` 清理 |
| 面板启动失败 auth.file | `auth.enabled=true` 时必需 `auth.file` 绝对路径（0600）；给出明确错误 |
| SSE 不更新（面板数据静止） | 反代缓冲/超时；`/api/v1/events` 需 `proxy_buffering off`；浏览器 DevTools 看 EventSource |
| 图表/列表空白 | 多为浏览器缓存旧 bundle：强刷；或 `curl /` 确认 `index-*.js` 与 `healthz` commit 对应 |

## 6. 安全运维

- 凭据清单：`sources.yaml`（sub-id）、`overlay.yaml`（controller secret）、`panel.yaml`（controller secret、可选 users 路径）、`panel-users.yaml`（密码哈希/TOTP）、订阅档案内容（节点凭据）、备份文件与 `panel-history/backup-*.json`。均不入库；备份加密保存。
- 审计不含请求体/凭据/配置内容；`actions.jsonl`/`audit.jsonl` 与 `state.json` 可作为排障与追责依据。
- 面板对外：仅反代 HTTPS + `auth.enabled=true` + `cookie_secure: true`；`panel-users.yaml` 与 `panel.yaml` 0600；限制 `/api/v1/*` 来源；`/healthz` 可公开。
- 订阅默认 UA 为 `mirage/<version>`；个别机场按 Clash UA 返回 YAML，新建远程订阅时把 User-Agent 填 `clash.meta`（排期 P3 记录在案，不强制改默认）。
- 审计轮转与备份保留周期由运维策略决定（当前无自动 rotation）。

## 7. 发布后回填清单

- [ ] 24h soak（目标机）：`make perf` / `scripts/perf.sh --connections 5000 --soak 86400`
- [ ] Debian 12 arm64 真机：`scripts/e2e-real.sh`（安装/重启/timer/POC-4/POC-5）
- [ ] 浏览器 JS 堆@5000 复测（Chrome CDP `Runtime.getHeapUsage`）
- [ ] 将结果回填 `docs/release-checklist-v0.3.0.md` 与 `docs/design.md §12.7`

## 8. 命令速查

```bash
mirage version | mirage status [--json] | mirage sync [--dry-run|--no-reload|--force] | mirage rollback
mirage serve --panel-config /etc/mirage/panel.yaml [--pprof] [--mock-core]
echo 'pw' | mirage serve --hash-password
make check | make web-check | make web-build | make build | make release RELVER=0.3.0 | make perf
scripts/e2e-real.sh --url '<订阅URL>' --mihomo /path/to/mihomo
curl -s http://127.0.0.1:8081/healthz
```

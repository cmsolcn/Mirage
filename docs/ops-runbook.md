# Mirage 运维手册（自包含 `/home/Mirage` 布局）

> 适用版本：**v0.3.0 发布候选（2026-12-15 第五轮）**；生产运行 `mirage 0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08，linux/amd64；2026-12-15 16:52 部署；mihomo v1.19.34）。
> 生产为**自包含 `/home/Mirage` 布局** + 两服务（`mirage-kernel`、`mirage-panel`）+ 原生 HTTPS `:8443` + 内置 30m 调度 + `--no-tun`；`/code/tools/Mirage` 仅为开发仓库。旧 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage` 与旧 `/home/Mirage` 归档均已清理；迁移前快照在 `/home/Mirage/backup/pre-home-migration-20261215-1628.tar.gz`。最新正式 tag `v0.2.2`，`v0.3.0` tag 待用户确认。

## 1. 部署布局与拓扑

### 1.1 当前生产（`/home/Mirage` 自包含）

| 路径 | 内容 / 权限 | 说明 |
|---|---|---|
| `/home/Mirage/bin/mirage` | 单二进制（sync + serve，含内嵌前端；`0.3.4-dev`/`5159466`；0755 root） | 升级覆盖前自动备份旧文件到 `backup/mirage-<时间>.bak` |
| `/home/Mirage/bin/mihomo` | mihomo v1.19.34（0755 root） | 内核二进制；`/usr/local/bin/mihomo` 软链指向此 |
| `/home/Mirage/config/{sources,overlay,patches,panel,panel-users}.yaml` | 输入/补丁/面板/用户（0600 root；`config` 0700） | `panel.yaml` 全部使用 `/home/Mirage/...`；`sources.yaml` 含 `source.extra_proxies_file`（默认 `/home/Mirage/state/panel-extra-nodes.yaml`） |
| `/home/Mirage/config/tls/panel.{crt,key}` | 证书 0644 / 私钥 0600（目录 0700） | 自签或复用证书；私钥不入库/日志 |
| `/home/Mirage/mihomo/{config.yaml,Country.mmdb,cache.db}` | live 0640 `root:mihomo`；geodata 0644；cache 内核写 | live 由 D15 流水线原子写；`config.yaml` 为 mihomo 工作目录 |
| `/home/Mirage/state/{state.json,last-good.yaml,lock}` | 0600；last-good 回滚源 | 同步状态/锁/回滚 |
| `/home/Mirage/state/panel-history/` | `actions.jsonl`、`audit.jsonl`、下发备份（0600） | 审计/配置历史；无自动轮转 |
| `/home/Mirage/state/panel-profiles/` | 订阅档案 JSON（0600） | 面板「订阅」持久化；含节点凭据 |
| `/home/Mirage/state/panel-extra-nodes.yaml` + `panel-extra-manifest.json` | 面板自动维护的额外节点（0600） | 手动档案全部节点 + 远程档案导入节点；**自动应用到内核**（见 §3.6） |
| `/home/Mirage/backup/` | 回滚备份（二进制/迁移快照） | 当前有 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、`pre-home-migration-20261215-1628.tar.gz` |
| `/usr/local/bin/{mirage,mihomo}` | 软链 → `/home/Mirage/bin/` | 命令入口 |
| `/etc/systemd/system/mirage-{kernel,panel}.service` | 仅两服务；`ProtectHome=no`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state` | 无 nginx、无 sync timer（sync-only 才用 `mirage-sync.service/.timer`） |
| 端口/日志 | `0.0.0.0:8443`（HTTPS）、`127.0.0.1:7891`（mixed）、`127.0.0.1:9091`（controller）；journald | `journalctl -u mirage-kernel -u mirage-panel` |

- **服务**：`mirage-kernel`（`ExecStartPre=/home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo --no-reload` + `mihomo -d /home/Mirage/mihomo`）；`mirage-panel`（`mirage serve --panel-config /home/Mirage/config/panel.yaml`，`After/Wants=mirage-kernel`）。
- **开发仓库**：`/code/tools/Mirage` 仅开发/构建；不要在其中运行生产服务；生产数据只在 `/home/Mirage`。
- **旧布局**：`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 www/nginx/timer 归档、`/root/mirage-prod-backup-*` 已清理（如仍见残留由 lead/用户确认）；不再作为运行/回滚基线。

### 1.2 仅同步器（sync-only）

`sudo ./scripts/install.sh --sync-only --url '<订阅URL或节点URI>' --enable`：仍使用 `/home/Mirage` 根，安装 `mirage-sync.service/.timer`（不等同面板部署）；不安装内核/面板，不自动下载 mihomo/geodata（显式 `--mihomo-bin/--geodata` 或已有文件可复用，缺失仅警告）。

## 2. 健康检查

```bash
systemctl is-active mirage-kernel mirage-panel
systemctl status mirage-kernel mirage-panel --no-pager
curl -sk https://127.0.0.1:8443/healthz; echo        # {"commit":"5159466","status":"ok",...}
journalctl -u mirage-kernel -u mirage-panel -n 100 --no-pager
sudo cat /home/Mirage/state/state.json               # last_result=ok（初始同步后；无变化 no-op）；proxy_count=7；last_error
ps -o pid,rss,comm -C mirage -C mihomo               # 面板 15–28MB（当前约 17MB）；mihomo 内核 58.5–73MB（当前约 58.5MB，另计）
curl -s http://127.0.0.1:9091/version; echo          # controller v1.19.34
```

- 登录：`https://<host>:8443/`（自签首次需信任），`admin` + 安装时设置/随机密码；登录后 9 tab 可切换、console 0/横向溢出 0。
- 生产基线（2026-12-15 16:52 部署 `5159466` 后）：两服务 active；`/healthz` commit `5159466`；7 真实节点（真实订阅 6 + 旧手动档案 B 导入 1）、PROXY `all`=9/自动 `all`=7、live=`last-good`（`4c9b4dae…`，4116 字节）、`last_result=ok`、`reload_pending=false`、`last_error` 空；6/6 订阅节点延迟 102–192ms；代理 `generate_204` 204≈48ms；面板 RSS ≈17MB、mihomo 内核 ≈58.5MB（迁移后新进程）；TUN 关闭。

## 3. 日常运维

### 3.1 修改面板密码 / TOTP

- 使用安装脚本或面板用户工具重写 `/home/Mirage/config/panel-users.yaml`（argon2id 哈希，0600）后重启面板；**不要**在文档/日志写真实口令。
- TOTP 配置见 [security-totp.md](security-totp.md)（改 `panel.yaml`/`panel-users.yaml` 后重启 `mirage-panel`）。

### 3.2 TLS 证书轮换 / 自签

```bash
sudo install -d -m 0700 /home/Mirage/backup/tls-$(date +%F)
sudo cp -a /home/Mirage/config/tls/panel.crt /home/Mirage/config/tls/panel.key /home/Mirage/backup/tls-$(date +%F)/
# 替换 /home/Mirage/config/tls/panel.{crt,key}（key 0600、目录 0700）或重新生成自签（SAN 含主机名/IP/127.0.0.1/localhost）
sudo systemctl restart mirage-panel
curl -sk https://127.0.0.1:8443/healthz; echo
```

- 自签 10 年；已有证书可复用；私钥不入库/日志；TLS 加载失败/配置错误启动退出 78（不降级 HTTP）。

### 3.3 配置下发、审计与备份

- 面板「配置」页编辑 live → 校验（L1 + `mihomo -t`）→ diff → apply（D15：备份 → 原子写 → 重载 → 探测 → 失败回滚 `last-good` → 审计）；`rolled_back=true/false` 语义见 design §8。
- 审计在 `/home/Mirage/state/panel-history/{actions,audit}.jsonl`（0600、追加、无自动轮转）；`detail` ≤200、`target` ≤120，无请求体/凭据/配置正文。
- 订阅档案整包备份含节点凭据，按密钥保管；升级/迁移前备份到 `/home/Mirage/backup/`。

### 3.4 内置调度与手动同步

- 生产 `panel.yaml` `sync.auto_interval: 30m`；与手动触发互斥（`ErrBusy`），定时触发不写 actions 审计、不更新 `last_run`。
- 手动：面板「总览 → 同步器 → 立即同步」或 `POST /api/v1/sync/run`（带 CSRF）；命令行等价：

```bash
sudo /home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml \
  --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
```

### 3.5 升级与回滚

**升级（推荐一条命令覆盖安装，保留配置/证书/users）**：

```bash
# 1) 备份（脚本覆盖二进制前也会自动备份旧 mirage 到 /home/Mirage/backup/）
sudo cp -a /home/Mirage/backup /home/Mirage/backup.bak-$(date +%F-%H%M) 2>/dev/null || true
# 2) 一条命令重装/升级（显式带齐生产参数；已有配置/证书/users 不覆盖）
sudo ./scripts/install.sh --url '<订阅URL或节点URI>' --listen 0.0.0.0:8443 --tls \
  --auto-interval 30m --no-tun
```

- 纯二进制/前端更新也可手工替换：停面板/内核前先复制旧 `/home/Mirage/bin/mirage` 到 `backup/` → 用「临时名 + mv」原子替换（不要 `cp` 覆盖运行中二进制）→ `systemctl restart mirage-panel`（或两服务）→ 查 `/healthz` commit、登录与页面。
- **注意**：`install.sh` 会按本次参数重建 `panel.yaml`；升级重跑须显式带齐 TLS/监听/auto-interval/TUN 参数，否则可能把面板重建为 loopback 明文。升级前备份 `/home/Mirage/config/` 与二进制。
- **回滚（二进制/配置）**：把 `/home/Mirage/backup/mirage-*.bak` 或升级前副本原子替换到 `/home/Mirage/bin/mirage` → `systemctl restart mirage-panel` → 查 `/healthz`；配置回滚恢复 `config/` 备份并重启；内核/配置回滚可用 `mirage rollback --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo` 或面板「配置 → 恢复」。
- **迁移回滚**：`/home/Mirage/backup/pre-home-migration-20261215-1628.tar.gz` 为迁移前快照（旧布局/旧 unit 等）；回滚到旧布局需由用户确认，且旧 `/opt`、`/etc` 目录已清理，需按备份内容恢复并重装旧 unit。**新布局回滚演练待用户确认**。
- 兼容性：状态/档案/审计无 schema 迁移；同版本回滚只换二进制/配置并重启。

### 3.6 面板额外节点自动应用到内核

- 机制：`sources.yaml` 的 `source.extra_proxies_file`（默认 `/home/Mirage/state/panel-extra-nodes.yaml`）由面板自动维护并合并进同步结果：**手动档案全部节点 + 远程档案通过节点管理导入的节点**；删除节点/档案、远程刷新后自动回收；与基础配置重名时跳过（额外文件内重名也只保留一次）；旧手动档案（如 B 档案）节点迁移后自动并入。
- 触发：导入节点/新建手动档案/删除节点或档案/刷新后，面板重建额外节点文件并**触发一次同步**；同步失败不炸线（live 不变，错误记入 state/日志，重试即可）。
- 文件含节点凭据（0600），不进入日志/错误/审计；空结果写 `proxies: []`；`extra_proxies_file` 未配置/不存在/为空时同步行为与旧版一致（Clash 输入字节不变）。文件损坏/超大/缺 name/type → 同步退出 69、不动 live。
- 直接在「配置」页编辑 live 不会修改该文件；如需手工处理额外节点请通过面板订阅/节点管理。
- **生产已验证（2026-12-15 16:52）**：初始同步后 7 真实节点（订阅 6 + 旧手动档案 B 的 1 个导入节点自动并入），PROXY all=9/自动 all=7；合成 vless 临时手动档案创建 → sync exit 0/`proxy_count=8`，删除 → sync 回 `proxy_count=7`；额外节点损坏/失败按 69 处理、live 不变。

### 3.7 一条命令安装细节

`sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<pw>']` 默认 `--panel --enable --init --tls` 自签、`0.0.0.0:8443`、内置 30m、`--no-tun`；自动构建/定位 mirage（`--no-build`）；自动发现或下载并校验 mihomo **v1.19.34**（SHA256+gzip+版本）到 `/home/Mirage/bin/mihomo`、geodata 到 `/home/Mirage/mihomo/Country.mmdb`（下载失败仅警告）；未传密码且无用户文件时随机生成仅打印一次；已有 config/证书/users 不覆盖；启用两服务并等待 healthz/state。离线：`--mihomo-bin/--geodata --no-download`；TUN：`--with-tun`；仅同步器：`--sync-only`；旧完整旗标兼容。

### 3.8 卸载

```bash
sudo ./scripts/install.sh --uninstall              # 默认：删除 /home/Mirage 全部、两 units/软链、/usr/local/bin 两软链
sudo ./scripts/install.sh --uninstall --keep-data  # 保留 config/、mihomo/、state/ 与 bin/mihomo；删 bin/mirage、backup、units、软链
```

- 默认会删除 `/home/Mirage/backup/`（含回滚备份/迁移快照）；需要保留先复制到仓库外安全位置或用 `--keep-data`。`--purge-legacy` 已废弃（仅兼容，无额外效果）。
- 卸载不触碰 `/code/tools/Mirage`、`/root` 备份与旧布局目录（已不存在）；重装直接再跑一条命令。生产执行卸载前务必确认已备份配置/凭据/回滚产物。

## 4. 故障处理

| 现象 | 排查/处理 |
|---|---|
| 服务未起 | `systemctl status mirage-kernel mirage-panel`、`journalctl -u ...`；确认 `/home/Mirage/config/panel.yaml`、`/home/Mirage/bin/{mirage,mihomo}`、`/home/Mirage/mihomo/config.yaml` 存在；unit 需 `ProtectHome=no` 与正确 ReadOnly/ReadWrite 路径（`install.sh` 生成） |
| 面板 TLS/启动失败 | 证书/私钥路径与权限（key 0600、目录 0700）、SAN；加载失败退出 78；自签需浏览器信任；重签见 §3.2 |
| 同步退出码 | 64 用法；65 输入错误（含非法节点 URI/配置）；69 上游不可用/格式无法规范化/额外节点文件损坏（不动 live）；70 回滚失败/内部（需人工）；71 环境；74 IO（含 CAP_CHOWN）；75 临时失败/已回滚；78 启动配置错误 |
| 订阅拉取失败/证书过期 | 上游 4xx/5xx/超时/TLS 分类；TLS 过期/不受信任按 design §7.2（不跳过校验、无自定义 CA 配置；由上游续期/系统信任库解决）；错误已脱敏；live 保持 `last-good` |
| 额外节点未进内核 | 确认 `sources.yaml` 有 `source.extra_proxies_file` 且指向 `/home/Mirage/state/panel-extra-nodes.yaml`；该文件是否含节点；重名节点会被跳过；查看最近同步 `state.json`/`journal`（错误 69 不触碰 live）；在面板重新导入/删除触发重建与同步 |
| 导入节点后未生效 | 第四/五轮：导入/删除后自动触发同步；若正忙/失败，稍后在总览手动「立即同步」；检查 `/home/Mirage/state/panel-extra-nodes.yaml` 与 `mihomo/config.yaml` 是否出现节点 |
| 表单逐字失焦/单节点添加失败/代理页异常 | 确认 `/healthz` commit `5159466`；单节点用「手动导入·节点 URI」或「导入节点」；代理页隐藏内置伪节点/GLOBAL、自动组只读、PROXY 下拉来自内核 `all`；若仍异常强刷并核对 bundle/commit |
| 总览内存 60–70MB | 「内核内存」为 mihomo 内核 RSS（58.5–73MB，当前约 58.5MB；RssAnon≈33MB、RssFile≈37.6MB；最小合成≈45.9MB）；不是面板/UI 泄漏；面板 RSS 15–28MB（当前约 17MB）。**v3.2 起总览不再包含内核内存趋势图/内存 SSE**，仅保留 KPI 值；流量图缩小，新增快捷切换（代理模式/节点）。不建议随意调 GOGC/GOMEMLIMIT |
| 面板 RSS 偏高 | 登录后 argon2id 临时内存已由 `b543ef6` 起 `debug.FreeOSMemory()` 归还；面板 15–28MB；用 `ps -o pid,rss,comm -C mirage -C mihomo` 区分内核；单次采样不作长稳结论（24h soak ⏳） |
| 端口/代理不通 | 确认 mihomo 监听 `127.0.0.1:7891/9091`、controller 可访问、`panel.yaml` controller 地址/secret 与 `overlay.yaml` 一致；内核`--no-tun` 时仅 mixed 代理；查 `mihomo -v`、`/home/Mirage/mihomo/Country.mmdb` |
| 安装下载失败 | mihomo 下载是致命错误：查网络/代理/磁盘，或 `--mihomo-bin --no-download` 离线；geodata 失败仅警告可 `--geodata`；镜像/测试用 `MIRAGE_MIHOMO_URL/SHA256`、`MIRAGE_GEODATA_URL/SHA256` |
| 磁盘/日志 | journald 轮转由系统管理；`state/panel-history` 与 `backup/` 需人工保留/清理；`backup/` 含旧二进制/敏感快照，按密钥保管 |
| Xray | 本机/生产未装 xray-core；`mirage-xray` 仅构建/单测沙盒；生产 `core.kind=mihomo` |

## 5. 安全运维

- 凭据清单：`/home/Mirage/config/{sources,overlay,patches,panel,panel-users}.yaml`、`config/tls/panel.key`、`mihomo/config.yaml`、`state/last-good.yaml`、`state/panel-profiles/*.json`、`state/panel-extra-nodes.yaml`、`state/panel-history/*.jsonl`、`backup/*`——均 0600/0640 且含敏感信息，按密钥保管，不入库/截图/日志/审计。
- 管理员口令仅部署者设置；仓库/文档/日志/argv 不得出现真实口令；旧初始密码文件已删除。
- 面板对外必须原生 HTTPS + auth + `cookie_secure=true`；`--no-auth` 仅 loopback；非 loopback 明文 HTTP 被 install.sh 禁止。
- 订阅拉取始终校验证书；不跳过 TLS；节点 `allowInsecure` 仅影响该节点并警告。
- 审计/导出最小化；`/sub/{token}` token 即凭据；开放端口仅 8443 对外，7891/9091 loopback；生产未启用 pprof（6060）。
- 卸载默认删除全部数据（含 backup）；升级/回滚前备份到 `/home/Mirage/backup/`。

## 6. 命令速查

```bash
systemctl status mirage-kernel mirage-panel
journalctl -u mirage-kernel -u mirage-panel -f
curl -sk https://127.0.0.1:8443/healthz; echo
sudo cat /home/Mirage/state/state.json
ps -o pid,rss,comm -C mirage -C mihomo
curl -s http://127.0.0.1:9091/version; echo
sudo /home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo
sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<pw>']
sudo ./scripts/install.sh --uninstall [--keep-data]
```

## 7. 相关文档

- 架构/决策/安全/格式/退出码：[design.md](design.md)
- 运行态与模块：[runtime-architecture.md](runtime-architecture.md)
- 性能/内存：[perf-report.md](perf-report.md)｜UI：[panel-ui.md](panel-ui.md)｜TOTP：[security-totp.md](security-totp.md)
- 截图索引：[screenshots/README.md](screenshots/README.md)｜变更：[../CHANGELOG.md](../CHANGELOG.md)｜协作：[../AGENTS.md](../AGENTS.md)

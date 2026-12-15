# 面板双因素（TOTP）启用指南

> 适用：`mirage serve` 面板（内置 TOTP，RFC 6238：SHA-1 / 30s / 6 位，允许 ±1 时间窗口）。生产当前（2026-12-15 第五轮，自包含 `/home/Mirage` 布局，`mirage 0.3.4-dev`/commit `5159466`，2026-12-15 16:52 部署）：**`auth.enabled=true`、单用户 `admin`、TOTP `off`**（`/home/Mirage/config/panel.yaml` 的 `auth.totp: false`，用户文件未配置 `totp_secret`）；原生 HTTPS `:8443`、`auth.cookie_secure=true`、登录限流/CSRF 生效。旧 www/nginx 布局与旧归档已清理；`/code/tools/Mirage` 仅为开发仓库。
> 行为以 `internal/panel/auth/`（`totp.go`、`middleware.go`、`users.go`、`ratelimit.go`）与 `internal/cli/serve.go` 为准；运维总览见 [ops-runbook.md](ops-runbook.md)，安全设计见 [design.md](design.md) §16.10，运行态见 [runtime-architecture.md](runtime-architecture.md)。

## 1. 当前行为（代码核对）

**配置字段（`panel.yaml`）**：`auth.enabled`、`auth.file`（绝对路径，必需）、`auth.session_ttl`（默认 `12h`）、`auth.cookie_secure`、`auth.totp`。生产值见 [runtime-architecture.md](runtime-architecture.md) §5。

**用户文件（`auth.file`，生产 `/home/Mirage/config/panel-users.yaml`，root:root 0600）**：

```yaml
users:
  - username: admin
    password_hash: "$argon2id$v=19$m=65536,t=3,p=2$..."   # 必填，argon2id PHC
    totp_secret: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"       # 可选；base32、无填充
```

- 文件必须是 **0600**（`mode & 077 == 0`），否则面板启动失败并提示「权限过宽」；至少一个用户、用户名唯一；`totp_secret` 加载时会校验 base32（无填充）。
- **TOTP 仅在 `auth.totp=true` 且该用户配置了 `totp_secret` 时才会要求**。只开 `auth.totp: true` 但用户没有 `totp_secret`，或只配了 `totp_secret` 但 `auth.totp: false`，都**不会**要求动态码（后者密钥被忽略）。
- 生产当前 `auth.totp: false` 且用户无 `totp_secret` → 登录只需用户名 + 密码。

**登录协议（`POST /api/v1/auth/login`）**：

- 请求 JSON：`{"username":"admin","password":"<密码>","totp":"123456"}`；**动态码字段名是 `totp`，不是 `code`**；未启用 TOTP 时省略或传空串均可。
- 响应 JSON：`{"authenticated":true,"user":"admin","csrf_token":"...","expires_at":"..."}`；**没有 `totp_required` 字段**，不会先返回「需要 TOTP」再二次提交——服务端按配置一次性校验密码与动态码。
- 失败：密码错/用户不存在 → `401 {"error":"用户名或密码错误"}`；TOTP 错 → `401 {"error":"TOTP 校验失败"}`；超限 → `429`。前端登录页始终显示「动态码（如已启用 TOTP）」可选输入框；错误提示为通用登录失败/限流，不区分具体原因。
- 登录成功下发 `mirage_session` Cookie（`HttpOnly; SameSite=Lax; Path=/; Secure=<cookie_secure>`）与 CSRF token；之后非 GET/HEAD 请求需 `X-CSRF-Token` 且 Origin 同源。会话是**内存表**（默认 12h），面板重启后全部失效。
- 登录限流与锁定（按来源 IP，内存计数）：**每分钟 10 次尝试；连续失败 5 次锁定 5 分钟**；TOTP 失败计入失败；成功登录清零失败计数；重启面板复位计数（同时清空所有会话）。锁定/超限返回 429「尝试过于频繁，请稍后再试」。
- 密码校验使用 argon2id（m=64MiB, t=3, p=2），单次校验有约 64MiB 瞬时内存峰值；**第三轮 `b543ef6` 起在登录校验后调用 `debug.FreeOSMemory()` 将该临时内存归还 OS**（当前面板 RSS 15–28MB、约 17MB；修复前曾 ≈98MB；mihomo 内核 58.5–73MB、当前约 58.5MB 另计），不要据此判断内存泄漏；不改变哈希参数/会话/CSRF/限流语义。见 [perf-report.md](perf-report.md) §5.2。

## 2. 在生产启用（`/home/Mirage` 布局）

路径为 `/home/Mirage/config/panel.yaml` 与 `/home/Mirage/config/panel-users.yaml`（0600 root:root）。修改后必须重启 `mirage-panel`（`systemctl restart mirage-panel`）。

### 2.1 生成 TOTP 密钥

```bash
# 推荐：20 字节随机 → 32 位 base32（无填充）；下面的密钥仅为格式示例，勿用
head -c 20 /dev/urandom | base32 | tr -d '='
# 记下密钥并导入手机/密码管理器（或手工输入）；不要把真实密钥贴到聊天/工单
```

### 2.2 写入用户文件

编辑 `/home/Mirage/config/panel-users.yaml`（保持 root:root `0600`），给 `admin` 增加 `totp_secret`：

```yaml
users:
  - username: admin
    password_hash: "<保留现有 argon2id 哈希>"
    totp_secret: "<上一步生成的 base32 密钥>"
```

### 2.3 打开 `auth.totp`

编辑 `/home/Mirage/config/panel.yaml`（root:root `0600`）：

```yaml
auth:
  enabled: true
  file: /home/Mirage/config/panel-users.yaml
  session_ttl: 12h
  cookie_secure: true       # 已启用原生 HTTPS（tls.*）时必须为 true，否则启动失败（78）
  totp: true
```

### 2.4 重启并验证（必须重启）

```bash
systemctl restart mirage-panel
systemctl is-active mirage-panel mirage-kernel
curl -sk https://127.0.0.1:8443/healthz; echo        # 自签证书用 -k；应返回 version/commit
# 浏览器：https://<host>:8443/ → 输入 admin + 密码 + 6 位动态码 → 登录成功
```

- 成功后：设置 → 关于显示「TOTP 已启用」；`GET /api/v1/panel` 返回 `totp_enabled: true`（该字段反映 `auth.totp` 配置，不逐个检查用户是否有密钥；实际是否要求动态码还取决于用户 `totp_secret`）。
- 失败排查：确认 `auth.totp: true` 且 `admin` 有合法 `totp_secret`；动态码字段为 `totp`；手机/服务器时间同步（NTP）；确认 6 位数字与当前窗口；看 `journalctl -u mirage-panel` / `logs/panel.log` 的 `totp failed` 审计。
- 改配置/用户文件后必须重启面板才生效；重启会使现有会话失效，需重新登录。
- **一条命令安装/卸载（第四/五轮）**：一条命令安装未传 `--admin-password` 时会随机生成密码并仅打印一次；TOTP 仍默认关闭，安装完按 §2 配置。**`--uninstall` 默认删除 `/home/Mirage` 全部（含 `config/panel-users.yaml`/TOTP 密钥与 `backup/`）**；如需保留先用 `--uninstall --keep-data`（保留 `config/`、`mihomo/`、`state/` 与 `bin/mihomo`）或手动备份用户文件（TOTP 密钥等同第二因素，按密码保管）。
- 登录后可用 API 验证会话：`GET /api/v1/auth/session`（200 + `authenticated/user/csrf_token`）；登录后的写操作还需要响应中的 `csrf_token` 作为 `X-CSRF-Token`。

## 3. 关闭、重置与轮换

**忘记动态码/手机丢失（单管理员场景）**：没有备用管理员、恢复码或自助找回；只能 SSH 到主机：

```bash
# 临时关闭 TOTP 登录
# 1) 将 /home/Mirage/config/panel.yaml 的 auth.totp 改为 false（或从用户文件移除 totp_secret）
# 2) 重启面板，用密码登录
systemctl restart mirage-panel
# 3) 重新生成密钥/绑定验证器后，把 auth.totp 改回 true 并重启；确认后删除旧密钥记录
```

- 这会暂时降低安全性；请在受信网络操作，完成后立即恢复 TOTP。不要长期保持 `auth.totp: false` 对外暴露。
- **轮换密钥**：生成新 secret → 替换用户 `totp_secret` → 重启 → 用新动态码验证；旧密钥立即失效。
- **关闭 TOTP**：移除 `totp_secret` 和/或设 `auth.totp: false` → 重启；确认登录只需密码；如非必要不建议关闭。
- 以上操作均需保持用户文件 0600；若改坏 YAML/权限，面板会启动失败（看 `journalctl -u mirage-panel` 与 `logs/panel.log`），修正后重启。

## 4. 常见问题

- **动态码总是不对**：确认手机时间已同步（NTP）；TOTP 用 UTC 时间戳，与服务器/手机时区无关；允许 ±1 窗口（约 90 秒）；密钥应为 base32 无填充且与用户文件一致；**请求字段名是 `totp` 而非 `code`**；动态码输入框是选填的——若 TOTP 已启用却留空，会返回 401「TOTP 校验失败」。
- **登录返回 401「用户名或密码错误」**：密码或用户名错；401 不区分用户是否存在，属设计行为；确认 `panel-users.yaml` 的哈希是 argon2id PHC。
- **登录返回 429**：触发限流/锁定（10 次/分钟或连续 5 次失败锁 5 分钟，TOTP 失败也计数）；等待窗口结束再试。重启面板会清空计数，但也会让所有会话失效，不建议作为常规手段。
- **登录后马上 401/403**：401 多为面板重启后内存会话失效或会话过期，重新登录；403 是 CSRF/Origin（非 GET 写操作缺 `X-CSRF-Token` 或反代未透传 `Host`/`X-Forwarded-Proto`），与 TOTP 无关。经 HTTP 访问时 `cookie_secure: true` 的 Cookie 不会生效，请走 HTTPS。
- **面板起不来，日志提示用户文件/配置错误（退出 78）**：`auth.enabled=true` 时必须给出存在的绝对 `auth.file`（0600）；`totp_secret` 必须是合法 base32；YAML 未知字段/重复用户会报错；启用 `tls.*` 时 `cookie_secure` 必须为 true；不会静默降级为无鉴权。看 `journalctl -u mirage-panel -n 50 --no-pager`。
- **这样安全吗**：TOTP 密钥等同于第二因素，按密码同级保护（0600、不进仓库/备份明文扩散）；面板对外使用原生 HTTPS（`tls.*`，D18）或 TLS 反代，保持 `auth.enabled=true`、`cookie_secure=true`；单管理员无多用户/恢复码，请保存好密钥并做好主机 SSH 安全。生产当前 TOTP 为 off，建议按 §2 启用；旧初始密码文件已删除，改密/启用 TOTP 后确认新凭据可登录。

相关：[ops-runbook.md](ops-runbook.md)（改密、重启、审计、凭据轮换）、[runtime-architecture.md](runtime-architecture.md)（鉴权/限流/模块）、[design.md](design.md) §16.10。

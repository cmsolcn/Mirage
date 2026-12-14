# 面板双因素（TOTP）启用指南

> 适用：`mirage serve` 面板（P6 起内置 TOTP，RFC 6238，SHA-1/30s/6 位，±1 窗口）。默认关闭。

## 1. 生成 TOTP 密钥

任选其一：

```bash
# 生成 32 位 base32 密钥（推荐）
head -c 20 /dev/urandom | base32 | tr -d '='

# 或用面板二进制生成用户哈希（密码用；TOTP 密钥仍需单独生成）
/opt/mirage/mirage serve --hash-password
```

## 2. 写入用户文件

`/etc/mirage/panel-users.yaml`（0600，属主为面板运行用户）：

```yaml
users:
  - username: admin
    password_hash: "$argon2id$v=19$m=65536,t=3,p=2$..."
    totp_secret: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
```

注意：`totp_secret` 必须为 base32（无填充），且该用户启用后登录需要输入 6 位动态码。

## 3. 开启面板 TOTP

`/etc/mirage/panel.yaml`：

```yaml
auth:
  enabled: true
  file: /etc/mirage/panel-users.yaml
  session_ttl: 12h
  cookie_secure: true
  totp: true
```

## 4. 重启并验证

```bash
systemctl restart mirage-panel
# 登录接口应返回 totp_required=true（或直接要求 code）
curl -s -X POST http://127.0.0.1:8081/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<密码>"}'
# 带动态码登录
curl -s -X POST http://127.0.0.1:8081/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<密码>","code":"123456"}'
```

浏览器打开面板 → 输入密码与动态码 → 登录成功即启用完成。

## 5. 常见问题

- **动态码总是不对**：确认手机时间已同步（NTP）；服务器与手机时区无关（TOTP 用 UTC 时间戳）。
- **密钥泄露**：立即更换 `totp_secret` 并重启面板，旧会话在 `session_ttl` 后失效（也可重启面板使内存会话全部失效）。
- **忘记动态码**：用另一管理员账号登录后修改该用户；或临时把 `auth.totp` 设为 false 并重启（不推荐长期关闭）。
- 面板默认仅监听 `127.0.0.1`；对外请经 nginx/TLS 反代并保持 `cookie_secure: true`。

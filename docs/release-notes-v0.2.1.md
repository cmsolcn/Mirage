# Mirage v0.2.1 发布说明

发布日期：2026-12-14（annotated tag `v0.2.1`）。本次为面板体验与可运维能力版本，同步器行为不变。

## 亮点

- **界面重做**：参考 Cloudflare Kumo（MIT）的语义 token 与组件规范，重做总览、连接、流量、代理、规则、日志、配置七页；支持明/暗/跟随系统、中英切换、移动端布局与键盘可访问性。
- **每页可操作**：
  - 总览：规则命中 Top5、出口延迟测速；
  - 连接：排序（流量/建立时间）、筛选合计、批量关闭筛选结果；
  - 代理：全组/单节点测速、搜索、按延迟排序；
  - 规则：搜索/过滤/排序、命中统计、规则 Provider 更新、临时启停；
  - 日志：级别过滤、搜索、暂停/继续、清空；
  - 配置：运行时设置（即时生效、不落盘）、FakeIP/DNS 缓存清理、原文编辑 + 校验 + diff + 安全下发 + 审计。
- **稳定性**：内核重启后面板 SSE 自动重连；systemd 单元化（kernel/sync/panel），失败自动重启。

## 升级方式

```bash
# 备份旧二进制
cp /home/Mirage/bin/mirage /home/Mirage/bin/mirage-backup
# 安装 v0.2.1（按你的部署路径）
install -o www -g www -m 0755 dist/mirage-linux-amd64 /home/Mirage/bin/mirage
systemctl restart mirage-panel
```

同步器（`mirage sync`）与配置文件 schema 无变化，无需迁移；`state.json` 兼容。

## 产物

`make release RELVER=0.2.1` 生成（不进仓库）：

- `mirage-linux-amd64` / `mirage-linux-arm64`（默认，无 Xray）
- `mirage-linux-amd64-xray` / `mirage-linux-arm64-xray`（`-tags xray`）
- `SHA256SUMS`

## 已知限制

- 运行时设置仅作用于内核运行态，重启后恢复 live 配置文件；配置下发仍走「L1 + 内核校验 + diff + 原子写 + 回滚」流水线。
- Xray 模式：gRPC 只提供统计与配置校验/应用/重启，连接列表/代理/规则/日志/运行时设置返回 501 并降级提示。
- 24h soak 与 Debian 12 arm64 真机验收仍待目标机回填（不阻塞本版本发布）。

## 验证

- `make check` 全绿；`make web-check` JS gzip ≈56.7KB / CSS ≈8.98KB；vitest 16 passed。
- 生产实例验证：登录/鉴权、SSE、运行时设置 PATCH、缓存清理、规则命中、配置校验 no-op 均通过；截图见 `/home/Mirage/screenshots-2026-12-14/`（真实数据，不入仓库）。

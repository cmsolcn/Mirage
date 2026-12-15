# Mirage v0.2.2 发布说明（历史记录）

> 历史版本状态：**已发布**（2026-12-14，annotated tag `v0.2.2`；截至 2026-12-15 为最新正式 tag）。本文件保留发布时内容；升级示例使用标准 `/opt/mirage` 布局，**当前生产也已回归标准布局（两服务+原生 HTTPS+内置调度），运行 `0.3.4-dev`（`d5a1d23`，第四轮重部署；第三/二轮曾为 `b543ef6`/`3c439d8`）**；旧 `/home/Mirage` 布局（`ec5e061`）已停用归档；v0.3.0 为发布候选（tag 待用户确认）。
> 原始发布状态：**已发布**（2026-12-14，annotated tag `v0.2.2`）。基于 v0.2.1 的界面与运维细节增强版本（P8.7）。

## 亮点

- **Provider 详情**：代理页可查看每个 provider 的节点列表、类型、测速地址、更新时间与延迟历史。
- **连接详情**：连接行点击或「详情」按钮打开抽屉，查看连接 ID、时间、主机/SNI、来源→目标、链路、命中规则、进程与流量/速率。
- **Xray 配置下发页**：Xray 模式下「配置」页可用，应用流程与 mihomo 等价：`xray run -test` 校验 → 原子写 → 重启 xray-core → gRPC 探测 → 失败回滚 → 审计；能力受限项 501 降级。
- **操作进度提示**：配置应用期间分阶段显示校验/写入/重启探测，避免长操作无反馈。
- 同步器与内核安全不变量不变；`make check`、web 预算（JS gzip≈58KB/CSS≈9KB）、vitest 全绿。

## 升级方式

```bash
cp /opt/mirage/mirage /opt/mirage/mirage.bak
install -m 0755 mirage-linux-amd64 /opt/mirage/mirage
systemctl restart mirage-panel
/opt/mirage/mirage version
```

> 历史提示：以上为发布时的标准 `/opt/mirage` 布局示例；现行升级/回滚步骤见 [ops-runbook.md](ops-runbook.md) §4（标准布局两服务 + 原生 HTTPS + 内置调度；旧 `/home/Mirage` 布局已归档；运行中二进制用 `install`/`mv` 原子替换，勿用 `cp` 覆盖；保留回滚备份）。

## 已知限制

- Xray 模式仍无连接列表/代理/规则 API（降级展示），连接/代理/规则页不可用。**（2026-12-15 补充：P9–P13 后 Xray 模式另可用总览/流量/订阅/配置/设置；连接、代理、规则、日志、运行时设置、DNS 查询仍 501 降级；本机与生产当前未启用 Xray，未做真机部署验收。）**
- 24h soak 与 Debian 12 arm64 真机验收待目标机执行后回填。**（截至 2026-12-15 仍未回填；浏览器堆@5000 目标机复测同样待回填。）**
- 配置 apply 期间页面需保持打开（最长约 40s）。

## 完整变更

见 [CHANGELOG.md](../CHANGELOG.md)。

## 相关记录

[v0.2.2 发布清单](release-checklist-v0.2.2.md) · [v0.2.1 发布说明](release-notes-v0.2.1.md) · [v0.3.0 发布说明（候选）](release-notes-v0.3.0.md) · [screenshots/README.md](screenshots/README.md) · [perf-report.md](perf-report.md)

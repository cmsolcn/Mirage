# Mirage v0.2.2 发布说明

> 发布状态：**已发布**（2026-12-14，annotated tag `v0.2.2`）。基于 v0.2.1 的界面与运维细节增强版本（P8.7）。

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

## 已知限制

- Xray 模式仍无连接列表/代理/规则 API（降级展示），连接/代理/规则页不可用。
- 24h soak 与 Debian 12 arm64 真机验收待目标机执行后回填。
- 配置 apply 期间页面需保持打开（最长约 40s）。

## 完整变更

见 [CHANGELOG.md](../CHANGELOG.md)。

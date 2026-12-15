# Mirage v0.2.0 发布说明（统一项目：面板 + 同步器）

> 历史版本状态：**已发布**（2026-12-14，annotated tag `v0.2.0`；首个正式发布版本，`v0.1.0` 未单独发布、内容并入本版本；tag 提交仅含文档收尾，发布产物对应源码 `573df24`）。本文件保留发布时内容；tag 状态已按 2026-12-15 事实修正；旧分阶段截图已随往期截图清理，当前 UI 截图见 [screenshots/README.md](screenshots/README.md)。24h soak、浏览器堆@5000 复测与 Debian 12 arm64 真机验收仍列为发布后验证项（用户已确认先发布再回填；**截至 2026-12-15 仍未回填**，见 [release-checklist-v0.2.0.md](release-checklist-v0.2.0.md)）。
> 后续版本：v0.2.1（界面重做）、v0.2.2（P8.7）已发布；v0.3.0 为发布候选（tag 待用户确认）。当前状态见 [CHANGELOG.md](../CHANGELOG.md)。
> 仓库：<https://github.com/cmsolcn/Mirage> · MIT · Linux + systemd（amd64 / arm64）

Mirage 现在是**一个仓库、一个二进制、两种角色**：`mirage serve` 常驻自研管理面板，`mirage sync` 仍是一次性同步器（systemd timer 周期触发，失败不炸线）。面板不重写协议栈，只通过 mihomo REST/流 与 Xray gRPC 适配内核，前端资源内嵌进二进制。

> 截图说明（2026-12-15）：v0.2.0 发布时的 10 张分阶段截图（含 Xray 沙盒 2 张，真实 Chromium + CDP，1440×1000）已随往期截图清理移除，旧文件不恢复；历史结论保留在本文件与发布清单中。当前 UI 截图（19 张）与索引见 [screenshots/README.md](screenshots/README.md)。

## 亮点

> 数值说明：本节的构建体积（≈42KB）、浏览器堆（2.4MB@500 / 5.2MB@5000）与 RSS（23–41MB）为 2026-12-14 发布时实测（历史）；当前 2026-12-15 数据（JS 75.0KB / CSS 12.6KB、RSS 23.6MB@5k 等）见 [perf-report.md](perf-report.md)。

- **自研低占用面板**：Go 标准库后端 + SolidJS/Vite/uPlot 前端；首屏 JS gzip ≈42KB（预算 120KB），浏览器 JS 堆实测 2.4MB@500 连接 / 5.2MB@5000（预算 25MB）；`connections` 快照单例序列化后 SSE 广播（5k 连接 + 10 客户端峰值 RSS 23–41MB，预算 80MB）。
- **mihomo 全功能**：总览/实时流量/连接（搜索、虚拟表格、单条与批量关闭）/分组切换/测速/provider 更新与健康检查/规则临时启停/日志级别热更；配置编辑（v0.2.0 为 live 原文编辑；P8.6 起补充运行时设置表单）→ L1 + `mihomo -t` → diff → 原子写 → 重载 → 探测 → `last-good` 回滚 + 审计。
- **Xray 适配（`xray` build tag）**：gRPC 统计（inbound/outbound/user 标签聚合、内存、版本）与配置安全下发（`xray run -test` → 原子写 → 重启 → 探测 → 回滚）；无连接列表 API 的能力以 501 明确降级，前端自动收起不可用页签。
- **安全**：argon2id 密码、会话 Cookie（HttpOnly/SameSite）、CSRF token + Origin 双校验、可选 TOTP、登录限流与锁定、审计日志；未启用鉴权时强制提示仅监听本机。
- **同步器不回退**：v0.1 的「失败不炸线」全部保留（未过 `mihomo -t` 不落 live、重载/探测失败回滚、回滚失败 70 + 人工指引、幂等 no-op、确定性渲染）。
- **可发布**：`make release` 一次产出 linux/amd64、linux/arm64 的常规与 xray 变体及 `SHA256SUMS`；CI 覆盖 `make check` + 前端体积门禁 + `-tags xray` 构建。

## 安装（面板）

```bash
git clone https://github.com/cmsolcn/Mirage.git && cd Mirage
make build                       # 或 make build-xray 获取含 Xray 适配的构建
sudo scripts/install.sh --init --non-interactive --url 'https://<面板>/mihomo/<sub-id>'
sudo scripts/install.sh --panel  # 安装 mirage-panel.service 与 /etc/mirage/panel.yaml 模板
# Xray 能力变体（含 gRPC 统计/配置下发）：make build-xray BIN=mirage-xray
sudo scripts/install.sh --xray --panel --enable
```

启用鉴权（推荐，尤其 `listen` 不是 127.0.0.1 时）：

```bash
echo '你的强密码' | sudo /usr/local/bin/mirage serve --hash-password
sudoedit /etc/mirage/users.yaml   # users: [{username, password_hash, totp_secret?}]，chmod 0600
sudoedit /etc/mirage/panel.yaml   # auth.enabled: true; auth.file: /etc/mirage/users.yaml
sudo systemctl restart mirage-panel
```

同步器安装与 `init/sync/status/rollback` 用法见 [README](../README.md) 与 [v0.1.0 说明](release-notes-v0.1.0.md)。

## 产物与校验

`make release` 输出到 `dist/`（不入库）：

| 产物 | 用途 |
|---|---|
| `mirage-linux-amd64` / `mirage-linux-arm64` | 同步器 + 面板（mihomo 模式） |
| `mirage-linux-amd64-xray` / `-arm64-xray` | 追加 Xray gRPC 适配 |

```bash
sha256sum -c dist/SHA256SUMS
./dist/mirage-linux-amd64 version   # mirage 0.2.0 (...)
```

## 已知限制

- **版本与 tag**（2026-12-15 按最终事实修正）：`v0.1.0` 未单独发布、未创建 tag，其同步器内容随本版本一并交付；`v0.2.0` 已于 2026-12-14 创建 annotated tag 并推送（发布产物对应源码 `573df24`）。后续 v0.2.1、v0.2.2 已发布；v0.3.0 为发布候选（tag 待用户确认）。
- 24h soak 需在目标机执行；开发机已完成 120–300s soak（无泄漏趋势）与浏览器 JS 堆实测（2.4 MiB@500 / 5.2 MiB@5000，为发布时开发机数据）。**截至 2026-12-15，24h soak、浏览器堆@5000 目标机复测与 Debian 12 arm64 真机验收仍未回填。**
- Xray 面板统计要求核心配置开启 `policy.system.stats*`（v26.11.9 实测默认关闭）；未开启时流量恒为 0。
- Xray 无连接列表 API：连接/代理/规则视图在 Xray 模式下不可用（501 降级的预期行为）。
- `mihomo -t` 在缺 geodata 的受限网络下会尝试联网下载；请预置 `Country.mmdb`/`geoip.metadb`。

## 验证

```bash
make check        # build/vet/test/gofmt（含 -tags xray 构建）
make web-check    # 前端类型/构建 + 首屏体积预算
make perf         # 5k 连接延迟/RSS/SSE/CPU 冒烟
bash -n scripts/install.sh scripts/e2e-real.sh
```

详细证据见 [docs/plan.md §11.5](plan.md) 与 [docs/perf-report.md](perf-report.md)。

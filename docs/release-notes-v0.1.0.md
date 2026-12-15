# Mirage v0.1.0 发布说明（历史记录）

> 历史版本状态：**未单独发布**（2026-12-15 核对）。`v0.1.0` 最终**未创建 tag**；本文是 2026-12-04 发布候选时的内容与验证记录，其同步器能力随首个正式发布版本 [v0.2.0](release-notes-v0.2.0.md)（2026-12-14，annotated tag `v0.2.0`）一并交付。
> 阅读提示：本文保留历史事实与当时路径（`/etc/mirage`、`/var/lib/mirage`）；**当前生产为标准布局、运行 `0.3.4-dev`（`d5a1d23`，2026-12-15 第四轮重部署；此前 b543ef6/3c439d8 为第三/二轮）**，旧 `/home/Mirage` 布局（`ec5e061`）已停用归档；最新正式 tag 为 `v0.2.2`，v0.3.0 为发布候选。当前状态见 [CHANGELOG.md](../CHANGELOG.md)、[design.md](design.md) §16.20 与 [release-notes-v0.2.0.md](release-notes-v0.2.0.md)。
> 仓库：<https://github.com/cmsolcn/Mirage>

Mirage 把 **3x-ui 订阅**安全地同步成本机 **mihomo 配置**：拉取 → overlay 合并 → 节点补丁 → 本地检查 → `mihomo -t` 内核校验 → 原子写入 → 热重载 → 探测 → 失败自动回滚。它是一个 oneshot CLI，由 systemd timer 周期触发，不常驻、不监听端口。

## 亮点

- **失败不炸线**：未通过 `mihomo -t` 的配置绝不落 live；重载/探测失败自动回滚 `last-good`；回滚失败以 70 退出并给出人工恢复指引。
- **幂等与确定性**：相同候选配置为 no-op（sha256 + controller 健康判定）；同输入两次渲染字节一致（yaml.v3、2 空格、稳定键序）。
- **订阅跟随**：3x-ui 输出按 `map[string]any` 透传，新字段不丢；overlay 深合并运行配置；`prepend-/append-` 指令与 `*`/`$ALL`/空数组占位自动生成默认分组。
- **Reality 适配**：节点 patch 引擎按名称/协议/端口等匹配并补齐字段（如 `flow`、`reality-opts.support-x25519mlkem768`、`udp`），字段齐全时 `patches.yaml` 可留空。
- **可运维**：`init` 生成三份输入模板与随机 controller secret；`status` 人类/JSON 输出；`rollback` 一键恢复；systemd 加固样例；退出码矩阵可按 unit 判定。
- **零常驻**：单个静态二进制（`CGO_ENABLED=0`），唯一第三方依赖 `gopkg.in/yaml.v3`。

## 安装

要求：Linux + systemd，root；mihomo ≥ v1.19（`mihomo -t` 与 `PUT /configs` 可用）。

```bash
git clone https://github.com/cmsolcn/Mirage.git Mirage && cd Mirage
make build                    # 或 make build VERSION=0.1.0

sudo scripts/install.sh \
  --init --non-interactive --url 'https://<面板>/mihomo/<sub-id>'
sudo scripts/install.sh --enable
```

`--init` 会生成 `/etc/mirage/{sources,overlay,patches}.yaml`（0600）并在 `/usr/local/bin/mirage` 创建命令入口；`--enable` 启用 30 分钟同步 timer。详细步骤、配置说明与故障排查见 [README](../README.md)。

## 验证状态（2026-12-04）

- `make check`：`go build`/`go vet`/`go test ./...`（12 包）/`gofmt` 全绿；`go test -race ./...` 全绿。
- 假环境全链路：`install.sh --init` → `sync --no-reload` → 真实 mihomo 启动 → 完整 sync（reloaded）→ 二次 no-op → `status` → `rollback`（mount namespace + stub systemd，沙箱关闭 TUN）。
- 错误码矩阵：sync/status/rollback 共 18 项 PASS（假面板 + 真实 mihomo v1.19.34）。
- `scripts/e2e-real.sh` 沙箱 13/13 PASS；systemd-analyze verify 通过；`linux/amd64`、`linux/arm64` 静态交叉构建通过。
- 发布 gate 逐项状态见 [release-checklist.md](release-checklist.md)（历史记录；v0.1.0 未单独发布）。

## 已知限制

- **POC-4 TUN 真机冒烟、真机安装 → 重启 → timer、POC-5 故障演练尚未执行**：目标 VPS 为 Debian 12 arm64，由用户运行 `scripts/e2e-real.sh` 后回填；因此本版本当时未打 tag。**最终结果（2026-12-15）：v0.1.0 未单独发布，未创建 tag；真机验收与发布项随 v0.2.0 统一项目一并处理（v0.2.x 仍将 24h soak、真机验收列为发布后回填，截至 2026-12-15 仍未完成）。**
- 规则含 `GEOIP` 但缺少 geodata（`Country.mmdb`/`geoip.metadb`）时，`mihomo -t` 会尝试联网下载；离线环境请预置 geodata 或删除 GEOIP 规则（见 README）。
- 同步周期 v0.1 固定 30 分钟；`Profile-Update-Interval` 自适应在 v0.2 规划。
- 不内置 Web UI：需要时可用 mihomo 的 `external-ui` 挂载 metacubexd 等静态面板。
- 单面板、单订阅；不做多面板编排与订阅转换（见 design §2.2 非目标）。

## 升级与回滚

- 覆盖安装 `scripts/install.sh` 即可（幂等，保留配置）；卸载 `sudo scripts/install.sh --uninstall`（保留 `/etc/mirage` 与 `/var/lib/mirage`）。
- 配置回滚使用 `sudo mirage rollback`（恢复 `last-good.yaml` 并热重载）。

## 后续规划

v0.2：`Profile-Update-Interval` 自适应、`include` 正则自动分组、多面板/多订阅；v0.3：订阅转换、对外指标。详见 [plan.md](plan.md) backlog。

> 历史规划说明：v0.2 实际转向「面板 + 同步器」统一项目（见 [v0.2.0 发布说明](release-notes-v0.2.0.md) 与 [CHANGELOG.md](../CHANGELOG.md)）；`Profile-Update-Interval` 已用于订阅档案间隔同步（`interval_hours`，2026-12-15 补齐），同步器周期仍为 30 分钟固定调度。

## 许可

[MIT](../LICENSE)，Copyright (c) 2026 cmsolcn。

# Mirage

[![CI](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml/badge.svg)](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml)

把 **3x-ui 订阅**安全地同步成本机 **mihomo 配置**的编排器。

> 状态：**v0.1.0 候选**（M0–M8 功能完成；本地测试、假环境全链路与错误码矩阵已验证），待目标 VPS（Debian 12 arm64）真机验收后打 `v0.1.0` tag。
> **2026-12-14 起进入阶段二（v0.2，开发中）**：Mirage 重构为「**面板 + 同步器**」统一项目，新增 `mirage serve` 自研轻量面板（mihomo + Xray），不再依赖 metacubexd。
> 阶段二进度：**P4 进行中**（Xray gRPC 统计与降级面板已接入：`mirage serve` + `core.kind=xray`；Xray 配置下发/重启待 P4.2；mihomo 侧 P1–P3 已闭环；JS 35.7KB gzip）。
> 仓库：<https://github.com/cmsolcn/Mirage>；设计事实来源见 [docs/design.md](docs/design.md)，开发计划与发布 gate 见 [docs/plan.md](docs/plan.md)，面板调研记录见 [docs/panel-v2-proposal.md](docs/panel-v2-proposal.md)。

**同步器** `mirage sync` 是 oneshot CLI，由 systemd timer 周期触发，固定流水线：

```
3x-ui 订阅 → overlay 深合并 → 节点补丁 → 本地 L1 校验 → mihomo -t 内核校验
          → 原子写入 → controller 热重载 → 探测 → 失败自动回滚 last-good
```

它**不重写**订阅转换器、内核协议栈与节点协议生成。
节点协议与订阅生成交给 3x-ui，TUN/DNS/分流交给 mihomo；同步器只补"安全下发"这一层。

**阶段二（v0.2，开发中）**：新增 `mirage serve` 自研面板——SolidJS 轻量前端 + Go 单二进制、内嵌静态资源、SSE 单上游流、低内存预算；支持 mihomo 与 Xray。面板与同步器共享模型/校验/状态，**不再依赖 metacubexd/zashboard**。架构与里程碑见 [docs/design.md §16](docs/design.md)、[docs/plan.md §11](docs/plan.md)。

## 核心保障

- **失败不炸线**：未通过 `mihomo -t` 的配置绝不落到 live 路径；重载/探测失败自动回滚 `last-good`；回滚也失败时退出码 70 并要求人工介入。
- **幂等**：同输入两次渲染字节一致（sha256 相同且 controller 健康时为 no-op，不重载、不更新 last-good）。
- **跟随上游**：订阅输出原样透传，字段缺失才用 `patches.yaml` 补齐（Reality 等）。
- **sync 零常驻**：`sync/init/status/rollback` 不监听端口、不建数据库、不开守护循环；常驻仅来自可选的阶段二面板进程。

## 环境要求

- Linux + systemd（amd64 / arm64）。目标 VPS：**Debian 12 arm64**（用户确认）；开发与假环境验收：Debian 13 amd64；
- root 安装；
- Go 1.24+（**仅从源码构建时需要**；发布二进制无运行时依赖）；
- [mihomo](https://github.com/MetaCubeX/mihomo)（`mihomo -t` 与 `PUT /configs` 可用，建议 ≥ v1.19）；
- 3x-ui 面板与订阅地址（`/mihomo/<sub-id>`，需在面板开启 Clash 订阅）。

## 安装（从源码）

```bash
git clone https://github.com/cmsolcn/Mirage.git Mirage && cd Mirage
make build                      # 生成静态二进制 ./mirage
sudo scripts/install.sh --init --url 'https://panel.example.com:2096/mihomo/SUBID' --enable
```

`install.sh` 会：安装二进制到 `/opt/mirage/mirage` 并创建 `/usr/local/bin/mirage` 软链；创建 `/etc/mirage`(0700)、`/var/lib/mirage`(0700)、`/etc/mihomo`(0750)；安装 `mirage-sync.service`/`.timer`；（未用 `--init` 时）放置 `deploy/patches.example.yaml`；`--init` 由 `mirage init` 生成三个输入文件（0600）；`--enable` 启用 timer（也可稍后手动 `systemctl enable --now mirage-sync.timer`）。

`mirage init` 生成的 `sources.yaml` 默认 `mihomo.config_path=/etc/mihomo/config.yaml`、`state.dir=/var/lib/mirage`；
`overlay.yaml` 默认 `mixed-port: 7890`、`external-controller: 127.0.0.1:9090` 与随机 `secret`。

### Debian 12 arm64 提示

- mihomo 选择 `mihomo-linux-arm64-compatible` 发布包（≥ v1.19），放到 `/usr/local/bin/mihomo` 并 `chmod +x`；
- TUN 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `/dev/net/tun`，见 [deploy/mihomo.service.example](deploy/mihomo.service.example)；
- 精简系统先装常用工具（`apt-get install -y curl ca-certificates make tar`），`scripts/e2e-real.sh` 需要 `curl` 与 `make`；
- 规则含 `GEOIP` 时依赖 geodata（`Country.mmdb`/`geoip.metadb`）：在线环境首次运行会自动下载，离线请预置，或先删除 GEOIP 规则；
- 同步周期固定 30 分钟；timer 在开机 45s 后首次触发（`Persistent=true` 会补跑错过的触发）。

**手动安装**（不用脚本）：

1. `sudo install -D -m 0755 ./mirage /opt/mirage/mirage`
2. `sudo ln -sfn /opt/mirage/mirage /usr/local/bin/mirage`（创建命令入口）
3. `sudo mkdir -p /etc/mirage && sudo chmod 700 /etc/mirage`，然后 `sudo mirage init --url ...`
4. `sudo install -m 0644 deploy/mirage-sync.service deploy/mirage-sync.timer /etc/systemd/system/`，`sudo systemctl daemon-reload`
5. 按 [deploy/mihomo.service.example](deploy/mihomo.service.example) 配置 mihomo 的 systemd unit（TUN 需 `CAP_NET_ADMIN`/`DeviceAllow=/dev/net/tun`）。

## 快速开始

```bash
# 1. 检查输入（注意 sources.yaml 权限 0600，不要提交到版本库）
sudo vi /etc/mirage/sources.yaml   /etc/mirage/overlay.yaml

# 2. 预览合并后的候选配置：不写 live、不重载
mirage sync --dir /etc/mirage --dry-run

# 3. 首次写入 + mihomo 启动（mihomo unit 的 ExecStartPre 也会做这一步）
sudo systemctl start mihomo
sudo mirage sync --dir /etc/mirage

# 4. 查看状态；开启 30 分钟定时同步
mirage status --dir /etc/mirage
sudo systemctl enable --now mirage-sync.timer
```

## 配置说明

`/etc/mirage/` 下三个文件（均由 `mirage init` 生成，`0600`）：

| 文件 | 作用 | 关键点 |
|---|---|---|
| `sources.yaml` | 订阅来源与运行时设置 | 严格 schema；支持 `url` 或 `panel_url`+`sub_id`；`http` 仅回环地址或显式 `allow_insecure_http` |
| `overlay.yaml` | 覆盖层（运行配置/分组/规则） | map 递归合并、数组整体替换；禁止写 `proxies`/`proxy-providers`；支持 `prepend-rules`/`append-rules` 等指令；`"*"`/`$ALL`/`[]` 占位展开全部节点 |
| `patches.yaml` | 节点字段补丁（可选） | `match`（点路径 + 正则/精确值，AND）+ `set`/`delete`；`3x-ui` 输出齐全时可留空 |

- **mihomo 工作目录**：live config 必须位于 `mihomo -d <dir>` 目录内（默认 `/etc/mihomo/config.yaml`），否则 `PUT /configs` 会因 SAFE_PATHS 拒绝。
- **`overlay.yaml` 至少要包含** `mixed-port`、`external-controller`、`secret`（Mirage 靠它们重载/探测）以及 `tun`/`dns`/分组等运行配置。
- 示例见 [deploy/sources.example.yaml](deploy/sources.example.yaml)、[deploy/overlay.example.yaml](deploy/overlay.example.yaml)、[deploy/patches.example.yaml](deploy/patches.example.yaml)。

## 日常运维

| 命令 | 用途 |
|---|---|
| `mirage sync --dir /etc/mirage` | 手动同步（timer 调用的同一条命令） |
| `mirage sync --dry-run [--output FILE]` | 预览候选配置，不写 live、不重载 |
| `mirage sync --no-reload` | 只写 live 不重载（适合 mihomo 停止/首装；成功会置 `reload_pending`） |
| `mirage sync --force` | 跳过 no-op，强制校验+重载 |
| `mirage status [--json]` | 最近状态、controller 在线情况、订阅节点数 |
| `mirage rollback` | 手工恢复 `last-good` 并重载 |
| `journalctl -u mirage-sync.service` | 查看同步日志（固定摘要行 `sync ok: N proxies, sha=…, reloaded`） |

退出码：`0` 成功/no-op；`64` 参数错误；`65` 本地输入错误；`69` 订阅源不可用；`70` 内部错误或回滚失败（需人工）；`71` 环境问题（如找不到 mihomo）；`74` 本地读写失败；`75` 临时失败/已回滚（systemd 视为成功）；`78` 候选配置被校验拒绝、live 未改动。

## 故障排查

| 现象 | 处理 |
|---|---|
| 退出 69 / 401、403 | 检查 `sub-id` 是否有效、面板是否开启 Clash 订阅；不要与手机复用同一 sub（HWID 超限可能返回"能连但不可用"的配置） |
| 退出 75，日志"controller 不可达" | 确认 mihomo 在跑、`external-controller` 地址与 `overlay.yaml` 一致、`secret` 正确；live 已被回滚到 last-good |
| 退出 78，日志含 `test failed` | 候选配置被 `mihomo -t` 拒绝；按日志修正 overlay/patches；live 未改动 |
| `mihomo -t` 超时，日志含 `Can't find MMDB, start download` | 规则含 `GEOIP` 但缺少 geodata，mihomo 正尝试联网下载：在 mihomo `-d` 目录放置 `Country.mmdb`/`geoip.metadb`（或 `--geodata` 给 `scripts/e2e-real.sh`），离线环境可删掉 GEOIP 规则 |
| 退出 71 | 找不到 mihomo：设置 `mihomo.binary` 或 `--mihomo /usr/local/bin/mihomo` |
| 日志"属组 mihomo 不存在" | 未安装 mihomo 的用户/组，属组设置被跳过；可创建组或忽略（文件仍为 0640） |
| 退出 70，日志"回滚失败，需要人工介入" | 按日志提示：`mirage status`、检查 `/var/lib/mirage/last-good.yaml`，必要时手工恢复 live 后 `systemctl restart mihomo` |
| TUN 不生效 | mihomo unit 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW`（或 root）与 `DeviceAllow=/dev/net/tun`；示例见 `deploy/mihomo.service.example` |

## 安全

- `sources.yaml` 含 sub-id，`overlay.yaml` 含 controller `secret`：权限 0600、目录 0700，不要提交到版本库。
- 日志与错误信息对 URL/sub-id 做脱敏，`state.json` 不保存 secret。
- 建议为服务端单独创建 3x-ui client/sub，不与手机等设备复用。

## 卸载

```bash
sudo systemctl disable --now mirage-sync.timer mihomo.service
sudo scripts/install.sh --uninstall      # 删除 units 与 /opt/mirage 二进制；保留配置与状态
# 如不再需要：sudo rm -rf /etc/mirage /var/lib/mirage
```

## 开发与测试

```bash
make check     # build + vet + test + gofmt，提交前必须全绿
make build     # 生成 ./mirage（-ldflags 注入 version/commit/date）
scripts/e2e-real.sh --url '<订阅URL>' --mihomo /path/to/mihomo   # 手动真机 E2E
```

测试只用合成数据与 `httptest`/stub 二进制，不访问真实面板、不启动真实 mihomo、不写 `/etc`（见 [AGENTS.md](AGENTS.md)）。
发布清单与真机验收步骤见 [docs/release-checklist.md](docs/release-checklist.md)。

## 反馈与贡献

- Bug/需求：GitHub Issues <https://github.com/cmsolcn/Mirage/issues>
- 提交前请阅读 [AGENTS.md](AGENTS.md)（协作公约，含 CI 与安全红线），并保证 `make check` 全绿。

## 许可证

本项目采用 [MIT License](LICENSE)，Copyright (c) 2026 [cmsolcn](https://github.com/cmsolcn)。

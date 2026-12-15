# v0.1.0 发布清单（M8，历史记录）

> **历史版本状态（2026-12-15 核对）**：**v0.1.0 未单独发布**，未创建 tag；本清单保留 2026-12-04 的本地验收与当时待办。发布 gate 中依赖真机的项未作为 v0.1.0 单独闭环，相关同步器能力随首个正式发布版本 [v0.2.0](release-notes-v0.2.0.md)（2026-12-14）一并交付；v0.2.0/0.2.1/0.2.2 的发布后真机与 soak 回填截至 2026-12-15 仍未完成。当前状态见 [CHANGELOG.md](../CHANGELOG.md) 与 [release-checklist-v0.2.2.md](release-checklist-v0.2.2.md)。
> 对照 [design.md](design.md) §7 的发布 gate 与 [plan.md](plan.md) §7.2（v0.1.0 发布 Gate）。
> 状态：✅ 已满足（本地可验证） / ⏳ 待用户环境或确认 / ❌ 未开始。以下状态行为 2026-12-04 当时记录，带「最终」字样的是 2026-12-15 补充的历史标注。
> 目标 VPS：**Debian 12 arm64**（用户 2026-12-04 确认，由用户执行真机验收）；仓库：`cmsolcn/mirage`（MIT）。

## Gate 对照

| # | Gate 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| 1 | `make check` 全绿（build/vet/test/gofmt） | ✅ | 12 个包测试通过；`gofmt -l` 空；`go test -race ./...` 通过；linux/amd64 与 linux/arm64 静态交叉构建成功（2026-12-04）；覆盖率基线：app 81.0%、cli 74.9%、config 88.0%、deploy 86.8%、fetch 87.5%、fsutil 71.4%、log 100%、merge 85.4%、model 86.7%、patch 84.8%、state 74.0%、validate 91.6%（`cmd/mirage` 与 `version` 为入口/常量，0%）；干净 clone 复验通过（`git clone` 后 `make check` 12 包全绿，2026-12-04）；arm64 构建产物在 `qemu-user-static 10.0.13` 下完成 `version/--help/init/sync --dry-run(L1)/status --json/rollback(71)` 冒烟（仅验证用户态二进制，TUN/内核路径仍待真机） |
| 2 | `init` + `sync` 假环境全链路 | ✅ | app/cli 单测（假面板+假 controller+stub mihomo）+ `scripts/e2e-real.sh` 沙箱运行（假面板 + 真实 mihomo v1.19.34）13/13 PASS + 错误码矩阵 18/18 PASS |
| 3 | 真机安装 → 首次同步 → 重启 → timer 连续 ≥2 次成功 | ⏳ 当时待用户执行；**最终未作为 v0.1.0 单独闭环** | 目标 VPS **Debian 12 arm64**（2026-12-04 确认）；用户自行运行 `scripts/e2e-real.sh --url ... --mihomo ...`（或按 README 安装）；`install.sh` 全流程已在 mount namespace + stub `systemctl` 沙箱验证（首装 `--init` 生成 3 个 0600 输入、幂等、`--enable`、`--uninstall` 保留配置，2026-12-04），真实 systemd/重启/timer 仍待 VPS；arm64 二进制已做 qemu 用户态冒烟（见 Gate 1） |
| 4 | 故障演练（design §12.6）全过 | ✅ 沙箱 / ⏳ 真机 | 沙箱内已验证：面板不可达 → 75 且 live 不变；`--no-reload` 失败 → 0 保留 live；坏 YAML → 69；`mihomo -t` 拒绝 → 78 且 live 不变；重载错误端口 → 回滚 75（单测覆盖）；凭据扫描通过；错误码矩阵 18/18 PASS（见下）。POC-5 真机演练待用户环境 |
| 5 | `systemd-analyze verify` 通过 | ✅ | 复制 units 到临时目录并把 `ExecStart` 指向现有二进制后 `verify exit=0`（直接对 `deploy/` 原文校验会因 `/opt/mirage/mirage` 尚未安装而告警） |
| 6 | 日志/`state.json`/`ps` 无凭据泄露 | ✅ 代码/沙箱/历史/验收实例 / ⏳ 真机 | 日志脱敏单测 + 冒烟脚本 `grep secret` 通过；`git log -p --all` 全量扫描真实 IP/UUID/pbk/sub-id 无命中；仓库未跟踪 `sources.yaml`/`overlay.yaml`/`patches.yaml`；验收实例运行时检查（2026-12-04）：`state.json` 只含 controller 地址/版本、sha256 与订阅摘要，无 secret/订阅 URL；`ps` 中 mihomo 参数仅 `-d` 目录、mirage 无凭据参数；凭据仅出现在预期的输入/候选/live/last-good 文件且权限 0600/0640，mihomo 日志无命中（见下节）；真机 `ps`/journal 检查待安装后执行 |
| 7 | README 能让陌生用户装好并覆盖常见错误码 | ✅ 初稿 | [README.md](../README.md)、[deploy/](../deploy/) 示例、退出码与故障排查表 |
| 8 | CHANGELOG / LICENSE / 版本号 / tag 就绪 | ✅ 文档 / ⏳ tag → **最终未打 v0.1.0 tag** | [CHANGELOG.md](../CHANGELOG.md) ✅；[LICENSE](../LICENSE) 为 **MIT**（2026-12-04 用户确认）✅；版本仍 `0.1.0-dev`，`v0.1.0` tag 当时待真机验收通过后打；**最终 v0.1.0 未单独发布，内容并入 v0.2.0（2026-12-14）** |
| 9 | 用户确认可上传 GitHub | ✅ | 2026-12-04 用户确认：面板验收通过、owner=`cmsolcn`、Go module path=`github.com/cmsolcn/mirage`（已全仓库替换）、LICENSE=MIT；仓库 `cmsolcn/Mirage` 已创建（public），本地已配置 remote origin 并合并其 initial commit，**仅剩 `git push` 需用户凭据**（本环境无 gh/token）。**后续（2026-12-04）：已完成推送并通过 CI；随后进入阶段二统一重构** |

## 沙箱验证环境与限制（2026-12-04）

- 环境：Debian 13 trixie / amd64；Go 1.24.4；mihomo v1.19.34（compatible 构建）；假面板 + 假 controller 由脚本/`httptest` 提供。
- 错误码矩阵（`sync`/`status`/`rollback`，真实二进制 + 真实 mihomo，18 项全 PASS）：
  - `--no-reload` 有效 → 0 且 `reload_pending=true`；`--no-reload` 坏 YAML 且 live 存在 → 0、live 不变；live 缺失 → 69。
  - 正常模式坏 YAML → 69 且 live 不变；上游 404 → 69；上游 500 → 75。
  - `--dry-run` 且 mihomo 缺失 → 0 + L1 降级警告；`--output` 未配 `--dry-run` → 64。
  - `status` 坏 `state.json` → 71；`rollback` 无 last-good → 71；正常模式 controller 不可达（首装）→ 70（回滚失败需人工介入，符合 §8.2）；锁占用 → 75。
- **geodata 限制**：若候选规则含 `GEOIP` 且 mihomo `-d` 目录没有 `Country.mmdb`/`geoip.metadb`，`mihomo -t` 会尝试联网下载（GitHub），本开发机网络受限导致 10s 校验超时（`Can't find MMDB, start download`）。因此沙箱矩阵把 `GEOIP` 换成 `IP-CIDR` 规则；`scripts/e2e-real.sh` 已支持 `--geodata <文件>` 预置、自动探测并复制，找不到时自动降级替换规则并提示。真实 VPS 上应预置 geodata 或允许首次下载后再跑完整链路。
- 假环境全链路（2026-12-04）：`unshare -m` 挂载命名空间 + stub `systemctl` 下，用 `scripts/install.sh --init` 生成的配置与安装后的 `/usr/local/bin/mirage` 命令入口，跑通 `sync --no-reload`（首装 0640）→ 启动真实 mihomo v1.19.34 → 完整 `sync`（`reloaded`）→ 二次 `sync`（`no-op`）→ `status` → `rollback`（恢复 last-good 并重载）→ controller 确认 mixed-port/TUN 生效状态；沙箱仅关闭 TUN、GEOIP 换 IP-CIDR 以隔离宿主网络，结束后宿主无残留接口/units/软链。
- install.sh 沙箱验证：`unshare -m` 私有挂载命名空间 + stub `systemctl`（不触碰宿主 systemd），验证首装/`--init`/幂等/`--enable`/`--uninstall` 全流程通过；期间发现并修复 `--init` 与示例播种冲突（见 [CHANGELOG](../CHANGELOG.md) Fixed）。 同时验证 `MIRAGE_BIN_DIR` 下的 `/usr/local/bin/mirage` 软链创建与 uninstall 清理（不触碰宿主 PATH）。
- 以上均**不替代**真机安装/重启/timer/POC-4 TUN 验收，后者仍待用户环境。

## 本地验收实例（2026-12-04，等待用户反馈）

为让用户通过 Web 面板做验收，在开发机临时启动过验收实例（目录 `/tmp/mirage-accept`，全部在仓库外，未提交任何密钥）：

- 输入：真实订阅（1 个节点）；overlay：TUN 关闭、`external-controller: 0.0.0.0:9090`、随机 32 hex secret；mihomo v1.19.34。
- 流程：`mirage sync --no-reload` 首次写入 live → `mihomo -d ...` 启动 → 完整 `mirage sync` 热重载成功。
- 证据：`mirage status` → `last_result=ok`、controller online (v1.19.34)、reload pending no；metacubexd `/ui/` HTTP 200（5287B，manifest 200）；`mirage status --json` schema 1 输出正常；经 mixed-port 访问 `https://www.gstatic.com/generate_204` → 204（约 0.6s）；日志出现 `sync ok: 1 proxies, sha=4d0fcc3a, reloaded`，重复执行出现 `no-op`，`--no-reload` 路径日志复验；controller API 复核 `/configs`、`/connections` 200 且真实节点延迟测试返回 `{"delay":128}`。
- 限制：同"沙箱验证环境与限制"（本机无 geodata → GEOIP 规则改为 IP-CIDR；TUN 关闭，POC-4 仍需目标 VPS）。
- 结论：用户 2026-12-04 反馈**面板验收通过**；真机安装/重启/timer/POC-4/POC-5 仍待用户 VPS（Debian 12 arm64）。

## 发布前步骤

> 以下为 2026-12-04 当时记录；后续实际情况：仓库已推送（2026-12-04），v0.1.0 最终未打 tag，改为 v0.2.0 发布（2026-12-14）。

已完成（2026-12-04）：

- ✅ Go module path 已替换为 `github.com/cmsolcn/mirage`（`go.mod`、Makefile、全部 import 与文档）；
- ✅ 添加 MIT `LICENSE`；
- ✅ 添加 GitHub Actions CI（`.github/workflows/ci.yml`：Go 1.24 `make check` + linux/arm64 交叉构建）；
- ✅ README 更新仓库地址、目标平台（Debian 12 arm64）、许可证、Debian 12 arm64 提示与反馈入口；
- ✅ 准备 GitHub Release 正文草稿：[release-notes-v0.1.0.md](release-notes-v0.1.0.md)（最终作为历史记录保留，未用于 v0.1.0 发布）；
- ✅ `docs/design.md §2.3/§12.5/§12.7/§14`、`AGENTS.md §10`、`docs/plan.md §7.2` 按用户确认更新。

待用户执行（创建 GitHub 仓库并推送；**历史记录，2026-12-04 已完成推送**）：

```bash
# GitHub 仓库 cmsolcn/Mirage 已存在（public，仅 GitHub 自动生成的 Initial commit/LICENSE）；
# 本地已 fetch 并合并该 initial commit（LICENSE blob 完全一致，无冲突），现在只需推送：
git remote add origin https://github.com/cmsolcn/Mirage.git   # 默认已在本仓库配置（2026-12-04）
git push -u origin main
```

真机验收通过后打 tag（再推送）——**历史计划；最终 v0.1.0 未单独打 tag**：

```bash
make build VERSION=0.1.0
./mirage version
git tag -a v0.1.0 -m 'Mirage v0.1.0'
git push origin v0.1.0
# 在 GitHub Releases 用 docs/release-notes-v0.1.0.md 作为正文
```

最终检查：

```bash
make check && bash -n scripts/install.sh scripts/e2e-real.sh
# 干净 clone 复验（确认仓库中没有漏提交的 fixture/文件，GitHub Actions 才能通过）：
git clone . /tmp/mirage-cleanroom && (cd /tmp/mirage-cleanroom && make check)
grep -rn 'OWNER' --include='*.go' --include='go.mod' . || true   # 应为空
```

## 运行时凭据检查（验收实例，2026-12-04）

实例：`/tmp/mirage-accept`（真实订阅 + 真实 mihomo v1.19.34 + metacubexd 面板，仅用于验收）。

- `state/state.json`：字段仅 `schema/last_attempt_at/last_success_at/last_result/last_config_sha256/last_good_sha256/reload_pending/source/controller/mihomo`；`source` 仅 HTTP 状态、订阅套餐摘要、节点数；无 secret、无订阅 URL。
- `ps`：`mihomo -d /tmp/mirage-accept/home`；无过滤器/凭据参数。
- 凭据（订阅 URL 关键段 + controller secret）仅在预期文件出现：`input/sources.yaml`（0600）、`input/overlay.yaml`（0600，含 secret）、`candidate.yaml`（0600）、`home/config.yaml`（0640，live）、`state/last-good.yaml`（0600）、`secret.txt`（0600）；`mihomo.log` 与 `state.json` 无命中。
- 结论：运行时不打印/不落盘凭据到日志或状态文件；配置类文件权限符合 design §6.1。

## 真机验收记录（待填，历史）

> 截至 2026-12-15，本节仍无目标机回填；v0.1.0 未单独发布，相关项随 v0.2.x 发布后验证继续挂起（见 [release-checklist-v0.2.0.md](release-checklist-v0.2.0.md)、[release-checklist-v0.2.2.md](release-checklist-v0.2.2.md)）。

- 目标 VPS：发行版 / 架构 / mihomo 版本：**Debian 12 arm64**（2026-12-04 确认）；mihomo 版本待用户回填
- 首次安装与首次同步结果：待执行
- 重启后 `ExecStartPre` 路径：待执行
- timer 连续 2 次同步结果：待执行
- 故障演练结果：待执行
- 结论回填位置：本文件 + `docs/design.md §12.5/§12.7`

## 自动轮次结束状态（2026-12-04，Round 16/16；历史）

> 以下为 2026-12-04 当时的最终状态，保留作为历史记录；后续已进入阶段二并发布 v0.2.0–v0.2.2，v0.1.0 最终未单独发布。

本地可验证项已全部完成；以下为当时的最终状态与剩余外部动作。

- 本地历史：按用户要求（2026-12-04）**已压缩为单一初始提交**（此前 40 个提交全部丢弃），工作区干净、无 tag。
- 验证（2026-12-04）：`make check` exit 0（12 包全绿）；`git clone` 干净副本 `make check` exit 0（12 包全绿）；文档相对链接/围栏检查通过；`git log -p --all` 真实凭据模式 0 命中；arm64 构建产物 qemu-user 冒烟通过；验收实例 controller/UI 200。
- 首次推送 GitHub 后 CI 曾失败于 `internal/fsutil` 的 `TestCommitMissingGroupWarns`（CI runner 非 root，属组警告顺序问题）；已修复为"先查属组是否存在，不存在则优先提示"。
- 剩余外部动作（按顺序）：
  1. **推送** ✅ 已完成（2026-12-04，SSH deploy key；历史压缩为单一提交后强制更新远端 `main`）。
  2. **CI** ✅ 通过（GitHub Actions run `47331311424`：`make check` 12 包全绿 + linux/arm64 交叉构建）。
  3. **VPS 真机验收（Debian 12 arm64）**：按 README 安装 → `scripts/install.sh --init` + `--enable` → 重启验证 `mihomo.service` 的 `ExecStartPre` 路径 → `mirage-sync.timer` 连续 ≥2 次成功 → `sudo scripts/e2e-real.sh --url ... --mihomo ... --with-tun`（POC-4 TUN / POC-5 故障演练）→ 回传结果。
  4. **回填与发布**：把真机结果回填 `docs/design.md §12.5/§12.7` 与本文件“真机验收记录” → `git tag -a v0.1.0 -m "..."` → GitHub Release（正文用 `docs/release-notes-v0.1.0.md`）。
- 结论：v0.1.0 本地开发/离线验收完成；发布阻塞于用户凭据（push）与用户 VPS（真机验收），不涉及代码剩余工作。

# Mirage 开发计划与验收记录（M0–M8 / P0–P14 / O1–O5）

> 状态：**2026-12-15 第四轮收口** · 同步器 v0.1 规范冻结 + 面板 v0.3（P0–P14、O1–O5 全部完成）+ 第一/二/三轮 + **第四轮**（表单失焦/单节点导入修复、代理页重构、内核内存说明、一条命令安装/彻底卸载）· 最新正式 tag **v0.2.2**；**v0.3.0 发布候选，tag / Release 待用户确认** · 代码 HEAD **`d5a1d23`**；生产运行 **0.3.4-dev（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，标准布局）** · 文档提交由 lead 随后收口 · 最后更新 2026-12-15
>
> 配套文档：[设计方案（事实来源）](design.md) · [面板 UI 规范](panel-ui.md) · [截图索引](screenshots/README.md) · [优化排期](optimization-roadmap.md) · [性能报告](perf-report.md) · [运维手册](ops-runbook.md) · [AGENTS.md](../AGENTS.md) · [README](../README.md)
>
> 原则：**文档驱动、小步提交、每个里程碑可独立验证、不引入未验证依赖**；不虚构测试/生产/E2E/soak/真机结果，未执行项保持 ⏳。
> 本文按"当前状态 → 历史验收记录 → 2026-12-15 第一/二/三/四轮验收"组织：2026-12-14 的实测与部署记录保留为历史；当前状态以顶部、§1、§11–§15 为准。第一轮（§12）、第二轮（§13）、第三轮（§14）保留为历史记录；**第四轮（§15）为当前事实**。

---

## 1. 当前状态与里程碑总览

**当前状态（2026-12-15 第四轮）**

- 代码/契约：HEAD = **`d5a1d23`**；第四轮代码提交 3 个：`e5f1ca5`（Proxy.all + mock 内置策略/GLOBAL）、`95e5469`（一条命令安装/彻底卸载）、`d5a1d23`（表单失焦/单节点导入/代理页重构/内核内存说明/19 张截图 v3.1）；文档与验收回填由 lead 另提交（docs-only）。第三轮 `b543ef6`、第二轮 `3c439d8`（历史）；文档提交 `9ad2b0c`；上一基线 `c13aaff`、第一轮 `c022916`（历史）。
- 版本：最新正式 tag **v0.2.2**；**v0.3.0 候选 = P9–P14 + O1–O5 + 2026-12-15 第一/二/三/四轮**，tag 与 GitHub Release 待用户确认；`v0.1.0` 未单独打 tag（内容并入 `v0.2.0`）。
- 生产：标准布局（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）；**仅两服务 `mirage-kernel` + `mirage-panel` active**；面板**原生 HTTPS `:8443`**；内置 30m 调度；`--no-tun`；mihomo `7891/9091`；无 nginx/timer/8081/6060；**第四轮 15:56 重部署 `d5a1d23`**（`/healthz`、登录、浏览器 CDP、RSS/安装卸载复核见 §15）；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`；旧 `/home/Mirage`（`ec5e061`）归档（§13.1–§13.3、§15.2）。
- 生产订阅/验收：通用格式真实订阅（base64 URI：1 SS + 5 VLESS Reality，6 节点）；真实 E2E **PASS=13**；生产同步 `last_result=no-op`（首次 `reloaded`）、`proxy_count=6`、live 与 `last-good` 同 sha（`22079a39…`）；6/6 延迟 **102–192ms**；代理 204（约 48ms）；旧初始密码文件已删除（§13.4）。
- **第四轮 UI/脚本/内存**：Dialog 逐字失焦修复、单节点/节点 URI 导入、代理页分组 `all` 重构、内核内存说明；一条命令安装/彻底卸载；浏览器 5000 连接 JS 堆 2.13–4.11MiB；面板 RSS 15–21MB（≈20.9MB）、mihomo 内核 62–71MB（≈71.1MB，另计）；JS/CSS 93.0/14.5KB；vitest 10 文件 49 passed；19 张截图 v3.1（总览 1440×1470）；生产 CDP 9 tab、表单/搜索 0 失焦、单节点创建/删除、代理页 6 真实节点/PROXY all 8 项、console 0/overflow 0（§15.2–§15.3）。
- 发布产物：`make release RELVER=0.3.0` 此前在第二轮代码 HEAD `3c439d8` 上验证（4 二进制 + `SHA256SUMS`）；**第三/四轮 `b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23` 尚未进入任何发布验证构建；最终 tag 确认后须在 tag 提交上重建并包含第三/四轮**。
- 未完成回填：v0.3.0 tag/Release、24h soak、Debian 12 arm64 VPS 真机（含 POC-4 TUN/POC-5）、浏览器 JS 堆@5000 目标机复测、Xray 真机、旧 `/home/Mirage` 归档/非 git 文档处置、新布局二进制回滚备份/演练（仅一个 `mirage-b543ef6.bak`）（§15.4、§16）。

### 1.1 第一阶段（同步器 v0.1）：M0–M8

| 里程碑 | 交付物 | 验收方式 | 依赖 | 状态 |
|---|---|---|---|---|
| **M0** | 方案、开发计划、AGENTS.md、本地 git 骨架 | 文档链接有效；`git log` 可见提交 | — | ✅ 完成 |
| **M1** | Go 工具链、CLI 骨架、配置加载与校验 | `go build`、`mirage version`、坏配置退出 65 | M0 | ✅ 完成（`0ae3b40`） |
| **M2** | 订阅拉取（HTTP）与本地解析 | 假面板单测 200/401/404/5xx/超时；`sync --dry-run` | M1 | ✅ 完成（`f2c222c`） |
| **M3** | 合并引擎（overlay + 指令 + 默认分组） | golden 全绿；两次渲染字节一致 | M2 | ✅ 完成（`4dee1f8`） |
| **M4** | 补丁引擎（Reality 适配） | 表驱动单测；非法正则 65；顺序覆盖语义 | M3 | ✅ 完成（`405c898`） |
| **M5** | 本地校验 + `mihomo -t` + 原子写 + 全链路 dry-run | 假二进制 0/1；失败 live 不变 | M4 | ✅ 完成（`cc0b4de`） |
| **M6** | 热重载、探测、回滚、状态与幂等 | 失败矩阵每行有测试；假 controller 可回滚 | M5 | ✅ 完成（`19e42a8`） |
| **M7** | init/status/rollback、systemd units、install.sh | `init` 产物合法；systemd verify；install 幂等 | M6 | ✅ 完成（`0498120`） |
| **M8** | 真机验收、POC 回填、README/CHANGELOG、v0.1.0 tag | 发布验收清单全过（§7） | M7 + POC | ⏳ 真机部分待用户 VPS；**v0.1.0 未单独发 tag，内容随 v0.2.0 交付** |

### 1.2 第二阶段（统一面板）：P0–P14 / O1–O5

| 里程碑 | 交付摘要 | 状态 | 主要证据 |
|---|---|---|---|
| P0–P8 | 面板从契约/只读/交互/配置安全下发/Xray/体验/安全/性能到 v0.2.0 发布 | ✅ 2026-12-14 | §10；tag `v0.2.0` |
| P8.5–P8.7 | Kumo 参考 UI 重构、运行时设置/规则命中/分组测速/日志运维、Provider/连接详情与 Xray 配置页 | ✅ 2026-12-14 | §10；tag `v0.2.1`、`v0.2.2` |
| P9–P14 | 订阅档案/节点/内置订阅、页面统一、用量与到期、整包备份恢复、设置页、DNS 查询 | ✅ 2026-12-14 | §11 |
| O1–O5 | 同步联动、UI 一致性/强调色/加载态、hash 路由/守卫/diff/快捷键/CSV、订阅复制/全局导出/写审计、运维手册与发布准备 | ✅ 2026-12-14 | §11；v0.3.0 候选 |
| 收尾（第一轮） | 登录/Icon 回归、TLS 诊断、xray 测试/CI、默认版本、OpenAPI 全量、订阅间隔落库、清理/生产升级/验证 | ✅ 2026-12-15 | §12 |
| 第二轮 | D17 通用订阅/节点格式（subconv、source.nodes、面板写路径规范化、错误脱敏）、D18 简化部署（原生 HTTPS、内置调度、两服务、一条命令安装、旧布局归档）、Kumo 风格图表/布局、本机真机验收（真实订阅 6 节点 + 真实 mihomo + 标准布局生产，TUN 关闭） | ✅ 2026-12-15 | §13 |
| 发布 | v0.3.0 tag / Release、最终 tag 提交重建产物 | ⏳ 待用户确认 | §13.7、§14 |

---

## 2. 第一阶段（同步器 v0.1）验收记录

> 以下为 2026-12-04 至 2026-12-15 的历史验收证据（命令 + 输出摘要），保留为追溯；环境为 Debian 13 amd64 开发机/沙箱。真机项未执行处明确标注。

### M0 文档与仓库骨架

- 交付：design/plan/AGENTS/README 骨架、本地 git 初始化（main）。
- 证据：`git log` 初提交；文档链接检查；M0 完成后 M1–M8 继续迭代。

### M1 Go 工具链、CLI 骨架与配置加载（`0ae3b40`）

- 交付：Go 1.24 模块 `github.com/cmsolcn/mirage`；目录骨架；`init/sync/status/rollback/version` 解析与退出码映射；三份 YAML 严格解析；`internal/log` 脱敏；Makefile。
- 证据（2026-12-04）：`make check` 全绿；`./mirage version` → `mirage 0.1.0-dev (commit d60cda3, built 2026-12-04T09:19:45Z)`；`./mirage sync --dir /nonexistent` → 71。

### M2 订阅拉取（`f2c222c`）

- 交付：`internal/fetch`（超时、重试、3 MiB 上限、响应头、错误分类、URL 脱敏）；`internal/app` 拉取+解析+L1；dry-run base 输出；合成 fixture。
- 证据：`make check` 全绿；dry-run 502B；真实面板 404 → 69、连接拒绝 → 75；真实订阅 200 / 1 proxy / interval=12h。

### M3 合并引擎（`4dee1f8`）

- 交付：`internal/merge` 深合并/指令/禁止键/占位/默认分组/悬空检查；确定性 YAML 渲染；golden 矩阵（minimal/defaults/full/placeholders/anchor）。
- 证据：`TestMergeDeterministic` 连续 5 次通过；真实订阅 502B → 候选 564B，`mihomo -t` 通过；两次 Render 字节一致。

### M4 补丁引擎（`405c898`）

- 交付：`internal/patch` 规则编译/match AND/set-delete 点路径/顺序覆盖/空 match 警告；与 merge 集成 golden。
- 证据：`go test ./internal/patch/... ./internal/merge/...` 通过；真实订阅候选 564B，`mihomo -t` 通过；POC-2 结论：该面板 Reality 字段齐全，模板可留空。

### M5 校验、原子写与全链路 dry-run（`cc0b4de`）

- 交付：`internal/validate`（L1 + `mihomo -t`）；`internal/fsutil`（同目录临时文件、0640/chown、fsync、rename）；失败 live 字节不变测试。
- 证据：`make check` 全绿；真实订阅 + mihomo v1.19.34 临时目录 smoke exit 0、live 0640；stub mihomo 退出 1 → 78 且 live 字节不变、tmp 清理。

### M6 热重载、探测、回滚、状态与幂等（`19e42a8`）

- 交付：`internal/deploy`（controller 客户端、连通性探测、回滚）；`internal/state`（state.json、flock、no-op、last-good）；`--no-reload`。
- 证据：首次 sync 0（1 node/502B → live 773B → PUT 204）；二次 0（no-op）；kill mihomo 后 70（回滚也失败，live 不变）；失败矩阵单测覆盖。

### M7 init、status、rollback 与 systemd 交付（`0498120`）

- 交付：`init` 交互/非交互；`status --json`；`rollback`；`deploy/` units；`scripts/install.sh` 安装/幂等/卸载说明。
- 证据：`init --non-interactive` 生成 3 个 0600 输入；`status --json` schema 1；`rollback` 无 last-good → 71；`bash -n scripts/install.sh` ok；`systemd-analyze verify` 临时副本 exit 0。

### M8 真机验收与 v0.1 发布

- 已完成：`scripts/e2e-real.sh`（默认关 TUN、沙箱、故障演练、`--geodata`）；README 用户文档；CHANGELOG；`docs/release-checklist.md`；错误码矩阵 18/18 PASS；跨架构 amd64/arm64 构建；`go test -race`；install.sh sandbox 全流程；假环境全链路（install → sync --no-reload → mihomo → sync → no-op → status → rollback）。
- 2026-12-04 用户确认：VPS=Debian 12 arm64、面板验收通过、LICENSE=MIT、owner/module path；仓库与 CI 就绪。
- 2026-12-15 复跑：`scripts/e2e-real.sh` 沙箱 **PASS=13 / FAIL=0**（合成订阅 + 真实 mihomo v1.19.34；未触碰生产；TUN 未启用）。
- ⏳ 未完成（需用户执行，不计为已完成）：POC-4 TUN 真机冒烟、真机安装→重启→timer 连续 2 次、真机故障演练（POC-5）与结果回填；因此 **v0.1.0 未单独打 tag**，其同步器内容随 `v0.2.0` 交付（2026-12-14）。现有生产升级验证（amd64）不等于 Debian 12 arm64 真机验收。

---

## 3. 版本与发布记录

| 版本 | 类型 | 内容 | 状态/证据 |
|---|---|---|---|
| v0.1.0 | 计划 tag | 同步器 v0.1（M0–M8） | ❌ 未单独打 tag；内容并入 v0.2.0 |
| **v0.2.0** | 正式 tag（annotated） | 统一项目首版：sync + 面板 P0–P8；发布说明/清单/CHANGELOG/截图 | ✅ 2026-12-14 已推送；哈希与产物见发布说明 |
| **v0.2.1** | 正式 tag（annotated） | P8.5 Kumo 参考 UI 重构 + P8.6 页面能力（运行时设置、规则命中/Provider、分组测速、日志运维） | ✅ 2026-12-14 已推送 |
| **v0.2.2** | 正式 tag（annotated，**最新正式 tag**） | P8.7 Provider/连接详情、Xray 配置下发页与进度提示 | ✅ 2026-12-14 已推送 |
| **v0.3.0** | 发布候选 | P9–P14 + O1–O5 + 2026-12-15 第一轮收尾 + **第二轮**（D17 通用订阅/节点格式、D18 简化部署、Kumo 图表/布局、本机真机验收） | ⏳ **tag 未创建，待用户确认**；已在最终代码 HEAD `3c439d8` 上验证构建（4 二进制 + SHA256SUMS，version 0.3.0）；第一轮旧构建记录（`ec5e061`/`c022916`）为历史 |

- 构建产物：**第二轮**在最终代码 HEAD `3c439d8` 上验证 `make release RELVER=0.3.0`（linux/amd64+arm64 × 普通/xray，4 二进制 + `SHA256SUMS`，`version=0.3.0`、commit `3c439d8`）；**收尾时 dist/、根 mirage、web/dist、内嵌前端资产等清理、不入库；tag 确认后需在最终 tag 提交上重建**（不得把本轮构建当最终上传物，不虚构最终 tag 提交 hash）。第一轮从 `ec5e061` 的验证构建（`c022916` 仅依赖整理）为历史记录。
- 历史发布说明/清单（v0.2.0/v0.2.1/v0.2.2、v0.1）保留为历史记录；当前候选文档为 [release-notes-v0.3.0.md](release-notes-v0.3.0.md) 与 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)。
- 生产部署历史（均发生在 2026-12-14，保留为历史，不代表当前）：
  - P8.6 时期生产 `0.2.1-dev`（commit `5fbd314`）验证运行时设置/缓存/规则命中；
  - P13 时期生产 `0.2.12-dev`；O3 时期生产 `0.3.2-dev`（commit `e7b5a66`）；O4/O5 时期生产 `0.3.3-dev`（`c5fe4bb`）；
  - O5 演练（历史，旧布局四服务）：生产 `0.3.2-dev` ↔ `0.3.3-dev` 二进制回滚+再升级，`healthz`/bundle/登录/旧四服务恢复；`cp` 覆盖运行中二进制报 ETXTBSY，改用 `install`（记录在 ops-runbook）；
  - **2026-12-15 第一轮生产（历史，已归档）**：旧 `/home/Mirage` 运行 `0.3.4-dev`（`ec5e061`），回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）；已停用归档。
  - **2026-12-15 第二轮生产（历史，已升级）**：标准布局两服务，运行 `mirage 0.3.4-dev`（`3c439d8`，built 2026-12-15T05:05:28Z）；生命周期与验收见 §13。
  - **2026-12-15 第三轮生产（历史，已升级）**：标准布局两服务，运行 `b543ef6`（14:51 +08）；见 §14。
  - **2026-12-15 第四轮当前生产**：标准布局两服务，运行 `d5a1d23`（built 2026-12-15T07:56:53Z = 15:56 +08）；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`；生产 CDP 复核见 §15。
- 版本语义：当前生产 `0.3.4-dev`（`d5a1d23`）与未来的 `0.3.0` 发布构建（在最终 tag 提交上重建）是不同构建标签，不是两个代码版本；旧发布验证构建在 `3c439d8`（不含第三/四轮），不可充当最终产物；旧 `ec5e061`/`c022916` 为第一轮历史基线；`v0.3.0` tag 创建后禁止改写历史。

---

## 4. 测试策略

| 层级 | 范围 | 工具 | 运行时机 |
|---|---|---|---|
| 单元测试 | merge/patch/config/state/fsutil/log 等纯逻辑 | `go test`，表驱动 + golden | 每次提交 |
| 集成测试 | fetch/app/validate/deploy：假面板 + 假 controller + stub mihomo + `t.TempDir()` | `httptest`、`exec` 临时脚本 | 每次提交 |
| 面板测试 | server/hub/configstore/auth/profiles/audit/syncview/adapters/mock；xray tag 测试 | `go test`（mock 内核、故障注入、xray 标签） | 每次提交 / CI |
| 端到端（本地） | init → dry-run → 完整 sync；面板 mock 冒烟；`scripts/e2e-real.sh` 沙箱 | `go test ./internal/app`；真实 mihomo 沙箱 | 里程碑结束 / 发布前 |
| 真机 E2E | 真实 3x-ui + mihomo + TUN | `scripts/e2e-real.sh`（手动，用户环境） | M8 / 发布后回填 |

规则：

- 单元/集成测试**不得**访问真实网络、真实面板、真实 `/etc` 或生产 mihomo 进程；用 `httptest`、`t.TempDir()`、stub 二进制、mock 内核。
- 外部副作用（HTTP、exec、文件、时钟）通过接口注入；golden 更新必须人工 review diff；失败信息必须定位到步骤。
- 不得 `t.Skip` 掉失败测试（环境依赖需注释原因）；涉及 `serve` 的测试按 `xray` 标签拆分，xray 构建不得绑定固定 8081/6060 端口。
- 发布前额外执行：`go test -race ./... -count=1`、`go test -tags xray ./... -count=1`、`go build/vet -tags xray`、linux/arm64 交叉构建、`cd web && npm test`、`make web-check`、`scripts/e2e-real.sh` 沙箱、`scripts/perf.sh`。
- 测试函数数量：当前工作树 365 个 `func Test`；2026-12-15 vitest 7 文件 / 33 passed。

---

## 5. Git 与提交节奏

- 本地 `main` 分支直进；大改动用 `feature/<name>`；Conventional Commits；一个提交只做一件事。
- 提交前必须通过：`go build ./... && go vet ./... && go test ./... && gofmt -l .`（空输出）；阶段二另加前端/预算/race/xray 检查。
- remote：`git@github-mirage:cmsolcn/Mirage.git`；用户已授权 push；改历史仅在用户明确要求时使用 `--force-with-lease`；**打 tag 后禁止改写历史**。
- tag 规则：已存在 `v0.2.0/v0.2.1/v0.2.2`；`v0.3.0` 待用户确认后创建；`v0.1.0` 不补打。子 agent 不 commit/push/tag，由 lead 提交。
- 版本注入：`-ldflags -X internal/version.{Version,Commit,Date}`；Makefile 默认 `VERSION=0.3.4-dev`、`RELVER=0.3.0`（可覆盖）。

---

## 6. 风险登记

| # | 风险 | 概率 | 影响 | 缓解 |
|---|---|---|---|---|
| R1 | 3x-ui 订阅输出字段/结构漂移，merge 假设失效 | 中 | 高 | POC-1 已回填；订阅解析保持 `map[string]any` 前向兼容；golden/真实输出复核 |
| R2 | Reality/MLKEM 字段缺失或版本不兼容 | 中 | 高 | POC-2/3；patch 引擎兜底；兼容表记录已验证版本（mihomo v1.19.34） |
| R3 | 误回滚（探测误判把好配置换回旧配置） | 中 | 中 | 连通性探测默认关闭；回滚仅由重载失败触发；`status` 可见 |
| R4 | 文件权限/属组错误导致 mihomo 无法读配置 | 低 | 高 | 显式 chmod/chown + 集成测试断言；生产 live 0640 |
| R5 | 回滚路径自身失败导致断网 | 低 | 高 | 同步回滚失败退出 70；面板 apply 回滚失败 500 + `rolled_back=false`；last-good 仅成功后覆盖 |
| R6 | 合成 fixture 与真实输出差异 | 中 | 中 | POC-1 后已回填；持续用脱敏真实样本复核 |
| R7 | 下载 mihomo/依赖网络不稳定 | 中 | 低 | 测试用 stub；发布提供 SHA256SUMS；源码构建 |
| R8 | systemd 沙箱与写路径冲突 | 低 | 中 | 模板显式 `ReadWritePaths`；`verify` + 生产验证 |
| R9 | 订阅 URL/sub-id 泄露（日志/状态/命令行/文档） | 低 | 高 | 统一脱敏 + 单测；发布前扫描；文档只用合成数据 |
| R10 | 阶段二范围蔓延（多租户/计费/订阅转换器/多面板） | 中 | 中 | N9/N10 + §16 范围 + AGENTS 红线 5；新需求先评 |
| R11 | 面板成为常驻攻击面（弱口令/未授权/CSRF） | 中 | 高 | 默认 127.0.0.1；argon2id + session + CSRF + 限流 + 可选 TOTP；TLS 反代；P6 安全清单 |
| R12 | 前端依赖膨胀导致包体/内存超预算 | 中 | 中 | D13 技术栈约束；`package-lock`；`make web-check` 门禁；当前 JS 75.0 / CSS 12.6KB |
| R13 | 单例上游流/SSE fan-out 被慢客户端拖垮 | 中 | 中 | 环形缓冲 + 慢客户端丢帧 + 单次序列化；5k 压测与修正（P7） |
| R14 | 面板配置下发绕过 sync 安全语义 | 低 | 高 | D15 强制同流水线；复用 validate/deploy/fsutil；P3/P4 故障注入 |
| R15 | 上游 TLS 证书/信任链/时钟异常导致同步不可用 | 中 | 中 | 五类 TLS 诊断 + 69 不重试；live 不变；上游续期后自动恢复（§12.3 事件） |
| R16 | 发布收尾遗漏（tag 前未重建产物、未跑 24h/真机） | 中 | 中 | tag 前按 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md) 逐项确认；未执行项保持 ⏳ |
| R17 | 审计/备份无自动轮转、单机内存 200 条 | 低 | 中 | 文档记录边界；按需人工归档；轮转策略待运维确认 |

---

## 7. POC 与发布 Gate

### 7.1 人工依赖

- POC-1/2/3：✅ 已完成并回填 design §12.2–§12.4/§12.7。
- POC-4 TUN 冒烟：⏳ 目标 VPS **Debian 12 arm64**，待用户执行 `scripts/e2e-real.sh --with-tun` 并回填。
- POC-5 真机故障演练：⏳ 待用户 VPS；沙箱等价场景已由 e2e-real/单测覆盖。

### 7.2 v0.1.0 发布 Gate（历史；未单独发 tag）

- [x] `go build && go vet && go test && gofmt -l` 全绿
- [x] init → sync 假环境全链路 + 沙箱 e2e-real 13/13（2026-12-04、2026-12-15 均通过）
- [ ] 真机：安装 → 首次同步 → 重启 → timer 连续 ≥2 次成功（待用户 VPS）
- [ ] 真机故障演练（沙箱/单测已覆盖）
- [x] systemd-analyze verify 通过
- [ ] 真机日志/state/ps 无凭据泄露（代码/沙箱/生产已查；真机待查）
- [x] README、CHANGELOG、LICENSE（MIT）就绪
- [x] 用户确认 GitHub owner/module path/LICENSE（2026-12-04）
- 结论：未创建 `v0.1.0` tag；同步器内容随 `v0.2.0` 发布（2026-12-14）。真机项继续由 §12.5 跟进。

### 7.3 v0.3.0 发布 Gate（当前候选）

逐项证据见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)；摘要：本地检查/前端预算/真实 E2E（真实订阅）/生产迁移与验收（标准布局、两服务、原生 HTTPS、真实同步/延迟/代理/9 tab）/第一轮升级回滚演练/第三轮 UI v3/第四轮（生产 CDP 复核、表单/单节点/代理页、安装卸载、内核内存；生产 CDP 9 tab、0 失焦、单节点创建/删除、代理 6 节点、RSS ≈20.9MB）/浏览器 5000 连接堆 2.13–4.11MiB/文档/安全审计均已完成；**tag、Release、产物重建（在最终 tag 提交上，须包含 `b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`）、24h soak、Debian 12 arm64 VPS 真机/TUN、浏览器 JS 堆@5000 目标机复测待完成**；旧上游证书事件为历史（旧布局已归档，§13）。

---

## 8. Backlog（未吸收项，历史参考）

> v0.2 条目已被阶段二 P 系列部分吸收；未吸收项仍属候选，不代表当前承诺。

- 3x-ui 面板 API 模式（`/panel/api/inbounds/list` + Bearer token）按 inbound/client 精细编排。
- 多订阅聚合（多个 3x-ui / 多个 sub-id）；分组 `include` 正则自动生成。（**2026-12-15 第二轮已支持**：单个 `source.url` 订阅 + `source.nodes` 追加 + 通用 Clash/base64/明文 URI；多 URL 聚合仍未实现。）
- `Profile-Update-Interval` 自适应调度（当前仅落库展示；内置 `sync.auto_interval` 与 sync-only timer 均为固定 30 分钟；第二轮真实订阅无 userinfo/interval 头）。
- 连通性探测增强（分组级 url-test 结果读取、失败节点剔除）。
- rootless 运行模式（旧生产面板曾以 `www` 运行并已归档；当前标准两服务以 root + systemd 沙箱/最小能力运行，rootless 仍未实现）。
- metacubexd 兼容挂载自动化（可选，不再需要）；健康检查失败自动降级。
- 只读账号/多用户角色、审计轮转/远程汇聚、live 配置结构化表单、多目标探测、Xray 真机与双核并存评估。
- 路由器/NAS/OpenWrt 与容器镜像。

---

## 9. 工作量估算（历史参考，人日）

| 里程碑 | 估计 | 说明 |
|---|---|---|
| M1 | 0.5 | 工具链 + 骨架 + 配置解析 |
| M2 | 0.5 | HTTP + 解析 + fixture |
| M3 | 1.0 | 合并语义与 golden 是质量重点 |
| M4 | 0.5 | 补丁引擎小，模板依赖 POC |
| M5 | 1.0 | 校验/原子写/全链路 |
| M6 | 1.0 | 重载/回滚/状态是风险重点 |
| M7 | 1.0 | init/status/units/install.sh |
| M8 | 0.5–1.0 | 真机验收 + 文档 |
| **合计** | **6–7** | 不含 POC 环境等待时间 |
| P0–P8 | 22–31 | 阶段二 P0–P8（见 design §16.7 原始估时） |
| P9–P14 / O1–O5 | — | 2026-12-14 连续交付；未单独估时 |

> 估时用于排期参考；实际以里程碑验收为准，不为赶工跳过失败路径测试。

---

## 10. 阶段二 P0–P8（含 P8.5–P8.7）交付与验收

> 依据：design §16（D12–D16）、[调研记录](panel-v2-proposal.md)。2026-12-14 的历史输出摘要保留如下；旧的分阶段截图路径已删除，当前截图统一见 [screenshots/README.md](screenshots/README.md)。

| 里程碑 | 交付摘要 | 验收证据（当时） | 状态 |
|---|---|---|---|
| P0（`a91f9aa`） | OpenAPI、mihomo mock、`internal/panel` 骨架、`serve --mock-core`、web 脚手架、预算脚本、CI web job | `make check`；`make web-check` JS 6.5KB；`/api/v1/meta` 200；SSE 事件 | ✅ |
| P1（`340143d`） | hub + mihomo 只读；总览/连接/流量/代理/规则/日志；SSE；虚拟列表 | 22 包全绿；vitest 11；500 连接 payload 178KB/1.5ms；真实 mihomo 只读 | ✅ |
| P2（`d97e3e2`） | 关连接/关全部、切换、测速、provider、规则禁用、日志级别；mock 状态机 | 操作接口 204/400 验证；budget JS 34.0KB；生命周期只改运行态 | ✅ |
| P3（`cc475b8`） | `configstore` + 配置页：edit/validate/diff/apply/history；L1+`mihomo -t`+原子写+重载+回滚+审计 | 坏配置不落 live；重载/探测失败回滚；真实 mihomo 沙盒验证；budget JS 35.5KB | ✅ |
| P4/P4.2（`b7d9275`） | Xray v1：gRPC 统计、tag 聚合、`XrayStore` 校验/应用/重启/回滚；xray build tag | Xray-core v26.11.9 沙盒（validate/apply/no-op/回滚失败注入）；`xray/tags` | ✅ |
| P5（`f2bf6a7`） | 主题/i18n/移动端/可访问性；Dialog 焦点、skip-link、AA 对比度 | vitest 16；JS 39.8KB/CSS 3.3KB；对比度抽检 | ✅ |
| P6（`4944968`） | auth（argon2id/session/TOTP/限流/CSRF）、`mirage-panel.service`、`install.sh --panel` | 未登录 401、CSRF 403；systemd verify；安全清单 | ✅ |
| P7（`04a80a7`） | 5k 压测、soak、4 项微基准、`scripts/perf.sh`、`--pprof`；SSE 通道放大修复 | 修复前 RSS 99–114MB → 修复后 23–39MB；JS 41.1KB；见 [perf-report.md](perf-report.md) | ✅ |
| P8（v0.2.0） | 发布：`make release RELVER=0.2.0` 4 二进制 + SHA256SUMS；发布说明/清单/CHANGELOG；截图 | tag `v0.2.0` 推送；真实截图 10 张（历史，已清理）；24h/真机回填项 | ✅ |
| P8.5（`f812080` 等） | Kumo 参考：token/组件重写、总览重构、列表页迁移、移动端、Dialog 焦点、对比度 | JS 51.3KB/CSS 8.5KB；vitest 16；截图（历史，已清理） | ✅ |
| P8.6 | 运行时设置、缓存清理、规则命中/Provider、分组测速、连接排序/合计/关闭筛选、日志运维 | 7 条新路由；mock 与当时生产 `0.2.1-dev` 验证；JS 56.7KB | ✅ |
| P8.7 | Provider 详情、连接详情、Xray 配置页与进度提示 | `/providers/{name}`；Xray 沙盒；JS 56.7KB/CSS 8.8KB | ✅ |

**历史预算节点（2026-12-14，保留为演进记录）**：P7 JS 41.1KB/CSS 3.5KB；P8 JS≈42.2KB；P8.5 JS 51.3KB/CSS 8.5KB；P8.6 JS 56.7KB；P8.7 JS 56.7KB；P9 JS 62.5KB/CSS 10.9KB；P10 JS 64.5KB/CSS 11.2KB；P12 JS 65.3KB/CSS 11.7KB；P13 JS 67.1KB/CSS 12.0KB；P14 JS 68.6KB/CSS 12.1KB；O1 JS 72.3KB/CSS 12.8KB；O2 JS 71.7KB/CSS 12.5KB；O3 JS 73.6KB/CSS 12.6KB；O4 JS 74.8KB/CSS 12.9KB。**当前最终值：JS 75.0KB / CSS 12.6KB（2026-12-15）**。
**历史浏览器堆节点**：2026-12-14 开发机 2.4 MiB@500、5.2 MiB@5000（P8 阶段，历史）；2026-12-15 截图/浏览器验证为演示数据 24 连接、约 2.4–4.2 MiB；@5000 复测待回填。

---

## 11. 阶段二扩展：P9–P14 与 O1–O5 验收记录

> 2026-12-14 连续交付；以下为关键交付与证据摘要（原始输出细节保留在 Git 历史与发布说明中）。当时的生产部署版本已标注为历史。

| 项 | 交付摘要 | 关键验收（当时） | 状态 |
|---|---|---|---|
| P9 | 订阅档案 CRUD、节点导入/删除/导出、内置 `/sub/{token}`、`profiles` 包持久化 | profiles/server 测试；内置链接 `curl` 可拉取；JS 62.5KB/CSS 10.9KB | ✅ |
| P10 | 除总览外页面统一（page-head/card/工具栏/表格/移动端） | JS 64.5KB/CSS 11.2KB；当前截图集 | ✅ |
| P11 | `Subscription-Userinfo` 解析/持久化；订阅卡片用量条；`Profile-Update-Interval` 解析 | 表驱动解析、刷新/清空测试；用量条；间隔落库于 2026-12-15 修复（§12.1） | ✅ |
| P12 | 整包备份/恢复（merge/replace）、非法零变更、token 保留 | bundle/server 测试；mock 导出→merge→导入→/sub→replace→非法 400 | ✅ |
| P13 | 设置页（外观/语言、备份、关于、操作审计、网络工具）；`GET /api/v1/panel` | server/panel 测试；当时生产 `0.2.12-dev` 部署验证；JS 67.1KB/CSS 12.0KB | ✅ |
| P14 | DNS 查询（内核 `/dns/query`、类型/RCode 白名单、Xray 501 降级、设置页卡片） | adapter/mock/server 测试；mock 查询与生产 `example.com` 实测；JS 68.6KB/CSS 12.1KB | ✅ |
| O1 | 同步状态卡片、`/healthz`、`/api/v1/sync`、`POST /sync/run`、`panel.yaml sync.*` | syncview/server 测试；生产 `healthz`/sync/run 验证；JS 72.3KB/CSS 12.8KB | ✅ |
| O2 | 4 强调色、i18n 收口、死代码清理、加载骨架 | vitest 17；JS 71.7KB/CSS 12.5KB；截图（历史，已清理） | ✅ |
| O3 | hash 路由、筛选持久化、未保存守卫、diff 预览、快捷键、CSV 导出 | vitest 28；CDP e2e；当时生产 `0.3.2-dev` 验证；JS 73.6KB/CSS 12.6KB | ✅ |
| O4 | 订阅复制、全局节点导出、写操作审计（17 类）、错误文案 | audit/profiles/server 测试（凭据不落审计/导出不泄 token）；当时生产 `0.3.3-dev` 验证；JS 74.8KB/CSS 12.9KB | ✅ |
| O5 | 运维手册、v0.3.0 发布说明/清单、升级→回滚→再升级演练、README/CHANGELOG | 文档链接/围栏校验；`0.3.2-dev` ↔ `0.3.3-dev` 演练；`make release RELVER=0.3.0` 验证 | ✅ |

> 旧截图（p9–p14、o1–o4、p8-6/7/8/9、sprint-*、kumo-fidelity、xray-*）已删除；当前 UI 与 19 张截图见 [panel-ui.md](panel-ui.md) 与 [screenshots/README.md](screenshots/README.md)。

---

## 12. 2026-12-15 第一轮收尾验证（历史记录）

> 本节保留第一轮收尾事实；**当前状态以 §13（第二轮）为准**。旧生产 `/home/Mirage` 已停用归档（§13.3）；第一轮遗留项中，上游证书事件随旧布局归档成为历史，其余见 §13.7。详细设计与行为差异见 design §16.19；生产拓扑见 [runtime-architecture.md](runtime-architecture.md) 与 [ops-runbook.md](ops-runbook.md)。

### 12.1 收尾提交（6 个：5 个代码/契约 + 1 个依赖整理，至 `c022916`）

| 提交 | 内容 |
|---|---|
| `715400b` | fix(panel)：登录页回归（`parseSessionResponse` + 5 vitest）、Icon 工厂函数修复、`Profile-Update-Interval` 落库（`Store.ReplaceContent` 参数 + `TestProfileIntervalFromUpstream`） |
| `cb4bc6c` | fix(fetch)：TLS 证书校验失败细分五类（过期/尚未生效/不受信任/主机名不匹配/其它无效）+ 确定性测试；均 69 永久失败、不重试、URL 脱敏 |
| `d1b6afc` | test(cli)：serve 测试拆分 `serve_noxray_test.go` / `serve_xray_test.go`；CI 增加 `go test -tags xray ./...` 与 `cd web && npm test`；Makefile 默认 `VERSION=0.3.4-dev`、`RELVER=0.3.0` |
| `9521b86` | docs(api)：OpenAPI v0.3.0 全量契约（56 ops / 50 paths / 69 schemas；servers=/；cookieAuth+csrfToken；覆盖 profiles/backup/sync/audit/dns/runtime/config apply progress/auth/healthz/sub） |
| `ec5e061` | docs：CHANGELOG Unreleased 同步 2026-12-15 修复与契约补齐 |
| `c022916` | chore(deps)：`go mod tidy` 将 `golang.org/x/crypto` 标为直接依赖（仅 `go.mod`/`go.sum`，无代码/二进制变化） |

> 6 个收尾提交 = 5 个代码/契约提交 + 1 个依赖整理提交；**生产运行二进制与 `make release RELVER=0.3.0` 验证构建仍基于 `ec5e061`**（`c022916` 不改变代码/二进制；tag 确认后在包含依赖整理的最终 tag 提交上重建）。文档重写与截图替换为独立 docs 提交（lead 收口），不在上述 6 个提交内；收尾不改代码/二进制。

### 12.2 本地验证与预算

- **后端**：`make check` 全绿（build/vet/test/gofmt）；`go test -race ./...` 全绿；`go test -tags xray ./...` 全绿；`go build -tags xray ./...`、`go vet -tags xray ./...` 通过；linux/arm64 交叉构建通过；Go 测试函数 365 个（当前工作树统计）。
- **前端**：vitest **7 文件 / 33 passed**（含登录/认证 5 个）；`tsc --noEmit` 通过；`make web-check`：JS gzip **75.0KB**（≤120）、CSS gzip **12.6KB**（≤15）。
- **OpenAPI 全量校验**：56 ops / 50 paths / 69 schemas；YAML 解析与路由差集校验通过（一次性校验，未纳入 CI 常驻门禁）。
- **真实内核 E2E（沙箱）**：`scripts/e2e-real.sh`（合成订阅 + 真实 mihomo v1.19.34，未触碰生产，TUN 未启用）**PASS=13 / FAIL=0**；覆盖 dry-run/`-t`、首写、热重载、no-op、面板不可达 75、`--no-reload` 失败 0、恢复、无 secret 泄露。
- **性能（2026-12-15，mock，5000 连接 / 10s）**：connections p50 **6.58ms** / p95 **9.77ms**（body 1.78MB）；overview p50 **1.45ms** / p95 **2.29ms**；filtered p50 **3.90ms**；RSS 基线 25.3MB / 负载 23.6MB（波动）；goroutines 15；CPU 8.2%。历史 P7 数据见 [perf-report.md](perf-report.md)。
- **浏览器/UI**：真实 Chromium（mock + 生产）验证登录页 → 登录 → 9 个 tab 正常无错误；Icon 与设置页主题卡图标恢复；浏览器 JS 堆约 2.4–4.2 MiB（演示数据 24 连接）；截图集 19 张见 [screenshots/README.md](screenshots/README.md)。
- **发布产物验证**：`make release RELVER=0.3.0` 从 `ec5e061` 构建成功（4 二进制 + SHA256SUMS，`version=0.3.0`）；`c022916` 仅依赖整理，不改变构建产物；**产物收尾清理、不入库；tag 确认后在最终 tag 提交（含依赖整理与 docs 收尾）上重新构建**。

### 12.3 生产升级与验证（`/home/Mirage`）

- **升级**：`0.3.3-dev`（`c5fe4bb`）→ **`0.3.4-dev`（`ec5e061`，built 2026-12-15T02:55:38Z，linux/amd64，plain 构建含内嵌前端）**；回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（0.3.3-dev）。二进制 0755 `www:www`；mihomo v1.19.34。收尾 HEAD `c022916` 仅依赖整理，生产二进制仍为 `ec5e061` 构建。
- **服务**：`mirage-panel` / `mirage-kernel` / `mirage-dashboard`（nginx TLS :8443 → 127.0.0.1:8081）/ `mirage-sync.timer` 四服务 active；`/healthz` 返回 `{"status":"ok","version":"0.3.4-dev","commit":"ec5e061",...}`；未登录 `/api/v1/meta` → 401；生产面板未启用 `--pprof`（6060 不监听）。
- **登录与 UI**：真实 Chromium（忽略自签证书）访问 → 登录页出现 → 用管理员登录成功 → 9 个 tab 全部可切换、无错误横幅；会话 Cookie `HttpOnly`。登录页与 Icon 回归已由 `715400b` 修复并验证。
- **配置调整**：`mirage-panel.service` 移除 `--pprof` 并更新 Description；`mirage-sync.timer` `OnBootSec` 60s→45s 对齐模板；`panel.yaml` 配置 `sync.state_dir`/`run_command`/`timeout`、`config.live_path/history_dir`、`profiles.dir`（生产布局见 design §6.1）。
- **同步失败事件（如实记录）**：上游 3x-ui HTTPS 证书于 **2026-12-14T15:19:02Z（北京时间 23:19:02）过期**；sync 自 23:19 起每 30 分钟退出 **69**（journald ERROR）。2026-12-15 手动 sync 验证：退出 69；**live 与 last-good sha 不变**（`579bb8bd…`）；`last_result=source-unavailable`、`last_error` 含新文案「TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）」；`last_success_at` 保持 2026-12-14T23:10:09+08:00、`reload_pending=false`。处置：上游续期证书/检查 ACME 或反代后自动恢复；不跳过 TLS 校验、无自定义 CA 配置项（系统信任库或 `SSL_CERT_FILE`）。截至收尾核验仍待上游恢复。
- **资源观测**：面板 RSS ≈ 14.8MB（无 pprof；argon2id 登录有 64MiB 瞬时峰值）；mihomo ≈ 109MB（内核自身，不计入面板后端预算）；预算口径见 design §16.4 / [perf-report.md](perf-report.md)。

### 12.4 清理与文档

- **部署清理**：`/home/Mirage` **260MB → 85MB**。删除 22 个旧版本/临时二进制（0.1.0–0.3.2 备份、arm64 临时件等）、测试产物/旧截图、overlay/panel 旧备份、旧日志与临时脚本；保留当前二进制、mihomo、回滚备份 `mirage-0.3.3.bak`、配置/状态/live/last-good、`panel-history`、`panel-profiles`、日志、nginx 配置/TLS、脚本、deploy、LICENSE 与全部非 git MD。
- **非 git MD 未动**：按用户约束，`/home/Mirage` 与 `/root` 下非 git 文档（历史部署文档、测试报告、历史发布粘贴稿、备份等）未修改/未删除；部分内容已过时（systemd 化/新版本），以仓库 git 文档为准。仓库外部署资产（含初始密码文件等）由用户处置，不在公开文档展开。
- **截图替换**：旧分阶段截图 **97 张**删除（sprint-a/b/c、kumo-fidelity、p8-6/7/8/9、p9–p14、o1–o4、旧 panel-*.png、xray-*.png），替换为当前 UI 截图 **19 张** + [screenshots/README.md](screenshots/README.md)（全部 mock 内核 + 合成数据；采集日期 2026-12-15）。
- **构建产物清理**：`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、`internal/panel/webui/dist` 资产等收尾清理、不入库；`web/node_modules` 保留作开发依赖。
- **文档重写**：design（事实来源/决定/§16/§7.2/§16.19）、plan（本文）、panel-ui（当前 UI 规范）；README/AGENTS/CHANGELOG/ops/roadmap/发布文档由对应 agent 并行收口，lead 统一提交。旧截图路径与过期状态已清除。

### 12.5 第一轮仍未完成 / 后续（历史；第二轮进展见 §13）

1. **v0.3.0 tag 与 GitHub Release**：待用户确认（第二轮继续 ⏳；最终 tag 提交上重建）。
2. **24h soak**：目标机执行 `scripts/perf.sh --connections 5000 --soak 86400`（第二轮继续 ⏳；perf 5000/10s 未重跑）。
3. **Debian 12 arm64 真机验收**：第二轮已完成本机参考验收（Debian 13 amd64，TUN 关闭），VPS/TUN 仍 ⏳。
4. **浏览器堆@5000 复测**：第二轮已实测 500 连接（≈4.8/4.3MiB）与 24 连接（3.4–4.4MiB）；@5000 仍 ⏳。
5. **上游证书续期**：旧生产事件（旧布局归档为历史）；第二轮改用通用格式真实订阅，同步正常（§13.4）。
6. **其他候选**：自适应同步周期、节点自动分组、只读账号/多用户、live 配置结构化表单、Xray 真机/双核与进度上报、审计轮转（design §14、AGENTS §11）。

---

## 13. 2026-12-15 第二轮：通用订阅格式 / 简化部署 / UI 与图表 / 真机验收

> 本节为当前事实；详细设计见 design D17/D18 与 §16.20，生产运行态见 [runtime-architecture.md](runtime-architecture.md)，操作步骤见 [ops-runbook.md](ops-runbook.md)。真实订阅/节点/口令/主机名/IP 不入库；旧 `/home/Mirage` 归档与非 git 文档未修改。

### 13.1 提交与版本

| 提交 | 内容 |
|---|---|
| `7bd6ed4` | feat(subconv)：通用订阅与节点 URI 输入（D17）；fetch/HTML body-first；openapi 描述与 `sources.example.yaml`；subconv/config/app/profiles/server 测试 |
| `d76b661` | feat(panel)：原生 HTTPS、内置定时同步、两服务模板与一条命令安装（D18）；`mirage-kernel.service` 新增、`mihomo.service.example` 删除 |
| `52c0fe5` | test(e2e)：真实订阅适配——`--geodata` 小写 `country.mmdb` 规范为 `Country.mmdb`、`mihomo -t` 使用 `-d HOME_DIR`；真实订阅 E2E PASS=13 |
| `03cffdb` | feat(web)：Kumo 风格图表、布局对齐优化、19 张新截图、`kumo-reference.md`/`screenshots/README.md` |
| `3c439d8` | fix(deploy)：kernel unit 增加 `CAP_CHOWN`（生产迁移实测 `ExecStartPre` chown 失败/退出 74）；**最终代码 HEAD、生产运行** |
| （lead docs 提交） | 本轮文档与验收回填（只改文档，不改代码/二进制） |

- 生产：`mirage 0.3.4-dev`（commit `3c439d8`，built 2026-12-15T05:05:28Z，go1.24.4，linux/amd64；`/usr/local/bin/mihomo` v1.19.34）；旧生产 `0.3.4-dev`（`ec5e061`）@ `/home/Mirage` 已停用归档。
- 发布产物：在 `3c439d8` 上验证 `make release RELVER=0.3.0` → 4 二进制（linux/amd64+arm64 × 普通/xray，version `0.3.0`，commit `3c439d8`）+ `SHA256SUMS`；`dist/` 收尾清理、不入库；**最终 tag 确认后在 tag 提交上重建**。最新正式 tag 仍 `v0.2.2`，v0.3.0 tag/Release 未创建。

### 13.2 通用订阅/节点格式（D17）验收

- `internal/subconv`（stdlib + yaml.v3，无新依赖）：Clash YAML 原字节透传；base64（标准/raw/URL-safe、有无 padding、空白换行）/明文 URI 列表/单 URI；协议 ss/vless/vmess/trojan/hysteria2/hy2/tuic/socks5；确定性命名与重名去重；≤5000 节点/8MiB；错误只含行号/协议/字段名（不回显 URI/UUID/密码/公钥）；warnings 透出。
- 同步/配置：`source.url` 支持订阅 URL 或单节点 URI；`source.nodes` 合并追加/仅 nodes 跳过 HTTP；`mirage init --url` 接受节点 URI；配置期非法节点 URI → 65；拉取内容无法规范化 → 69；HTTP 拉取失败不退化；失败不炸线；Clash 输入未追加时保持原字节，追加时重新渲染。
- 面板：远程/手动/节点导入/备份导入统一规范化；`/sub/{token}`、导出、用量、`Profile-Update-Interval` 不变；`text/html` + base64 远程订阅可正常拉取（body-first HTML 判定）；错误映射 400/502 不变。
- 真实样本（仅本地/生产 0600 配置）：base64 URI 6 行 = 1 个旧式 SS + 5 个 VLESS Reality；无 `Subscription-Userinfo` 头；`mihomo -t` 通过；6 节点解析成功。真实节点信息不入库。

### 13.3 简化部署（D18）与生产迁移验收

- 原生 HTTPS：`panel.yaml tls.*`（成对绝对路径；加载失败退出 78；TLS1.2+/HTTP2）；`tls.*` + auth 强制 `cookie_secure=true`；`/ui`、`/ui/` 302 → `/`；启动日志带 `scheme=https`。
- 内置调度：`sync.auto_interval: 30m`；首次 30m 后触发；固定 argv/超时/互斥；与手动并发跳过；不写 actions 审计/不更新 `last_run`；日志只记退出码/耗时；`journalctl -u mirage-panel` 可见「内置定时同步已启用 interval=30m0s」。
- 两服务：`mirage-kernel`（`ExecStartPre` 预同步 + `mihomo -d /etc/mihomo`；root + `CAP_CHOWN CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`；`DeviceAllow=/dev/net/tun`；生产 `--no-tun`）与 `mirage-panel`（`serve`；`ProtectSystem=strict`；只读 `/etc/mirage`；可写 `/etc/mihomo`/`/var/lib/mirage`）；无 nginx、无 `mirage-dashboard`、无 `mirage-sync.timer`。
- 安装：`scripts/install.sh` 一条命令（`--panel --enable --init --url ... --mihomo-bin ... --geodata ... --mixed-port 7891 --controller-port 9091 --listen 0.0.0.0:8443 --tls-cert/--tls-key ... --admin-password ... --auto-interval 30m --no-tun`）；`MIRAGE_ROOT` 隔离场景 A/B/B2/B3/D/E/F/G/G2/H 全绿；生产首次迁移与第二次幂等重跑（exit 0，保留 users/配置、重启 active 服务）通过。
- 迁移实测修复：① 内核 unit 缺 `CAP_CHOWN` → `ExecStartPre` sync 无法 chown live 属组 `mihomo`，退出 74 → `3c439d8` 补齐能力后成功；② 旧 `/home/Mirage/mihomo/country.mmdb` 无效（MMDB invalid）→ 安装有效 `Country.mmdb`（小写规范为大写）；③ `mihomo -t` 使用 `-d HOME_DIR` 与 sync 一致（`52c0fe5`）；④ 真实订阅 `text/html` + base64 → body-first HTML 判定（`7bd6ed4`）。
- 归档：旧 `/home/Mirage` 停用保留；旧 `mirage-dashboard`/`mirage-sync.*` 停用并移除（旧 unit 在备份 tar）；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（0600，含旧 units/config/tls/nginx/live）；旧初始密码文件已删除；非 git MD 未改。

### 13.4 生产验收（2026-12-15，实测）

| 项 | 结果 |
|---|---|
| 服务/端口 | `mirage-kernel` + `mirage-panel` active；监听 `*:8443`（mirage 原生 HTTPS）、`127.0.0.1:7891`、`127.0.0.1:9091`；无 8081/6060/nginx/timer |
| 入口/认证 | `/healthz` 200（version `0.3.4-dev`、commit `3c439d8`）；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；`POST /api/v1/auth/login`（admin）200；`GET /api/v1/auth/session` 200；无 CSRF `POST /api/v1/sync/run` → 403；带 CSRF → 200（`result.exit_code=0`、no-op、`duration_ms≈901`） |
| 同步 | 真实订阅 HTTP 200；6 节点（1 SS + 5 VLESS Reality）；首次完整同步 `reloaded`，当前 `last_result=no-op`、`proxy_count=6`、`reload_pending=false`、`last_error` 空、`http_status=200`、`controller=v1.19.34`、`validate_ok=true`；live 与 `last-good` sha 均 `22079a39292ca5e627ba0e2e8e88e4ec92f292880c4558da97caebc14e4265f1`（live 3612 字节） |
| 内核/节点 | `/etc/mihomo/config.yaml` 6 proxies；`mihomo -t` 通过；controller `/proxies` 含 6 节点 + 分组 `PROXY`/`自动`；6/6 节点 delay 通过，**102–192ms**（临时沙箱早期 346–1735ms 仅参考） |
| 代理 | `curl -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204` → **204，约 48ms** |
| 浏览器 | Chromium CDP（生产 HTTPS，自签证书）：登录页 → admin 登录 → 9 tab（overview/connections/traffic/proxies/subscriptions/rules/logs/config/settings）全部可切换；无 console error/exception（仅登录前预期 401 `/auth/session`）；无横向溢出；overview 2 个 uPlot canvas；页面内存约 52MB（非后端 RSS） |
| 真实 E2E | `scripts/e2e-real.sh`（真实订阅 + 真实 mihomo v1.19.34，临时目录，TUN 关闭）**PASS=13 / FAIL=0**：含 `mihomo -t`、首次写入、controller、完整同步 reload、state ok、幂等 no-op、不可达 69/75 且 live 不变、`--no-reload` 失败保 live、恢复一致、日志无 secret |

### 13.5 本地验证与预算（第二轮最终树，2026-12-15 13:01）

- 后端：`make check` 全绿；`go test -tags xray ./...`、`go test -race ./...` 全绿；`go vet -tags xray ./...`、xray 构建、linux/arm64 交叉构建通过；`gofmt -l` 为空；Go 测试函数 **425**（默认 `-list` 412、`-tags xray` 423）。
- 前端：vitest **7 文件 33 passed**；`tsc --noEmit` 与 Vite 构建通过；`make web-check`：JS gzip **80.3KB**（≤120）、CSS gzip **13.9KB**（≤15）。
- 浏览器 JS 堆：24 连接演示（截图）3.4–4.4MiB；mock **500 连接** CDP：总览 ≈4.8MiB、连接页 ≈4.3MiB（虚拟列表仅渲染 19 行，低于 25MB 预算）；@5000 仍 ⏳（历史 5.2MiB@5000 为 2026-12-14 记录）。
- 性能：5000 连接/10s **未重跑**，沿用第一轮数据（connections p50/p95 6.58/9.77ms、overview 1.45/2.29ms、RSS 23.6–25.3MB、goroutine 15、CPU 8.2%；§12.2/[perf-report.md](perf-report.md)）；24h soak 未跑。
- 截图：19 张重拍（浅色中文 10 含 login、深色 4、移动 3、英文 2；总览 1440×1420、登录 1440×1000、其余桌面 1440×1100、移动 390×844；mock + 合成数据；console 错误/横向溢出 0）。
- 安装脚本：`bash -n`/`--help` 通过；`MIRAGE_ROOT` 隔离场景全绿；生产幂等重跑 exit 0。

### 13.6 发布产物与版本

- 已在最终代码 HEAD `3c439d8` 上验证 `make release RELVER=0.3.0`：产出 4 二进制（linux/amd64+arm64 × 普通/xray，version `0.3.0`，commit `3c439d8`）+ `SHA256SUMS`；`dist/` 收尾清理、不入库。
- **最终 v0.3.0 发布须在最终 tag 提交（docs-only）上重新执行 `make release RELVER=0.3.0`**，不把本次验证构建 hash 当作最终产物；最新正式 tag 仍为 `v0.2.2`；本轮不创建 tag/Release。

### 13.7 未完成项（保持 ⏳，不得写成已完成）

1. **v0.3.0 tag 与 GitHub Release**：待用户确认；确认后在最终 tag 提交上重建产物、打 annotated tag、推送、网页创建 Release（上传 4 二进制 + SHA256SUMS）；本机无 gh/token；打 tag 后禁止改写历史。
2. **Debian 12 arm64 VPS 真机验收**：安装/重启/内置调度/POC-4 TUN/POC-5 仍待用户 VPS；本机参考验收（Debian 13 amd64，TUN 关闭）不等同。
3. **24h soak**：`scripts/perf.sh --connections 5000 --soak 86400`，回填 [perf-report.md](perf-report.md)。
4. **浏览器 JS 堆@5000 复测**：目标机 Chrome CDP；预算 25MB@500（历史 5.2MiB@5000 仅参考）。
5. **TUN 真机**：生产与本机验收均 `--no-tun`；TUN 可选能力真机路径未验证。
6. **Xray 真机/生产启用**：本机/生产未装 xray-core；仅沙盒 v26.11.9；`mirage-xray` 发布形态待定。
7. **旧 `/home/Mirage` 归档/非 git 文档/迁移前备份 tar 处置**：保留未改，待用户决定；旧初始密码文件已删除。
8. **新布局二进制回滚备份/回滚演练**：升级前自留副本；旧布局回滚可用归档 + 迁移前备份；演练待用户确认。
9. **既有候选**：自适应同步周期、节点自动分组、只读账号/多用户、live 配置结构化表单、审计轮转、旧 `/home/Mirage` 归档清理等（§14、design §14）。

---

## 14. 2026-12-15 第三轮：UI v3 / 三页增强 / 浏览器与面板内存减负

> 用户第三轮要求：参考 Cloudflare 控制台进一步美化 UI、降低内存占用，重点丰富代理/订阅/规则三页。无 Go 路由/API/OpenAPI 变更、无新依赖；浏览器端 `web/**` + 截图/参考文档（UI agent）；后端仅 `b543ef6` 4 行。真实数据/凭据不入库；截图全部 mock + 合成数据。详见 [design §16.20.8](design.md#16208-第三轮-ui-v3cloudflare-风格壳层三页增强与内存减负2026-12-15-14481451) 与 [perf-report §5](perf-report.md)。

### 14.1 提交、生产重部署与验证

| 项 | 结果 |
|---|---|
| 提交 | `b3ff71f`（`feat(web)`：UI v3 壳层/三页/内存优化/19 截图 + docs/screenshots + kumo §8）；`b543ef6`（`fix(panel)`：登录后 `debug.FreeOSMemory()`）；文档由 lead docs 提交收口 |
| 生产重部署 | 2026-12-15 14:51 +08 替换 `/opt/mirage/mirage` 并重启两服务；`mirage 0.3.4-dev`（`b543ef6`，built 2026-12-15T06:51:48Z）；`/healthz` commit=`b543ef6`；两服务 active；端口/配置/同步状态不变（`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`） |
| 生产浏览器 CDP | `https://<host>:8443/` 登录 200；9 tab 全部存在且可切换（overview/traffic/connections/proxies/subscriptions/rules/logs/config/settings）；总览/代理/订阅/规则页面正常渲染；console error/warning 0；横向溢出 0 |
| 面板 RSS | 登录后约 **17.8MB**（部署后实测；当前观测约 18MB 波动）；修复前 ≈98MB；旧面板 ≈20.5MB；mihomo ≈62.5MB（当前 65.6MB 波动）属内核进程、不计入 |
| 发布构建 | 旧 `make release RELVER=0.3.0` 验证在 `3c439d8`（不含 UI v3/内存修复）；**最终 tag 提交上重建并验证** |

### 14.2 UI v3 壳层与三页增强

- 壳层：左侧分组导航（概览：总览/流量；网络：连接/代理/订阅；策略与系统：规则/日志/配置/设置）+ 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动抽屉（≤1080px）；细边框/无重阴影/留白；9 tab 全部可达，保留 `#tab-*`/role=tab/键盘/hash；`⌘K` 在 mock 浏览器验证筛选/↑↓/Enter 跳转与移动抽屉。
- 代理：KPI 4 卡、分组卡、虚拟化节点表（搜索/类型/收藏/排序/多选/并发 4 批量测速/详情）、Provider 表 + 详情/更新/健康检查。
- 订阅：KPI 4 卡、类型筛选/排序、顺序批量刷新远程、用量/到期/节点类型分布、虚拟化节点管理（搜索/类型/全选/批量删除）、导入导出、复制订阅链接。
- 规则：KPI 4 卡、搜索/状态/类型/排序、虚拟化表（复选框/开关/命中条形图/详情/复制 payload）、批量启停（一次 `PATCH /api/v1/rules/disable` map）、Provider 更新。
- 无新 API 路由（`api.setRulesDisabled` 复用现有 PATCH map）；批量操作客户端顺序/受限并发调用现有端点，失败逐项提示；写审计仍由服务端记录。

### 14.3 本地验证与预算（第三轮最终树）

- 前端：vitest **8 文件 37 passed**（新增 `summary.test.ts` 4 例）；`make web-check`：JS gzip **89.4KB**（≤120）、CSS gzip **14.3KB**（≤15；余量约 0.7KB）；`tsc --noEmit` 与 Vite 构建通过。
- 浏览器 JS 堆（mock，Chromium CDP GC 后）：**5000 连接**：总览 4137→**2154**KiB（-48%）、连接 4208→4148（-1%，完整列表仅此页保留、虚拟渲染 19 行）、代理 4084→**2199**、订阅 4119→**2247**、规则 4136→**2308**、日志 4162→2317、流量 4251→2384、离开连接页回总览 4507→**2674**KiB（-41%）；**500 连接** 2.15–3.16MiB；24 连接演示 3.5–4.7MiB；DOM 213–469（v2 147–426）；v2 基线用 worktree 从 `9ad2b0c` 同脚本测得；@5000 目标机复测仍 ⏳。
- 截图：19 张重拍（2026-12-15 14:34–14:47 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1450、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` console 0/溢出 0；`screenshots/README.md`、`kumo-reference.md` §8 由 UI agent 更新。
- 后端：仅 `b543ef6` 4 行（`runtime/debug`）；Go 测试基线沿用第二轮（425 函数：默认 412 / xray 423；本轮未新增 Go 测试，最终树已由 lead 复核通过）；perf 5000/10s 未重跑（沿用第一轮数据）。
- 生产 CDP（已复核）：登录 200；9 tab 全部存在且可切换；总览/代理/订阅/规则正常渲染；console error/warning 0；横向溢出 0；RSS ≈17.8MB；两服务 active、端口/同步状态不变；`⌘K` 命令面板筛选/Enter 跳转（mock 浏览器验证）；三页批量操作与图表交互沿用/抽样验证。

### 14.4 未完成项（保持 ⏳，不得写成已完成）

1. **v0.3.0 tag 与 GitHub Release**：待用户确认；确认后在最终 tag 提交上重建产物（**必须包含 `b3ff71f`/`b543ef6`**）、打 annotated tag、推送、网页创建 Release。
2. **Debian 12 arm64 VPS 真机验收**（安装/重启/内置调度/POC-4 TUN/POC-5）：本机参考验收不等同。
3. **24h soak**：`scripts/perf.sh --connections 5000 --soak 86400`，回填 [perf-report.md](perf-report.md)。
4. **浏览器 JS 堆@5000 目标机/真实规模复测**：本轮为 mock 5000（2.15–4.15MiB）；预算 25MB@500。
5. **第三轮 5000/10s 后端 perf 复测**（未重跑；沿用第一轮数据）。
6. **TUN 真机、Xray 真机/生产启用、旧 `/home/Mirage` 归档/备份 tar 处置、新布局回滚演练**（同 §13.7）。
7. **既有候选**：自适应同步周期、节点自动分组、只读账号/多用户、live 配置结构化表单、审计轮转等。

---

## 15. 2026-12-15 第四轮：表单/单节点/代理页修复、内核内存、一条命令安装与卸载

> 用户第四轮反馈 5 项；无新运行时依赖。后端 `e5f1ca5`（Proxy.all 映射+测试）、脚本 `95e5469`、前端 `d5a1d23`；文档由 lead docs 提交。详见 [design §16.20.9](design.md)、[perf-report §5](perf-report.md)、[release-notes](release-notes-v0.3.0.md)。

### 15.1 提交与生产

| 项 | 结果 |
|---|---|
| 提交 | `e5f1ca5`（代理分组暴露 `all` + mock 内置策略/GLOBAL）；`95e5469`（一条命令安装/彻底卸载）；`d5a1d23`（表单失焦/单节点导入/代理页重构/内核内存/19 截图 v3.1） |
| 生产 | 2026-12-15 15:56 +08 重部署 `d5a1d23`（`0.3.4-dev`，built 07:56:53Z）；`/healthz` commit=`d5a1d23`；两服务 active；`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`；旧 `/home/Mirage` 未动 |
| 面板/内核 RSS | 面板 ≈20.9MB（15–21MB）；mihomo 内核 ≈71.1MB（62–71MB；RssAnon≈33MB、RssFile≈37.6MB；最小合成配置≈45.9MB、加 GEOIP≈46.9MB；旧归档 mihomo≈109MB） |
| 发布构建 | 旧验证仍在 `3c439d8`（不含第三/四轮）；最终 tag 提交上重建并验证 |

### 15.2 修复与体验

- **Dialog 逐字失焦**：`open` 改为布尔边沿 + 微任务焦点校验 + 关闭仅恢复仍连接元素；CDP 名称/间隔/URL/内容/节点搜索/代理搜索逐字符 0 失焦。
- **单节点/节点 URI**：来源「远程订阅 / 手动导入·节点 URI」；工具栏「导入节点」；`profile-utils.resolveProfileSubmission` 识别 vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5；URL 空但内容非空归 manual；节点管理支持单条/多条 URI 导入；生产 CDP 创建合成 vless 单节点（节点数=1）→节点管理 1 节点→删除恢复。
- **代理页**：后端 `Proxy.all`；前端隐藏内置伪节点/GLOBAL，selector 下拉只用 `all`，自动组只读并解析最终出口；当前分组（默认 PROXY）、节点「使用/切换」、高亮、自动组禁切、测速全部/选中并发进度；生产 CDP 分组 2、真实节点 6（原 12 中 GLOBAL/COMPATIBLE 等不出现）、PROXY 下拉恰为 `all` 8 项、自动组无下拉、搜索 0 失焦、console 0/overflow 0。
- **内核内存**：总览「内存占用」→「内核内存」并注明不含面板；mihomo 62–71MB 为正常量级（非面板/UI 泄漏）；不建议随意调 GOGC/GOMEMLIMIT。
- **一条命令安装/卸载**：安装 `--url` 默认自动构建/发现/下载校验 mihomo v1.19.34 + geodata、自签 TLS、随机密码、两服务/healthz；卸载默认彻底清理，`--keep-data` 保留配置/状态/mihomo，`--purge-legacy` 删旧 `/home/Mirage`；隔离 S1–S16 + lead 安装/卸载 smoke 全绿；生产未执行安装/卸载。

### 15.3 本地验证与预算（第四轮最终树）

- 全量 Go 检查（`make check`、xray、race、vet、xray 构建、arm64 交叉构建）全绿；`gofmt -l` 空；Go 测试函数 **425**（默认 412 / xray 423）。
- 前端：vitest **10 文件 49 passed**（新增 profile-utils 5、proxy-utils 6、summary +1）；`make web-check` JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB）；`tsc --noEmit`/Vite 构建通过。
- 浏览器 JS 堆（mock 5000 连接，CDP GC 后）：总览 **2126KiB**、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB。
- 截图：19 张 v3.1 重拍（2026-12-15 15:47–15:55 CST；总览 1440×1470、其余桌面 1440×1100、登录 1440×1000、移动 390×844；mock：代理 2 真实节点、订阅 4 档案 8 节点；`SHOT_STRICT=1` console 0/溢出 0）。
- 生产 CDP：登录 200、9 tab、console 0/overflow 0；表单/搜索 0 失焦；单节点创建→1 节点→删除恢复；代理分组 2/真实节点 6/无内置伪节点/PROXY all 8 项/自动组无下拉；总览「内核内存」新文案（旧“内存占用”不存在）。

### 15.4 未完成项（保持 ⏳）

1. **v0.3.0 tag/Release**：最终 tag 提交上重建产物（必须包含 `b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`）。
2. **Debian 12 arm64 VPS/TUN 真机验收**（本机参考不等同）。
3. **24h soak**、**浏览器 JS 堆@5000 目标机复测**、**第四轮 5000/10s 后端 perf 复测**。
4. **TUN/Xray 真机、旧 `/home/Mirage` 归档/备份 tar 处置、新布局回滚演练/备份（当前仅一个 `mirage-b543ef6.bak`）**。
5. 既有候选：自适应同步周期、节点自动分组、只读账号/多用户、live 配置结构化表单、审计轮转等。

---

## 16. 相关文档

- 设计事实来源：[design.md](design.md)（D1–D18、§7.2/§7.5/§7.6、§13 退出码、§16 面板、§16.19 第一轮、§16.20 第二/三/四轮（§16.20.8/§16.20.9））
- UI：[panel-ui.md](panel-ui.md)、[kumo-reference.md](kumo-reference.md)、[screenshots/README.md](screenshots/README.md)、[panel-parity.md](panel-parity.md)
- 运维与运行态：[ops-runbook.md](ops-runbook.md)、[runtime-architecture.md](runtime-architecture.md)、[security-totp.md](security-totp.md)
- 优化与性能：[optimization-roadmap.md](optimization-roadmap.md)、[perf-report.md](perf-report.md)
- 发布：[release-notes-v0.3.0.md](release-notes-v0.3.0.md)、[release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)；历史：[release-notes-v0.2.2.md](release-notes-v0.2.2.md)、[release-notes-v0.2.1.md](release-notes-v0.2.1.md)、[release-notes-v0.2.0.md](release-notes-v0.2.0.md)、[release-notes-v0.1.0.md](release-notes-v0.1.0.md)、[release-checklist.md](release-checklist.md)
- 协作与入口：[AGENTS.md](../AGENTS.md)、[README.md](../README.md)、[CHANGELOG.md](../CHANGELOG.md)、[api/openapi.yaml](../api/openapi.yaml)

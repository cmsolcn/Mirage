# AGENTS.md

本文件是本仓库的**协作公约**，面向所有在此工作的 AI agent 与人类贡献者。
开始任何修改前，必须阅读本文件与 [`docs/design.md`](docs/design.md)；两者冲突时以设计文档为准，并先修正本文件。

---

## 1. 项目速览

| 项 | 内容 |
|---|---|
| 项目 | **Mirage** —— 「面板 + 同步器」统一项目：sync 把 3x-ui 订阅安全同步成本机 mihomo 配置；`mirage serve` 提供自研 mihomo/Xray 管理面板（阶段二） |
| 技术栈 | **Go 1.24+**；单静态二进制（`CGO_ENABLED=0`）；sync 依赖 `gopkg.in/yaml.v3`；阶段二面板：Go 标准库 + SolidJS/Vite/uPlot（Node 仅构建期）；Xray 适配依赖（grpc/protobuf）仅 `xray` build tag |
| 目标平台 | Linux + systemd（amd64 / arm64） |
| 当前状态 | **v0.1 发布准备完成**（待 VPS 真机验收后打 v0.1.0 tag）；**2026-12-14 进入阶段二**：统一项目重构（面板 + 同步器，P8/P8.5/P8.6/P8.7 完成 / v0.2.2 已发布：mihomo/Xray 面板、配置安全下发、主题/i18n/移动端、鉴权/CSRF/TOTP/限流、性能专项与预算证据已落地；`make release` 产物、10 张真实截图（含 Xray）、浏览器堆证据（2.4MiB@500）与 annotated tag `v0.2.2` 已推送；P8.6 增运行时设置/缓存/规则命中与 Provider/分组测速/日志暂停等能力；P8.7 增 Provider/连接详情与 Xray 配置下发页；P9 增订阅档案与节点导入/导出（内置订阅链接 /sub/{token}）；P10 完成除总览外 6 页 UI 统一整改（card/工具栏/表格栅格/移动端）；P11 订阅卡片增加流量/到期用量条（解析 Subscription-Userinfo）；P12 增订阅档案整包备份/恢复（JSON 导出、merge/replace 导入、配置页备份卡片）；P13 增「设置」页（主题/语言单选卡、备份迁移、关于/面板信息 `GET /api/v1/panel`）；P14 增 DNS 查询测试（设置页网络工具，经内核 `/dns/query`，`core.DNSTester` 可选能力，Xray 501 降级）；O1 增同步器状态与手动触发（总览「同步器状态」卡片、`GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`，`panel.yaml` `sync.*`）；O2 增 4 强调色主题（设置页单选卡）、i18n 残留清理、死代码删除与加载骨架；O3 增交互体验（hash 路由与筛选持久化、配置未保存离开确认与应用前 diff 预览、`/` 与 `Ctrl+S` 快捷键、连接/日志 CSV 导出）；O4 增功能补齐（订阅复制 `POST /profiles/{id}/duplicate`、全局节点导出 `GET /profiles/export`、写操作审计 `GET /audit/actions` + `internal/panel/audit`、设置页「操作审计」与订阅页复制/导出）；O5 增运维手册 `docs/ops-runbook.md`、v0.3.0 发布说明/清单与升级→回滚→再升级演练；优化排期见 `docs/optimization-roadmap.md`（O1–O5 已完成，**v0.3.0 tag 待用户确认**）；24h soak 与真机验收作为发布后验证回填） |
| 事实来源 | [`docs/design.md`](docs/design.md)（架构、决策 D1–D16、行为规范、§16 统一面板） |
| 计划 | [`docs/plan.md`](docs/plan.md)（M0–M8 已完成/发布准备 + 阶段二 P0–P8、验收标准、风险）；[`docs/optimization-roadmap.md`](docs/optimization-roadmap.md)（O1–O5 优化排期） |
| 用户文档 | [`README.md`](README.md)；运维手册 [`docs/ops-runbook.md`](docs/ops-runbook.md)；功能对照 [`docs/panel-parity.md`](docs/panel-parity.md)；优化排期 [`docs/optimization-roadmap.md`](docs/optimization-roadmap.md)；阶段二调研记录 [`docs/panel-v2-proposal.md`](docs/panel-v2-proposal.md) |
| 本地环境 | Debian 13；Go 1.24.4 已安装；Node v24 / npm 11（前端构建可用）；mihomo v1.19.34 生产二进制；xray 未安装 |

---

## 2. 绝对红线（违反即回滚该提交）

1. **不把未通过 `mihomo -t` 的配置写入 live 路径**（`/etc/mihomo/config.yaml`）。
2. **不破坏"失败不炸线"不变量**：任何失败路径要么不动 live，要么回滚到 `last-good`；新增路径必须说明失败行为。
3. **不提交真实密钥**：`sources.yaml`、sub-id、`secret`、UUID、真实节点/域名/服务器地址一律不得进入仓库；测试只用合成数据。
4. **单元/集成测试不得接触真实环境**：不访问真实面板、不启动真实 mihomo、不写 `/etc`、不修改用户网络配置；用 `httptest`、`t.TempDir()`、stub 二进制。
5. **v0.1 范围冻结，阶段二只按 §16 推进**：v0.1 不新增范围；`serve` 面板/常驻仅按 design D12–D16 与 P0–P8 实施；不做多租户/计费/订阅转换器，不接管 iptables/nftables（N9/N10）。
6. **不新增未登记依赖**。白名单：`gopkg.in/yaml.v3`；阶段二允许 `golang.org/x/crypto`（argon2id，P6）、`google.golang.org/grpc` + `google.golang.org/protobuf`（仅 `xray` build tag，P4）。前端 npm 依赖必须 `package-lock.json` 锁定并纳入体积门禁。新依赖先在 `docs/design.md` 说明理由并在此登记。
7. **不把 sub-id/secret/节点凭据写进**日志、错误信息、`state.json`、命令行参数；统一使用 `internal/log` 的脱敏函数。
8. **不改动超出任务写作用域的文件**；共享文件（`docs/design.md`、`docs/plan.md`、`AGENTS.md`、`go.mod`、`Makefile`）由 lead/integrator 统一修改。
9. **不配置 git remote、不 push** 是 v0.1 的历史约定，已由用户 2026-12-04 更新：允许 push 到 `github.com/cmsolcn/Mirage`；改历史只在用户明确要求时用 `--force-with-lease`，**打 tag 后禁止改写历史**。
10. **行为变更必须同步文档**：CLI、退出码、配置 schema、同步顺序、决策变更 → 同时更新 `docs/design.md`，提交信息注明决策编号（D1–D16）。
11. **面板不得绕过安全下发**：任何配置 apply 必须走 L1 + 内核原生校验 + diff + 原子写 + 探测 + last-good 回滚（D15）；禁止面板直接写 live。
12. **前端/后端预算不得回退**：首屏 JS gzip ≤120KB、CSS ≤15KB、浏览器堆 ≤25MB@500 连接、后端 RSS ≤80MB@5k 连接（§16.4）；超预算即阻断合并。

---

## 3. 架构边界

依赖方向（禁止反向、禁止循环）：

```
cmd/mirage → internal/cli → internal/app → 功能包（config/fetch/merge/patch/validate/deploy/state）→ internal/model
                       ↘ internal/panel（阶段二）→ {hub, core, adapters, configstore, auth, obs} → internal/model
                                                ↘ internal/fsutil · internal/log · internal/version
```

| 包 | 职责 | 约束 |
|---|---|---|
| `internal/cli` | 参数解析、子命令、退出码映射、人类可读输出 | 不写业务逻辑；不直接发 HTTP/写文件 |
| `internal/app` | 串流水线、失败策略、状态提交 | 唯一编排者；通过接口调用功能包 |
| `internal/config` | 三个 YAML 输入严格解析与校验 | 不做网络/文件写入 |
| `internal/fetch` | 订阅 HTTP 拉取 | 只返回数据+元数据，不解析业务模型 |
| `internal/merge` | 深合并、指令、占位、默认分组、悬空检查 | 纯函数；无 I/O |
| `internal/patch` | 节点字段补丁 | 纯函数；无 I/O |
| `internal/validate` | L1 检查 + 调用 `mihomo -t` | exec 必须有超时 |
| `internal/deploy` | 原子写、controller 重载、探测、回滚 | 副作用集中于此 |
| `internal/state` | `state.json`、文件锁、幂等 | 不含密钥 |
| `internal/fsutil` / `internal/log` / `internal/version` | 基础设施 | 无业务依赖 |
| `internal/panel`（阶段二） | `serve` 子命令、HTTP/SSE、鉴权、静态资源嵌入、统一 Core Adapter、配置仓库 | 不得被同步流水线反向依赖；前端资源 `embed` |
| `web/`（阶段二） | SolidJS + Vite 源码；构建产物 embed 进二进制 | 产物不进仓库；体积预算进 CI |

- 外部副作用（HTTP、`exec`、时钟、文件系统）必须可通过接口注入，生产实现与测试实现分离。
- 新增包/改变依赖方向：先更新 `docs/design.md §4.3`。

---

## 4. 构建、测试与检查

> 构建与检查以 `Makefile` 为准（M1 起可用；阶段二增加 web 任务）；以下命令均已在 M1 验证。

```bash
# 环境（Debian 13）
apt-get install -y golang-go          # Go 1.24；或使用官方 tarball
go version

# 日常
make build        # CGO_ENABLED=0 go build -trimpath ./cmd/mirage
make test
make vet
make fmt
make lint         # gofmt -l + go vet；可选 staticcheck
make web-build    # 构建前端并生成 embed 资源（Node 仅构建期；P0 起）
make web-check    # 前端类型/构建 + 首屏 gzip 体积门禁（P0 起）
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1000  # 截图/浏览器堆（需 chromium --remote-debugging-port=9333）

# 提交前（必须全绿）
go build ./... && go vet ./... && go test ./... -count=1 && test -z "$(gofmt -l .)"

# 真实内核 E2E（手动，需要 mihomo + 真实环境；不进 CI）
scripts/e2e-real.sh
```

测试分层（详见 `docs/plan.md §4`）：

- **单元**：merge/patch/config/state/fsutil/log —— 表驱动 + golden。
- **集成**：fetch/app/validate/deploy —— `httptest` 假面板/假 controller + stub `mihomo` + `t.TempDir()`。
- **真机 E2E**：手动，用户环境；结论回填 `design.md §12.7`。

规则：不得 `t.Skip` 掉失败测试（环境依赖需注释原因）；golden 更新必须人工 review diff；失败信息必须定位到具体步骤。

---

## 5. 代码风格

- 标准库优先；错误用 `fmt.Errorf("...: %w", err)` 包装，`errors.Is/As` 判断；除 `main` 顶层外不 `panic`。
- 日志统一 `log/slog`（输出 stderr）；CLI 的正常结果输出才用 stdout；禁止散落 `fmt.Println`。
- 时间/HTTP client/文件操作/exec 通过注入，便于测试；exec 禁止拼接 shell 字符串，统一参数数组 + 超时。
- mirage 自有 YAML 用严格模式（`KnownFields(true)`）；订阅配置解析为 `map[string]any`（前向兼容）。
- 输出必须确定性（design D11）：同输入两次渲染字节一致。
- 文件权限显式设置（不依赖 umask）：mirage 配置 0600、live config 0640、目录 0700。
- 包名小写单词；导出符号必须有文档注释；标识符英文，注释/文档中文可。
- 前端：`web/` 内 SolidJS + TypeScript + Vite；不引入运行时 CDN/外链字体/PWA；组件按页面分包；高频列表必须虚拟化；构建产物不进仓库。

---

## 6. Git 工作流

- 本地 `main` 分支直进（单人项目）；大改动用 `feature/<name>`。
- 提交信息：Conventional Commits（`feat/fix/docs/test/refactor/chore`），中文描述可用。
- 一个提交只做一件事；提交前必须通过 §4 检查；**不提交**二进制、生成配置、真实输入文件。
- 不配置 remote、不 push、不 force-push 已提交历史。
  - **2026-12-04 更新**：remote 已配置 `git@github-mirage:cmsolcn/Mirage.git`，用户已授权 push；改历史仅限用户明确要求且必须 `--force-with-lease`；**打 tag 后禁止改写历史**。
- 版本：`v0.1.0` tag 待 VPS 真机验收后打；阶段二发布 `v0.2.0`；`version` 通过 `-ldflags -X` 注入。

---

## 7. 安全与密钥

- 测试 fixture 中：UUID 用 `00000000-…`、域名用 `example.com`、IP 用 `127.0.0.1`/文档保留段。
- 新增日志/错误信息先考虑脱敏；URL 只允许输出 scheme+host+path 前缀，sub-id 段打码。
- 执行外部二进制前校验路径；不执行用户可控的任意命令。
- 发布前检查：`journalctl`、`state.json`、`ps`、git 历史中无真实凭据。

---

## 8. 多 Agent 协作规则（使用 Agent Teams 时）

- 每个 agent 只修改自己任务声明的写作用域；共享文件由 lead/integrator 统一改。
- 任务描述写清：目标、写作用域、依赖、验收命令；可能冲突的任务加 `blocked_by`。
- 并行任务不得同时运行会互相覆盖的生成脚本/格式化命令。
- 完成后由 integrator 复核最终 diff 并跑全量检查；子 agent 的结果需被实际验证，不能只凭自述。

---

## 9. 文档维护

- `docs/design.md` 是事实来源：**先改文档、再改代码**；决策变更保留原决策说明并标注取代关系。
- `docs/plan.md`：里程碑完成时勾选并记录验收证据（命令 + 输出摘要）。
- `README.md`：面向使用者（安装/快速开始/配置/故障排查），不写内部实现细节。
- 文档语言：中文为主，技术标识英文；链接必须相对路径可点。

---

## 10. 待人工确认事项

1. **POC-4**（TUN 冒烟，design §12.5）需要真实 VPS：目标 VPS 已确认为 **Debian 12 arm64**（2026-12-04），待用户执行 `scripts/e2e-real.sh`（含真机安装/重启/timer/POC-4/POC-5）并回传结果；POC-1/2/3 已完成并回填 design §12/§14（结论以实测为准，**不得编造**）。
2. **GitHub owner / Go module path**：已确认 owner=`cmsolcn`，Go module path=`github.com/cmsolcn/mirage`（2026-12-04 全仓库替换完成）。
3. **LICENSE**：**MIT**（2026-12-04 用户确认，见仓库根 `LICENSE`）。
4. **目标 VPS 发行版/架构**：**Debian 12 arm64**（2026-12-04 用户确认）；真机验收由用户执行，结果回填 design §12.5/§12.7 与 `docs/release-checklist.md`。
5. **是否接受 30 分钟固定同步周期**（v0.1 固定；自适应在 v0.2）。
6. **阶段二可选项**：面板认证已实现单账号 + 可选 TOTP（P6）；只读账号/多用户角色、P4 双核并存是否允许、`mirage-xray` 变体是否单独发布仍待确认。

---

## 11. Definition of Done（每个任务）

- [ ] 行为与 `docs/design.md` 一致（不一致则先更新设计文档）
- [ ] 所有失败路径有明确退出码与日志，且不破坏"失败不炸线"不变量
- [ ] 新增/修改逻辑有对应测试；`go test ./...` 全绿；`go vet` 干净；`gofmt -l .` 为空
- [ ] 无真实密钥/个人信息进入仓库
- [ ] 相关文档（design/plan/README 按需）已同步
- [ ] 阶段二涉及前端时：`make web-check` 通过且体积/内存预算未回退
- [ ] 提交信息符合规范、变更可独立回滚

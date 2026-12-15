# AGENTS.md

本文件是本仓库的**协作公约**，面向所有在此工作的 AI agent 与人类贡献者。
开始任何修改前，必须阅读本文件与 [`docs/design.md`](docs/design.md)；两者冲突时以设计文档为准，并先修正本文件。最近一次全量校对：**2026-12-15**（v0.3.0 收尾文档重写）。

---

## 1. 项目与当前状态

| 项 | 内容 |
|---|---|
| 项目 | **Mirage** —— 「面板 + 同步器」统一项目：`mirage sync` 把 3x-ui 订阅安全同步成本机 mihomo 配置；`mirage serve` 提供自研 mihomo/Xray 管理面板 |
| 技术栈 | **Go 1.24+**；单静态二进制（`CGO_ENABLED=0`）；sync 依赖 `gopkg.in/yaml.v3`；面板：Go 标准库 + SolidJS/Vite/uPlot（Node 仅构建期）；Xray 适配依赖（grpc/protobuf）仅 `xray` build tag；argon2id 用 `golang.org/x/crypto` |
| 目标平台 | Linux + systemd（amd64 / arm64）；目标 VPS 为 **Debian 12 arm64**（用户确认，真机验收待执行） |
| 当前状态 | **P0–P14 + O1–O5 已收口；v0.3.0 为 2026-12-15 收尾校验后的发布候选，tag 与 GitHub Release 待用户确认（尚未打 tag）**；最新正式 tag 为 **v0.2.2**；`v0.1.0` 未单独打 tag（内容随 v0.2.0 交付） |
| 生产运行 | `/home/Mirage` 运行 `0.3.4-dev`（commit `ec5e061`，2026-12-15 升级并验证）；回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak` = `0.3.3-dev`（`c5fe4bb`）；四服务 active（`mirage-panel`/`mirage-kernel`/`mirage-dashboard`/`mirage-sync.timer`） |
| 当前生产事件 | 上游 3x-ui 面板 TLS 证书过期 → 同步以 `69` 失败；live 与 `last-good` sha 未变（`last_result=source-unavailable`、`reload_pending=false`）；需上游续期，属预期保护行为（详见 README 故障排查与 ops-runbook） |
| 事实来源 | [`docs/design.md`](docs/design.md)（架构、决策 D1–D16、行为规范、§16 统一面板；TLS 分类 §7.2；退出码 §13） |
| 计划与验收 | [`docs/plan.md`](docs/plan.md)（M0–M8、P0–P14、O1–O5 的验收证据）；[`docs/optimization-roadmap.md`](docs/optimization-roadmap.md)（O1–O5 收口与后续建议） |
| 契约 | [`api/openapi.yaml`](api/openapi.yaml)（v0.3.0 全量 HTTP/SSE 契约：56 ops / 50 paths / 69 schemas；路由以 `internal/panel/server/server.go` 为准） |
| 用户与运维文档 | [`README.md`](README.md)（用户入口）；[`docs/ops-runbook.md`](docs/ops-runbook.md)（运维手册）；[`docs/runtime-architecture.md`](docs/runtime-architecture.md)（运行态与模块）；[`docs/panel-ui.md`](docs/panel-ui.md)、[`docs/panel-parity.md`](docs/panel-parity.md)、[`docs/perf-report.md`](docs/perf-report.md)、[`docs/security-totp.md`](docs/security-totp.md) |
| 本地环境 | Debian 13；Go 1.24.4；Node v24 / npm 11（前端构建/测试可用）；Chromium（截图/浏览器堆）；mihomo v1.19.34 生产二进制；**xray-core 本机未安装**（Xray 能力仅在 Xray-core v26.11.9 沙盒验证；`xray` 标签构建/单测可本机执行） |
| 收尾日期 | 统一用 **2026-12-15**；发布候选证据见 [`docs/release-notes-v0.3.0.md`](docs/release-notes-v0.3.0.md) 与 [`docs/release-checklist-v0.3.0.md`](docs/release-checklist-v0.3.0.md) |

---

## 2. 绝对红线（违反即回滚该提交）

1. **不把未通过内核原生校验的配置写入 live**：mihomo 用 `mihomo -t`（Xray 用 `xray run -test`）；失败绝不替换 live。
2. **不破坏「失败不炸线」不变量**：任何失败路径要么不动 live，要么回滚到 `last-good`；回滚也失败必须明确报告（同步退出 `70`；面板 apply 返回 `500 + rolled_back=false` 并提示人工介入），不得静默吞掉。新增路径必须说明失败行为。
3. **不提交真实密钥/真实环境信息**：`sources.yaml`、sub-id、controller `secret`、UUID、真实节点/域名/IP/端口/订阅路径、面板密码或哈希、TOTP 密钥一律不得进入仓库、截图、日志、审计或文档示例；测试与截图只用合成数据（`*.example.com`、全零 UUID、`127.0.0.1`/文档保留段、临时目录）。生产 `state.json` 的 `last_error` 可能含脱敏后的上游地址，禁止原样复制到仓库。
4. **单元/集成测试不得接触真实环境**：不访问真实面板、不启动生产 mihomo、不写 `/etc`、不修改用户网络配置；用 `httptest`、`t.TempDir()`、stub 二进制、mock 内核。真实 E2E（`scripts/e2e-real.sh`）仅手动执行，不进 CI。
5. **范围边界**：统一项目按 design D12–D16 与已收口的 P0–P14 / O1–O5 推进；不做多租户/计费/订阅转换器，不接管 iptables/nftables（N9/N10）；新功能/新端点先更新 `docs/design.md` 与 `api/openapi.yaml`，不擅自扩范围。
6. **不新增未登记依赖**。Go 直接依赖白名单：`gopkg.in/yaml.v3`；`golang.org/x/crypto`（argon2id）；`google.golang.org/grpc` + `google.golang.org/protobuf`（仅 `xray` build tag）。前端 npm 依赖必须由 `web/package-lock.json` 锁定并纳入体积门禁；禁止运行时 CDN/外链字体/PWA。新依赖先在 `docs/design.md` 说明理由并在此登记。
7. **不把凭据写进日志、错误信息、`state.json`、审计、命令行参数、全局节点导出**：统一用 `internal/log` 脱敏（URL 只留 scheme+host+路径前段，sub-id 打码）；审计不含请求体/凭据/配置正文（`detail` ≤200 字符）；导出只含节点，不含订阅 URL/token/userinfo。
8. **不改动超出任务写作用域的文件**；共享文件（`docs/design.md`、`docs/plan.md`、`AGENTS.md`、`go.mod`、`Makefile`、`api/openapi.yaml`、`.github/workflows/ci.yml`）由 lead/integrator 统一修改。**子 agent 不执行 `git commit` / `git tag` / `git push`**，由 lead 提交。
9. **Git 纪律**：`main` 直进可 push 到 `github.com/cmsolcn/Mirage`；不改写已提交历史；`--force-with-lease` 仅在用户明确要求时使用；**打 tag 后禁止改写历史**；`v0.3.0` tag 必须等用户确认后再创建，未确认前不得声称已发布。
10. **行为/契约变更必须同步文档**：CLI、退出码、配置 schema、同步顺序、API、错误分类、状态语义、审计字段 → 同步更新 `docs/design.md` / OpenAPI / README / CHANGELOG / 发布文档；提交信息注明决策编号（D1–D16）。**文档与实现不得矛盾**。
11. **面板不得绕过安全下发（D15）**：任何配置 apply 必须走 L1 + 内核原生校验 + diff + 原子写 + 重载/重启 + 探测 + `last-good` 回滚（+审计）；禁止面板直接写 live。Xray 的 `XrayStore` 同样遵守。
12. **前端/后端预算不得回退**：首屏 JS gzip ≤120KB、CSS ≤15KB、浏览器 JS 堆 ≤25MB@500 连接、后端 RSS ≤80MB@5k 连接、空闲 CPU ≤1%（§16.4）；超预算即阻断合并。
13. **文档与发布纪律**：不虚构测试、生产、E2E、soak、真机或浏览器堆结果；未执行项保持 ⏳；文档中的版本表述统一为「最新 tag v0.2.2 / v0.3.0 发布候选 tag 待确认 / 生产 0.3.4-dev ec5e061」；不修改/删除非 git 部署文档（`/home/Mirage/*.md`、`/root/*.md` 等）；不修改仓库外文件；旧截图路径不得再引用；不提交 `dist/`、二进制、生成物、真实配置。

---

## 3. 仓库结构与架构边界

```
cmd/mirage/                 入口（main）
internal/                   同步器 + 面板（见下表）
api/openapi.yaml            v0.3.0 全量 HTTP/SSE 契约（56 ops / 50 paths / 69 schemas）
api/xray/stats/v1/          Xray 最小 wire-compatible stats proto（仅 xray tag 编译）
web/                        SolidJS + Vite + uPlot 前端源码、vitest、体积门禁脚本；产物 embed，不入库
deploy/                     systemd unit 模板（mirage-sync.service/.timer、mirage-panel.service、mihomo.service.example）与示例 YAML
scripts/                    install.sh、e2e-real.sh、perf.sh、ui-shots.mjs
docs/                       当前规范/运维/参考文档 + 历史发布记录 + screenshots/
.github/workflows/ci.yml    CI：check（含 xray 测试/交叉构建）+ web（vitest/预算）
Makefile                    构建、测试、前端、perf、release 入口
```

- `docs/screenshots/`：**当前 UI 截图集 19 张 + `README.md`**（浅色中文 10、深色 4、移动 3、英文 2；全部 mock 内核 + 合成数据）。旧的分阶段验收截图已清理；新增/替换截图必须同步 `README.md`，不得引用已删除路径。
- 构建产物不入库：`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、`web/node_modules`；`internal/panel/webui/dist/` 仅跟踪 `.keep`（前端构建时填充）。`web/node_modules` 可在本地保留作开发依赖。
- 生产布局（`/home/Mirage`）与标准安装（`/opt/mirage`、`/etc/mirage`）不同，见 [`docs/runtime-architecture.md`](docs/runtime-architecture.md) 与 [`docs/ops-runbook.md`](docs/ops-runbook.md)。

依赖方向（禁止反向、禁止循环）：

```
cmd/mirage → internal/cli → internal/app → 同步功能包（config/fetch/merge/patch/validate/deploy/state）→ internal/model
                       ↘ internal/panel → {server, hub, core, adapters, configstore, profiles, audit, syncview, auth, panelcfg, mock, webui} → internal/model
                                                ↘ internal/fsutil · internal/log · internal/version
```

| 包/目录 | 职责 | 约束 |
|---|---|---|
| `internal/cli` | 参数解析、子命令（init/sync/status/rollback/serve/version）、退出码映射、人类可读输出 | 不写业务逻辑；不直接发 HTTP/写文件 |
| `internal/app` | 同步流水线编排、失败策略、状态提交 | 唯一编排者；通过接口调用功能包 |
| `internal/config` | 三个 YAML 输入严格解析与校验 | 不做网络/文件写入 |
| `internal/fetch` | 订阅 HTTP 拉取与 TLS/网络错误分类 | 只返回数据/元数据；错误文案与分类见 design §7.2；TLS 校验不可跳过 |
| `internal/merge` / `patch` | 深合并、指令、占位、默认分组、悬空检查；节点字段补丁 | 纯函数；无 I/O |
| `internal/validate` / `deploy` / `state` | L1 + `mihomo -t`；原子写/重载/探测/回滚；`state.json` + 锁 + 幂等 | exec 必须有超时；回滚语义见 design §8 |
| `internal/panel`（`server`/`hub`/`core`/`adapters`/`configstore`/`auth`/`webui`） | `serve` 子命令、HTTP/SSE、鉴权/CSRF/TOTP、统一 Core Adapter、配置安全下发 | 不得被同步流水线反向依赖；前端资源 `embed`；D15 |
| `internal/panel/profiles` / `audit` / `syncview` / `panelcfg` / `mock` | 订阅档案与内置 `/sub/{token}`；写操作审计；同步状态投影；panel.yaml 严格解析；mock 内核 | 凭据/审计/导出边界见红线 3、7；同步器状态只读 |
| `web/` | SolidJS + Vite 源码；构建产物 embed 进二进制 | 产物不进仓库；体积/内存预算进 CI；不引入运行时 CDN |
| `api/openapi.yaml` | 面板 HTTP/SSE 契约（鉴权与 CSRF、错误语义） | 路由/字段变更必须同步契约；历史「仅 P0–P3」限制已解除 |

- 外部副作用（HTTP、`exec`、时钟、文件系统）必须可通过接口注入，生产实现与测试实现分离。
- 新增包/改变依赖方向：先更新 `docs/design.md` §4.3。

---

## 4. 本地环境

- Debian 13 amd64；Go 1.24.4；Node v24 / npm 11；Chromium（CDP 截图）；`mihomo v1.19.34` 可用（生产二进制 `/home/Mirage/bin/mihomo`，本地测试可用系统安装的等价版本）。
- **xray-core 未安装在开发/生产机**；Xray 能力由 `-tags xray` 构建与单测覆盖，真实 Xray 行为来自 Xray-core v26.11.9 沙盒验证。生产 `core.kind=mihomo`。
- 生产（`/home/Mirage`）：linux/amd64、`www` 用户、mihomo v1.19.34、nginx 1.30.6；目标 VPS（Debian 12 arm64）真机验收仍未执行。
- 生产/仓库外文档（`/home/Mirage/*.md`、`/root/*.md`、`README-DEPLOY.md.bak-*` 等）不属仓库资产，按用户要求本轮**不修改、不删除**；对外说明以仓库文档为准。

---

## 5. 构建、测试与检查

```bash
# 构建
make build                                   # CGO_ENABLED=0 go build -trimpath（默认 --pprof 等未启用）
make build-xray BIN=mirage-xray              # Xray 能力变体（-tags xray）
make web-build                               # 构建前端并复制到 internal/panel/webui/dist（Node 仅构建期）
make release RELVER=0.3.0                   # 先 web-build；产出 dist/ 4 二进制 + SHA256SUMS（不入库）

# 后端检查
make check                                   # CGO_ENABLED=0 build + vet + test + gofmt 检查
make lint                                    # gofmt -l + go vet
go test -tags xray ./... -count=1            # xray 构建标签测试（CI 必跑；serve 测试已拆分 noxray/xray）
go vet -tags xray ./...
go test -race ./... -count=1                 # 并发相关改动/发布前必跑
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /tmp/mirage-arm64 ./cmd/mirage

# 前端检查
cd web && npm test                           # vitest（7 文件；2026-12-15 为 33 passed）
make web-check                               # tsc + vite build + 首屏 gzip 体积门禁（JS≤120KB / CSS≤15KB）
node web/scripts/check-budgets.mjs           # 仅体积检查（需已有构建）

# 性能、E2E、截图
make perf                                    # 5000 连接 + 10s mock 内核（scripts/perf.sh）
scripts/perf.sh --connections 5000 --duration 10 [--soak 86400]
scripts/e2e-real.sh --url '<订阅URL>' --mihomo /path/to/mihomo   # 手动、真实 mihomo、默认关 TUN；不进 CI
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100  # 需 Chromium --remote-debugging-port=9333
```

- **CI**（`.github/workflows/ci.yml`）：
  - `check` job：`make check` → `go build -tags xray ./... && go vet -tags xray ./...` → `go test -tags xray ./... -count=1` → linux/arm64 交叉构建。
  - `web` job：`npm ci` → `npm test` → `make web-check`。
- **Makefile 默认值**：`VERSION ?= 0.3.4-dev`、`RELVER ?= 0.3.0`；命令行可覆盖。`make check` 不包含 xray 标签测试、race、前端测试；这些由 CI/发布前单独执行。
- **测试分层**（详见 `docs/plan.md` §4）：单元（表驱动 + golden）；集成（`httptest` 假面板/假 controller + stub mihomo + `t.TempDir()`）；面板测试（mock 内核、configstore、auth、profiles、audit、syncview、xray tag）；真实内核 E2E（手动，用户环境）。
- **规则**：不得 `t.Skip` 掉失败测试（环境依赖需注释原因）；golden 更新必须人工 review diff；失败信息必须定位到具体步骤；新增/修改逻辑必须有测试；涉及 `serve` 的测试按 `xray` 标签拆分，xray 构建不得绑定固定 8081/6060 端口。
- **2026-12-15 收尾基线**：`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`、xray 构建与 arm64 交叉构建全绿；vitest 7 文件 33 passed；`make web-check` JS 75.0KB / CSS 12.6KB；`scripts/e2e-real.sh` 沙箱 PASS=13 FAIL=0；perf 5000/10s 数据见 `docs/perf-report.md`；`make release RELVER=0.3.0` 从 `ec5e061` 验证构建成功（最终 tag 确认后需重建）。
- **截图/文档基线**：截图必须用合成数据与 mock 内核采集，记录日期与构建；`docs/screenshots/README.md` 为索引；旧分阶段截图路径不得出现。

---

## 6. 代码风格

- 标准库优先；错误用 `fmt.Errorf("...: %w", err)` 包装，`errors.Is/As` 判断；除 `main` 顶层外不 `panic`。
- 日志统一 `log/slog`（stderr）；CLI 正常结果输出才用 stdout；禁止散落 `fmt.Println`。日志/错误先考虑脱敏。
- 时间/HTTP client/文件操作/exec 通过注入，便于测试；exec 禁止拼接 shell 字符串，统一参数数组 + 超时；不执行用户可控任意命令。
- mirage 自有 YAML 严格模式（`KnownFields(true)`）；订阅配置解析为 `map[string]any`（前向兼容）。
- 输出必须确定性（design D11）：同输入两次渲染字节一致。
- 文件权限显式设置（不依赖 umask）：mirage 配置 0600、live config 0640、目录 0700/0750；生产 live 0640 `www:www`，配置 0600。
- 包名小写单词；导出符号必须有文档注释；标识符英文，注释/文档中文可。
- 前端：`web/` 内 SolidJS + TypeScript + Vite；不引入运行时 CDN/外链字体/PWA；组件按页面分包；高频列表必须虚拟化；构建产物不进仓库；登录/会话响应解析用纯函数（如 `parseSessionResponse`）并补 vitest；Icon 等复用节点用工厂函数创建，避免 Solid 搬移 DOM。
- Xray 代码用 `//go:build xray` 隔离；默认构建保持轻量；无 tag 时提供 stub 降级；涉及 Xray 的修复必须同时跑 xray 构建/vet/test。
- 配置下发必须经 D15 流水线；错误映射保持可读且稳定（400 校验/请求错误；500 下游错误或回滚结果；501 未启用/不支持；409/504 并发与超时），不得静默吞掉回滚失败。
- 审计/导出遵循最小化：审计无请求体/凭据/配置正文，`detail`/target 截断并去换行；导出不含 URL/token/userinfo。

---

## 7. Git 工作流

- 本地 `main` 分支直进（单人项目）；大改动用 `feature/<name>`。
- 提交信息：Conventional Commits（`feat/fix/docs/test/refactor/chore`），中文描述可用；一个提交只做一件事；提交前必须通过 §5 检查；**不提交**二进制、`dist/`、生成配置、真实输入文件、`web/dist`、内嵌前端构建产物、`node_modules`。
- remote：`git@github-mirage:cmsolcn/Mirage.git`（用户已授权 push）；**打 tag 后禁止改写历史**；`--force-with-lease` 仅在用户明确要求时使用；不替用户创建/推送未确认的 tag。
- **版本与 tag 规则**：
  - 已存在正式 tag：`v0.2.0`、`v0.2.1`、`v0.2.2`（annotated）；**最新正式 tag 为 `v0.2.2`**。
  - `v0.3.0`：**发布候选，tag 尚未创建**；必须等用户确认后，在最终收尾提交（docs-only，不改代码/二进制）上创建 annotated tag、推送并做 GitHub Release。确认前不得声称 v0.3.0 已发布。
  - `v0.1.0`：从未单独打 tag；内容已并入 `v0.2.0`，不要补打 tag。
  - 打 tag 后禁止改写历史；不要移动/重建已有 tag。
- 版本注入：`-ldflags -X internal/version.{Version,Commit,Date}`；`make build` 默认 `0.3.4-dev`；`make release RELVER=0.3.0` 产出 `0.3.0` 发布产物。生产运行 0.3.4-dev（`ec5e061`）与发布验证构建（`0.3.0`，同一提交 `ec5e061`）是不同构建标签，不是两个代码版本。
- 发布构建流程（用户确认 tag 后）：确认 HEAD/CI → 在最终 tag 提交上 `make release RELVER=0.3.0`（自动先 `web-build`）→ 生成 `dist/` 4 二进制 + `SHA256SUMS` → 打 annotated tag 并推送 → 网页创建 GitHub Release 上传 4 二进制与 `SHA256SUMS`（本机无 `gh`/token）；`dist/` 不入库，收尾时清理。
- 子 agent 只改自己作用域，**不 commit/push/tag**；lead/integrator 负责最终 diff 复核、全量检查与提交。

---

## 8. 安全与密钥

- 测试 fixture：UUID 用 `00000000-…`、域名用 `example.com`、IP 用 `127.0.0.1`/文档保留段；截图数据全合成（`*.example.com`、全零 UUID、临时 state），不得含真实节点/订阅。
- 新增日志/错误信息先考虑脱敏；URL 只允许输出 scheme+host+路径前段，sub-id 段打码；TLS 错误诊断也须脱敏。
- 订阅拉取始终校验证书；**不得跳过 TLS 校验**；当前不支持自定义 CA/mTLS（系统信任库或 `SSL_CERT_FILE` 生效）；上游证书过期/不受信任由上游续期或修复信任链解决。
- 面板：默认仅监听 `127.0.0.1`；对外必须 HTTPS 反代 + `auth.enabled=true` + `cookie_secure: true`；`auth.enabled=true` 但缺 `auth.file` 时启动即失败；用户文件仅存 argon2id 哈希与可选 TOTP 密钥（0600）；`/healthz` 只返回版本/时间；`/sub/{token}` 无鉴权、token 即凭据，按密码保护；未启用鉴权时 `/api/v1/auth/*` 不挂载。
- 审计边界：`actions.jsonl`/`audit.jsonl` 0600、只追加、无自动轮转；不含请求体/凭据/配置正文；`detail` ≤200、`target` ≤120；生产按需人工归档。
- 备份与导出：订阅档案整包备份含节点凭据，按密钥保管；全局节点导出不含订阅 URL/token/用量；备份/导出接口需鉴权。
- 发布前检查：`journalctl`、`state.json`、`ps`、git 历史、文档与截图中无真实凭据/上游 IP/路径/密码哈希；仓库外部署资产（初始密码文件、非 git MD）由用户处置并在交接中提醒（不写入公开文档）。
- 生产未启用 pprof；仅排障/压测时临时在 `127.0.0.1:6060` 开启，用完移除；`scripts/perf.sh` 的 mock 实例自带 `--pprof`。

---

## 9. 文档地图与维护

**当前文档（随代码与收尾状态同步）**：

| 文档 | 定位 | 维护要求 |
|---|---|---|
| [`docs/design.md`](docs/design.md) | 事实来源：架构、D1–D16、§7.2 TLS 分类、§13 退出码、§16 面板 | **先改文档再改代码**；决策变更保留原说明并标注取代关系 |
| [`docs/plan.md`](docs/plan.md) | 里程碑与验收证据（M0–M8、P0–P14、O1–O5） | 完成时勾选并记录命令 + 输出摘要；不虚构 |
| [`README.md`](README.md) | 面向使用者的入口：安装/配置/运维/截图/排障/测试发布/文档索引 | 不写内部实现细节；版本/状态与事实一致；截图只用当前集 |
| [`docs/ops-runbook.md`](docs/ops-runbook.md) | 生产运维：布局、健康检查、升级/回滚、故障、凭据轮换、回填清单 | 以生产实际 unit/路径为准；命令可复制 |
| [`docs/runtime-architecture.md`](docs/runtime-architecture.md) | 运行态：拓扑、进程/端口、文件权限、模块职责、当前实例状态 | 与生产一致；变更后更新「当前实例状态」 |
| [`docs/panel-ui.md`](docs/panel-ui.md) | UI 规范、页面设计与验收记录 | 与当前 UI/交互一致；不引用旧截图 |
| [`docs/optimization-roadmap.md`](docs/optimization-roadmap.md) | O1–O5 收口与后续优化建议 | 收口项不保留为待办 |
| [`docs/panel-parity.md`](docs/panel-parity.md) | 与 MetaCubeXD 的功能对照 | 能力变化时更新 |
| [`docs/perf-report.md`](docs/perf-report.md) | 性能/内存预算证据与复现 | 实测数据须注明环境与命令 |
| [`docs/security-totp.md`](docs/security-totp.md) | TOTP 启用指南 | 与 auth 实际行为一致 |
| [`docs/screenshots/README.md`](docs/screenshots/README.md) | 当前 19 张 UI 截图索引、合成数据说明、复现方法 | 截图替换/新增必须同步；不出现已删路径 |
| [`api/openapi.yaml`](api/openapi.yaml) | v0.3.0 全量 HTTP/SSE 契约 | 路由/字段/鉴权/错误语义变更必须同步；不得回退为仅 P0–P3 |
| [`CHANGELOG.md`](CHANGELOG.md)、[`AGENTS.md`](AGENTS.md) | 变更记录；协作公约 | 保留历史版本小节；当前状态与事实一致 |
| [`docs/release-notes-v0.3.0.md`](docs/release-notes-v0.3.0.md)、[`docs/release-checklist-v0.3.0.md`](docs/release-checklist-v0.3.0.md) | **当前发布候选**的说明、升级/回滚、逐项证据与待办 | 未执行项保持 ⏳；不声称 tag 已打/已发布 |

**历史文档（保留追溯，不代表当前状态）**：

- 发布记录：[`docs/release-notes-v0.1.0.md`](docs/release-notes-v0.1.0.md)（未单独发布）、[`docs/release-checklist.md`](docs/release-checklist.md)（v0.1 时代）、v0.2.0 / v0.2.1 / v0.2.2 的 release notes 与 checklist。
- 调研/参考：[`docs/panel-v2-proposal.md`](docs/panel-v2-proposal.md)（已采纳调研记录）、[`docs/kumo-reference.md`](docs/kumo-reference.md)（UI 参考记录）。
- 维护历史文档时：只做状态标注/事实纠错，不把旧状态写成当前状态；若需变更，在文件顶部明确「历史记录」。

**文档维护规则**：

- 当前 vs 历史：当前文档用最新事实（tag、生产版本、验证结果、待办）；历史发布记录保留当时结果并标注状态；`v0.3.0` 发布说明/清单属当前候选文档。
- 中文为主，技术标识英文；相对链接必须可点且指向存在文件；完成后检查链接与代码围栏配对；不使用会失效的旧截图路径。
- 生产机上非 git 部署文档（`/home/Mirage/*.md`、`/root/*.md` 等）不在仓库维护范围，**本轮不修改/不删除**；如需更新由用户另行决定。
- 文档改动由 lead 统一提交；同一轮多人改文档时按写作用域分工，避免互相覆盖。

---

## 10. Agent Teams 规则（使用 Agent Teams 时）

- 每个 agent 只修改自己任务声明的写作用域；共享文件由 lead/integrator 统一改；子 agent 不执行 git 提交/打 tag/推送。
- 共享任务板流程：`team_task_list` → `team_task_get` → 用当前 revision `claim` → 执行 → `complete`；任务描述写清目标、写作用域、依赖、验收；有依赖/可能冲突时用 `blocked_by`。
- 并行任务不得同时运行会互相覆盖的生成/格式化命令（`make web-build`、`make fmt`、`make release`、截图采集、清理构建产物等）；如必须运行，先协调或由 lead 串行执行。
- 不修改他人写作用域内的文件；不修改仓库外文件（尤其 `/home/Mirage` 非 git MD）；不跑会写生产环境的命令；生产状态只读核对。
- 完成后回报：每文件改动摘要、关键事实/版本表述、链接与围栏自检结果、仍存疑点；**证据优先于自述**，不得虚构执行结果。
- lead 负责等待/收集子 agent 结果、复核最终 diff、运行全量检查（`make check`、xray 测试、race、vitest、web-check 等）并提交；子 agent 结果需被实际验证。

---

## 11. 待人工确认事项

1. **`v0.3.0` tag 与 GitHub Release（待用户确认）**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` annotated tag 尚未创建。用户确认后：在最终收尾提交（docs-only）上重新 `make release RELVER=0.3.0` → 打 tag → 推送 → 网页创建 GitHub Release（上传 4 二进制 + `SHA256SUMS`，粘贴发布说明）；本机无 `gh`/token。**打 tag 后禁止改写历史**。收尾后 `dist/` 等构建产物清理，不入库。
2. **生产升级/回滚收尾**：生产已升级到 `0.3.4-dev`（`ec5e061`）并验证；回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）已保留。2026-12-14 已在生产演练 0.3.2-dev ↔ 0.3.3-dev 回滚+再升级；本次升级未再次执行回滚；如需在 0.3.4-dev 上再演练由用户确认（步骤见 ops-runbook/release notes）。
3. **生产同步恢复（外部依赖）**：2026-12-15 生产同步失败源于上游 3x-ui 面板证书过期（退出 69）；Mirage 保持 live/last-good 不变，未跳过 TLS 校验。需在上游续期证书（或修复反代/ACME）；续期后自动恢复，无需改 Mirage/live。当前无自定义 CA 配置项（系统信任库或 `SSL_CERT_FILE`）。
4. **Debian 12 arm64 真机验收**：待用户 VPS 执行 `scripts/e2e-real.sh`（安装/重启/timer/POC-4/POC-5）并回填 design §12.5/§12.7 与发布清单；本地 2026-12-15 E2E 是沙箱（TUN 未启用），不能替代真机。
5. **24h soak**：待目标机执行 `scripts/perf.sh --connections 5000 --soak 86400`，回填 `docs/perf-report.md` 与发布清单；当前只有 10s/300s 级验证与 2026-12-15 的 10s 压测数据。
6. **浏览器 JS 堆@5000 复测**：待目标机 Chrome CDP `Runtime.getHeapUsage`；此前记录 5k 连接约 5.2MiB（v0.2.0 阶段），本轮未复测；当前截图采集为 24 连接演示数据（2.4–4.2MiB），不能替代 5000 连接复测。
7. **面板认证扩展**：当前单管理员 + 可选 TOTP；多用户/只读角色、TOTP 多用户流程仍待确认（见 design §10/§16.10 与发布后规划）。
8. **Xray 真机与范围**：本机/生产未安装 xray-core，Xray 仅沙盒验证（Xray-core v26.11.9）；`mirage-xray` 变体是否单独发布、P4 双核并存/生产切换 Xray、Xray 配置进度分阶段上报（`SetOnStage`）与连接等能力仍待决策。
9. **同步周期**：当前固定 30 分钟（timer）；`Profile-Update-Interval` 已同步到档案的 `interval_hours`，但按该值自适应调度尚未实现；是否改为自适应调度待确认。
10. **审计轮转与备份保留**：当前无自动轮转/远程汇聚，需人工归档；保留周期/轮转策略待运维确认。
11. **生产安全残留与非 git 文档处置（待用户确认）**：生产初始管理员密码文件仍有效（按用户要求未改仓库外文件），建议轮换并删除；`/home/Mirage` 与 `/root` 下非 git 部署 MD（含备份）保留未改，systemd 化后部分已过时，是否更新由用户另行决定。
12. **已确认事项（勿重复询问）**：GitHub owner=`cmsolcn`、Go module path=`github.com/cmsolcn/mirage`；LICENSE=**MIT**；目标 VPS=**Debian 12 arm64**；允许 push 到 `github.com/cmsolcn/Mirage`；同步周期 30 分钟（当前固定）。

---

## 12. Definition of Done（每个任务）

- [ ] 行为与 `docs/design.md` 一致（不一致则先更新设计文档并注明决策编号）
- [ ] 失败路径有明确退出码/HTTP 状态与日志，保持「失败不炸线」；回滚结果语义准确（同步 70；面板 `rolled_back=true/false`）
- [ ] 新增/修改逻辑有对应测试；`make check` 全绿；`go vet` 干净；`gofmt -l .` 为空；涉及 Xray/并发时补 `go test -tags xray ./...` / `go test -race ./...`；前端改动补 `cd web && npm test` 与 `make web-check`
- [ ] 无真实密钥/上游地址/个人信息进入仓库、日志、审计、导出、文档或截图；合成数据合规
- [ ] API/契约变更已同步 `api/openapi.yaml` 与相关文档；错误语义可读且与实现一致
- [ ] 相关文档已同步且状态准确：当前文档与历史文档区分清楚；旧截图/过期表述清除；相对链接有效、代码围栏配对
- [ ] 不提交构建产物/二进制/`dist/`/真实配置；不修改写作用域外文件、非 git 文档或仓库外文件
- [ ] 提交信息符合 Conventional Commits、变更可独立回滚；子 agent 由 lead 复核并提交
- [ ] 发布相关任务：验证证据完整、未执行项保持 ⏳；不虚构 tag/Release/soak/真机/浏览器堆结果

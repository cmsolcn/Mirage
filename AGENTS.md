# AGENTS.md

本文件是本仓库的**协作公约**，面向所有在此工作的 AI agent 与人类贡献者。开始任何修改前必须先读本文件与 [`docs/design.md`](docs/design.md)；两者冲突时以设计文档为准，并先修正本文件。最近一次全量校对：**2026-12-15**（第五轮：生产迁移到自包含 `/home/Mirage`、README 精简、文档清理、installer 新布局）。

---

## 1. 项目与当前状态

| 项 | 内容 |
|---|---|
| 项目 | **Mirage** —— 「面板 + 同步器」统一项目：`mirage sync` 把 Clash YAML / base64/明文节点 URI / 单节点 URI / `source.nodes` 安全同步成本机 mihomo 配置；`mirage serve` 提供自研 mihomo/Xray 管理面板（原生 HTTPS、内置定时同步、两服务部署） |
| 技术栈 | **Go 1.24+**；单静态二进制（`CGO_ENABLED=0`）；sync/规范化依赖 `gopkg.in/yaml.v3`；面板：Go 标准库 + SolidJS/Vite/uPlot（Node 仅构建期）；Xray 适配（grpc/protobuf）仅 `xray` build tag；argon2id 用 `golang.org/x/crypto`；**无新增依赖**（subconv 为 stdlib+yaml.v3；图表 uPlot+SVG；UI 为纯 SolidJS/CSS + `summary.ts`/`profile-utils.ts`/`proxy-utils.ts` 纯函数，无 ECharts/组件库/CDN） |
| 目标平台 | Linux + systemd（amd64 / arm64）；本机参考验收 Debian 13 amd64（真实订阅 + 真实 mihomo，TUN 关闭）；目标 VPS **Debian 12 arm64** 真机验收待执行 ⏳ |
| 当前状态 | P0–P14 + O1–O5 + 2026-12-15 第一/二/三/四轮 + **第五轮（生产迁移自包含 /home/Mirage、README 精简/文档 25→10、installer 新布局、面板额外节点自动应用、总览 v3.2 精简与快捷切换）已全部落地、生产部署并复核**；代码 HEAD 与生产 = `5159466`（`8c9900b` install / `11e2394` panel 额外节点 / `5159466` web v3.2）；`v0.3.0` 为发布候选，**tag 与 GitHub Release 待用户确认，尚未打 tag**；最新正式 tag **v0.2.2**；`v0.1.0` 未单独打 tag |
| 生产（自包含 `/home/Mirage`） | `/home/Mirage/bin/{mirage,mihomo}`（`mirage 0.3.4-dev`，commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08，linux/amd64；mihomo v1.19.34）、`config/`（sources/overlay/patches/panel/panel-users + `tls/`）、`mihomo/`（config.yaml/Country.mmdb/cache.db）、`state/`（state.json/last-good.yaml/lock/panel-history/panel-profiles/panel-extra-nodes.yaml/panel-extra-manifest.json）、`backup/`（`mirage-b543ef6.bak`、`mirage-d5a1d23.bak` 回滚备份 + `pre-home-migration-20261215-1628.tar.gz` 迁移快照；覆盖旧二进制前自动备份）；`/usr/local/bin/{mirage,mihomo}` 为软链；**仅两服务** `mirage-kernel` + `mirage-panel`（active）；面板原生 HTTPS `0.0.0.0:8443`、mihomo `127.0.0.1:7891/9091`；内置 `sync.auto_interval: 30m`、`--no-tun`；无 nginx/timer/8081/6060；日志 journald；**旧 www/nginx 归档、旧 `/opt/mirage` 等标准布局目录与 `/root` 旧备份已清理**； |
| 第五轮特性（已验证） | **额外节点自动应用**：`sources.yaml` `source.extra_proxies_file`（默认 `/home/Mirage/state/panel-extra-nodes.yaml`）由面板维护（手动档案全部节点 + 远程档案导入节点；删除/刷新回收、重名跳过；旧手动档案迁移并入），导入/删除后自动触发同步，失败 69 不炸线；**生产验证**：旧手动档案 B 的 1 个导入节点自动并入 → 7 真实节点（订阅 6 + 1），PROXY `all`=9、自动 `all`=7，live=`last-good` 4116 字节、`last_result=ok`；合成 vless 临时手动档案创建后 sync exit 0/`proxy_count=8`、删除后回 7。**总览 v3.2**：流量图缩小、移除内存趋势图/内存 SSE（KPI 内核内存保留）、新增快捷切换卡（规则/全局/直连 + 9 个 PROXY 选项），模式/节点切换实测通过并恢复；文档集 10 个 MD。 |
| 生产运行证据 | 2026-12-15 16:28 迁移自包含 `/home/Mirage`，**16:52 部署 `5159466`**（旧 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 www/nginx 归档与 `/root` 旧备份已清理；`backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、迁移快照）；`/healthz` 返回 `version=0.3.4-dev`/`commit=5159466`；真实订阅 6 节点 + 旧手动档案 B 导入 1 节点 = **7 真实节点**，`last_result=ok`、live=`last-good`（`4c9b4dae…`，4116 字节）；PROXY `all`=9、自动 `all`=7；模式 API global→rule、节点 DIRECT→自动通过并恢复；CDP：登录 200、9 tab、总览无内存趋势/KPI 在、快捷切换卡、console error/warning 0、横向溢出 0；面板 RSS 15–28MB（当前约 17MB）、mihomo 内核 58.5–73MB（当前约 58.5MB，迁移后新进程；内核另计） |
| 事实来源 | [`docs/design.md`](docs/design.md)（架构、D1–D18、§6 布局、§7.2/§7.5/§7.6、§11 安全、§13 退出码、§16 面板与历轮） |
| 运维/运行态 | [`docs/ops-runbook.md`](docs/ops-runbook.md)、[`docs/runtime-architecture.md`](docs/runtime-architecture.md)、[`docs/security-totp.md`](docs/security-totp.md)、[`docs/perf-report.md`](docs/perf-report.md) |
| 契约 | [`api/openapi.yaml`](api/openapi.yaml)（56 ops / 50 paths / 69 schemas；路由以 `internal/panel/server/server.go` 为准） |
| 本地环境 | Debian 13 amd64；Go 1.24.4；Node v24 / npm 11；Chromium（CDP 截图/堆）；mihomo v1.19.34；**xray-core 未安装**（Xray 仅 `-tags xray` 构建/单测与 v26.11.9 沙盒验证） |
| 收尾日期 | 统一用 **2026-12-15**；证据见 [`docs/perf-report.md`](docs/perf-report.md)、[CHANGELOG.md](CHANGELOG.md) |

---

## 2. 绝对红线

1. **不把未通过内核原生校验的配置写入 live**：mihomo 用 `mihomo -t`（Xray 用 `xray run -test`）；失败绝不替换 live。
2. **不破坏「失败不炸线」**：任何失败路径要么不动 live、要么回滚 `last-good`；回滚也失败必须明确报告（sync 退出 `70`；面板 `500 + rolled_back=false`）；D17 新增格式失败：配置期非法节点 URI → 65，拉取内容无法规范化 → 69。
3. **不提交真实密钥/真实环境信息**：真实订阅 URL、节点 URI/节点名/域名/IP/端口、controller secret、UUID、密码/哈希、TOTP 密钥、TLS 私钥、真实主机名/本机 IP 一律不得进入仓库、截图、日志、审计或文档；示例只用 `*.example.com`、全零 UUID、`127.0.0.1`/文档保留段；真实订阅只能写通用描述（如“base64 URI，1 SS + 5 VLESS Reality，6 节点”）。**仓库/文档不得写任何真实口令**。
4. **测试/脚本不得接触真实生产**：单测用 `httptest`/`t.TempDir()`/stub 二进制/mock 内核；真实 E2E 仅手动、不进 CI；**不要直接在 `/home/Mirage` 生产目录跑开发构建/测试/迁移**；生产变更与迁移由 lead 执行；只读核对生产状态。
5. **范围边界**：不做多租户/计费/订阅转换器，不接管 iptables/nftables；**不引入 ECharts/新依赖/CDN**；新功能/新端点先更新 `docs/design.md` 与 `api/openapi.yaml`。
6. **不新增未登记依赖**。Go 白名单：`gopkg.in/yaml.v3`、`golang.org/x/crypto`（argon2id）、`google.golang.org/grpc`+`protobuf`（仅 xray tag）；`internal/subconv` 只允许 stdlib+yaml.v3；前端依赖由 `web/package-lock.json` 锁定并纳入体积门禁。
7. **不把凭据写进日志/错误/`state.json`/审计/argv/导出**：统一用 `internal/log` 脱敏；节点 URI/`source.nodes` 错误只含行号/协议/字段名，不回显 URI/UUID/密码/公钥/节点名；审计无请求体/凭据/配置正文（`detail` ≤200）；导出只含节点；安装密码经 stdin 传哈希。
8. **不改超出写作用域的文件**；子 agent 不执行 `git commit`/`tag`/`push`，由 lead 提交。
9. **Git 纪律**：`main` 直进；不改写已提交历史；`--force-with-lease` 仅用户明确要求；**打 tag 后禁止改写历史**；`v0.3.0` tag 必须等用户确认；未确认前不得声称已发布或已打 tag。
10. **行为/契约变更必须同步文档**：CLI、退出码、配置 schema（`tls`/`sync.auto_interval`/`source.nodes`）、同步顺序/格式、API、错误分类、状态语义、审计字段 → 更新 `docs/design.md`/OpenAPI/README/CHANGELOG；文档与实现不得矛盾。
11. **面板不得绕过 D15**：任何配置 apply 必须走 L1 + 内核原生校验 + diff + 原子写 + 重载/重启 + 探测 + `last-good` 回滚（+审计）；Xray 同样遵守。
12. **前端/后端预算不得回退**：首屏 JS gzip ≤120KB、CSS ≤15KB、浏览器 JS 堆 ≤25MB@500 连接、后端 RSS ≤80MB@5k、空闲 CPU ≤1%（§16.4）；当前 **JS 94.3KB / CSS 14.6KB**（CSS 余量约 0.4KB，改样式先 `make web-check`）；5000 连接 mock 各页 2.0–4.3MiB（v3.2：总览 2055KiB、连接 4220、代理 2156、订阅 2171、规则 2218、日志 2180、流量 2310、离开回连接页回总览 2543KiB）；面板 RSS 15–28MB（当前约 17MB）、mihomo 内核 58.5–73MB（当前约 58.5MB；内核进程另计，不建议随意调 GOGC/GOMEMLIMIT）；**非所属 tab 不长期持有完整连接/日志；Overview 只消费 `summary.ts` 聚合；长列表必须虚拟化**。
13. **文档与发布纪律**：不虚构测试/生产/E2E/soak/真机/堆结果；未执行项保持 ⏳；保留文档仅 **README、AGENTS、CHANGELOG、design、ops-runbook、runtime-architecture、panel-ui、perf-report、security-totp、screenshots/README**（历史发布/路线图/对照/调研已删除，追溯查 git 历史）；**不重新引入已删除文档的链接**；旧截图路径不得引用；不引用已删除的 `deploy/mihomo.service.example`；生产布局为 `/home/Mirage`（不再写 `/opt/mirage`/`/etc/mirage`/`/etc/mihomo`/`/var/lib/mirage` 为当前生产）；不把 nginx/`mirage-dashboard`/sync timer 写成面板部署必需；不提交 `dist/`、二进制、生成物、真实配置。
14. **部署安全边界（D18）**：对外面板必须原生 HTTPS（`panel.yaml tls.*`）或 TLS 反代，且 `auth.enabled=true`、`cookie_secure=true`（TLS+auth 强制）；非 loopback 明文 HTTP 禁止；`--no-auth` 仅 loopback；TLS 证书加载失败/配置错误退出 78；生产 TUN 默认关闭（`--no-tun`）。**卸载/回滚注意**：`--uninstall` 默认删除 `/home/Mirage` 与 units/软链；`--keep-data` 保留 config/mihomo/state+bin/mihomo；升级/回滚先备份到 `/home/Mirage/backup/`。

---

## 3. 仓库结构与架构边界

```
cmd/mirage/                 入口（main）
internal/                   同步器 + 面板（见下）
api/openapi.yaml            HTTP/SSE 契约（56 ops / 50 paths / 69 schemas）
web/                        SolidJS + Vite + uPlot 源码、vitest、体积门禁；产物 embed，不入库
deploy/                     mirage-kernel.service / mirage-panel.service / mirage-sync.service/.timer 与示例 YAML
scripts/                    install.sh（默认 /home/Mirage）、e2e-real.sh、perf.sh、ui-shots.mjs
docs/                       保留文档 + screenshots/（历史文档已清理；/code/tools/Mirage 仅开发目录）
.github/workflows/ci.yml    CI：check + web
```

- **生产 = `/home/Mirage` 自包含布局**（见 §1）；开发仓库 `/code/tools/Mirage` 不参与生产运行；`deploy/` 与 `scripts/install.sh` 必须与生产布局一致（unit 内逻辑路径为 `/home/Mirage/...`，`ProtectHome=no`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`）。
- **文档集（10 个 MD）**：`README.md`、`AGENTS.md`、`CHANGELOG.md`、`docs/{design,ops-runbook,runtime-architecture,panel-ui,perf-report,security-totp}.md`、`docs/screenshots/README.md`；历史发布/路线图/功能对照/调研已删。`docs/screenshots/` 当前 19 张（2026-12-15 16:44–16:48 v3.2 重拍；总览浅 1440×1231 / 深 1440×1267 / 英 1440×1289，其余桌面 1440×1100、登录 1440×1000、移动 390×844）。
- 构建产物不入库：`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、`web/node_modules`；`internal/panel/webui/dist/` 仅跟踪 `.keep`。

依赖方向：`cmd/mirage → internal/cli → internal/app → {config,fetch,subconv,merge,patch,validate,deploy,state} → internal/model`；`internal/panel → {server,hub,core,adapters,configstore,profiles,syncview,audit,panelcfg,mock,webui} → internal/model`；禁止反向/循环。

| 包/目录 | 职责 | 约束 |
|---|---|---|
| `internal/subconv` | **D17**：Clash YAML 透传/base64/明文 URI/单 URI→mihomo proxies；确定性命名/去重；≤5000/8MiB；错误脱敏；`AppendNodes` | 无 I/O、纯函数、无新依赖；错误只含行号/协议/字段名 |
| `internal/{config,fetch,merge,patch,validate,deploy,state,app}` | 严格配置、TLS/格式分类、合并/补丁、L1+`mihomo -t`、原子写/重载/探测/回滚、state/锁、同步编排 | 唯一编排 `app`；exec 带超时；失败不炸线 |
| `internal/panel`（server/hub/core/adapters/configstore/auth/webui/panelcfg/profiles/syncview/audit/mock） | `serve`、HTTP/SSE、原生 HTTPS、`/ui` 302、鉴权/CSRF/TOTP、统一 Core Adapter、配置安全下发、订阅档案/内置 `/sub/{token}`、内置调度、写审计、mock | 不得被同步流水线反向依赖；D15；TLS+auth 强制 `cookie_secure`；登录后 `debug.FreeOSMemory()`；定时同步不写 actions 审计/不更新 `last_run` |
| `web/` | Cloudflare 风格壳层（`App.tsx`+`styles/shell.css`）、代理/订阅/规则、Kumo 图表（uPlot+SVG）、`summary.ts`/`profile-utils.ts`/`proxy-utils.ts` | 不引入组件库/图表库/CDN；长列表虚拟化；连接/日志按 tab 活跃持有；Dialog `open` 用布尔边沿；代理隐藏内置伪节点/GLOBAL、自动组只读 |
| `deploy/`、`scripts/install.sh` | 两服务 units；一条命令安装/卸载（默认 `/home/Mirage`；自动构建/下载校验 mihomo v1.19.34+geodata、自签 TLS、随机密码、healthz；`--keep-data`；只读/可写路径与生产一致） | 密码经 stdin；不覆盖已有配置；`MIRAGE_ROOT` 可隔离测试；不恢复 `mihomo.service.example`；不把 nginx 写成必需 |

---

## 4. 本地环境

- Debian 13 amd64；Go 1.24.4；Node v24 / npm 11；Chromium（CDP）；mihomo v1.19.34；xray-core 未安装（`-tags xray` 构建/单测 + v26.11.9 沙盒）。
- **生产 = `/home/Mirage`**（见 §1）；`/code/tools/Mirage` 仅为开发仓库。生产数据/凭据只在 `/home/Mirage/config`（0600），绝不入库/文档/截图/测试。
- 本机真机验收：真实订阅（base64 URI，1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34；E2E PASS=13；6/6 延迟 102–192ms；代理 204≈48ms（历史验收，第三/四轮未重跑）。
- 旧 www/nginx 归档、旧 `/opt/mirage` 等标准布局目录与 `/root` 旧备份已清理；新回滚备份/迁移快照放 `/home/Mirage/backup/`。

---

## 5. 构建、测试与检查

```bash
make web-build && make build     # 前端内嵌 + 静态二进制；Xray 变体 make build-xray BIN=mirage-xray
make check                       # build + vet + test + gofmt
make lint                        # gofmt -l + go vet
go test -tags xray ./... -count=1 && go vet -tags xray ./...
go test -race ./... -count=1
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /tmp/mirage-arm64 ./cmd/mirage
cd web && npm test               # vitest（10 文件 52 passed）
make web-check                   # JS 94.3KB / CSS 14.6KB（限 120/15；CSS 余量约 0.4KB）
bash -n scripts/install.sh && scripts/install.sh --help
MIRAGE_ROOT=/tmp/mirage-test ... scripts/install.sh ...   # 隔离测试，stub systemctl；勿触碰 /home/Mirage 生产
make release RELVER=0.3.0        # 先 web-build；产出 dist/ 4 二进制 + SHA256SUMS（不入库）
```

- CI（`.github/workflows/ci.yml`）：check（`make check` → xray build/vet/test → arm64 交叉构建）；web（`npm ci` → `npm test` → `make web-check`）。
- 测试分层：单元（表驱动/golden，含 subconv、panelcfg、scheduler）；集成（`httptest`+stub mihomo+`t.TempDir()`）；面板测试（mock 内核、configstore、auth、profiles、audit、syncview、xray tag）；真实 E2E 手动。
- 规则：不 `t.Skip` 掉失败测试；golden 人工 review；新逻辑必须有测试；`serve` 测试按 xray 拆分；TLS 用 `t.TempDir()` 自签；调度器用短 interval + 注入命令。
- **当前基线（2026-12-15 第五轮最终树，lead 已复核）**：全量 Go 检查（`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`）全绿；`gofmt -l` 空；Go 测试函数 **433**（第四轮 425 + 本轮 8：`internal/app` 4、`internal/config` 1、`internal/panel/server` 3）；vitest **10 文件 52 passed**；JS **94.3KB** / CSS **14.6KB**（CSS 余量约 0.4KB）；19 张截图 v3.2（2026-12-15 16:44–16:48；`SHOT_STRICT=1` console 0/溢出 0）；浏览器 5000 连接堆：总览 2055KiB/442 DOM、连接 4220/469、代理 2156/349、订阅 2171/257、规则 2218/307、日志 2180/218、流量 2310/213、离开连接页回总览 2543/442；24 连接采集 3.3–4.8MiB。**安装/卸载隔离 smoke、生产迁移与生产 E2E/CDP 已复核**（见 §1）。
- 截图/文档基线：截图用 mock+合成数据；`docs/screenshots/README.md` 为索引（19 张 v3.2，UI 已更新）；旧截图路径不得出现。

---

## 6. 代码风格

- 标准库优先；`fmt.Errorf("...: %w", err)` + `errors.Is/As`；除 `main` 外不 `panic`；日志 `log/slog`；先想脱敏。
- **D17 脱敏**：subconv 错误只含行号/协议/字段名；不拼接 URI/UUID/密码/公钥/节点名；新增错误路径断言不含 secret/UUID/公钥。
- **D11 确定性**：同输入两次渲染字节一致；Clash YAML 字节不变；URI/base64 输出确定性。
- 时间/HTTP/文件/exec 可注入；exec 用参数数组+超时；不执行用户可控命令；mirage YAML `KnownFields(true)`；`panelcfg` 严格解析（tls 成对绝对路径、auto_interval 仅 0/正 duration、>0 需 run_command）。
- 文件权限显式设置：配置 0600、live 0640、目录 0700/0750、TLS key 0600、cert 0644；生产 unit `ProtectSystem=strict` + 最小 `ReadWritePaths` + `ProtectHome=no`（生产在 `/home/Mirage`）。
- 前端：`web/` SolidJS+TS+Vite；不引入运行时 CDN/外链字体/PWA/图表库/组件库；高频列表虚拟化；图表 uPlot+SVG + 语义 token；聚合/表单/代理判定纯函数并补 vitest；Dialog `open` 布尔边沿+微任务焦点；节点 URI 用 `profile-utils`；代理用 `proxy-utils`（过滤内置伪节点/GLOBAL、自动组只读、`all` 解析）；总览内存文案「内核内存」并注明不含面板；**v3.2 总览不订阅 memory SSE/不保留 `memoryPoints`/不画内存趋势图（KPI 保留）、流量图缩小、快捷切换走既有接口；导入/删除后触发同步**；新数据不得在非所属 tab 长期持有。
- Xray 代码 `//go:build xray`；默认构建 stub 降级；Xray 改动跑 xray 构建/vet/test。
- 配置下发必须走 D15 流水线；错误映射稳定（400/500/501/409/504）；`serve` 启动配置错误退出 78；审计/导出最小化。

---

## 7. Git 工作流

- local `main` 直进；Conventional Commits；一提交一事；提交前过 §5 检查；不提交二进制/`dist/`/生成物/`web/dist`/内嵌前端产物/`node_modules`。
- remote `git@github-mirage:cmsolcn/Mirage.git`（已授权 push）；**打 tag 后禁止改写历史**；不替用户创建/推送未确认 tag。
- 版本/tag：正式 tag `v0.2.0/0.2.1/0.2.2`（最新 `v0.2.2`）；`v0.3.0` 候选，**tag 未创建**；`v0.1.0` 未单独打 tag。用户确认后在最终收尾提交上重建产物、打 annotated tag、推送并做 GitHub Release；本机无 `gh`/token。
- **提交记录**：第二轮 `7bd6ed4`（D17）、`d76b661`（D18）、`52c0fe5`（E2E）、`03cffdb`（图表/截图）、`3c439d8`（CAP_CHOWN）；第三轮 `b3ff71f`（UI v3）、`b543ef6`（登录内存归还）；第四轮 `e5f1ca5`（Proxy.all）、`95e5469`（一条命令安装/卸载）、`d5a1d23`（表单/单节点/代理页/截图 v3.1）；文档 `9ad2b0c`、`8b43bd9`、`fa9f1af`、`5eae297`；**第五轮**：`8c9900b`（`feat(install)`：生产布局迁移自包含 `/home/Mirage`）、`11e2394`（`feat(panel)`：订阅档案节点自动应用到内核）、`5159466`（`feat(web)`：总览 v3.2 精简与快捷切换、订阅变更自动同步）；文档精简/回填由 lead 提交。
- 生产运行 `0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08；2026-12-15 16:52 部署于 `/home/Mirage`）；发布验证构建此前在 `3c439d8`（第二轮）上，**不含第三/四/五轮**；最终 tag 提交上必须重建并验证。
- 子 agent 只改作用域内文件，不 commit/push/tag；lead 负责复核、全量检查与提交。

---

## 8. 安全与密钥

- 测试 fixture：UUID 全零、域名 `example.com`、IP `127.0.0.1`/文档保留段、临时目录；截图全合成。
- 日志/错误脱敏；订阅拉取始终校验证书，**不得跳过 TLS 校验**；无自定义 CA/mTLS（系统信任库/`SSL_CERT_FILE`）；节点 `allowInsecure` 仅影响该节点并警告，不能当订阅校验。
- 面板：默认 loopback；对外必须原生 HTTPS（`panel.yaml tls.*`）或 TLS 反代 + auth + `cookie_secure=true`；缺 `auth.file` 启动失败 78；用户文件仅存 argon2id 哈希+可选 TOTP（0600）；`/healthz` 仅版本/时间；`/sub/{token}` token 即凭据；`--no-auth` 仅 loopback。
- 管理员口令仅部署者设置（`--admin-password` stdin 哈希或随机仅打印一次）；仓库/文档/日志/argv 不得出现真实口令；旧初始密码文件已删除。
- TLS 私钥：`/home/Mirage/config/tls/panel.key` 0600、目录 0700；证书轮换/自签见 ops-runbook；私钥不入库/日志。
- 审计：`/home/Mirage/state/panel-history/{actions,audit}.jsonl` 0600、只追加、无自动轮转；无请求体/凭据/配置正文；`detail` ≤200、`target` ≤120。
- 备份/导出：订阅档案备份含节点凭据，按密钥保管；全局导出仅节点；迁移/升级前备份到 `/home/Mirage/backup/`；`/root` 旧备份已删，不要再引用或恢复旧说明。
- 生产未启用 pprof（6060 不监听）；TUN 默认关闭；发布前查 journal/state/ps/git/文档/截图无真实凭据与真实主机信息。

---

## 9. 文档地图与维护

**保留文档（仅这 10 个 MD；历史发布/路线图/对照/调研已删除，查 git 历史）**：

| 文档 | 定位 | 维护要求 |
|---|---|---|
| [README.md](README.md) | 用户入口：能力、一条命令安装/卸载、面板访问、代理/订阅/规则要点、格式、`/home/Mirage` 布局、开发、文档索引 | 精简（约 100–160 行）；不写历史/发布流程/长篇 FAQ；版本/布局与事实一致 |
| [AGENTS.md](AGENTS.md) | 协作公约：状态/红线/结构/构建/Git/安全/文档/待办/DoD | 本文件；变更后同步 |
| [CHANGELOG.md](CHANGELOG.md) | 版本变更（当前 `[Unreleased]` 第五轮 + 第四/三/二/一轮历史） | 保留历史小节；删除旧文档链接 |
| [docs/design.md](docs/design.md) | 事实来源：架构/D1–D18/§6 布局/§7.2/§7.5/§7.6/§11/§13/§16 | 先改文档再改代码；不引用已删文档/旧截图 |
| [docs/ops-runbook.md](docs/ops-runbook.md) | 运维：`/home/Mirage` 布局、证书、升级/卸载/回滚、备份、排障、安全、命令速查 | 以生产实际 unit/路径为准；命令可复制 |
| [docs/runtime-architecture.md](docs/runtime-architecture.md) | 运行态：两服务拓扑、模块、权限、当前实例快照 | 与生产一致；变更后更新快照 |
| [docs/panel-ui.md](docs/panel-ui.md) | UI 规范：壳层/页面/交互/内存策略/v3.1/v3.2 | 与当前 UI 一致；不引用旧截图 |
| [docs/perf-report.md](docs/perf-report.md) | 性能/内存：JS 堆、面板 RSS、mihomo 内核内存、预算与复现 | 实测注明环境/方法；未复测注明 ⏳ |
| [docs/security-totp.md](docs/security-totp.md) | TOTP 启用指南（`/home/Mirage/config` 路径） | 与 auth 行为一致 |
| [docs/screenshots/README.md](docs/screenshots/README.md) | 19 张 UI 截图（v3.2）索引、合成数据、复现 | 图片替换/新增必须同步；不出现已删路径 |

- 当前 vs 历史：保留文档用最新事实（生产 `/home/Mirage`、`5159466`、tag `v0.2.2`、`v0.3.0` 候选待确认）；历史细节查 git 历史与 CHANGELOG。`design §16.19/§16.20` 作为历史记录保留，但生产布局/路径/链接须与当前一致或明确标注历史。
- 链接规则：相对链接必须可点；**不得引用已删除的文档**（`plan.md`、`release-*.`、`panel-v2-proposal.md`、`kumo-reference.md`、`optimization-roadmap.md`、`panel-parity.md`）；完成前跑链接脚本 + 围栏检查；不引用旧截图路径。
- 中文为主，技术标识英文；真实订阅/凭据/生产口令/私钥/真实主机 IP 不入文档；文档改动由 lead 统一提交。

---

## 10. Agent Teams 规则

- 每个 agent 只改任务声明作用域；共享文件由 lead 统一改；子 agent 不 commit/tag/push。
- 任务板：`team_task_list` → `team_task_get` → 当前 revision `claim` → 执行 → `complete`；依赖用 `blocked_by`。
- 并行任务不得同时跑互相覆盖的生成/格式化命令（`make web-build`、`make release`、截图、清理等）；**不要直接操作生产 `/home/Mirage`**；生产迁移/重部署由 lead 执行；测试用 `MIRAGE_ROOT` 隔离。
- 不修改他人作用域/仓库外文件；不跑写生产命令；只读核对生产。
- 完成后回报：每文件摘要、关键事实/版本表述、链接/围栏自检、遗留；证据优先于自述。
- lead 负责等待/收集子 agent、复核 diff、跑全量检查并提交；子 agent 结果需实际验证。

---

## 11. 待人工确认事项

1. **`v0.3.0` tag 与 GitHub Release（待用户确认）**：最新正式 tag 仍 `v0.2.2`；`v0.3.0` 未打 tag。确认后在最终收尾提交上 `make release RELVER=0.3.0`（**必须包含第三/四/五轮：`b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`/`8c9900b`/`11e2394`/`5159466`**；旧验证在 `3c439d8`）→ 打 tag → 推送 → 网页 Release 上传 4 二进制+ `SHA256SUMS`；本机无 `gh`/token；打 tag 后禁改历史。
2. **生产迁移到 `/home/Mirage`（2026-12-15 16:28 迁移，16:52 部署 `5159466`）**：旧 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 www/nginx 归档与 `/root` 旧备份已清理；新布局自包含（`bin/config/mihomo/state/backup` + 软链 + 两服务）；`backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、`pre-home-migration-20261215-1628.tar.gz`；`/healthz` commit `5159466`、两服务 active、7 真实节点（订阅 6 + 旧手动档案导入 1）、PROXY all=9/自动 all=7、live=`last-good` 4116 字节、`last_result=ok`；生产 E2E 已验证额外节点自动应用（合成临时手动档案创建→同步 8 节点→删除回 7）、模式/节点快捷切换并恢复；CDP 登录 200、9 tab、console 0/溢出 0、总览高 1273、订阅页有导入节点/自动同步提示；面板 RSS ≈17MB、mihomo ≈58.5MB。**第五轮已全部落地并复核；剩余仅发布 tag、24h soak、Debian 12 arm64 VPS/TUN、@5000 目标机堆、新布局回滚演练等 ⏳。**
3. **真实订阅与旧上游证书事件**：旧 3x-ui 证书过期（69）为历史；现用通用格式真实订阅（base64 URI，6 节点），E2E PASS=13；再遇证书问题按 design §7.2 处理（不跳过校验、无自定义 CA）。
4. **Debian 12 arm64 VPS 真机验收**：安装/重启/内置调度/POC-4 TUN/POC-5 待用户 VPS；本机参考（Debian 13 amd64，TUN 关闭）不等同；TUN 真机 ⏳。
5. **24h soak**：`scripts/perf.sh --connections 5000 --soak 86400`，回填 perf-report；当前仅 10s 压测（第一轮数据）与 120–300s 历史 soak。
6. **浏览器 JS 堆@5000 目标机/真实规模复测**：mock 5000 各页 2.0–4.3MiB（v3.2）已测；目标机仍 ⏳。
7. **面板认证扩展**：单管理员 + 可选 TOTP；多用户/只读角色、TOTP 多用户流程待确认。
8. **Xray 真机与范围**：本机/生产未装 xray-core；仅沙盒 v26.11.9；`mirage-xray` 发布形态、双核并存/切换待决策。
9. **同步周期**：内置 `sync.auto_interval`（30m）与 sync-only timer 均固定；`Profile-Update-Interval` 自适应调度未实现。
10. **审计轮转与备份保留**：无自动轮转/远程汇聚；`/home/Mirage/backup/` 保留策略由运维决定。
11. **已确认事项**：GitHub owner `cmsolcn`、module `github.com/cmsolcn/mirage`、LICENSE MIT、VPS Debian 12 arm64、允许 push、TUN 关闭、原生 HTTPS 替代 nginx（D18）、通用订阅格式（D17）、不引入 ECharts/组件库、Cloudflare 控制台式导航（D14 补充）。

---

## 12. Definition of Done

- [ ] 行为与 `docs/design.md` 一致（不一致先改设计并注明 D 编号）
- [ ] 失败路径有明确退出码/HTTP 状态与日志，保持失败不炸线；回滚语义准确；D17 失败 65/69 与脱敏符合 §7.2/§7.5
- [ ] 新逻辑有测试；`make check`/`go vet`/`gofmt -l` 绿；涉及 xray/并发补 xray/race；前端补 `npm test`+`make web-check`（长列表虚拟化、数据生命周期、纯函数单测、`#tab-*`/键盘/hash 兼容、console 0/溢出 0）；安装脚本补 `bash -n`/`--help`/`MIRAGE_ROOT` 隔离测试；TLS/调度补单测
- [ ] 无真实密钥/上游地址/节点 URI/订阅 URL/个人信息进仓库、日志、审计、导出、文档、截图；合成数据合规
- [ ] API/契约变更同步 `api/openapi.yaml` 与文档；错误语义可读且与实现一致
- [ ] 文档同步且状态准确：只引用保留文档；相对链接有效、围栏配对；无旧截图/旧布局/nginx 必需/`mihomo.service.example` 等过期表述；未执行项保持 ⏳
- [ ] 不提交构建产物/二进制/`dist/`/真实配置；不改作用域外文件；不触碰生产 `/home/Mirage`
- [ ] 提交信息符合 Conventional Commits、可独立回滚；子 agent 由 lead 复核并提交
- [ ] 发布任务：证据完整、未执行项 ⏳；不虚构 tag/Release/soak/真机/堆结果；最终构建必须包含全部已提交代码（含第三/四/五轮），不得用旧验证产物

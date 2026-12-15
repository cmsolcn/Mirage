# AGENTS.md

本文件是本仓库的**协作公约**，面向所有在此工作的 AI agent 与人类贡献者。
开始任何修改前，必须阅读本文件与 [`docs/design.md`](docs/design.md)；两者冲突时以设计文档为准，并先修正本文件。最近一次全量校对：**2026-12-15**（v0.3.0 第四轮：表单失焦/单节点导入/代理页重构、mihomo 内核内存说明、一条命令安装/彻底卸载；含第一/二/三轮历史）。

---

## 1. 项目与当前状态

| 项 | 内容 |
|---|---|
| 项目 | **Mirage** —— 「面板 + 同步器」统一项目：`mirage sync` 把任意可解析订阅来源（Clash YAML / Xray base64 或明文 URI / 单节点 URI / `source.nodes`）安全同步成本机 mihomo 配置；`mirage serve` 提供自研 mihomo/Xray 管理面板（原生 HTTPS + 内置定时同步 + 两服务部署） |
| 技术栈 | **Go 1.24+**；单静态二进制（`CGO_ENABLED=0`）；sync/规范化依赖 `gopkg.in/yaml.v3`；面板：Go 标准库 + SolidJS/Vite/uPlot（Node 仅构建期）；Xray 适配依赖（grpc/protobuf）仅 `xray` build tag；argon2id 用 `golang.org/x/crypto`；**无新增依赖**（subconv 为 stdlib + yaml.v3；图表为 uPlot+SVG；UI v3 为纯 SolidJS/CSS + `summary.ts` 纯函数，未引入 ECharts/组件库/图标库） |
| 目标平台 | Linux + systemd（amd64 / arm64）；**本机参考验收**在 Debian 13 amd64 完成（2026-12-15 第二轮，真实订阅 + 真实 mihomo + 标准布局生产，TUN 关闭）；目标 VPS 为 **Debian 12 arm64**（安装/重启/内置调度/POC-4 TUN 仍待用户执行，⏳） |
| 当前状态 | **P0–P14 + O1–O5 + 2026-12-15 第一/二/三轮 + 第四轮（表单失焦/单节点导入修复、代理页分组重构、内核内存说明、一条命令安装/彻底卸载）已收口；v0.3.0 为发布候选，tag 与 GitHub Release 待用户确认（尚未打 tag）**；最新正式 tag 为 **v0.2.2**；`v0.1.0` 未单独打 tag（内容随 v0.2.0 交付） |
| 生产运行 | **标准布局**（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）：**仅两个常驻服务** `mirage-kernel` + `mirage-panel`（均 active）；面板**原生 HTTPS `:8443`**、内置 `sync.auto_interval: 30m`、`--no-tun`；mihomo `:7891`（mixed）/ `:9091`（controller，loopback）；日志 journald；无 nginx、无 `mirage-sync.timer`、无 8081/6060；**`mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，linux/amd64；第四轮已重部署；`/healthz` version=`0.3.4-dev`/commit=`d5a1d23`）**；**面板进程 RSS 15–21MB（当前 ≈20.9MB）；mihomo 内核 RSS 62–71MB（当前 ≈71.1MB，内核进程另计）**；生产 CDP 复核：登录 200、9 tab、console 0/overflow 0 |
| 旧布局归档 | 旧 `/home/Mirage`（`www` 用户 + nginx + `mirage-sync.timer` + `mirage-dashboard`，0.3.4-dev `ec5e061`，回滚备份 `mirage-0.3.3.bak`）在 2026-12-15 第二轮迁移后**停用并保留为归档/回滚参考**；非 git 文档与旧证书/旧 unit 未删；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（仓库外，仅本机） |
| 当前生产事件 | 2026-12-15 第二轮起生产使用**通用格式真实订阅**（base64 URI：1 SS + 5 VLESS Reality，6 节点；无 `Subscription-Userinfo` 头；响应头 `text/html` 但正文为 base64——HTML 判定已改 body-first）；真实 E2E PASS=13；生产 6/6 节点延迟 **102–192ms**（临时沙箱早期 346–1735ms 仅作参考）；生产 `state.json` `last_result=no-op`（首次完整同步 reloaded）、`proxy_count=6`、`http_status=200`、`controller v1.19.34`、live 与 `last-good` sha 一致（`22079a39…`，live 3612 字节）、`reload_pending=false`、`last_error` 空；代理 204（约 48ms）；真实 Chromium 登录 → 9 tab 全部可切换、无 console error/横向溢出；未登录 `/api/v1/meta` 401、`/ui` 302、无 CSRF 写操作 403、带 CSRF 同步 run 200（exit 0）。**2026-12-15 第三轮（14:51）**：生产重部署 `b543ef6`；UI v3（Cloudflare 风格壳层 + 代理/订阅/规则增强）；真实 Chromium CDP 复核生产：登录 200、9 tab 全部存在且可切换、console error/warning 0、横向溢出 0；面板 RSS 登录后约 17.8MB；浏览器 5000 连接 JS 堆总览 4137→2154KiB 等（-41%~-48%）、DOM 213–469；mihomo 内核另计。
**2026-12-15 第四轮（15:56）**：生产重部署 `d5a1d23`；修复对话框逐字失焦、单节点/节点 URI 添加、代理页按分组 `all` 重构（隐藏内置伪节点/GLOBAL、当前分组/节点切换/自动组只读）、总览「内核内存」说明；`install.sh` 支持一条命令安装/彻底卸载（自动构建/发现/下载校验 mihomo v1.19.34 + geodata；`--keep-data`/`--purge-legacy`）。Lead 复核：全量 Go 检查全绿、npm test 10 文件 49 passed、JS 93.0KB/CSS 14.5KB、`bash -n`/`--help`/安装卸载隔离 smoke 全绿；生产 CDP：登录 200、9 tab、表单/搜索 0 失焦、单节点创建→1 节点→删除恢复、代理分组 2/真实节点 6/无 GLOBAL 等/PROXY 下拉 all 8 项/自动组无下拉/console 0/overflow 0、总览「内核内存」新文案（旧“内存占用”不存在）；面板 RSS ≈20.9MB、mihomo ≈71.1MB；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak` 一个回滚备份。mihomo 62–71MB 为内核 Go 运行时+规则/geodata/映射正常量级（最小合成配置≈45.9MB、加 GEOIP≈46.9MB），非面板泄漏/UI 造成；旧 3x-ui 上游证书过期（69、失败不炸线）为历史事件（design §16.19.4）。
| 事实来源 | [`docs/design.md`](docs/design.md)（架构、决策 D1–D18、行为规范、§7.2 TLS 分类、§7.5 格式、§7.6 内置调度、§16 统一面板、§16.20 第二/三/四轮（第四轮 §16.20.9）；退出码 §13） |
| 计划与验收 | [`docs/plan.md`](docs/plan.md)（M0–M8、P0–P14、O1–O5、2026-12-15 第一/二/三/四轮验收证据）；[`docs/optimization-roadmap.md`](docs/optimization-roadmap.md) |
| 契约 | [`api/openapi.yaml`](api/openapi.yaml)（v0.3.0 全量 HTTP/SSE 契约：56 ops / 50 paths / 69 schemas；本轮补充通用格式/规范化描述；路由以 `internal/panel/server/server.go` 为准） |
| 用户与运维文档 | [`README.md`](README.md)（用户入口）；[`docs/ops-runbook.md`](docs/ops-runbook.md)（运维手册）；[`docs/runtime-architecture.md`](docs/runtime-architecture.md)（运行态与模块）；[`docs/panel-ui.md`](docs/panel-ui.md)（v3.1 壳层/表单/单节点/代理/内存规范）、[`docs/panel-parity.md`](docs/panel-parity.md)、[`docs/perf-report.md`](docs/perf-report.md)（含第三轮前后堆对比/RSS）、[`docs/security-totp.md`](docs/security-totp.md)、[`docs/kumo-reference.md`](docs/kumo-reference.md)（Kumo/Charts §7 + UI v3 §8 参考） |
| 本地环境 | Debian 13 amd64；Go 1.24.4；Node v24 / npm 11；Chromium（截图/浏览器堆）；mihomo v1.19.34（本机旧生产二进制 `/home/Mirage/bin/mihomo` 已用于 E2E；新标准布局为 `/usr/local/bin/mihomo`）；**xray-core 本机未安装**（Xray 能力仅在 Xray-core v26.11.9 沙盒验证；`xray` 标签构建/单测可本机执行） |
| 收尾日期 | 统一用 **2026-12-15**；第三轮证据见 [`docs/release-notes-v0.3.0.md`](docs/release-notes-v0.3.0.md)、[`docs/release-checklist-v0.3.0.md`](docs/release-checklist-v0.3.0.md) 与 [`docs/perf-report.md`](docs/perf-report.md) |

---

## 2. 绝对红线（违反即回滚该提交）

1. **不把未通过内核原生校验的配置写入 live**：mihomo 用 `mihomo -t`（Xray 用 `xray run -test`）；失败绝不替换 live。
2. **不破坏「失败不炸线」不变量**：任何失败路径要么不动 live，要么回滚到 `last-good`；回滚也失败必须明确报告（同步退出 `70`；面板 apply 返回 `500 + rolled_back=false` 并提示人工介入），不得静默吞掉。新增路径必须说明失败行为（D17 新增格式失败：配置期非法节点 URI → 65；拉取内容无法规范化 → 69；均不触碰 live）。
3. **不提交真实密钥/真实环境信息**：`sources.yaml`、sub-id、节点 URI/节点名/节点域名/IP/端口/订阅路径、真实订阅 URL、controller `secret`、UUID、密码/哈希、TOTP 密钥、TLS 私钥、真实主机名/本机 IP 一律不得进入仓库、截图、日志、审计或文档示例；测试与截图只用合成数据（`*.example.com`、全零 UUID、`127.0.0.1`/文档保留段、临时目录）。**生产管理员口令只由部署者通过 `--admin-password` 设置，仓库/文档不得写任何真实口令或口令示例（不要写本轮生产使用过的口令）**。生产 `state.json` 的 `last_error` 可能含脱敏后的上游地址，禁止原样复制到仓库。真实订阅只能写通用描述（如“base64 URI，1 SS + 5 VLESS Reality，6 节点”），不得写节点名/域名/IP/URL/凭据。
4. **单元/集成测试不得接触真实环境**：不访问真实面板、不启动生产 mihomo、不写 `/etc`、不修改用户网络配置；用 `httptest`、`t.TempDir()`、stub 二进制、mock 内核。真实 E2E（`scripts/e2e-real.sh`）仅手动执行，不进 CI；真实订阅只在本地/生产 0600 配置中使用，不落仓库/测试/截图。
5. **范围边界**：统一项目按 design D12–D18 与已收口的 P0–P14 / O1–O5 / 2026-12-15 第二轮推进；不做多租户/计费/订阅转换器，不接管 iptables/nftables（N9/N10）；**不引入 ECharts/新依赖/CDN**；新功能/新端点先更新 `docs/design.md` 与 `api/openapi.yaml`，不擅自扩范围。
6. **不新增未登记依赖**。Go 直接依赖白名单：`gopkg.in/yaml.v3`；`golang.org/x/crypto`（argon2id）；`google.golang.org/grpc` + `google.golang.org/protobuf`（仅 `xray` build tag）。`internal/subconv` 只允许 stdlib + yaml.v3。前端 npm 依赖必须由 `web/package-lock.json` 锁定并纳入体积门禁；禁止运行时 CDN/外链字体/PWA/图表库。新依赖先在 `docs/design.md` 说明理由并在此登记。
7. **不把凭据写进日志、错误信息、`state.json`、审计、命令行参数、全局节点导出**：统一用 `internal/log` 脱敏（URL 只留 scheme+host+路径前段，sub-id 打码）；**`source.url` 为节点 URI 或 `source.nodes` 时，错误/日志只含行号/协议/字段名，绝不回显 URI/UUID/密码/公钥/节点名**；审计不含请求体/凭据/配置正文（`detail` ≤200 字符）；导出只含节点，不含订阅 URL/token/userinfo；安装脚本密码经 stdin 传哈希，不出现在 argv/日志。
8. **不改动超出任务写作用域的文件**；共享文件（`docs/design.md`、`docs/plan.md`、`AGENTS.md`、`go.mod`、`Makefile`、`api/openapi.yaml`、`.github/workflows/ci.yml`）由 lead/integrator 统一修改。**子 agent 不执行 `git commit` / `git tag` / `git push`**，由 lead 提交。
9. **Git 纪律**：`main` 直进可 push 到 `github.com/cmsolcn/Mirage`；不改写已提交历史；`--force-with-lease` 仅在用户明确要求时使用；**打 tag 后禁止改写历史**；`v0.3.0` tag 必须等用户确认后再创建，未确认前不得声称已发布。
10. **行为/契约变更必须同步文档**：CLI、退出码、配置 schema（`tls`/`sync.auto_interval`/`source.nodes`）、同步顺序/格式、API、错误分类、状态语义、审计字段 → 同步更新 `docs/design.md` / OpenAPI / README / CHANGELOG / 发布文档；提交信息注明决策编号（D1–D18）。**文档与实现不得矛盾**。
11. **面板不得绕过安全下发（D15）**：任何配置 apply 必须走 L1 + 内核原生校验 + diff + 原子写 + 重载/重启 + 探测 + `last-good` 回滚（+审计）；禁止面板直接写 live。Xray 的 `XrayStore` 同样遵守。
12. **前端/后端预算不得回退**：首屏 JS gzip ≤120KB、CSS ≤15KB、浏览器 JS 堆 ≤25MB@500 连接、后端 RSS ≤80MB@5k 连接、空闲 CPU ≤1%（§16.4）；当前 **JS 93.0KB / CSS 14.5KB**（第四轮 v3.1；CSS 余量约 0.5KB，新增样式/图表须先跑 `make web-check`）；浏览器 5000 连接 mock 各页 2.13–4.11MiB、500 连接 2.09–2.61MiB；生产面板 RSS 15–21MB（当前 ≈20.9MB）；mihomo 内核 RSS 62–71MB（当前 ≈71.1MB）属内核进程、不计入面板预算；超预算即阻断合并。**新增前端数据不得在非所属 tab 长期持有完整列表**（连接/日志按 tab 活跃持有；Overview 只消费 `summary.ts` 聚合摘要）；长列表必须虚拟化。
13. **文档与发布纪律**：不虚构测试、生产、E2E、soak、真机或浏览器堆结果；未执行项保持 ⏳；文档中的版本表述统一为「最新 tag v0.2.2 / v0.3.0 发布候选 tag 待确认 / 生产 0.3.4-dev（commit d5a1d23，2026-12-15 第四轮重部署；此前 b543ef6/3c439d8 为第三/二轮历史；旧 /home/Mirage 为 ec5e061）」；不修改/删除非 git 部署文档（旧 `/home/Mirage/*.md`、`/root/*.md` 等）与旧 `/home/Mirage` 归档；不修改仓库外文件；旧截图路径不得再引用；**不得引用已删除的 `deploy/mihomo.service.example`**（用 `deploy/mirage-kernel.service`）；不把 nginx/`mirage-dashboard`/sync timer 写成面板部署必需；不提交 `dist/`、二进制、生成物、真实配置。
14. **部署安全边界（D18）**：对外面板必须原生 HTTPS（`panel.yaml tls.*`）或 TLS 反代，且 `auth.enabled=true`、`cookie_secure=true`（TLS+auth 时强制）；非 loopback 明文 HTTP 禁止；`--no-auth` 仅 loopback；TLS 证书加载失败/配置错误退出 78；生产 TUN 默认关闭（`--no-tun`）；不要用明文 HTTP 或关闭 TLS 校验规避问题。

---

## 3. 仓库结构与架构边界

```
cmd/mirage/                 入口（main）
internal/                   同步器 + 面板（见下表）
api/openapi.yaml            v0.3.0 全量 HTTP/SSE 契约（56 ops / 50 paths / 69 schemas）
api/xray/stats/v1/          Xray 最小 wire-compatible stats proto（仅 xray tag 编译）
web/                        SolidJS + Vite + uPlot 前端源码、vitest、体积门禁脚本；产物 embed，不入库
deploy/                     systemd 单元模板（mirage-kernel.service、mirage-panel.service、mirage-sync.service/.timer）与示例 YAML（mihomo.service.example 已删除）
scripts/                    install.sh、e2e-real.sh、perf.sh、ui-shots.mjs
docs/                       当前规范/运维/参考文档 + 历史发布记录 + screenshots/
.github/workflows/ci.yml    CI：check（含 xray 测试/交叉构建）+ web（vitest/预算）
Makefile                    构建、测试、前端、perf、release 入口
```

- `docs/screenshots/`：**当前 UI 截图集 19 张 + `README.md`**（浅色中文 10 含 login、深色 4、移动 3、英文 2；**2026-12-15 15:47–15:55 第四轮 v3.1 重拍**；全部 mock 内核 + 合成数据；总览 1440×1470、其余桌面 1440×1100；mock 数据：代理 2 真实节点、订阅 4 档案 8 节点）。旧的分阶段验收截图已清理；新增/替换截图必须同步 `README.md`，不得引用已删除路径。
- 构建产物不入库：`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、`web/node_modules`；`internal/panel/webui/dist/` 仅跟踪 `.keep`（前端构建时填充）。
- **标准布局 = 当前生产布局**（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`；两服务 `mirage-kernel` + `mirage-panel`）；旧 `/home/Mirage` 仅归档/回滚参考。详见 [`docs/runtime-architecture.md`](docs/runtime-architecture.md) 与 [`docs/ops-runbook.md`](docs/ops-runbook.md)。

依赖方向（禁止反向、禁止循环）：

```
cmd/mirage → internal/cli → internal/app → {config, fetch, subconv, merge, patch, validate, deploy, state} → internal/model
                       ↘ internal/panel → {server, hub, core, adapters, configstore, profiles, syncview, audit, panelcfg, mock, webui} → internal/model
                                                ↘ internal/fsutil · internal/log · internal/version
```

| 包/目录 | 职责 | 约束 |
|---|---|---|
| `internal/cli` | 参数解析、子命令（init/sync/status/rollback/serve/version）、退出码映射、人类可读输出；`serve` 原生 HTTPS 启动、调度器生命周期 | 不写业务逻辑；不直接发 HTTP/写文件 |
| `internal/app` | 同步流水线编排、失败策略、状态提交；`prepareSource`（拉取/内联 → 规范化 → 追加 `source.nodes`） | 唯一编排者；通过接口调用功能包 |
| `internal/config` | 三个 YAML 输入严格解析与校验；`source.url` 节点 URI 与 `source.nodes` 校验（错误不回显 URI） | 不做网络/文件写入 |
| `internal/subconv` | **D17**：识别 Clash YAML（透传）/ base64 URI / 明文 URI 列表或单 URI；URI→mihomo proxies；确定性命名/去重；上限 5000/8MiB；错误/警告脱敏；`AppendNodes` | **无 I/O、纯函数、无新依赖**；错误只含行号/协议/字段名；不改写 Clash 原字节 |
| `internal/fetch` | 订阅 HTTP 拉取与 TLS/网络错误分类；HTML 判定以 body 为准 | 只返回数据/元数据；错误文案与分类见 design §7.2；TLS 校验不可跳过 |
| `internal/merge` / `patch` | 深合并、指令、占位、默认分组、悬空检查；节点字段补丁 | 纯函数；无 I/O |
| `internal/validate` / `deploy` / `state` | L1 + `mihomo -t`；原子写/重载/探测/回滚；`state.json` + 锁 + 幂等 | exec 必须有超时；回滚语义见 design §8 |
| `internal/panel`（`server`/`hub`/`core`/`adapters`/`configstore`/`auth`/`webui`/`panelcfg`） | `serve` 子命令、HTTP/SSE、原生 HTTPS（`tls.*`）、`/ui` 重定向、鉴权/CSRF/TOTP、统一 Core Adapter、配置安全下发 | 不得被同步流水线反向依赖；前端资源 `embed`；D15；TLS+auth 强制 `cookie_secure`；**auth 登录后 `debug.FreeOSMemory()` 归还 argon2id 临时内存（`b543ef6`）**，不得改变哈希/会话/CSRF 语义 |
| `internal/panel/profiles` / `audit` / `syncview` / `mock` | 订阅档案与内置 `/sub/{token}`（写路径经 `subconv` 规范化）；写操作审计；同步状态投影 + **内置调度器**（`StartScheduler`）；mock 内核 | 凭据/审计/导出边界见红线 3、7；定时同步不写 actions 审计/不更新 `last_run` |
| `web/` | SolidJS + Vite 源码；Cloudflare 风格壳层（`App.tsx` + `styles/shell.css`）+ 三页增强 + Kumo 风格图表（uPlot+SVG）+ 数据生命周期/聚合（`summary.ts`）；构建产物 embed 进二进制 | 产物不进仓库；体积/内存预算进 CI；不引入 ECharts/组件库/CDN；`style.css` + `ui.css` 收敛、`styles/polish.css`/`shell.css`；长列表虚拟化、连接/日志按 tab 活跃持有 |
| `deploy/` | `mirage-kernel.service` / `mirage-panel.service`（两服务）；`mirage-sync.service/.timer`（仅 sync-only）；`panel.example.yaml`、`sources.example.yaml` 等 | 与 `scripts/install.sh` 一致；不恢复已删除的 `mihomo.service.example`；不把 nginx 模板写成必需 |
| `scripts/install.sh` | 一条命令安装（`--url` 触发；自动定位/构建 mirage、发现/下载并校验 mihomo v1.19.34 + geodata、自签 TLS、随机密码、启用两服务、healthz）与一条命令卸载（默认彻底清理；`--keep-data`/`--purge-legacy`）；兼容旧完整旗标与 `--sync-only` | 密码经 stdin；不覆盖已有配置；**mihomo 下载固定版本+SHA256；卸载默认删 `/usr/local/bin/mihomo`、默认不碰 `/home/Mirage` 与 `/root` 备份**；`MIRAGE_ROOT` 可隔离测试 |
| `api/openapi.yaml` | 面板 HTTP/SSE 契约（鉴权与 CSRF、错误语义、通用格式描述） | 路由/字段变更必须同步契约；历史「仅 P0–P3」限制已解除 |

- 外部副作用（HTTP、`exec`、时钟、文件系统）必须可通过接口注入，生产实现与测试实现分离。
- 新增包/改变依赖方向：先更新 `docs/design.md` §4.3。

---

## 4. 本地环境

- Debian 13 amd64；Go 1.24.4；Node v24 / npm 11；Chromium（CDP 截图）；`mihomo v1.19.34` 可用（E2E 用旧生产二进制 `/home/Mirage/bin/mihomo`；新标准布局为 `/usr/local/bin/mihomo`）。
- **xray-core 未安装在开发/生产机**；Xray 能力由 `-tags xray` 构建与单测覆盖，真实 Xray 行为来自 Xray-core v26.11.9 沙盒验证。生产 `core.kind=mihomo`。
- 生产：标准布局（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`），两个常驻服务 `mirage-kernel`/`mirage-panel`，原生 HTTPS `:8443`，内置 30m 调度，`--no-tun`；旧 `/home/Mirage` 归档。旧生产曾为 linux/amd64 + `www` + nginx + timer（已归档）；目标 VPS（Debian 12 arm64）真机验收仍 ⏳。
- 本机真机验收（2026-12-15 第二轮）：真实订阅（base64 URI，1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34 + 有效 `Country.mmdb`；真实凭据只进生产 0600 配置，**绝不入库/文档/截图/测试**。
- 2026-12-15 第三轮：UI v3（`b3ff71f`）+ 登录内存归还（`b543ef6`）；生产已重部署 `b543ef6`（14:51 +08）；浏览器堆对比用 git worktree 从 `9ad2b0c` 重建同脚本测量；面板 RSS 登录后 15–17MB（当前观测约 18MB 波动）；mihomo 约 62.5MB 属内核进程、不计入面板预算。
- 生产/仓库外资产（旧 `/home/Mirage/*.md`、`/root/*.md`、迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`、旧 nginx 配置/证书）不属仓库资产，按用户要求本轮**不修改、不删除**（旧初始密码文件 `/root/.mirage-panel-initial-password` 已按用户要求删除）；对外说明以仓库文档为准。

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
cd web && npm test                           # vitest（10 文件；2026-12-15 第四轮为 49 passed）
make web-check                               # tsc + vite build + 首屏 gzip 体积门禁（JS≤120KB / CSS≤15KB；当前 93.0/14.5KB，CSS 余量约 0.5KB）
node web/scripts/check-budgets.mjs           # 仅体积检查（需已有构建）

# 安装/性能/E2E/截图（手动、不进 CI）
bash -n scripts/install.sh && scripts/install.sh --help
MIRAGE_ROOT=/tmp/mirage-install-test ... scripts/install.sh ...   # 隔离测试（stub systemctl；勿触碰 /etc、/opt、生产）
make perf                                    # 5000 连接 + 10s mock 内核（scripts/perf.sh）；本轮未重跑
scripts/e2e-real.sh --url '<订阅URL或节点URI>' --mihomo /path/to/mihomo [--geodata Country.mmdb]   # 真实 mihomo、默认关 TUN；不进 CI
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100  # 需 Chromium --remote-debugging-port=9333
```

- **CI**（`.github/workflows/ci.yml`）：
  - `check` job：`make check` → `go build -tags xray ./... && go vet -tags xray ./...` → `go test -tags xray ./... -count=1` → linux/arm64 交叉构建。
  - `web` job：`npm ci` → `npm test` → `make web-check`。
- **Makefile 默认值**：`VERSION ?= 0.3.4-dev`、`RELVER ?= 0.3.0`；命令行可覆盖。`make check` 不包含 xray 标签测试、race、前端测试；这些由 CI/发布前单独执行。
- **测试分层**（详见 `docs/plan.md` §4）：单元（表驱动 + golden；含 `internal/subconv`、`internal/panel/panelcfg`、`syncview` 调度器）；集成（`httptest` 假面板/假 controller + stub mihomo + `t.TempDir()`；`source.nodes`/内联 URI/base64；面板 profiles 规范化）；面板测试（mock 内核、configstore、auth、profiles、audit、syncview、xray tag）；真实内核 E2E（手动，用户环境）。
- **规则**：不得 `t.Skip` 掉失败测试（环境依赖需注释原因）；golden 更新必须人工 review diff；失败信息必须定位到具体步骤；新增/修改逻辑必须有测试；涉及 `serve` 的测试按 `xray` 标签拆分，xray 构建不得绑定固定 8081/6060 端口；`tls.*` 测试用临时自签证书（`t.TempDir()`）；调度器测试用短 interval + 注入命令，不触碰生产。
- **2026-12-15 第四轮基线（当前，lead 已复核）**：全量 Go 检查（`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`、xray 构建、linux/arm64 交叉构建）全绿；`gofmt -l` 为空；Go 测试函数 **425**（默认 412 / xray 423；第四轮后端仅 `e5f1ca5` 的 `Proxy.all` 映射+测试）。前端 vitest **10 文件 49 passed**（新增 `profile-utils.test.ts` 5、`proxy-utils.test.ts` 6、`summary.test.ts` +1）；`make web-check` JS **93.0KB** / CSS **14.5KB**；`tsc --noEmit` 与 Vite 构建通过；19 张截图 v3.1 重拍（`SHOT_STRICT=1` console 0/溢出 0；总览 1440×1470）；浏览器 JS 堆（mock 5000 连接，CDP GC 后）：总览 2126KiB、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB。脚本：`bash -n scripts/install.sh`、`--help`、一条命令安装/卸载隔离 smoke（合成节点 URI + 本地 mihomo/geodata + stub systemctl，exit 0；uninstall 清理 root 内资产、保留 `/home/Mirage` 与 `/root` 备份、幂等）全绿。**生产**：`d5a1d23` 已重部署；`/healthz` commit=`d5a1d23`；两服务 active；状态 `no-op`/6 节点；面板 RSS ≈20.9MB、mihomo ≈71.1MB；生产 CDP：登录 200、9 tab、表单/搜索 0 失焦、单节点导入创建→1 节点→删除恢复、代理页分组 2/真实节点 6/无 GLOBAL 等/PROXY 下拉恰为 all 8 项/自动组无下拉/console 0/overflow 0、总览「内核内存」新文案（旧“内存占用”不存在）。`/opt/mirage` 仅当前 + `mirage-b543ef6.bak` 一个回滚备份。
- **截图/文档基线**：截图必须用合成数据与 mock 内核采集，记录日期与构建；`docs/screenshots/README.md` 为索引（19 张，**2026-12-15 15:47–15:55 第四轮 v3.1 重拍**；桌面 1440×1100/总览 1440×1470/登录 1440×1000/移动 390×844；mock：代理 2 真实节点、订阅 4 档案 8 节点）；旧分阶段截图路径不得出现；`docs/kumo-reference.md` §7（Kumo Charts）+ §8（Cloudflare 控制台式 UI v3）+ v3.1 记录取证与落地。

---

## 6. 代码风格

- 标准库优先；错误用 `fmt.Errorf("...: %w", err)` 包装，`errors.Is/As` 判断；除 `main` 顶层外不 `panic`。
- 日志统一 `log/slog`（stderr）；CLI 正常结果输出才用 stdout；禁止散落 `fmt.Println`。日志/错误先考虑脱敏。
- **脱敏（D17）**：`subconv` 错误/警告只含行号、协议、字段名/参数名；不支持的协议只报 scheme；绝不拼接 URI/UUID/密码/公钥/节点名；`config` 校验 `source.nodes` 只报索引/协议/字段名；新增错误路径必须有“错误文本不含 secret/UUID/公钥”的断言。
- **确定性（D11/D17）**：同输入两次渲染字节一致；Clash YAML 输入字节不变；URI/base64 输入转换输出确定性（名称/去重/键序）；`subconv` 不读时钟/环境/随机数（随机只用于命名缺失时的确定性派生）。
- 时间/HTTP client/文件操作/exec 通过注入，便于测试；exec 禁止拼接 shell 字符串，统一参数数组 + 超时；不执行用户可控任意命令。
- mirage 自有 YAML 严格模式（`KnownFields(true)`）；订阅配置解析为 `map[string]any`（前向兼容）。`panelcfg` 严格解析（`tls` 成对绝对路径、`auto_interval` 仅 0 或正 duration、>0 需 `run_command`）。
- 输出必须确定性（design D11）；文件权限显式设置（不依赖 umask）：mirage 配置 0600、live config 0640、目录 0700/0750、TLS key 0600、cert 0644；standard unit 以 root 运行但 `ProtectSystem=strict` + 最小 `ReadWritePaths`。
- 包名小写单词；导出符号必须有文档注释；标识符英文，注释/文档中文可。
- 前端：`web/` 内 SolidJS + TypeScript + Vite；不引入运行时 CDN/外链字体/PWA/图表库/组件库；组件按页面分包；高频列表必须虚拟化（连接/代理节点/订阅节点/规则统一 `virtualRange` 固定行高）；构建产物不进仓库；图表用 uPlot+SVG（`charts.tsx`/`Donut.tsx`），配色走语义 token（`tokens.css` 的 `--chart-*`），hover/tooltip/图例/阈值/柱状/骨架保持 i18n 与主题；登录/会话响应解析用纯函数并补 vitest；Icon 等复用节点用工厂函数创建，避免 Solid 搬移 DOM。
- **前端内存约束（第三轮）**：完整连接数组仅在 Connections tab 活跃时保留、离开清空；Logs 仅在 Logs tab 活跃时拉取/保留（上限 200）；Overview 只消费 `summary.ts` 聚合摘要（不保留输入对象）；纯函数聚合必须补 vitest；壳层/三页新增交互保持 `#tab-*` 与 role=tab/键盘/截图脚本兼容；样式改动先跑 `make web-check`（CSS 余量很小）。
- **前端对话框/表单（第四轮）**：Dialog 的 `open` 用布尔/边沿信号，不要每次输入传新对象（会触发 `createEffect` 重跑 `focus()` 导致逐字失焦）；打开后微任务校验焦点仍在面板内再聚焦；关闭仅恢复仍连接的触发元素。表单提交判定放纯函数（`profile-utils.ts`）并补 vitest；节点 URI 识别 `vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5`。
- **代理展示（第四轮）**：前后端统一用分组 `all` 作为可选成员；前端过滤内置伪节点（direct/reject/pass/compatible 等）与 GLOBAL，selector 组可切换、自动组只读并解析最终出口；相关判定放 `proxy-utils.ts` 并补 vitest。总览内存指标文案必须是「内核内存」并注明不含面板（mihomo 内核 RSS 另计）。
- Xray 代码用 `//go:build xray` 隔离；默认构建保持轻量；无 tag 时提供 stub 降级；涉及 Xray 的修复必须同时跑 xray 构建/vet/test。
- 配置下发必须经 D15 流水线；错误映射保持可读且稳定（400 校验/请求错误；500 下游错误或回滚结果；501 未启用/不支持；409/504 并发与超时），不得静默吞掉回滚失败。`serve` 启动配置错误统一退出 78（`EX_CONFIG`）。
- 审计/导出遵循最小化：审计无请求体/凭据/配置正文，`detail`/target 截断并去换行；导出不含 URL/token/userinfo；定时同步不写 actions 审计。

---

## 7. Git 工作流

- 本地 `main` 分支直进（单人项目）；大改动用 `feature/<name>`。
- 提交信息：Conventional Commits（`feat/fix/docs/test/refactor/chore`），中文描述可用；一个提交只做一件事；提交前必须通过 §5 检查；**不提交**二进制、`dist/`、生成配置、真实输入文件、`web/dist`、内嵌前端构建产物、`node_modules`。
- remote：`git@github-mirage:cmsolcn/Mirage.git`（用户已授权 push）；**打 tag 后禁止改写历史**；`--force-with-lease` 仅在用户明确要求时使用；不替用户创建/推送未确认的 tag。
- **版本与 tag 规则**：
  - 已存在正式 tag：`v0.2.0`、`v0.2.1`、`v0.2.2`（annotated）；**最新正式 tag 为 `v0.2.2`**。
  - `v0.3.0`：**发布候选，tag 尚未创建**；必须等用户确认后，在最终收尾提交（docs-only，不改代码/二进制）上创建 annotated tag、推送并做 GitHub Release。确认前不得声称 v0.3.0 已发布。
  - `v0.1.0`：从未单独打 tag；内容已并入 `v0.2.0`，不要补打 tag。
  - 2026-12-15 第二轮代码提交：`7bd6ed4`（subconv/D17）、`d76b661`（原生 HTTPS/调度/部署/D18）、`52c0fe5`（E2E geodata/工作目录适配）、`03cffdb`（Kumo 图表/布局/截图）、`3c439d8`（内核 unit 增加 `CAP_CHOWN`）；文档回填为 `9ad2b0c`。
  - 2026-12-15 第三轮代码提交：`b3ff71f`（`feat(web)`：UI v3 Cloudflare 风格壳层、代理/订阅/规则增强、浏览器内存优化、19 张截图重拍 + `kumo-reference.md` §8/`screenshots/README.md`）、`b543ef6`（`fix(panel)`：登录后 `debug.FreeOSMemory()` 归还 argon2id 临时内存）；文档与验收回填由 lead 作为 docs 提交收口（不改代码/二进制）。**生产运行 `0.3.4-dev`（`b543ef6`，built 2026-12-15T06:51:48Z = 14:51 +08，标准布局两服务）；第二轮生产曾为 `3c439d8`；旧生产 `ec5e061` 已归档。**
  - 2026-12-15 第四轮代码提交：`e5f1ca5`（`feat(panel)`：代理分组暴露 `all`，mock 对齐内置策略/GLOBAL）、`95e5469`（`feat(install)`：一条命令安装/彻底卸载，自动发现/下载并校验 mihomo v1.19.34 与 geodata）、`d5a1d23`（`fix(web)`：表单失焦/单节点导入修复、代理页重构、内核内存说明、19 张截图 v3.1 重拍）；文档回填由 lead 作为 docs 提交收口。**生产运行 `0.3.4-dev`（`d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08）；`/opt/mirage` 仅当前二进制 + `mirage-b543ef6.bak` 一个回滚备份；第三轮生产曾为 `b543ef6`、第二轮 `3c439d8`；旧生产 `ec5e061` 已归档。**
  - **发布构建注意**：已完成的 `make release RELVER=0.3.0` 验证在 `3c439d8`（第二轮）上，**不含第三轮 `b3ff71f`/`b543ef6` 与第四轮 `e5f1ca5`/`95e5469`/`d5a1d23`**；最终 tag 确认后须在最终 tag 提交上重新构建并验证，不得直接使用旧验证产物。
  - 打 tag 后禁止改写历史；不要移动/重建已有 tag。
- 版本注入：`-ldflags -X internal/version.{Version,Commit,Date}`；`make build` 默认 `0.3.4-dev`；`make release RELVER=0.3.0` 产出 `0.3.0` 发布产物。生产开发版本号与发布验证构建（`0.3.0`，最终 tag 提交）是不同构建标签，不是两个代码版本；发布构建在最终 tag 提交上重建。
- 发布构建流程（用户确认 tag 后）：确认 HEAD/CI → 在最终 tag 提交上 `make release RELVER=0.3.0`（自动先 `web-build`）→ 生成 `dist/` 4 二进制 + `SHA256SUMS` → 打 annotated tag 并推送 → 网页创建 GitHub Release 上传 4 二进制与 `SHA256SUMS`（本机无 `gh`/token）；`dist/` 不入库，收尾时清理。
- 子 agent 只改自己作用域，**不 commit/push/tag**；lead/integrator 负责最终 diff 复核、全量检查与提交。

---

## 8. 安全与密钥

- 测试 fixture：UUID 用 `00000000-…`、域名用 `example.com`、IP 用 `127.0.0.1`/文档保留段、临时目录；截图数据全合成（`*.example.com`、全零 UUID、临时 state），不得含真实节点/订阅。
- 新增日志/错误信息先考虑脱敏；URL 只允许输出 scheme+host+路径前段，sub-id 段打码；TLS 错误诊断也须脱敏；节点 URI/`source.nodes` 错误只含行号/协议/字段名（D17）。
- 订阅拉取始终校验证书；**不得跳过 TLS 校验**；当前不支持自定义 CA/mTLS（系统信任库或 `SSL_CERT_FILE` 生效）；上游证书过期/不受信任由上游续期或修复信任链解决。节点 URI 自身 `allowInsecure` 仅影响 mihomo 对该节点的校验并产生警告，不能当作订阅拉取跳过校验；验收样本不使用。
- 面板：默认仅监听 `127.0.0.1`；对外必须**原生 HTTPS（`panel.yaml tls.*`）或 TLS 反代** + `auth.enabled=true` + `cookie_secure: true`（TLS+auth 时强制）；`auth.enabled=true` 但缺 `auth.file` 时启动即失败（78）；用户文件仅存 argon2id 哈希与可选 TOTP 密钥（0600）；`/healthz` 只返回版本/时间；`/sub/{token}` 无鉴权、token 即凭据，按密码保护；未启用鉴权时 `/api/v1/auth/*` 不挂载；`--no-auth` 仅 loopback；非 loopback 明文 HTTP 被 install.sh 禁止。
- 管理员口令：只由部署者设置（`--admin-password` 经 stdin 生成哈希，或随机生成仅输出一次，或手写用户文件）；**仓库/文档/日志/命令行不得出现真实口令**；安装/改密后确认登录并删除旧初始密码文件（本轮已删除 `/root/.mirage-panel-initial-password`）。
- TLS 私钥：`/etc/mirage/tls/panel.key` 0600、目录 0700；证书轮换/自签 SAN 说明见 ops-runbook；私钥不入库/不进日志。
- 审计边界：`actions.jsonl`/`audit.jsonl` 0600、只追加、无自动轮转；不含请求体/凭据/配置正文；`detail` ≤200、`target` ≤120；生产按需人工归档。
- 备份与导出：订阅档案整包备份含节点凭据，按密钥保管；全局节点导出不含订阅 URL/token/用量；备份/导出接口需鉴权；迁移前备份（`/root/mirage-prod-backup-20261215.tar.gz`）属仓库外敏感备份，按密钥保管。
- 发布前检查：`journalctl`、`state.json`、`ps`、git 历史、文档与截图中无真实凭据/真实订阅/节点 URI/上游 IP/路径/密码哈希；真实订阅仅以通用描述出现；旧 `/home/Mirage` 归档、旧初始密码文件、非 git MD 由用户处置并在交接中提醒（不写入公开文档）。
- 生产未启用 pprof；仅排障/压测时临时在 `127.0.0.1:6060` 开启，用完移除；`scripts/perf.sh` 的 mock 实例自带 `--pprof`。生产 TUN 默认关闭（`--no-tun`）。

---

## 9. 文档地图与维护

**当前文档（随代码与 2026-12-15 第四轮状态同步）**：

| 文档 | 定位 | 维护要求 |
|---|---|---|
| [`docs/design.md`](docs/design.md) | 事实来源：架构、D1–D18、§7.2 TLS 分类、§7.5 格式、§7.6 内置调度、§13 退出码、§16 面板、§16.4/§16.9.3/§16.10/§16.11、§16.20（§16.20.8 第三轮、§16.20.9 第四轮） | **先改文档再改代码**；决策变更保留原说明并标注取代关系 |
| [`docs/plan.md`](docs/plan.md) | 里程碑与验收证据（M0–M8、P0–P14、O1–O5、第一/二/三/四轮） | 完成时勾选并记录命令 + 输出摘要；不虚构 |
| [`README.md`](README.md) | 面向使用者的入口：一条命令安装、通用订阅/节点格式、原生 HTTPS/调度、运维、截图、排障、测试发布/文档索引 | 不写内部实现细节；版本/状态与事实一致；截图只用当前集 |
| [`docs/ops-runbook.md`](docs/ops-runbook.md) | 运维手册：标准布局/两服务/端口、证书轮换、内置调度、升级/回滚、旧布局归档、故障、凭据轮换、回填清单 | 以生产实际 unit/路径为准；命令可复制 |
| [`docs/runtime-architecture.md`](docs/runtime-architecture.md) | 运行态：两服务拓扑、进程/端口/文件权限、模块职责、当前实例状态 | 与生产一致；变更后更新「当前实例状态」 |
| [`docs/panel-ui.md`](docs/panel-ui.md) | UI 规范（v3.1 Cloudflare 风格壳层、表单/单节点/代理页修复、数据生命周期与内存策略）、页面设计、验收记录 | 与当前 UI/交互一致；不引用旧截图 |
| [`docs/kumo-reference.md`](docs/kumo-reference.md) | Kumo/Charts（§7）与 Cloudflare 控制台式 UI v3（§8）参考取证、落地映射与差异登记 | 图表/布局/壳层变更同步；UI agent 维护 |
| [`docs/optimization-roadmap.md`](docs/optimization-roadmap.md) | O1–O5 收口与后续优化建议（含第二/三轮 UI/部署/内存） | 收口项不保留为待办 |
| [`docs/panel-parity.md`](docs/panel-parity.md) | 与 MetaCubeXD 的功能对照 | 能力变化时更新 |
| [`docs/perf-report.md`](docs/perf-report.md) | 性能/内存/体积/JS 堆/面板 RSS/内核 RSS 预算证据与复现（含第三轮前后对比与第四轮 mihomo 内存实测） | 实测数据须注明环境与命令；未复测须注明 |
| [`docs/security-totp.md`](docs/security-totp.md) | TOTP 启用指南（标准布局路径/重启命令） | 与 auth 实际行为一致 |
| [`docs/screenshots/README.md`](docs/screenshots/README.md) | 当前 19 张 UI 截图（v3.1 重拍）索引、合成数据说明、复现方法与内存对比 | 截图替换/新增必须同步；不出现已删路径；UI agent 维护 |
| [`api/openapi.yaml`](api/openapi.yaml) | v0.3.0 全量 HTTP/SSE 契约 | 路由/字段/鉴权/错误语义变更必须同步；不得回退为仅 P0–P3 |
| [`CHANGELOG.md`](CHANGELOG.md)、[`AGENTS.md`](AGENTS.md) | 变更记录；协作公约 | 保留历史版本小节；当前状态与事实一致 |
| [`docs/release-notes-v0.3.0.md`](docs/release-notes-v0.3.0.md)、[`docs/release-checklist-v0.3.0.md`](docs/release-checklist-v0.3.0.md) | **当前发布候选**的说明、升级/回滚、逐项证据与待办 | 未执行项保持 ⏳；不声称 tag 已打/已发布 |

**历史文档（保留追溯，不代表当前状态）**：

- 发布记录：[`docs/release-notes-v0.1.0.md`](docs/release-notes-v0.1.0.md)（未单独发布）、[`docs/release-checklist.md`](docs/release-checklist.md)（v0.1 时代）、v0.2.0 / v0.2.1 / v0.2.2 的 release notes 与 checklist。
- 调研/参考：[`docs/panel-v2-proposal.md`](docs/panel-v2-proposal.md)（已采纳调研记录）。
- 维护历史文档时：只做状态标注/事实纠错，不把旧状态写成当前状态；若需变更，在文件顶部明确「历史记录」。

**文档维护规则**：

- 当前 vs 历史：当前文档用最新事实（tag、生产版本/commit、验证结果、待办）；历史发布记录保留当时结果并标注状态；`v0.3.0` 发布说明/清单属当前候选文档。
- 中文为主，技术标识英文；相对链接必须可点且指向存在文件；完成后检查链接与代码围栏配对；不使用会失效的旧截图路径；不引用已删除的 `mihomo.service.example`。
- 旧 `/home/Mirage` 归档下的非 git 部署文档（`README-DEPLOY.md`、`/root/*.md` 等）不在仓库维护范围，**本轮不修改/不删除**；如需更新由用户另行决定。
- 文档改动由 lead 统一提交；同一轮多人改文档时按写作用域分工，避免互相覆盖。真实订阅/节点信息不得写入文档；生产口令/哈希/TLS 私钥/真实主机 IP 不写入文档。

---

## 10. Agent Teams 规则（使用 Agent Teams 时）

- 每个 agent 只修改自己任务声明的写作用域；共享文件由 lead/integrator 统一改；子 agent 不执行 git 提交/打 tag/推送。
- 共享任务板流程：`team_task_list` → `team_task_get` → 用当前 revision `claim` → 执行 → `complete`；任务描述写清目标、写作用域、依赖、验收；有依赖/可能冲突时用 `blocked_by`。
- 并行任务不得同时运行会互相覆盖的生成/格式化命令（`make web-build`、`make fmt`、`make release`、截图采集、清理构建产物等）；如必须运行，先协调或由 lead 串行执行。
- 不修改他人写作用域内的文件；不修改仓库外文件（尤其旧 `/home/Mirage` 非 git MD 与归档）；不跑会写生产环境的命令；生产状态只读核对。
- 完成后回报：每文件改动摘要、关键事实/版本表述、链接与围栏自检结果、仍存疑点；**证据优先于自述**，不得虚构执行结果。
- lead 负责等待/收集子 agent 结果、复核最终 diff、运行全量检查（`make check`、xray 测试、race、vitest、web-check 等）并提交；子 agent 结果需被实际验证。

---

## 11. 待人工确认事项

1. **`v0.3.0` tag 与 GitHub Release（待用户确认）**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` annotated tag 尚未创建。用户确认后：在最终收尾提交（docs-only）上重新 `make release RELVER=0.3.0` → 打 tag → 推送 → 网页创建 GitHub Release（上传 4 二进制 + `SHA256SUMS`，粘贴发布说明）；本机无 `gh`/token。**打 tag 后禁止改写历史**。收尾后 `dist/` 等构建产物清理，不入库。
2. **生产迁移/验收收尾**：2026-12-15 第二轮已完成生产迁移（标准布局、两服务、原生 HTTPS `:8443`、内置 30m 调度、`--no-tun`、真实订阅 6 节点；`3c439d8`）并验收；第三轮 14:51 重部署 `b543ef6`（`/healthz` 核对、登录 `login ok`、两服务 active、端口/配置/同步状态不变、RSS 15–17MB）。旧 `/home/Mirage` 停用归档；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（含旧 unit/配置/TLS/nginx/live）；旧初始密码文件已删除。剩余：新布局自身二进制回滚备份/回滚演练待用户确认；**第三轮尚未进入发布验证构建**（`make release RELVER=0.3.0` 旧验证在 `3c439d8` 上），最终 tag 提交上重建时须包含 `b3ff71f`/`b543ef6`。**第三轮生产已由 lead 用真实 Chromium CDP 复核**：登录 200、9 tab 全部存在且可切换、总览/代理/订阅/规则正常渲染、console error/warning 0、横向溢出 0、RSS ≈17.8MB、两服务 active、端口/同步状态不变；`⌘K` 命令面板在 mock 浏览器验证筛选/Enter 跳转。
3. **真实订阅与旧上游证书事件**：旧 3x-ui 上游证书过期（2026-12-14/15，69）为历史事件（旧布局已归档）；第二轮起使用通用格式真实订阅（base64 URI，6 节点）并完成 E2E PASS=13、6/6 延迟。后续如再遇上游证书过期/不受信任，按 design §7.2 处理（不跳过校验、当前无自定义 CA 配置项）；真实订阅信息不入库。
4. **Debian 12 arm64 VPS 真机验收**：待用户 VPS 执行安装/重启/内置调度/POC-4 TUN/POC-5 并回填 design §12.5/§12.7 与发布清单；本机参考验收（Debian 13 amd64，TUN 关闭）**不等同**该验收。TUN 真机路径仍 ⏳。
5. **24h soak**：待目标机执行 `scripts/perf.sh --connections 5000 --soak 86400`，回填 `docs/perf-report.md` 与发布清单；当前只有 10s 压测（第一轮数据，第二轮未重跑）与 120–300s 级历史 soak。
6. **浏览器 JS 堆@5000 复测**：第三轮已实测 **mock 5000 连接**（CDP GC 后）各页 2.15–4.15MiB（总览 2154KiB、连接 4148KiB、代理 2199、订阅 2247、规则 2308、日志 2317、流量 2384、离开连接回总览 2674KiB；对比 v2 基线 4084–4507KiB）；500 连接 2.15–3.16MiB、24 连接演示 3.5–4.7MiB；全部低于 25MB@500 预算（历史 5.2MiB@5000 仅参考）。**真实/生产数据规模或目标机上的 @5000 复测仍 ⏳**（mock 数据不等同真实环境）。
7. **面板认证扩展**：当前单管理员 + 可选 TOTP；多用户/只读角色、TOTP 多用户流程仍待确认（见 design §10/§16.10 与发布后规划）。
8. **Xray 真机与范围**：本机/生产未安装 xray-core，Xray 仅沙盒验证（Xray-core v26.11.9）；`mirage-xray` 变体是否单独发布、P4 双核并存/生产切换 Xray、Xray 配置进度分阶段上报（`SetOnStage`）与连接等能力仍待决策。
9. **同步周期**：内置 `sync.auto_interval`（标准安装 30m）与 sync-only timer（30m）均为固定周期；`Profile-Update-Interval` 已同步到档案的 `interval_hours`，但按该值自适应调度尚未实现；是否改为自适应调度待确认。
10. **审计轮转与备份保留**：当前无自动轮转/远程汇聚，需人工归档；保留周期/轮转策略待运维确认。
11. **旧 `/home/Mirage` 归档与非 git 文档处置（待用户确认）**：旧归档、旧 unit/nginx 配置与证书、`/home/Mirage/*.md`、`/root/*.md` 保留未改；旧初始管理员密码文件 `/root/.mirage-panel-initial-password` 已在确认新口令可登录后删除；迁移前备份 tar 的保留周期待确认（回滚依赖）。以上均为仓库外资产，本轮未修改/未删除（旧密码文件除外，已按用户要求删除）。
12. **已确认事项（勿重复询问）**：GitHub owner=`cmsolcn`、Go module path=`github.com/cmsolcn/mirage`；LICENSE=**MIT**；目标 VPS=**Debian 12 arm64**；允许 push 到 `github.com/cmsolcn/Mirage`；同步周期 30 分钟（当前固定）；生产 TUN 关闭（`--no-tun`）；原生 HTTPS 替代 nginx 反代（D18）；通用订阅格式（D17）；不引入 ECharts/组件库（uPlot+SVG、纯 SolidJS/CSS）；第三轮 UI v3 采用 Cloudflare 控制台式左侧分组导航（D14 内存策略补充，无新决策编号）。

---

## 12. Definition of Done（每个任务）

- [ ] 行为与 `docs/design.md` 一致（不一致则先更新设计文档并注明决策编号 D1–D18）
- [ ] 失败路径有明确退出码/HTTP 状态与日志，保持「失败不炸线」；回滚结果语义准确（同步 70；面板 `rolled_back=true/false`）；D17 格式失败语义（65/69）与错误脱敏符合 §7.2/§7.5
- [ ] 新增/修改逻辑有对应测试；`make check` 全绿；`go vet` 干净；`gofmt -l .` 为空；涉及 Xray/并发时补 `go test -tags xray ./...` / `go test -race ./...`；前端改动补 `cd web && npm test` 与 `make web-check`；**前端数据/壳层改动确认：长列表虚拟化、非所属 tab 不长期持有完整连接/日志、纯函数聚合有 vitest、`#tab-*`/role=tab/键盘/hash 与截图脚本兼容、无 console error/横向溢出**；安装脚本改动补 `bash -n`、`--help`、`MIRAGE_ROOT` 隔离测试；TLS/调度改动补对应单测
- [ ] 无真实密钥/上游地址/节点 URI/订阅 URL/个人信息进入仓库、日志、审计、导出、文档或截图；合成数据合规；测试断言错误文本不含 secret/UUID/公钥
- [ ] API/契约变更已同步 `api/openapi.yaml` 与相关文档；错误语义可读且与实现一致
- [ ] 相关文档已同步且状态准确：当前文档与历史文档区分清楚；旧截图/过期表述（nginx 为必需、`mihomo.service.example`、旧 `/home/Mirage` 为当前生产、旧 6060/8081）清除；相对链接有效、代码围栏配对；未执行项保持 ⏳
- [ ] 不提交构建产物/二进制/`dist/`/真实配置；不修改写作用域外文件、非 git 文档或仓库外文件；不触碰旧 `/home/Mirage` 归档
- [ ] 提交信息符合 Conventional Commits、变更可独立回滚（注明决策编号）；子 agent 由 lead 复核并提交
- [ ] 发布相关任务：验证证据完整、未执行项保持 ⏳；不虚构 tag/Release/soak/真机/浏览器堆结果；生产/验收事实以回填为准；**发布构建必须包含全部已提交代码（含 UI v3 `b3ff71f` 与内存修复 `b543ef6`），不得用旧提交的验证构建充当最终产物**

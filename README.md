# Mirage

[![CI](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml/badge.svg)](https://github.com/cmsolcn/Mirage/actions/workflows/ci.yml)

**Mirage 是一个「面板 + 同步器」统一项目**：`mirage sync` 把任意可解析的订阅来源（3x-ui/Clash YAML 订阅、Xray/V2Ray base64 或明文节点 URI 列表、单个节点 URI、`source.nodes` 内联节点）安全同步成本机 mihomo 配置；`mirage serve` 提供自研轻量管理面板（原生 HTTPS、内置定时同步、支持 mihomo 与 Xray），部署只需 **两个常驻服务**。同一个静态二进制、同一套安全下发流水线；同步器仍是 oneshot，面板是唯一可选的常驻服务。

> 仓库：<https://github.com/cmsolcn/Mirage> · 许可证：[MIT](LICENSE) · 目标平台：Linux + systemd（amd64 / arm64）

## 版本与当前状态（2026-12-15 第四轮：安装/卸载、表单与代理修复、内核内存说明）

| 项 | 当前事实 |
|---|---|
| 最新正式 tag | **`v0.2.2`**（2026-12-14，annotated tag；含同步器与面板 P0–P8.7） |
| 发布候选 | **`v0.3.0`**：v0.2.2 之后的 P9–P14 + O1–O5，**加上 2026-12-15 第一轮收尾、第二轮**（D17 通用订阅/节点格式、D18 简化部署、Kumo 风格图表、本机真机验收参考）、**第三轮 UI v3**（Cloudflare 风格壳层、代理/订阅/规则增强、浏览器与面板内存减负）与**第四轮**（表单失焦/单节点导入修复、代理页分组重构、内核内存说明、一条命令安装/卸载）；annotated tag 与 GitHub Release **待用户确认，尚未创建/发布** |
| 生产运行 | **标准布局**（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）：两个常驻服务 `mirage-kernel` + `mirage-panel`（均 active），面板**原生 HTTPS `:8443`**、内置 30m 调度、`--no-tun`；**`mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，linux/amd64；第四轮已重新部署）**；无 nginx、无 sync timer、无 8081/6060；**面板进程 RSS 15–21MB（当前约 20.9MB）；mihomo 内核 RSS 62–71MB（当前 71.1MB，内核进程另计，含二进制/geodata 映射）** |
| 历史生产基线 | 第三轮生产 `b543ef6`（14:51–15:56；保留一个回滚备份 `/opt/mirage/mirage-b543ef6.bak`，目录仅当前二进制 + 该备份）；第二轮 `3c439d8`；第一轮旧 `/home/Mirage` 运行 `ec5e061`（已归档） |
| 旧布局归档 | 旧 `/home/Mirage`（www 用户 + nginx + `mirage-sync.timer` + `mirage-dashboard`）在 2026-12-15 第二轮迁移后**停用并保留为归档/回滚参考**（旧目录、二进制、配置、证书与非 git 部署文档未删；旧 unit 另存备份）；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（仓库外，仅本机；含旧 unit/配置/TLS/nginx 配置/旧 live） |
| 旧生产基线 | 归档前 `/home/Mirage` 运行 `0.3.4-dev`（commit `ec5e061`）；旧回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）；旧二进制仍在 `/home/Mirage/bin/` 归档 |
| `v0.1.0` | 未单独打 tag；同步器内容随 `v0.2.0` 一并交付 |
| 版本号约定 | `Makefile` 默认 `VERSION=0.3.4-dev`、`RELVER=0.3.0`；通过 `-ldflags -X` 注入。生产使用 main 上的开发版本号；发布产物用 `RELVER` 覆盖为 `0.3.0` |
| 发布文档 | [v0.3.0 发布说明](docs/release-notes-v0.3.0.md) · [v0.3.0 发布清单](docs/release-checklist-v0.3.0.md) · [CHANGELOG](CHANGELOG.md) |

- **`v0.3.0` 候选内容**：订阅档案与节点管理（P9）、全页面 UI 统一（P10）、订阅用量与到期（P11）、整包备份/恢复（P12）、设置页与面板信息（P13）、DNS 查询测试（P14）；同步器联动（O1）、主题与 UI 一致性（O2）、交互体验（O3）、功能补齐与写操作审计（O4）、运维手册与发布文档（O5）；2026-12-15 第一轮收尾（登录页/图标/TLS 诊断/订阅间隔修复、xray 标签测试与 CI、OpenAPI 全量契约、文档与截图重写）；**2026-12-15 第二轮**：通用订阅/节点格式（D17）、简化部署（D18）、Kumo 风格图表与全页对齐/间距优化、本机真机验收参考（真实订阅 + 真实 mihomo + 标准布局生产，TUN 关闭）；**2026-12-15 第三轮 UI v3**：Cloudflare 风格左侧分组导航/顶栏面包屑/⌘K 命令面板/移动抽屉，代理/订阅/规则三页增强，浏览器 JS 堆与面板 RSS 减负（5000 连接各页堆 4.1–4.5MiB→2.2–4.1MiB；登录后 RSS 98MB→15–17MB）；**2026-12-15 第四轮**：修复对话框逐字输入失焦与单节点/节点 URI 添加、代理页按真实分组 `all` 重构（隐藏内置伪节点/GLOBAL、当前分组/节点切换/自动组只读解析）、mihomo 内核内存说明与总览「内核内存」标注、**一条命令安装/彻底卸载**（自动构建 mirage、自动发现/下载校验 mihomo v1.19.34 与 geodata；`--keep-data`/`--purge-legacy`）。
- **待用户确认 / 目标环境（⏳，不得写成已完成）**：`v0.3.0` tag 与 GitHub Release；Debian 12 arm64 VPS 真机验收（本机参考验收已执行，VPS 仍待）；24h soak；浏览器 JS 堆@5000 复测；TUN 真机；Xray 真机；旧 `/home/Mirage` 归档/非 git 文档处置；新布局二进制回滚备份/演练。详见 [AGENTS.md](AGENTS.md) 与 [发布清单](docs/release-checklist-v0.3.0.md)。
- **生产运行现状（2026-12-15 第四轮）**：生产已重新部署 **`0.3.4-dev`（`d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08）**；`/healthz` 返回 `version=0.3.4-dev`、`commit=d5a1d23`；两服务 active、端口/配置/同步状态不变（`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`）；生产 CDP 复核：登录 200、9 tab 全部可切换、console error/warning 0、横向溢出 0；代理页仅 2 个真实节点（隐藏 GLOBAL/COMPATIBLE 等 6 个内置伪节点）、PROXY 下拉恰为 `all` 8 项、自动组无下拉、节点搜索/表单输入 0 失焦；生产实测「导入节点」以合成 vless URI 创建单节点档案成功、节点管理显示 1 节点、随后删除恢复。面板 RSS 约 15–21MB（当前 20.9MB），mihomo ≈62–71MB（当前 71.1MB，内核进程另计）。第四轮修复与安装/卸载见下文、[perf-report](docs/perf-report.md) 与 [design §16.20](docs/design.md)；`/opt/mirage` 仅保留当前二进制 + `mirage-b543ef6.bak` 一个回滚备份。发布验证构建此前在 `3c439d8` 上完成（不含第三/四轮）；**最终构建须包含 `b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23` 并在最终 tag 提交上重新执行/验证**。
- **生产同步现状（2026-12-15 第二轮起；第三/四轮部署后复核不变）**：生产已改用**通用格式真实订阅**（base64 URI 列表：1 个旧式 SS + 5 个 VLESS Reality，共 6 节点；真实凭据仅存生产 0600 配置，不入库/不入文档/不进截图）。真实内核 E2E（真实订阅 + 真实 mihomo v1.19.34，TUN 关闭）**PASS=13 / FAIL=0**；生产 6/6 节点延迟 **102–192ms**（临时沙箱早期 346–1735ms 仅参考）；经 `127.0.0.1:7891` 访问 `generate_204` 返回 **204（约 48ms）**。生产 `state.json`：首次完整同步 `reloaded`、当前 `last_result=no-op`、`proxy_count=6`、`http_status=200`、`controller v1.19.34`、live 与 `last-good` sha 一致（`22079a39…`，live 3612 字节）、`reload_pending=false`、`last_error` 空；面板「立即同步」exit 0（约 0.9s）；`/healthz` 返回 `0.3.4-dev`/`d5a1d23`；`/` 200、`/ui` 302、未登录 `/api/v1/meta` 401；登录 200、无 CSRF 写 403、带 CSRF 同步 run 200；真实 Chromium 登录 → 9 tab 全部可切换、无 console error/横向溢出。第一轮遇到的旧 3x-ui 上游证书过期（退出 69、失败不炸线）已作为历史事件保留在 [ops-runbook](docs/ops-runbook.md) 与 [design §16.19.4](docs/design.md#16194-生产升级清理与事件2026-12-15)。

## 能力总览

### 同步器（Mirage Sync，`mirage sync`）

`mirage sync` 是 oneshot CLI；面板部署模式下由面板内置调度（默认 30 分钟）触发，sync-only 安装仍由 systemd timer（30 分钟）触发。流水线固定：

```
订阅来源（Clash YAML / base64 URI / 明文 URI / 节点 URI / source.nodes）
  → 格式识别与规范化（internal/subconv）→ overlay 深合并 → 节点补丁
  → 本地 L1 校验 → mihomo -t 内核校验 → 原子写入 → controller 热重载
  → 探测 → 失败自动回滚 last-good
```

- **通用订阅/节点格式（D17）**：自动识别 Clash YAML（**原字节透传**，3x-ui 旧行为零回归）、base64 URI 列表（标准/URL-safe、有/无 padding、换行）、明文 URI 列表或单个节点 URI。支持协议：`ss`（legacy/SIP002/明文、obfs-local/simple-obfs、v2ray-plugin）、`vless`（tls/reality/none；tcp/ws/grpc/http/h2；flow/sni/fp/pbk/sid/spx/alpn/packetEncoding）、`vmess`（base64 JSON）、`trojan`、`hysteria2`/`hy2`、`tuic`、`socks5`/`socks`。节点名取 fragment 或生成确定性名称，重名确定去重；单次上限 5000 节点。详见 [design §7.5](docs/design.md#75-订阅格式与节点规范化d17)。
- **三种来源写法**：`source.url` 可以是 http(s) 订阅地址，也可以是**单个节点 URI**（跳过 HTTP 拉取；多个节点请用 `source.nodes` 或 URI 列表订阅）；`source.nodes` 是可选的节点 URI 列表（与 url 拉取结果合并追加；仅 nodes 时跳过 HTTP 拉取）；`mirage init --url` 同样接受节点 URI。**不支持 base64(Clash YAML)**（base64 只用于 URI 列表）。
- **内容识别以正文为准**：HTML 判定看 body（trim 后以 `<` 开头才拒绝），**不因 `Content-Type: text/html` 误拒**——部分订阅服务返回 `text/html` 但正文是 base64/URI 列表（本次真实订阅即如此）；真正的 HTML 登录/错误页仍拒绝。
- **协议边界**：`source.url` 仅单个节点 URI；vless `xhttp`/`kcp`、vmess `kcp`/`quic` 等不支持的传输方式会明确报错；hysteria2 端口跳跃 `ports`/`mport` 等未知参数警告并忽略；TUIC 需 `uuid:password`（v4 形式不支持）；`spx` 写入 `reality-opts.spider-x` 并提示 mihomo 兼容性；均不静默降级。详见 [design §7.5](docs/design.md#75-订阅格式与节点规范化d17)。
- **失败不炸线**：未通过 `mihomo -t` 的配置绝不落到 live；重载/探测失败自动回滚 `last-good`；回滚也失败时退出码 `70` 并要求人工介入。HTTP 拉取失败按原分类（69/75）处理，**不会**因为配置了 `source.nodes` 而退化为只用内联节点。
- **错误脱敏**：节点 URI/订阅内容的错误只含行号、协议与字段名（不支持的协议只报 scheme），**绝不回显 URI、UUID、密码、公钥或节点名**；`source.url` 为节点 URI 时的配置错误只报协议/字段名；URL 脱敏规则保持不变。
- **`allowInsecure` 语义**：仅作用于 URI 节点自身的 TLS 校验（`security=tls` 时映射 `skip-cert-verify: true` 并产生中间人风险警告；reality/none 下忽略并提示）；**订阅拉取始终校验证书、不跳过**，两者是不同层。
- **幂等与确定性**：同输入两次渲染字节一致；Clash YAML 输入原字节透传；配置 sha 相同且 controller 健康时为 no-op（不重载、不更新 `last-good`）。
- **跟随上游**：订阅输出原样透传，字段缺失才用 `patches.yaml` 补齐（Reality 等）；不重写订阅转换器、内核协议栈与节点协议生成。
- **sync 零常驻**：`init/sync/status/rollback` 不监听端口、不建数据库、不开守护循环；面板部署的定时同步由 `serve` 内的调度器以子进程执行同一固定命令（D18）。
- **TLS 诊断**：证书过期 / 尚未生效 / 不受信任 / 主机名不匹配 / 其它无效分别给出可操作提示，全部按永久失败（`69`、不重试）处理，URL 仍脱敏。
- 支持 `--dry-run`、`--output`、`--no-reload`、`--force`、`--verbose`；完整退出码见下文。

### 面板（Mirage Panel，`mirage serve`）

SolidJS + Vite + uPlot 前端内嵌进 Go 单二进制；SSE 单上游流、低内存预算；**不再依赖 metacubexd / zashboard**。

| 能力域 | 内容 | 里程碑 |
|---|---|---|
| 页签与体验 | 总览、连接、流量、代理、订阅、规则、日志、配置、设置 9 个页签 + 登录页；明/暗/跟随系统、4 种强调色、中/英文、移动端断点、键盘与读屏可访问性、加载骨架；hash 路由、筛选排序持久化、配置未保存守卫与应用前 diff 预览、`/` 与 `Ctrl/Cmd+S` 快捷键、连接/日志 CSV 导出 | P0–P2、P5、P10、O2、O3 |
| **UI v3 壳层与三页增强（第三轮）** | **Cloudflare 风格壳层**：左侧分组导航（概览：总览/流量；网络：连接/代理/订阅；策略与系统：规则/日志/配置/设置）+ 顶栏面包屑 + `⌘K` 命令面板（页面/主题/语言，过滤、↑↓、Enter）+ 内核状态 chip + 主题/语言/用户；细边框、无重阴影、更多留白；移动端抽屉（≤1080px）；保留 `#tab-*`/role=tab/键盘/hash。**代理**：KPI/分组卡/虚拟化节点表（搜索/类型/收藏/排序/多选/并发 4 批量测速/详情）/Provider 详情与操作。**订阅**：KPI/筛选排序/批量刷新远程/用量到期/节点类型分布/虚拟化节点管理（搜索/类型/全选/批量删除）/导入导出/复制订阅链接。**规则**：KPI/搜索状态类型筛选排序/虚拟化表/批量启停（一次 PATCH map）/详情与复制 payload/命中条形图/Provider 更新 | 第三轮（`b3ff71f`） |
| 图表与布局（第二轮） | 参考 [Kumo Charts](https://kumo-ui.com/charts/) 重做图表：语义色/分类色、渐变面积、平滑线、淡网格、无重轴边框、hover 十字线 + tooltip、图例当前值与点击隐藏/恢复、内存阈值参考线、连接趋势柱状、Donut 重做、加载骨架/空态；9 页 + 登录 + 顶栏的图标/文案/对齐与间距统一，清理历史冗余 CSS；**不引入 ECharts/新依赖/CDN**（uPlot+SVG） | 第二轮 |
| **内存与 RSS（第三轮）** | 浏览器（mock 5000 连接，CDP GC 后）：总览 4137→2154KiB（-48%）、代理/订阅/规则/日志/流量各降 44–46%、离开连接页回总览 4507→2674KiB；连接页 4208→4148KiB（完整列表仅此页保留、虚拟渲染 19 行）；Overview 只保留聚合摘要（`summary.ts`），连接/日志按 tab 活跃持有，长列表虚拟化。面板 RSS：登录后 15–17MB（修复前 argon2id 64MiB 临时分配曾致 ≈98MB；旧面板 ≈20.5MB）；mihomo ≈62.5MB 属内核进程、不计入面板预算 | 第三轮（`b3ff71f`/`b543ef6`） |
| mihomo 运行态 | 总览指标与趋势、连接（搜索/排序/虚拟列表/详情/单条与批量关闭/CSV）、代理（分组与节点切换、单节点/分组测速、Provider 列表/详情/更新/健康检查）、规则（命中统计/排序/临时启停/Provider 更新）、日志（级别过滤/搜索/暂停/清空/自动滚动/CSV）、运行时设置（模式/日志级别/混合端口/监听地址/allow-lan/IPv6/TCP 并发/统一延迟，即时生效、不落盘）、FakeIP/DNS 缓存清理 | P2、P8.6、P8.7、O3 |
| 配置安全下发 | live 原文编辑 → L1 + 内核原生校验（`mihomo -t` / `xray run -test`）→ diff → 原子写 → 热重载/重启 → 探测 → 失败回滚 `last-good` + 审计；配置备份/历史。运行时设置表单（模式/日志级别/端口等）即时生效、不落盘、不走 D15；live 的结构化表单编辑未实现（见 design D15/§16.5） | P3 |
| Xray 适配 | gRPC 统计（inbound/outbound/user 标签聚合、内存、版本）、标签流量表、配置校验/下发/重启/回滚；连接/代理/规则/日志等无 API 能力以 `501` 明确降级；新版 Xray 需在核心配置开启 `policy.system.stats*` 才有统计 | P4、P8.7 |
| 鉴权与安全 | 单管理员 + 可选 TOTP、argon2id 密码（登录校验约 64MiB 瞬时内存，**登录后 `debug.FreeOSMemory()` 归还 OS**——第三轮降低面板 RSS）、`HttpOnly; SameSite=Lax` 会话 Cookie、`X-CSRF-Token` + Origin 双校验、登录限流（10 次/分钟）与 5 次失败锁定 5 分钟；默认仅监听 `127.0.0.1`；**原生 HTTPS（`tls.*`）启用时强制 `cookie_secure=true`** | P6、D18、第三轮 |
| 简化部署（D18） | 一条 `install.sh` 命令完成安装/配置/启用；`mirage-kernel` + `mirage-panel` 两服务；原生 HTTPS 直接对外（TLS 1.2+、HTTP/2；证书加载失败退出 78）；`/ui`、`/ui/` 302 到 `/`；内置定时同步 `sync.auto_interval`（默认 30m，与手动触发互斥、不写 actions 审计/不更新 `last_run`）；无 nginx、无 timer（sync-only 仍可用 timer） | 第二轮 |
| 订阅档案与节点 | 远程/手动档案（内容支持 Clash YAML / base64 URI / 明文 URI / 单节点 URI，写入时自动规范化）、节点增删与导入/导出（支持 `proxies` 映射、裸数组、URI 列表）、内置订阅链接 `GET /sub/{token}`（输出规范化 Clash YAML）、订阅复制、全局节点导出（仅节点）、用量/到期条（`Subscription-Userinfo`）、`Profile-Update-Interval` 落库、整包备份/恢复（仅档案；merge/replace）；**第三轮**：KPI/筛选排序/批量刷新远程/节点类型分布/虚拟化节点管理（搜索/类型/全选/批量删除） | P9、P11、P12、O4、D17、第三轮 |
| 设置与运维工具 | 主题/强调色/语言、备份与恢复、DNS 查询测试（经内核 `/dns/query`，Xray `501` 降级）、操作审计、关于/面板信息（`GET /api/v1/panel`） | P13、P14、O4、O5 |
| 同步器联动 | 总览「同步器状态」卡片、免鉴权 `GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`（固定 argv、不经 shell、带超时与并发锁）、`panel.yaml sync.*`（含内置 `auto_interval`） | O1、D18 |
| 写操作审计 | 17 类写操作的成功/失败记录（连接关闭、切节点、规则启停、运行时设置、Provider 更新/健康检查、缓存清理、订阅/节点变更、备份导入、配置应用、手动同步等）；内存 200 条 + `history_dir/actions.jsonl`，不含请求体与凭据；定时同步不写审计 | O4 |
| 契约与运维 | `api/openapi.yaml` 全量 v0.3.0 契约（56 个操作 / 50 个 path / 69 个 schema；本轮补充通用格式描述）、[运维手册](docs/ops-runbook.md)、[运行态架构](docs/runtime-architecture.md)、升级→回滚→再升级演练、发布说明与清单 | O5、2026-12-15 收尾 |

**能力边界**（按实际实现）：

- 面板中的交互操作（关连接、切节点、测速、规则临时启停、运行时设置等）只改内核运行态，内核重启后回到 live 配置；落盘改动必须走安全下发。
- 「配置」页编辑的是**当前 live 配置**；下一次 `mirage sync` 会按 `sources/overlay/patches` 重新渲染并覆盖 live。长期改动应写回输入层（或停用 sync）。
- Xray 模式仅开放「总览 / 流量 / 订阅 / 配置 / 设置」；连接、代理、规则、日志不可用（`501`），DNS 查询不可用（`501`），运行时设置与缓存清理不展示。
- 订阅管理（P9–P12）是独立的数据档案能力，不直接改 live；内置订阅链接可填入 `sources.yaml`，由 sync 流水线统一写入内核。
- 审计为单机轻量实现（无自动轮转/远程汇聚）；全局节点导出不提供一键回灌（用单档案导入或备份导入）。
- 生产与本机验收均关闭 TUN（`--no-tun`）；TUN 仍是可选能力，需内核 unit 的 capabilities/DeviceAllow 与 `tun.enable`，真机路径待目标 VPS 验证。

## 环境要求

- Linux + systemd（amd64 / arm64）。**本机参考验收**在 Debian 13 amd64 完成（2026-12-15 第二轮）；目标 VPS 为 **Debian 12 arm64**（安装/重启/内置调度/POC-4 TUN 仍待用户执行，⏳）。本机参考验收（TUN 关闭）**不等于** VPS/TUN 真机验收。
- 标准安装需要 root；一条命令安装默认自动下载 mihomo/geodata，需要网络与 `curl/tar`（自签证书需要 OpenSSL 1.1.1+）；离线用 `--mihomo-bin/--geodata --no-download`。仅从源码构建时需要 Go 1.24+，构建前端时需要 Node（本机 Node v24 / npm 11，CI 使用 Node 22）。
- [mihomo](https://github.com/MetaCubeX/mihomo)（`mihomo -t` 与 `PUT /configs` 可用；已验证 v1.19.34）。Xray 能力需自行安装 xray-core 并使用 `-tags xray` 构建；本机/生产未安装 xray-core，Xray 仅在 Xray-core v26.11.9 沙盒验证。
- **订阅来源**：任意可解析来源——3x-ui Clash 订阅（`https://panel.example.com:2096/mihomo/<sub-id>`）、通用 Clash YAML、Xray/V2Ray base64 或明文节点 URI 列表、单个节点 URI，或 `source.nodes` 内联节点。**无需再局限于 3x-ui。**
- 截图复现需要 Chromium（CDP 模式）；Linux 无头环境可直接使用。

## 安装

### 一条命令部署面板（推荐：标准布局 + 两服务 + 原生 HTTPS + 内置调度）

```bash
git clone https://github.com/cmsolcn/Mirage.git Mirage && cd Mirage

# 一条命令安装（推荐；自动构建/发现/下载/自签/启用/自检）
sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<密码>']

# 一条命令卸载（默认彻底清理安装器管理的资产；见下）
sudo ./scripts/install.sh --uninstall
```

> **一条命令做了什么**：自动定位并构建 `mirage`（仓库内 `make build`；无 make 时 `go build`；`--no-build` 可禁止）→ 自动发现 `mihomo`（`--mihomo-bin` > `/usr/local/bin/mihomo` > `/home/Mirage/bin/mihomo`；否则下载官方 **v1.19.34** linux-amd64/arm64 资产并校验 SHA256/gzip/版本）→ 自动发现或下载 `Country.mmdb`（`--geodata` > `/etc/mihomo/Country.mmdb` > 旧归档；否则下载 MetaCubeX 最新 country.mmdb 并校验大小/MMDB/sidecar SHA256，失败仅警告）→ 初始化输入（已有则保留）→ 写 `panel.yaml`/`panel-users.yaml`/`tls/panel.{crt,key}`（自签 10 年、自动 SAN）→ 启用两服务并等待 `/healthz` 与首次 `state.json` → 输出面板 URL/用户名/密码（随机时仅一次）/TLS/健康检查/同步状态。默认 **`--panel --enable --init --tls` 自签、`0.0.0.0:8443`、内置 30m 调度、`--no-tun`**。需要 TUN 时加 `--with-tun`；离线环境用 `--mihomo-bin/--geodata` 或 `--no-download`；需要同步器-only 用 `--sync-only`。需要 root、网络（自动下载时）、`curl/tar/openssl`（自签需要 OpenSSL 1.1.1+）；下载固定 v1.19.34 并校验 SHA256，失败时 mihomo 为致命错误、geodata 仅为警告。

兼容旧用法（仍可用，不自动启用一条命令默认项）：
```bash
# 显式完整旗标（旧行为）
sudo ./scripts/install.sh --panel --enable --init --url '<订阅URL或节点URI>' \
  --mihomo-bin /path/to/mihomo [--geodata /path/to/Country.mmdb] \
  --mixed-port 7891 --controller-port 9091 --listen 0.0.0.0:8443 --tls \
  --admin-password '<密码>' --auto-interval 30m --no-tun

# 仅同步器（安装 mirage-sync.service/.timer；不装面板/内核）
sudo ./scripts/install.sh --sync-only --url '<订阅URL或节点URI>' --mihomo-bin /path/to/mihomo
```

`scripts/install.sh` 的关键行为：

| 项 | 说明 |
|---|---|
| 一条命令参数 | `--url <订阅URL或节点URI>`（必需；未显式 `--panel/--init/--sync-only` 时触发一条命令默认安装）、`--admin-password`（未传且无用户文件时随机生成仅打印一次）、`--with-tun`（默认 `--no-tun`）、`--no-tls`（仅 loopback；默认自签 HTTPS）、`--no-download`（只用本地发现/显式路径）、`--no-build`（不自动构建）、`--mihomo-bin`/`--geodata`（显式优先于发现/下载）、`--listen`、`--mixed-port`/`--controller-port`、`--sync-only`、`--xray` |
| 显式/兼容参数 | `--panel`（显式面板模式，保持旧行为：不自动 enable/TLS/下载）、`--enable`、`--init`、`--tls`/`--tls-cert`/`--tls-key`/`--tls-san`、`--no-auth`（仅 loopback）、`--no-kernel`、`--auto-interval`（默认 30m；0 关闭）、`--no-tun/--with-tun`、`--uninstall` + `--keep-data`/`--purge-legacy` |
| 自动下载/校验 | mihomo 固定 **v1.19.34**（GitHub MetaCubeX/mihomo release；amd64/arm64 官方资产；SHA256 内嵌校验 + gzip -t + `mihomo -v`）；geodata 用 MetaCubeX/meta-rules-dat 最新 `country.mmdb`（大小/MMDB 结构 + sidecar SHA256；失败仅警告）。可用 `MIRAGE_MIHOMO_URL/SHA256`、`MIRAGE_GEODATA_URL/SHA256/SHA256SUM_URL` 覆盖（镜像/测试）；下载失败用 `--mihomo-bin` 离线安装 |
| TLS | 一条命令默认 `--tls` 自签 10 年证书到 `/etc/mirage/tls/panel.crt|key`（SAN 含主机名、本机 IPv4、`127.0.0.1`、`localhost`；可用 `--tls-san 'host,192.0.2.10'` 追加）；已有证书则复用不重生成。`--tls-cert/--tls-key`：复用已有证书（复制到 `/etc/mirage/tls/`，key 0600）；`--no-tls` 仅 loopback。非 loopback 监听**必须**启用原生 HTTPS；`--no-auth` 仅允许 loopback |
| 管理员 | 默认启用鉴权，用户名 `admin`；`--admin-password` 经 stdin 交给 `mirage serve --hash-password` 生成 argon2id 哈希（不进入 argv/日志）；未传且无用户文件时生成随机强密码**仅安装输出显示一次**；已有 `panel-users.yaml` 且未传 `--admin-password` 时保留（显式传入会重写，旧文件先备份） |
| 幂等/备份 | 已有 `sources/overlay/patches` 时跳过 `--init`（保留现有配置）；`panel.yaml`/`panel-users.yaml` 内容变化前自动备份 `*.bak-<时间>`；已有证书复用；已 active 的旧实例会被 restart 以应用新 unit/配置；不覆盖/不触碰 `/home/Mirage`。**再次运行会按本次参数重建 `panel.yaml`**（TLS/监听/端口等需按当前生产值显式带齐），纯二进制升级建议只替换 `/opt/mirage/mirage` 并重启面板 |
| 迁移旧布局 | 面板模式会停用并移除旧 `mirage-sync.service/.timer` 与旧 `mirage-dashboard.service`（nginx 反代）；旧 nginx 配置/证书文件不删；旧 `mirage-kernel`/`mirage-panel` unit 被新标准模板覆盖 |
| 输出 | 面板 URL（`https://<host>:8443/` 或 loopback）、用户名、密码（仅随机生成时显示）/设置说明、TLS 模式、`/healthz` 健康检查结果、`state.json` 同步状态、服务状态、日志命令；失败时给出 journalctl 排查命令并以非零退出 |
| 卸载 | `sudo scripts/install.sh --uninstall` 默认**彻底清理**安装器管理的资产（units/二进制/配置/状态/live/mihomo/软链）；`--keep-data` 保留配置/状态/mihomo；`--purge-legacy` 额外删除旧 `/home/Mirage`；详见下方「卸载」 |

标准布局一览（D18；当前生产与文档默认）：

| 路径 | 内容 |
|---|---|
| `/opt/mirage/mirage` | 单二进制（sync + serve，含内嵌前端） |
| `/usr/local/bin/mirage`、`/usr/local/bin/mihomo` | 命令入口软链、内核二进制 |
| `/etc/mirage/` | `sources.yaml`、`overlay.yaml`、`patches.yaml`、`panel.yaml`、`panel-users.yaml`（均 0600；目录 0700） |
| `/etc/mirage/tls/panel.crt|key` | 原生 HTTPS 证书/私钥（crt 0644、key 0600） |
| `/etc/mihomo/` | `config.yaml`（live，0640 root:mihomo）、`Country.mmdb`（geodata）与 mihomo 工作目录 |
| `/var/lib/mirage/` | `state.json`、`last-good.yaml`、`lock`、`panel-history/`（审计/备份）、`panel-profiles/`（订阅档案） |
| `/etc/systemd/system/` | `mirage-kernel.service` + `mirage-panel.service`（面板模式两服务；无 nginx、无 sync timer） |
| 日志 | journald：`journalctl -u mirage-kernel -u mirage-panel` |

- **面板模式（默认推荐）**：两服务即可对外提供 HTTPS 面板 + 代理内核 + 30m 定时同步；首次启动时 `mirage-kernel` 的 `ExecStartPre` 会执行一次 `mirage sync --no-reload` 预同步（失败且 live 已存在时不阻止启动）。部署后首次完整同步可在面板「立即同步」或 `systemctl restart mirage-kernel` 触发。
- **仅同步器（sync-only）**：`sudo scripts/install.sh --sync-only --url '<订阅URL或节点URI>' --mihomo-bin /path/to/mihomo` 安装 `mirage-sync.service/.timer`（30 分钟 timer）；旧写法 `--init --url ... --enable`（不带 `--panel`）等价；内核 unit 可另装 [deploy/mirage-kernel.service](deploy/mirage-kernel.service) 或由外部管理（`--no-kernel` 可跳过内核管理）。
- **手动安装**（不用脚本）：按上表创建目录与权限，`sudo install -D -m 0755 ./mirage /opt/mirage/mirage` 并软链到 `/usr/local/bin/mirage`；将 `deploy/mirage-kernel.service`、`deploy/mirage-panel.service`（sync-only 用 `deploy/mirage-sync.service/.timer`）安装到 `/etc/systemd/system/` 并 `daemon-reload`；编辑 `/etc/mirage/panel.yaml`（含 `tls.*`、`auth`、`sync.auto_interval`）与 `panel-users.yaml`（`echo 'pw' | mirage serve --hash-password`）。
- 默认仅监听 `127.0.0.1:8081`（未启用 TLS 时）；对外暴露必须启用原生 HTTPS（`tls.*`）并开启鉴权；不提供明文 HTTP 对外模式。
- 开启 TOTP 见 [docs/security-totp.md](docs/security-totp.md)。
- 不构建前端直接 `make build` 时内嵌的是占位页，仅影响面板 UI。

### 从旧布局迁移 / 旧 `/home/Mirage` 归档

2026-12-15 第二轮已在本机把生产从旧 `/home/Mirage`（`www` 用户 + nginx + timer）迁移到上面的标准布局。迁移要点（运维手册有完整命令与回滚步骤）：

1. 停止旧 `mirage-sync.timer`、`mirage-panel`、`mirage-kernel`、`mirage-dashboard`（旧文件保留为归档，不删除）。
2. 备份旧部署（本机为 `/root/mirage-prod-backup-20261215.tar.gz`，仓库外，仅本机保留）。
3. 按「一条命令部署面板」执行安装：复用旧证书可传 `--tls-cert/--tls-key`（或 `--tls` 重新自签），保留原有端口（`--mixed-port 7891 --controller-port 9091`），`--no-tun`，`--auto-interval 30m`。
4. 验证两服务 active、原生 HTTPS `:8443`、`/healthz`、登录与 9 tab、真实同步与代理。
5. 旧 `/home/Mirage` 目录、旧 unit、旧 nginx 配置/证书、非 git 文档保留归档；**不要**改回旧路径或继续使用 nginx 反代。

> 本机迁移记录（2026-12-15 第二轮已完成）：新布局 `/opt/mirage/mirage`、`/usr/local/bin/mihomo`、`/etc/mirage`（含 `tls/panel.{crt,key}` 复用旧证书）、`/etc/mihomo`、`/var/lib/mirage`；两服务 active；面板原生 HTTPS `:8443`、mihomo `7891/9091`；`state.json` `last_result=no-op`、`proxy_count=6`、live 与 `last-good` 同 sha（`22079a39…`）；旧 `/home/Mirage` 停用归档。迁移实测发现内核 unit 缺 `CAP_CHOWN` 导致 `ExecStartPre` 同步 chown 失败（退出 74），已由 `3c439d8` 修复（`deploy/mirage-kernel.service` 增加 `CAP_CHOWN`）。详见 [design §16.20](docs/design.md#1620-2026-12-15-第二轮通用订阅格式--简化部署--ui-与图表优化--真机验收本机参考) 与 [ops-runbook](docs/ops-runbook.md)。

### Debian 12 arm64 提示

- mihomo 选择 `mihomo-linux-arm64-compatible` 发布包（≥ v1.19），放到 `/usr/local/bin/mihomo` 并 `chmod +x`；或安装时 `--mihomo-bin` 指定。
- TUN 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `/dev/net/tun`，见 [deploy/mirage-kernel.service](deploy/mirage-kernel.service)；生产与本次本机验收默认关闭 TUN（`--no-tun`）。
- 精简系统先装常用工具（`apt-get install -y curl ca-certificates make tar openssl`）；`scripts/e2e-real.sh` 需要 `curl` 与 `make`，`make release` 需要 Go 与 Node；`--tls` 自签需要 OpenSSL 1.1.1+（`-addext`）。
- 规则含 `GEOIP` 时依赖 geodata（`Country.mmdb`/`geoip.metadb`）：在线环境首次运行会自动下载，离线请用 `--geodata` 预置，或先删除 GEOIP 规则（`scripts/e2e-real.sh` 支持 `--geodata`）。**`Country.mmdb` 大小写敏感**：mihomo v1.19 在 Linux 上按 `Country.mmdb` 查找，小写 `country.mmdb` 会被视为缺失并尝试联网下载；`install.sh --geodata` 与 `scripts/e2e-real.sh` 已把 `country.mmdb`/`Country.mmdb` 规范安装为 `Country.mmdb`。
- 内置调度在 `serve` 启动后每 30 分钟触发一次（首次在 30m 后；不补跑停机期间错过的触发）；启动时由 `mirage-kernel` 的 `ExecStartPre` 完成预同步。sync-only 的 timer 仍是 `OnBootSec=45s`、`Persistent=true`。
- Debian 12 arm64 VPS 的安装/重启/调度/POC-4 真机验收仍待用户执行并回填（⏳）；本机参考验收在 Debian 13 amd64、TUN 关闭下完成，不能替代。

### 卸载

```bash
# 默认：彻底清理安装器管理的资产（幂等）
sudo ./scripts/install.sh --uninstall

# 保留配置/状态/mihomo（仅删程序与 units）
sudo ./scripts/install.sh --uninstall --keep-data

# 同时删除旧布局归档 /home/Mirage（默认不删！）
sudo ./scripts/install.sh --uninstall --purge-legacy
```

| 模式 | 删除 | 保留 |
|---|---|---|
| 默认 `--uninstall` | 停用/禁用/reset-failed 并删除 `mirage-kernel`/`mirage-panel`/`mirage-sync`/`mirage-dashboard` units 与 enable 软链 → `daemon-reload` → 删除 `/opt/mirage`（含备份二进制）、`/etc/mirage`、`/var/lib/mirage`、`/etc/mihomo`、`/usr/local/bin/mihomo`、`/usr/local/bin/mirage` 软链 | `/home/Mirage` 旧归档（默认）、`/root` 下备份（如 `mirage-prod-backup-*.tar.gz`）、nginx 系统配置（如 `/etc/nginx`） |
| `--keep-data` | 程序/units/软链 | `/etc/mirage`、`/var/lib/mirage`、`/etc/mihomo`、`/usr/local/bin/mihomo` |
| `--purge-legacy` | 默认清理 + 旧 `/home/Mirage` 归档（`MIRAGE_ROOT` 隔离时只删其 root 内路径） | `/root` 备份、nginx 系统配置 |

> **卸载注意**：① 默认会删除 `/usr/local/bin/mihomo`（即使该 mihomo 在安装 Mirage 前已存在）；如仍需 mihomo 请先备份或用 `--keep-data`。② 默认**不触碰**旧 `/home/Mirage` 归档与 `/root` 下备份；彻底清理旧归档需显式 `--purge-legacy` 或手动 `rm -rf /home/Mirage`。③ 卸载后如需重装：直接重跑一条命令安装；`--purge-legacy` 前请确认不再需要旧布局回滚。

## 配置说明

### 同步器输入（`/etc/mirage/`）

三个文件均由 `mirage init` 生成（0600）；严格解析，未知字段会报错。

| 文件 | 作用 | 关键点 |
|---|---|---|
| `sources.yaml` | 订阅来源与运行时设置 | `version: 1`；`source.url` = http(s) 订阅地址**或单个节点 URI**；`source.nodes` = 可选节点 URI 列表（与 url 合并追加；仅 nodes 时跳过 HTTP 拉取）；或 `source.panel_url` + `sub_id`；`mihomo.binary`/`config_path`、`validate.timeout`、`reload.mode`、`probe`、`state.dir`；`http://` 仅回环地址或显式 `allow_insecure_http` |
| `overlay.yaml` | 覆盖层（运行配置/分组/规则） | map 递归合并、数组整体替换；禁止写 `proxies`/`proxy-providers`；支持 `prepend-rules`/`append-rules` 等指令与 `"*"`/`$ALL`/`[]` 占位展开；至少包含 `mixed-port`、`external-controller`、`secret` 与运行配置 |
| `patches.yaml` | 节点字段补丁（可选） | `match`（点路径 + 正则/精确值，AND）+ `set`/`delete`；3x-ui 输出齐全时可留空 |

- **订阅来源示例**（详见 [deploy/sources.example.yaml](deploy/sources.example.yaml)，全部为合成示例）：
  - 3x-ui / Clash 订阅：`url: "https://panel.example.com:2096/mihomo/SUB_ID"`（Clash YAML 原字节透传）；
  - 通用 base64 URI 订阅（Xray/V2Ray）：同一个 `url`，正文为 base64 编码的 URI 列表，自动识别；
  - 明文 URI 列表订阅：同一个 `url`，正文为多行节点 URI；
  - 单个节点 URI：`url: "vless://00000000-0000-0000-0000-000000000000@node.example.com:443?security=reality&...&sni=www.example.com#node-1"`（跳过 HTTP 拉取）；
  - 内联节点：`source.nodes:` 列表（可与 url 共存；仅 nodes 时无需 url）；
  - 面板内置订阅：把 `https://<面板地址>/sub/<token>` 填入 `source.url`（本机/反代均可；token 即凭据）。
- 节点 URI 字段错误/不支持协议属于本地输入错误（退出 65）；HTTP 拉取内容无法识别/非法/超限属于上游不可用（退出 69）；错误都不会回显 URI 凭据、也不会触碰 live（详见 [design §7.2/§7.5](docs/design.md#72-拉取失败分类)）。
- `source.url` 为节点 URI 或 `source.nodes` 时，`allowInsecure` 仅映射到该节点的 mihomo TLS 校验并产生警告；**订阅拉取本身始终校验证书、不跳过**。
- live config 必须位于 mihomo `-d <dir>` 目录内（标准 `/etc/mihomo/config.yaml`），否则 `PUT /configs` 会因 SAFE_PATHS 拒绝。
- `state.json` 只保存 sha、结果、订阅摘要与 controller 信息，不含 secret；`sources.yaml`、`overlay.yaml` 与 `panel.yaml` 含凭据，权限 0600、目录 0700，**不要提交到版本库**。

### 面板配置（`panel.yaml`，0600）

| 字段 | 说明 |
|---|---|
| `listen` | 监听地址；默认 `127.0.0.1:8081`；启用 TLS 后常用 `0.0.0.0:8443`；非 loopback 必须启用 TLS |
| `title` | 面板标题 |
| `tls.cert_file` / `tls.key_file` | **原生 HTTPS（D18）**：必须成对且为绝对路径；启动时加载，失败退出 78；TLS 1.2+、HTTP/2；启用 `tls` 且 `auth.enabled=true` 时强制 `auth.cookie_secure=true` |
| `core.kind` / `core.controller` / `core.secret` / `core.api` / `core.timeout` | `mock` / `mihomo` / `xray`；mihomo 的 controller 地址与 secret；Xray gRPC API 地址（默认 `127.0.0.1:10085`） |
| `config.live_path` / `binary` / `workdir` / `group` / `history_dir` / `validate_timeout` | 配置下发：live 路径、校验二进制、mihomo `-d` 工作目录、属组、备份/审计目录；`live_path` 为空则写接口 501 |
| `config.restart_argv` / `restart_timeout` | Xray 配置下发后的重启命令（默认 `["systemctl","restart","xray"]`，参数数组、不经 shell）与超时 |
| `auth.enabled` / `file` / `session_ttl` / `cookie_secure` / `totp` | 鉴权开关、用户文件（0600）、会话有效期（默认 12h）、HTTPS 时置 `cookie_secure: true`（原生 TLS 下强制）、TOTP 开关 |
| `profiles.dir` / `profiles.disabled` | 订阅档案目录（默认 `/var/lib/mirage/panel-profiles`）与开关 |
| `sync.state_dir` / `run_command` / `timeout` / `auto_interval` | 同步联动：只读 `state.json` 目录（默认 `/var/lib/mirage`）、固定 argv 同步命令（首元素绝对路径、不经 shell、留空则不可手动/定时触发）、超时（默认 120s）、**内置定时同步间隔**（duration；默认 0 关闭；>0 必须有 `run_command`；标准安装 30m） |

用户文件 `panel-users.yaml` 仅存 PHC 格式 argon2id 哈希与可选 `totp_secret`（base32）；用 `serve --hash-password` 从 stdin 生成哈希（`--admin-password` 安装时会自动调用）。示例见 [deploy/panel.example.yaml](deploy/panel.example.yaml)，TOTP 步骤见 [docs/security-totp.md](docs/security-totp.md)。

> **配置修改边界**：面板「配置」页与安全下发修改的是当前 live 配置；下一次 `mirage sync` 会按输入重新渲染并覆盖 live。需要长期生效的改动应写入 `overlay.yaml`/`patches.yaml`/`sources.yaml`（或停用 sync）；面板运行时设置不落盘。

## 快速开始

```bash
# 一条命令安装（自动构建/发现或下载 mihomo+geodata/自签/两服务/内置 30m 调度）
sudo ./scripts/install.sh --url '<订阅URL或节点URI>' --admin-password '<密码>'

systemctl status mirage-kernel mirage-panel --no-pager
journalctl -u mirage-kernel -u mirage-panel -n 50 --no-pager
curl -sk https://127.0.0.1:8443/healthz            # {"status":"ok","version":"...","commit":"...","time":"..."}
curl -sk https://127.0.0.1:8443/api/v1/panel         # 需登录；面板/内核版本、当前用户
```

- 浏览器打开安装输出给出的 `https://<host>:8443/`（自签证书首次需手动信任/继续访问），用安装时设置的管理员账号登录；密码未传时随机生成并仅在安装输出显示一次。
- 如需 TUN 加 `--with-tun`；离线/内网加 `--mihomo-bin /path/to/mihomo --geodata /path/to/Country.mmdb --no-download`；仅同步器用 `--sync-only`。
- 首次完整同步：安装时 `mirage-kernel` 的 `ExecStartPre` 已执行一次 `sync --no-reload`；如需立即热重载/验证，在面板总览点「立即同步」或 `systemctl restart mirage-kernel`（或手动 `mirage sync`）。
- 纯同步器（sync-only）：
  ```bash
  sudo scripts/install.sh --sync-only --url '<订阅URL或节点URI>' --mihomo-bin /path/to/mihomo
  sudo systemctl start mirage-kernel.service     # 如手工安装该 unit 或由外部管理内核
  mirage sync --dir /etc/mirage --dry-run        # 预览候选：不写 live、不重载
  sudo mirage sync --dir /etc/mirage             # 首次写入并热重载
  mirage status --dir /etc/mirage                # 查看状态与 controller 健康
  sudo systemctl enable --now mirage-sync.timer  # 每 30 分钟同步（sync-only）
  ```

## 日常运维

| 命令 | 用途 |
|---|---|
| `mirage sync --dir /etc/mirage` | 手动同步（内置调度与 timer 调用的同一条命令） |
| `mirage sync --dry-run [--output FILE]` | 预览候选配置，不写 live、不重载 |
| `mirage sync --no-reload` | 只写 live 不重载（内核预同步/首装；成功会置 `reload_pending`） |
| `mirage sync --force` | 跳过 no-op，强制校验+重载 |
| `mirage status [--json]` | 最近状态、controller 在线情况、订阅节点数 |
| `mirage rollback` | 手工恢复 `last-good` 并重载 |
| `mirage serve` | 启动面板（常驻；标准安装由 `mirage-panel.service` 管理） |
| `echo 'pw' \| mirage serve --hash-password` | 从 stdin 读取密码并输出 argon2id 哈希 |
| `mirage serve --mock-core --listen 127.0.0.1:18099` | 开发/演示用假内核（不连真实 mihomo） |
| `journalctl -u mirage-kernel -f` | 内核/预同步日志（固定摘要行 `sync ok: N proxies, sha=…, reloaded`） |
| `journalctl -u mirage-panel -f` | 面板日志（内置定时同步的退出码/耗时/错误也在这里） |
| `journalctl -u mirage-sync.service` | 仅 sync-only 模式下的同步日志 |
| `systemctl restart mirage-kernel` | 触发 `ExecStartPre` 预同步并重启内核（会短暂中断代理） |

**退出码**：

| 码 | 含义 | unit 视为成功？ |
|---|---|---|
| `0` | 成功，或 no-op | ✅ |
| `64` | 参数/用法错误 | ❌ |
| `65` | 本地输入（sources/overlay/patches，含非法节点 URI/`source.nodes`）不合法 | ❌ |
| `69` | 订阅源不可用 / 认证失败 / 上游内容不可解析（含 base64/URI 规范化失败）/ TLS 证书校验失败 | ❌ |
| `70` | 内部错误，或回滚也失败需人工介入 | ❌ |
| `71` | 环境问题（mihomo 缺失、目录不可读等） | ❌ |
| `74` | 本地读写 / rename / fsync 失败 | ❌ |
| `75` | 临时失败（网络/controller 不可达/重载失败已回滚/锁占用） | ✅（`SuccessExitStatus=0 75`） |
| `78` | 候选配置被本地检查或 `mihomo -t` 拒绝；live 未被替换。`mirage serve` 启动配置错误（`panel.yaml` 非法、缺 `auth.file`、TLS 证书加载失败、TLS+auth 未设 `cookie_secure`）同样退出 78 | ❌ |

`--no-reload` 特殊语义：live 已存在且可读时，任何失败都保持原样并退出 0（避免开机因上游/面板故障起不来）；live 不存在（首装）时按失败类型返回 `65/69/71/74/78`。`--no-reload` 写入成功会置 `reload_pending=true`，不更新 `last-good`；下次正常 sync 自动补重载并更新 `last-good`。

**内置定时同步（D18）**：

- `panel.yaml` 的 `sync.auto_interval`（标准安装 30m）由 `mirage serve` 启动调度：首次在 interval 后触发，此后每 interval 一次；复用 `sync.run_command` 固定 argv、`sync.timeout` 与互斥锁；与手动触发/上一轮并发时**跳过**（不排队、不重叠）；随面板停止而取消。
- 定时触发**不写 actions 审计、不更新 `last_run`**（`last_run` 仅表示最近一次手动触发）；同步结果仍写入 `state.json`，供总览同步卡片展示。
- 日志只记录退出码/耗时/错误，不记录命令输出。需要无面板的定时同步时用 sync-only 安装（`mirage-sync.timer`）。

**面板日常操作**（入口为面板页面或对应 API，均需登录；写操作需要 CSRF）：

- 健康检查：`GET /healthz`（免鉴权，仅版本/时间）；总览「同步器状态」卡片只读 `state.json`；面板「设置 → 关于」显示版本/内核/运行时长/认证状态。
- 手动同步：总览「立即同步」→ `POST /api/v1/sync/run`（受 `sync.run_command`、`sync.timeout` 与文件锁约束；忙 409、超时 504）。
- 配置变更：配置页编辑 → 校验 → diff → 应用（安全下发）→ 查看配置历史/审计；不要直接写 live。
- 订阅管理：订阅页新建/刷新/复制/节点管理/导入导出/全局导出；内容支持 Clash YAML / base64 URI / 明文 URI / 单节点 URI；设置页备份与恢复。
- 改密码：`echo '新密码' | mirage serve --hash-password` → 更新 `/etc/mirage/panel-users.yaml` → `systemctl restart mirage-panel`；旧会话在面板重启后失效。也可重跑 `install.sh --panel --admin-password '<新密码>'`（会备份旧用户文件并按当前 overlay/参数重建 `panel.yaml`）。
- 证书轮换：替换 `/etc/mirage/tls/panel.crt|key`（key 保持 0600）→ `systemctl restart mirage-panel`；或重跑 `install.sh --panel --tls-cert ... --tls-key ...`；自签证书可用 `--tls` 重新生成（先移除旧文件）。详见 [docs/ops-runbook.md](docs/ops-runbook.md)。
- 审计：设置页「操作审计」或 `GET /api/v1/audit/actions?limit=50`（`actions.jsonl`）；配置下发审计 `GET /api/v1/config/history`（`audit.jsonl`）。
- 审计归档：`actions.jsonl`/`audit.jsonl` 只追加、无自动轮转；按需归档旧文件并重启面板。
- 备份：订阅档案整包备份（含节点凭据，按密钥保管）；另建议备份 `/etc/mirage`、`/var/lib/mirage`、live 与 `panel-history/`。
- pprof：生产未启用（6060 已关闭）；需要压测时使用 `scripts/perf.sh` 的临时 mock 实例（自带 `--pprof`），或临时加 `--pprof` 仅绑定 `127.0.0.1:6060`。
- 升级/回滚：见 [docs/ops-runbook.md](docs/ops-runbook.md) 与 [v0.3.0 发布说明](docs/release-notes-v0.3.0.md)；不要用 `cp` 覆盖运行中的二进制（ETXTBSY），用 `install` 或 `mv`。**第三轮（UI v3 + 登录内存归还）为纯二进制/内嵌前端更新**：无配置、API 或数据 schema 变更，替换 `/opt/mirage/mirage` 后 `systemctl restart mirage-panel` 即可（2026-12-15 14:51 生产已重部署 `b543ef6`）；升级前仍建议备份旧二进制。旧 `/home/Mirage` 归档与迁移前备份是旧布局回滚参考。

## 同步器联动

面板与同步器是两个进程；面板部署模式下，面板通过只读 `state.json`、固定 argv 命令触发与内置调度与同步器联动：

- `panel.yaml` 配 `sync.state_dir`（标准 `/var/lib/mirage`）后，总览显示最近一次 `mirage sync` 的结果、最近成功时间、节点数、配置 SHA、`last-good` SHA、待重载与错误；状态文件缺失/损坏时卡片降级为不可用，不影响其他功能。
- 配 `sync.run_command`（固定 argv 数组、首元素绝对路径、不经 shell）后，可在总览「立即同步」；`sync.timeout` 默认 120s；与内置调度/timer 并发时依赖 sync 自身文件锁（`ErrLocked` → 退出 75，面板按临时失败提示）。
- `sync.auto_interval` 启用内置定时同步（详见上节与 [design §7.6](docs/design.md#76-内置定时同步d18)）。
- 面板进程与同步命令以同一用户（标准 unit 为 root，受 systemd 沙箱限制）运行，需对 `/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage` 有相应读写权限；同步仍走完整校验/回滚流水线，面板不绕过安全下发。
- 内置订阅链接（`GET /sub/{token}`）可直接填进 `sources.yaml` 的 `source.url`，由 sync 统一写入内核（`/sub/{token}` 无鉴权、token 即凭据；输出为规范化 Clash YAML）。
- 免鉴权 `GET /healthz` 只返回 `status/version/commit/time`，供原生 HTTPS/监控探活，不含路径、节点或凭据。

标准安装生成的生产配置示例（不含密钥，`panel.yaml` 关键段）：

```yaml
listen: "0.0.0.0:8443"
core:
  kind: mihomo
  controller: "http://127.0.0.1:9091"
  secret: "<overlay.yaml 的 secret>"
tls:
  cert_file: /etc/mirage/tls/panel.crt
  key_file: /etc/mirage/tls/panel.key
auth:
  enabled: true
  file: /etc/mirage/panel-users.yaml
  cookie_secure: true
sync:
  state_dir: /var/lib/mirage
  run_command: ["/opt/mirage/mirage", "sync", "--dir", "/etc/mirage", "--config", "/etc/mihomo/config.yaml", "--state-dir", "/var/lib/mirage", "--mihomo", "/usr/local/bin/mihomo"]
  timeout: 120s
  auto_interval: "30m"
```

## 面板能力与截图

当前 UI 截图全部来自 **mock 内核 + 合成数据**（`*.example.com`、全零 UUID、`127.0.0.1`/文档保留段、临时 `state.json`），**2026-12-15 第四轮 v3.1 重拍（15:47–15:55 CST）**，为 **UI v3.1（Cloudflare 风格壳层 + 表单/单节点/代理页修复 + Kumo 风格图表）** 后的版本；不包含真实订阅、节点凭据或生产数据。旧的分阶段验收截图已清理，只保留以下 19 张与索引说明：[docs/screenshots/README.md](docs/screenshots/README.md)（含复现方法与演示数据写入方式）。

![面板总览（浅色中文）](docs/screenshots/panel-overview.png)

![连接页（浅色中文）](docs/screenshots/panel-connections.png)

![设置页（浅色中文）](docs/screenshots/panel-settings.png)

> 桌面 1440×1100（总览 1440×1470）、登录 1440×1000、移动 390×844；全部为 UI v3.1。

| 页面 | 浅色 · 中文 | 深色 · 中文 | 移动端 · 中文 | 英文 · 浅色 |
|---|---|---|---|---|
| 总览（1440×1470） | [panel-overview.png](docs/screenshots/panel-overview.png) | [panel-dark-overview.png](docs/screenshots/panel-dark-overview.png) | [panel-mobile-overview.png](docs/screenshots/panel-mobile-overview.png) | [panel-en-overview.png](docs/screenshots/panel-en-overview.png) |
| 连接 | [panel-connections.png](docs/screenshots/panel-connections.png) | [panel-dark-connections.png](docs/screenshots/panel-dark-connections.png) | [panel-mobile-connections.png](docs/screenshots/panel-mobile-connections.png) | — |
| 流量 | [panel-traffic.png](docs/screenshots/panel-traffic.png) | — | — | — |
| 代理 | [panel-proxies.png](docs/screenshots/panel-proxies.png) | — | — | — |
| 订阅 | [panel-subscriptions.png](docs/screenshots/panel-subscriptions.png) | — | — | — |
| 规则 | [panel-rules.png](docs/screenshots/panel-rules.png) | — | — | — |
| 日志 | [panel-logs.png](docs/screenshots/panel-logs.png) | — | — | — |
| 配置 | [panel-config.png](docs/screenshots/panel-config.png) | [panel-dark-config.png](docs/screenshots/panel-dark-config.png) | — | — |
| 设置 | [panel-settings.png](docs/screenshots/panel-settings.png) | [panel-dark-settings.png](docs/screenshots/panel-dark-settings.png) | [panel-mobile-settings.png](docs/screenshots/panel-mobile-settings.png) | [panel-en-settings.png](docs/screenshots/panel-en-settings.png) |
| 登录 | [panel-login.png](docs/screenshots/panel-login.png) | — | — | — |

- **UI v3 壳层（第三轮）**：Cloudflare 风格左侧分组导航（概览：总览/流量；网络：连接/代理/订阅；策略与系统：规则/日志/配置/设置）+ 顶栏面包屑 + `⌘K` 命令面板（输入过滤、↑↓ 选择、Enter 跳转；含页面/主题/语言命令）+ 内核状态 chip + 主题/语言/用户；1px 细边框、无重阴影、更多留白；移动端（≤1080px）侧栏变抽屉（菜单/遮罩/Esc/导航后自动关闭）；页脚保留预算提示。保留 `#tab-*`、`role=tab`、←/→ 键盘切换与 `#/<tab>` hash 直达。
- **第四轮修复（UI v3.1，2026-12-15）**：
  - **表单失焦**：修复 Dialog `open` 每次输入因对象变化触发 `createEffect` 重跑 `focus()` 导致逐字符失焦；改为布尔边沿 + 微任务校验 + 关闭仅恢复仍连接元素。CDP 实测名称/间隔/URL/内容/节点搜索/代理搜索逐字符输入 0 失焦，关闭后焦点回触发按钮。
  - **单节点/节点 URI**：新建订阅支持来源「远程订阅 / 手动导入·节点 URI」；工具栏新增「导入节点」；自动识别 `vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5` URI；URL 为空但内容非空自动按手动导入；空 URL/空内容给出明确错误；节点管理支持单条/多条 URI 导入。生产 CDP 实测以合成 vless URI 创建单节点档案成功（节点数=1），节点管理显示 1 节点，删除后恢复。
  - **代理页**：后端暴露分组 `all`（mihomo `/proxies.all`，OpenAPI 已加；mock 含 GLOBAL + 6 个内置伪节点）；前端隐藏 GLOBAL 与 DIRECT/REJECT/PASS/COMPATIBLE 等内置伪节点；selector 下拉只用 `all`，url-test 等自动组只读并解析最终出口；新增当前分组（默认 PROXY）、节点「使用/切换」、当前项高亮、自动组禁切、测速全部/选中并发进度；保留收藏/搜索/排序/详情/Provider/虚拟化。生产 CDP：分组 2、真实节点 6（原 12 中的 GLOBAL/COMPATIBLE 等不再出现）、PROXY 下拉恰为 `all` 8 项、自动组无下拉、搜索 0 失焦、console 0、overflow 0。
  - **内核内存**：总览「内存占用」改为「内核内存」并注明「内核进程，不含面板；面板进程约 15–20MB」（中英文）；mihomo RSS 62–71MB 是内核 Go 运行时 + 规则/geodata/映射的正常量级，不是面板泄漏/UI 造成（详见下文与 [perf-report](docs/perf-report.md)）。
- **三页增强（第三轮）**：
  - **代理**：KPI 4 卡（分组/节点/可用/中位延迟）、分组卡（切换/全组测速）、虚拟化节点表（搜索/类型/收藏/排序/多选/并发 4 批量测速/节点详情/单测速）、Provider 表 + 详情（类型/vehicle/test_url/更新时间/节点列表）+ 更新 + 健康检查。**第四轮补充**：仅真实节点进入列表，分组下拉来自 `all`，自动组只读并显示最终出口，新增当前分组与节点「使用/切换」。
  - **订阅**：KPI 4 卡（档案/节点/平均用量/临近到期）、类型筛选 + 排序、批量刷新远程档案、用量/到期/节点类型分布、虚拟化节点管理（搜索/类型/全选/批量删除/导入导出）、全局导出、复制订阅链接、新建/编辑/删除。
  - **规则**：KPI 4 卡（总数/启用/禁用/累计命中）、搜索 + 状态/类型筛选 + 排序、虚拟化规则表（复选框/开关/命中条形图/详情/复制 payload）、批量启停（一次 `PATCH /api/v1/rules/disable` map）、规则 Provider 更新。
- **图表与布局（第二轮）**：总览/流量/连接趋势等图表参考 [Kumo Charts](https://kumo-ui.com/charts/) 重做——语义色/分类色、渐变面积、平滑线、淡网格、无重轴边框、hover 十字线 + tooltip、可交互图例（当前值/点击隐藏或恢复）、内存阈值参考线、连接趋势柱状、Donut 重做、加载骨架/空态；9 页 + 登录对齐与间距统一。未引入 ECharts/新依赖/CDN，继续 uPlot+SVG。
- **体积与浏览器堆/RSS（第四轮 v3.1）**：`make web-check` JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB；第三轮 89.4/14.3KB）；**mock 5000 连接**（Chromium CDP GC 后）：总览 **2126KiB**、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB（第三轮为 2154/4148/2199/2247/2308/2317/2384/2674）；500 连接 2.09–2.61MiB；24 连接演示 3.7–4.8MiB；DOM 未单列（与第三轮同量级）；全部远低于 25MB@500 预算；**@5000 目标机复测仍 ⏳**。
- **内存口径（第四轮明确）**：面板进程 RSS **15–21MB**（当前约 20.9MB；第三轮登录修复前曾 ≈98MB、旧面板 ≈20.5MB），含登录后 `debug.FreeOSMemory()` 归还 argon2id 临时内存；**mihomo 内核 RSS 62–71MB（当前 71.1MB）不计入面板预算**——其中 RssAnon ≈33MB、RssFile ≈37.6MB（二进制/geodata 等映射）；同机最小合成配置（1 节点、无 GEOIP）≈45.9MB，加 GEOIP + Country.mmdb ≈46.9MB；旧归档 mihomo 曾 ≈109MB。**结论：60–70MB 是 mihomo Go 运行时 + 规则/geodata/映射的正常量级，不是面板泄漏或 UI 造成**；不建议随意调 `GOGC/GOMEMLIMIT`（可用 `GOMEMLIMIT` 限制但会增加 GC/CPU，当前未改动）。第三轮浏览器侧内存优化仍有效（总览/非连接页 -41%~-48%）。详见 [perf-report](docs/perf-report.md) 与 [design §16.20.8](docs/design.md#16208-第三轮-ui-v3cloudflare-风格壳层三页增强与内存减负2026-12-15-14481451)。
- 交互特性：主题跟随系统/浅色/深色 + 4 种强调色（橙/蓝/绿/紫）；中/英文；移动端抽屉与响应式；`#/connections` 等 hash 直达与刷新保留；筛选排序按浏览器记忆；配置未保存守卫与 diff 预览；`/` 聚焦搜索、`Ctrl/Cmd+K` 命令面板、`Ctrl/Cmd+S` 校验；连接/日志 CSV 导出（UTF-8 BOM）；批量测速并发 4、批量刷新/删除顺序请求、失败逐项提示。
- 写操作审计与「操作审计」卡片、DNS 查询测试、订阅复制、全局节点导出、备份恢复等均可在对应页面完成，截图索引中有逐页说明。

复现命令与演示数据写入步骤见 [docs/screenshots/README.md](docs/screenshots/README.md)；UI 规范与验收记录见 [docs/panel-ui.md](docs/panel-ui.md)，Kumo 参考与 Charts 落地见 [docs/kumo-reference.md](docs/kumo-reference.md)，MetaCubeXD 功能对照见 [docs/panel-parity.md](docs/panel-parity.md)，性能与预算证据见 [docs/perf-report.md](docs/perf-report.md)。

## 安全

- **凭据**：`sources.yaml` 含订阅地址/节点 URI/节点凭据、`overlay.yaml` 与 `panel.yaml` 含 controller secret、`panel-users.yaml` 含密码哈希/TOTP、`/etc/mirage/tls/panel.key` 为 TLS 私钥、订阅档案与备份含节点凭据。全部 0600（目录 0700/0750），不入库、不入日志、不进审计；备份按密钥保管。
- **管理员口令**：只由部署者设置（`install.sh --admin-password` 经 stdin 生成哈希，或手写 `panel-users.yaml`）；仓库与文档不包含任何真实口令/哈希；未传时生成随机强密码仅安装输出显示一次。改密码后旧会话在面板重启后失效。
- **日志与状态脱敏**：URL 只输出 scheme+host+路径前段（sub-id 打码）；`source.url` 为节点 URI 或 `source.nodes` 时错误/日志只含行号/协议/字段名，**不回显 URI/UUID/密码/公钥**；`state.json` 不含 secret；审计不含请求体/凭据/配置正文；全局节点导出不含订阅 URL/token/用量。
- **TLS 分层**：订阅拉取始终校验证书，不提供跳过校验或自定义 CA 配置项（系统信任库或 `SSL_CERT_FILE` 可影响 Go 根证书）；节点 URI 的 `allowInsecure` 仅影响 mihomo 对该节点的 TLS 校验并产生警告，与订阅拉取无关；生产验收样本未使用 `allowInsecure`。
- **面板认证与传输**：原生 HTTPS（`tls.*`）直接对外，TLS 1.2+、HTTP/2；`auth.enabled=true` 后所有 `/api/v1/*`（登录/会话端点除外）需要登录，非 GET 还需 `X-CSRF-Token` 与同源 Origin；argon2id 密码（登录校验有约 64MiB 瞬时内存峰值，不是常驻泄漏；**登录处理完成后调用 `debug.FreeOSMemory()` 归还 OS**，第三轮后面板登录后 RSS 15–17MB，修复前曾 ≈98MB）；`mirage_session` Cookie 为 `HttpOnly; SameSite=Lax`（HTTPS 时 `Secure`，原生 TLS 下强制 `cookie_secure=true`）；可选 TOTP；登录限流 10 次/分钟、5 次失败锁定 5 分钟（内存态，重启复位）。`auth.enabled=true` 但缺 `auth.file` 时启动即失败（78），不静默降级。
- **默认最小暴露**：面板默认仅监听 `127.0.0.1`；对外必须原生 HTTPS（或 TLS 反代）+ 鉴权 + `cookie_secure: true`；非 loopback 明文 HTTP 被安装脚本禁止；`--no-auth` 仅允许 loopback；`/healthz` 免鉴权仅版本/时间；`/sub/{token}` 免鉴权、token 即凭据，请按密码同等保护。
- **TUN**：生产与本机验收均 `--no-tun`；启用 TUN 时内核 unit 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `DeviceAllow=/dev/net/tun`（见 [deploy/mirage-kernel.service](deploy/mirage-kernel.service)），属于可选能力，真机待验证。
- **旧布局**：旧 `/home/Mirage` 已停用归档，不对外服务；旧非 git 部署文档与旧配置/证书保留未改，按需处置归档；**旧初始管理员密码文件 `/root/.mirage-panel-initial-password` 已在确认新口令可登录后删除**。
- **安装/卸载**：一条命令自动下载的 mihomo 固定 **v1.19.34** 官方资产并校验 **SHA256 + gzip + `mihomo -v`**；geodata 校验大小/MMDB 结构 + sidecar SHA256（失败仅警告），可用 `MIRAGE_MIHOMO_URL/SHA256` 等覆盖（用于镜像/测试）。下载源/哈希写死在脚本，不执行远端脚本；管理员密码经 stdin 生成哈希、不进入 argv/日志。**卸载注意**：默认 `--uninstall` 会删除 `/usr/local/bin/mihomo`（即使安装前已存在）与 `/etc/mihomo`；默认不触碰旧 `/home/Mirage` 归档与 `/root` 备份，彻底清理旧归档需显式 `--purge-legacy` 或手动删除。
- **生产运维**：生产未启用 pprof；故障排查时按需临时启用并仅绑定本机。RSS 口径：面板后端不含 mihomo 内核（约 62.5MB）；登录后面板 RSS 15–17MB（当前观测约 18MB 波动）；旧面板约 20.5MB。发布前扫描 `journalctl`、`state.json`、`ps`、git 历史与文档/截图中无真实凭据、上游 IP/路径、密码哈希、节点 URI。第三轮仅改前端资源与登录内存归还（`b3ff71f`/`b543ef6`），无新 API/依赖/凭据处理变化。

## 测试、构建与发布

```bash
# 后端（提交前必须全绿）
make check                                   # CGO_ENABLED=0 build + vet + test + gofmt 检查
go test -tags xray ./... -count=1            # xray 构建标签测试（serve 测试已按标签拆分）
go vet -tags xray ./...
go test -race ./... -count=1                 # 并发相关改动/发布前
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /tmp/mirage-arm64 ./cmd/mirage

# 前端（Node 仅构建期）
make web-build                               # 构建并生成内嵌资源（先 web-build 再 build）
cd web && npm test                           # vitest（7 个文件）
make web-check                               # 前端构建 + 首屏 gzip 体积门禁

# 发布、性能、E2E、截图
make release RELVER=0.3.0                    # 自动先 web-build；产出 dist/ 4 二进制 + SHA256SUMS（不入库）
make perf                                    # 5000 连接 + 10s mock 内核压测
scripts/e2e-real.sh --url '<订阅URL或节点URI>' --mihomo /path/to/mihomo   # 真实 mihomo 沙箱/真机，手动执行，不进 CI
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100  # 截图/浏览器堆（需 Chromium CDP）
```

- **CI**（[.github/workflows/ci.yml](.github/workflows/ci.yml)）：`check` job 跑 `make check`、`go build/vet -tags xray ./...`、`go test -tags xray ./... -count=1`、linux/arm64 交叉构建；`web` job 跑 `npm ci`、`npm test`、`make web-check`。
- **测试分层**：单元（merge/patch/config/state/fsutil/log/subconv/panel 各包）；集成（`httptest` 假面板/假 controller + stub mihomo + `t.TempDir()`；mock 内核/真实内核沙箱）；真实内核 E2E（手动，不进 CI）。测试只用合成数据，不访问真实面板、不启动生产 mihomo、不写 `/etc`。
- **2026-12-15 第四轮基线（当前）**：前端 vitest **10 文件 49 passed**（新增 `profile-utils.test.ts` 5 例、`proxy-utils.test.ts` 6 例、`summary.test.ts` +1）；`make web-check` JS gzip **93.0KB** / CSS gzip **14.5KB**（≤120/15，CSS 余量约 0.5KB）；`tsc --noEmit` 与 Vite 构建通过；19 张截图 v3.1 重拍（`SHOT_STRICT=1` console 0/溢出 0；总览 1440×1470）；浏览器 JS 堆（mock 5000 连接，CDP GC 后）：总览 2126KiB、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB。**后端/脚本**：`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`、xray 构建、linux/arm64 交叉构建全绿；`gofmt -l` 为空；Go 测试函数 **425 个**（默认 412 / xray 423；第四轮后端仅 `e5f1ca5` 的 `Proxy.all` 映射+测试）；`bash -n scripts/install.sh`、`--help`、一条命令安装/卸载隔离 smoke（合成节点 URI + 本地 mihomo/geodata + stub systemctl，exit 0；uninstall 清理 root 内资产、保留 `/home/Mirage` 与 `/root` 备份、幂等）全绿。**以上已由 lead 复核通过**（含全量检查与生产部署验证）。
- **生产（第四轮）**：`d5a1d23`（0.3.4-dev，built 15:56 +08）已重部署；`/healthz` commit=`d5a1d23`；两服务 active；同步 `no-op`/6 节点/live=`last-good`；生产 CDP：登录 200、9 tab、表单/搜索逐字符 0 失焦、单节点导入创建→节点管理 1 节点→删除恢复、代理页分组 2/真实节点 6/无 GLOBAL 等内置项/PROXY 下拉恰为 all 8 项/自动组无下拉/console 0/overflow 0、总览「内核内存」新文案（旧“内存占用”不存在）；面板 RSS ≈20.9MB、mihomo ≈71.1MB；`/opt/mirage` 仅当前 + `mirage-b543ef6.bak`。
- 历史证据保留：真实 E2E **PASS=13 / FAIL=0**；生产节点延迟 6/6 **102–192ms**；代理 204≈48ms；perf 5000/10s 未重跑（沿用第一轮数据：connections p50 6.58ms / p95 9.77ms、overview 1.45/2.29ms、RSS 23.6–25.3MB、goroutine 15、CPU 8.2%）。详见 [发布清单](docs/release-checklist-v0.3.0.md)。
- **发布状态**：最新正式 tag `v0.2.2`；`v0.3.0` 是发布候选，tag 与 GitHub Release 待用户确认。`make release RELVER=0.3.0` 此前在第二轮代码 HEAD `3c439d8` 上验证产出 4 二进制（linux/amd64+arm64 × 普通/xray，version `0.3.0`，commit `3c439d8`）+ `SHA256SUMS`；**第三轮 `b3ff71f`/`b543ef6` 与第四轮 `e5f1ca5`/`95e5469`/`d5a1d23` 尚未进入发布验证构建；最终构建必须在最终 tag 提交上重新执行并包含第三/四轮**；收尾后构建产物（`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、内嵌前端资产）清理且不入库。详见 [发布说明](docs/release-notes-v0.3.0.md) 与 [发布清单](docs/release-checklist-v0.3.0.md)。
- **真机/长稳**：Debian 12 arm64 VPS 真机验收、24h soak、浏览器 JS 堆@5000 复测仍 ⏳，不虚构结果。复现方式见 [docs/ops-runbook.md](docs/ops-runbook.md) 与 [docs/perf-report.md](docs/perf-report.md)。

## 故障排查

### 同步器（`mirage sync`）

| 现象 | 处理 |
|---|---|
| 退出 65，日志含 `source.url`/`source.nodes` 字段错误 | 节点 URI 字段非法或不支持协议；错误只报协议/字段名/索引（不回显 URI）。按提示修正 `sources.yaml`；不要开启跳过 TLS |
| 退出 69，日志含「无法识别的订阅内容」/「内容为空」/HTML 页面 | 订阅地址错误、需要登录/返回网页、或正文既非 Clash YAML、base64 也非节点 URI 列表；用 `curl -fsS -D - '<订阅URL>' | head` 核对（注意不要贴出真实订阅/节点信息）；检查 UA/路径/是否开启 Clash 或 base64 输出。注意：`Content-Type: text/html` 本身不再触发拒绝（以 body 是否以 `<` 开头为准）；真正的 HTML 页面仍报此错 |
| 退出 69，日志含 base64 解码失败或「第 N 行：不支持的协议/字段无效」 | 订阅正文中的 URI 列表损坏或含不支持协议；错误只给行号/scheme/字段名，原 URI 不会回显。修正订阅源或改用支持的格式；单次上限 5000 节点/8MiB |
| 退出 69，日志含 `401/403` | 检查 sub-id/订阅 token 是否有效、面板是否开启对应订阅；不要与手机复用同一个 sub（HWID 超限可能返回「能连但不可用」的配置） |
| 退出 69，日志含 **TLS 证书已过期** | 上游证书已过期（`NotAfter` 已过）。请在上游续期证书（或检查其 ACME/反代），并确认本机系统时间正确；Mirage **不会**跳过校验；续期后下一轮调度或手动 `mirage sync` 自动恢复，无需改 live。旧 3x-ui 生产实例 2026-12-15 曾遇此情况（历史事件，已归档） |
| 退出 69，日志含 **TLS 证书尚未生效** | `NotBefore` 未到：检查本机系统时间与上游证书有效期；Mirage 已兼容 Go 1.24 将「尚未生效」报为 `Expired` 的情况 |
| 退出 69，日志含 **TLS 证书不受信任** | 自建面板/私有 CA：把 CA 加入系统信任库，或通过 `SSL_CERT_FILE` 指定；当前没有自定义 CA 配置项。不要关闭 TLS 校验 |
| 退出 69，日志含 **TLS 证书与主机名不匹配** | 检查订阅 URL 主机名与证书 SAN 是否一致（不要用 IP 访问只签了域名的证书，反之亦然） |
| 退出 69，其它 TLS 无效 / 返回非 YAML / `proxies` 为空 | 检查上游证书配置、订阅路径（3x-ui `subClashPath`）与面板状态；`source-unavailable` 属永久失败，不重试 |
| 节点 URI 里带 `allowInsecure=1` | 仅该节点会跳过 mihomo 的 TLS 校验并打印中间人风险警告；不会跳过订阅拉取校验。生产/验收样本不应使用；优先修证书/SNI |
| 退出 75，日志「controller 不可达」 | 确认内核在跑、`external-controller` 地址与 `overlay.yaml` 一致、`secret` 正确；live 已被回滚到 `last-good` |
| 退出 78，日志含 `test failed` | 候选配置被 `mihomo -t` 拒绝；按日志修正 overlay/patches；live 未改动 |
| `mihomo -t` 超时，日志含 `Can't find MMDB, start download` | 规则含 `GEOIP` 但缺 geodata，mihomo 正尝试联网下载：用 `install.sh --geodata` 安装 `Country.mmdb` 到 `/etc/mihomo/`（或 `--geodata` 给 `scripts/e2e-real.sh`），离线环境可删掉 GEOIP 规则 |
| 退出 71 | 找不到 mihomo 或目录不可读：设置 `mihomo.binary` 或 `--mihomo`；标准布局为 `/usr/local/bin/mihomo` |
| 日志「属组 mihomo 不存在」 | 未安装 mihomo 用户/组，属组设置被跳过；标准安装会创建系统组 `mihomo`；可创建组或忽略（文件仍为 0640） |
| 退出 70，日志「回滚失败，需要人工介入」 | `mirage status`、检查 `/var/lib/mirage/last-good.yaml`，必要时手工恢复 live 后 `systemctl restart mirage-kernel` |
| TUN 不生效 | 生产/验收默认 `--no-tun`；启用时内核 unit 需要 `CAP_NET_ADMIN`/`CAP_NET_RAW` 与 `DeviceAllow=/dev/net/tun`，见 [deploy/mirage-kernel.service](deploy/mirage-kernel.service) |
| `--no-reload` 失败但退出 0 | 预期行为：live 已存在时保开机；查看 `mirage status`/日志确认失败原因，修复后下一次正常 sync 补齐 |

### 面板与部署（`mirage serve` / 两服务）

| 现象 | 处理 |
|---|---|
| 面板打不开 / 连接被拒绝 | `systemctl status mirage-kernel mirage-panel`、`journalctl -u mirage-panel -n 80 --no-pager`；确认监听 `ss -ltnp | grep -E '8443|7891|9091'`；旧 `/home/Mirage` 已停用，不要再访问旧 8081/nginx 入口 |
| 一条命令安装失败（下载 mihomo/geodata） | mihomo 下载为致命错误：检查网络/代理、`curl`、磁盘；或离线用 `--mihomo-bin /path/to/mihomo`（并 `--no-download`）。geodata 下载失败仅警告：可稍后 `--geodata` 安装 `Country.mmdb`。脚本固定 v1.19.34 并校验 SHA256/gzip/版本；镜像/测试可用 `MIRAGE_MIHOMO_URL/SHA256`、`MIRAGE_GEODATA_URL/SHA256` 覆盖 |
| 一条命令安装后仍要求手动配置/想重装 | 一条命令默认 `--panel --enable --init --tls` 自签、`0.0.0.0:8443`、内置 30m、`--no-tun`；重跑会按本次参数重建 `panel.yaml`（TLS/监听/端口需带齐），已有 sources/users/证书默认保留；纯二进制升级只需替换 `/opt/mirage/mirage` 并重启面板 |
| 卸载后发现 mihomo/配置被删 | 默认 `--uninstall` 为**彻底清理**，会删除 `/usr/local/bin/mihomo`（即使安装前已存在）、`/etc/mihomo`、`/etc/mirage`、`/var/lib/mirage`、units 与软链；只想删程序用 `--uninstall --keep-data`。旧 `/home/Mirage` 归档与 `/root` 备份默认保留，彻底清理需 `--purge-legacy`。重装直接再跑一条命令安装 |
| 新建订阅/导入单节点失败 | 来源选「手动导入·节点 URI」时内容必填；URL 为空但内容非空会自动按手动导入；`vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5` URI 自动识别；空 URL/空内容会给出明确错误。也可在订阅页工具栏「导入节点」或节点管理单条/批量 URI 导入；错误只给行号/协议/字段名，不回显凭据 |
| 代理页看不到节点/内置项或自动组不能切 | 预期：仅显示真实节点，隐藏 GLOBAL 与 DIRECT/REJECT/PASS/COMPATIBLE 等内置伪节点；分组下拉来自内核 `all`，自动组（url-test 等）只读并显示解析后的最终出口；节点「使用/切换」仅对 selector 组且节点在该组 `all` 中生效。查 `GET /api/v1/proxies` 的 `group/all` 确认后端返回 |
| 总览「内核内存」60–70MB 是否异常 | **正常**：该值是 mihomo 内核进程 RSS（当前约 71.1MB，62–71MB 区间；含 RssAnon ~33MB + RssFile ~37.6MB 二进制/geodata 映射），不是面板/UI 泄漏；同机最小合成配置约 45.9MB、加 GEOIP/Country.mmdb 约 46.9MB；面板进程 RSS 15–21MB（当前约 20.9MB）。总览已改「内核内存」并注明不含面板；旧归档 mihomo 曾约 109MB。不建议随意调 `GOGC/GOMEMLIMIT`（`GOMEMLIMIT` 可限制但增加 GC/CPU，当前未改） |
| 表单输入逐字失焦/新增节点失败 | 第四轮已修复 Dialog 输入失焦（后续版本请确认 `/healthz` commit 为 `d5a1d23` 或更新）；单节点用「导入节点」或来源「手动导入·节点 URI」，内容支持 `vless://` 等 URI。若仍复现，强刷清缓存并核对 bundle/commit |
| HTTPS 浏览器证书警告 | 自签证书首次需手动信任/继续访问；生产证书在 `/etc/mirage/tls/panel.{crt,key}`（SAN 需覆盖访问用的主机名/IP）。可换受信任证书或内网 CA；替换后 `systemctl restart mirage-panel`。TLS 证书缺失/无效时 `mirage-panel` 启动失败并退出 78，看 journald |
| 面板启动失败（退出 78） | 常见：`panel.yaml` 非法/缺 `tls` 成对文件、证书不可读/无效、`auth.enabled=true` 缺 `auth.file`、TLS+auth 但 `cookie_secure=false`、`core.kind` 非法。日志会给出具体字段；不要用明文 HTTP 绕过 |
| 登录页不出现 / 页面 401 | 确认已启用鉴权且 `panel-users.yaml` 有 admin 哈希；401 也可能表示 Cookie/系统时间/会话过期；强刷以加载新 bundle |
| 登录后面板 RSS 偏高 | 旧版/第三轮修复前：argon2id 校验约 64MiB 临时分配可能被 Go 长期保留，登录后 RSS 曾达 ≈98MB；`b543ef6` 起登录后调用 `debug.FreeOSMemory()` 归还 OS，当前实测 15–21MB（第四轮约 20.9MB），低于旧面板约 20.5MB。用 `ps -o pid,rss,comm -C mirage -C mihomo` 区分：`mihomo` 62–71MB 属内核进程、不计入面板预算（见上「内核内存」）；确认 `/healthz` commit 为 `d5a1d23` 或更新。RSS 单次采样不作长稳结论（24h soak 仍 ⏳） |
| 新壳层/侧栏/命令面板异常 | UI v3（`b3ff71f`）为左侧分组导航 + 顶栏面包屑 + `⌘K` 命令面板 + 移动端抽屉；若仍看到旧版顶部 tab，多为浏览器缓存旧 bundle：强刷并核对 `/healthz` commit 与页面资源；命令面板支持页面/主题/语言，非跨资源后端搜索；移动端点击菜单打开抽屉，导航后自动关闭，Esc/遮罩可关 |
| 批量测速/刷新/删除部分失败 | 代理批量测速为并发 4、订阅批量刷新/节点批量删除为顺序请求，失败逐项提示或保留旧快照；写入操作仍由服务端审计；批量规则启停为一次 `PATCH /api/v1/rules/disable` map；失败时看页面错误条/Toast 与 `journalctl -u mirage-panel`，不要重复并发触发 |
| 面板 401 / 403 | 401：未登录或会话过期（检查 `auth.enabled`、Cookie、系统时间）；403：缺 `X-CSRF-Token` 或 Origin 不匹配（写操作须由面板页面发起；原生 HTTPS 下确保通过正确的 scheme/host 访问；反代须透传 `Host` 含端口与 `X-Forwarded-Proto`） |
| 面板 429 | 登录限流（10 次/分钟）或 5 次失败锁定 5 分钟；等待窗口结束，或重启面板复位内存态 |
| 面板 501 | Xray 模式不支持的能力（连接/代理/规则/日志/DNS 等）；或未配置 `config.live_path`/`profiles.dir`/`sync.run_command`；或功能被禁用（如 `profiles.disabled`） |
| 内置定时同步没有跑 | 检查 `panel.yaml` 的 `sync.auto_interval`（默认 0 关闭；标准安装为 30m；>0 必须同时配置 `run_command`）、`sync.run_command` 与 `journalctl -u mirage-panel`（“内置定时同步已启用”与定时同步日志）；首次触发在 30m 后；与手动触发并发时会跳过（日志“定时同步跳过”）；手动点「立即同步」可验证命令本身 |
| 手动同步 409 / 504 | 已有同步在进行（文件锁或内置调度）或超过 `sync.timeout`；看 `journalctl -u mirage-panel`（定时）或 sync 日志；同步失败仍保 live |
| 配置 apply 返回 400 | 内容为空、JSON/YAML 非法或未通过 L1/`xray run -test`/`mihomo -t`；live 未改动；按返回的可读错误修正 |
| 配置 apply 返回 500 且 **`rolled_back=true`** | 重载/重启或探测失败，但已成功回滚到备份（live 不变）；查看 `/var/lib/mirage/panel-history/audit.jsonl` 与面板日志，修正 live/配置后重试 |
| 配置 apply 返回 500 且 **`rolled_back=false`** | 回滚也失败，**需人工介入**：按返回的 `error`/日志提示恢复 live 并重启内核，检查 `panel-history/backup-*.yaml`；不要反复重试。实际语义以返回字段为准（旧稿若写「回滚失败仍为 true」不正确） |
| `PATCH /api/v1/configs` 返回 400 / 500 | 仅支持热更新 `log-level`；其它键或非字符串类型 → 400；值由内核校验，非法 `log-level` 由内核拒绝 → 500（可读错误），不落盘 |
| `PATCH /api/v1/rules/disable` 返回 400 / 500 | 非数字/负下标 → 400；越界或空集合由内核/mock 拒绝 → 500（文案可读，如「规则下标 9 越界」）；规则未被改动 |
| `GET /api/v1/providers/{name}` 返回 500 | 未知 provider 由 adapter 返回错误，未映射 404（可读文案）；Provider 更新/健康检查失败同样按 500 返回并写审计 |
| Xray 配置应用进度停在 `validating` | `XrayStore` 未实现分阶段进度上报（`SetOnStage`），进度可能保持 `validating` 直到 done/failed；以 apply 最终响应为准 |
| 同步器状态卡片不可用 / `available:false` | `panel.yaml` 未配 `sync.state_dir`（或目录/`state.json` 权限不可读）；配置后无需重启即可读取（以实际刷新为准）；`state.json` 损坏会降级为不可用 |
| 订阅导入/新建返回 400 | 内容需为 Clash YAML（含非空 `proxies`）、base64/明文节点 URI 列表或单节点 URI；错误只给行号/协议/字段名，不回显凭据；节点重名/冲突按 409 处理（`replace=true` 覆盖） |
| 登录后页面空白 / 图标缺失 | 2026-12-15 已修复登录页与图标回归；确认 bundle 与 `/healthz` commit 对应，强刷或重启面板 |
| 图表/列表空白或样式错乱 | 多为浏览器缓存旧 bundle：强刷；或 `curl -sk https://127.0.0.1:8443/` 确认 `index-*.js` 与 `/healthz` commit 对应 |
| SSE 不更新 / 数据静止 | 原生 HTTPS 直连无需反代；若使用反代，需对 `/api/v1/events` 关闭缓冲并设足够读超时；确认内核/controller 在线；面板会自动重连上游 |
| 生产 6060 / pprof 访问失败 | 预期：生产未启用 `--pprof`，6060 不监听；需要诊断时临时启用或使用 `scripts/perf.sh` 的 mock 实例 |
| 需要回滚到旧布局 | 见 [docs/ops-runbook.md](docs/ops-runbook.md) §升级与回滚：新标准布局回滚到迁移前备份 / 旧 `/home/Mirage` 归档的步骤与注意事项；回滚前先备份当前配置与状态 |

## 文档索引

**当前文档（与 2026-12-15 第四轮状态一致）**：

| 文档 | 内容 |
|---|---|
| [README.md](README.md) | 本文件：使用者入口（安装、配置、运维、截图、排障、测试/发布） |
| [AGENTS.md](AGENTS.md) | 协作公约：红线、仓库结构、构建/测试、Git/发布规则、Agent Teams、待确认事项、DoD |
| [docs/design.md](docs/design.md) | 事实来源：架构、D1–D18、行为规范、TLS 分类、退出码、§16 统一面板、§16.20 第二/三/四轮（第三轮 §16.20.8 UI v3/内存；第四轮 §16.20.9 安装/卸载、表单/单节点/代理、内核内存） |
| [docs/plan.md](docs/plan.md) | 里程碑与验收证据（M0–M8、P0–P14、O1–O5、2026-12-15 第一/二/三/四轮） |
| [docs/ops-runbook.md](docs/ops-runbook.md) | 运维手册：标准布局、两服务、原生 HTTPS/证书轮换、内置调度、升级/回滚、旧布局归档、故障处理 |
| [docs/runtime-architecture.md](docs/runtime-architecture.md) | 运行态：进程/端口/模块/文件权限与当前生产实例状态 |
| [docs/panel-ui.md](docs/panel-ui.md) | 面板 UI 规范（v3.1 Cloudflare 风格壳层、表单/单节点/代理页、数据生命周期与内存策略）、页面设计、验收记录 |
| [docs/kumo-reference.md](docs/kumo-reference.md) | Kumo UI/Charts（§7）、Cloudflare 控制台式壳层/UI v3（§8）与 v3.1 参考取证、落地映射与差异登记 |
| [docs/optimization-roadmap.md](docs/optimization-roadmap.md) | O1–O5 收口与后续优化建议 |
| [docs/panel-parity.md](docs/panel-parity.md) | 与 MetaCubeXD 的功能对照账本 |
| [docs/perf-report.md](docs/perf-report.md) | 性能/内存/体积/JS 堆证据与复现方法（含第三轮浏览器堆前后对比、面板 RSS 修复、第四轮 mihomo 内核内存实测与 v3.1 堆） |
| [docs/security-totp.md](docs/security-totp.md) | 面板 TOTP 启用指南（标准布局路径） |
| [docs/screenshots/README.md](docs/screenshots/README.md) | 当前 19 张 UI 截图（2026-12-15 第四轮 v3.1 重拍）索引、合成数据说明、复现方法与内存对比 |
| [api/openapi.yaml](api/openapi.yaml) | v0.3.0 全量面板 HTTP/SSE 契约（56 ops / 50 paths / 69 schemas；鉴权与 CSRF；通用格式描述） |
| [CHANGELOG.md](CHANGELOG.md) | 版本变更记录（当前 `[Unreleased]` 第四轮 + 第三轮 UI v3 + 第二轮 + 第一轮收尾 + 历史版本） |
| [v0.3.0 发布说明](docs/release-notes-v0.3.0.md)、[v0.3.0 发布清单](docs/release-checklist-v0.3.0.md) | 发布候选（tag 待确认）的升级/回滚、验证证据与逐项状态 |
| [LICENSE](LICENSE) | MIT |

**历史发布记录（保留，仅用于追溯；不代表当前状态）**：

- [docs/release-notes-v0.1.0.md](docs/release-notes-v0.1.0.md)（未单独发布；内容并入 v0.2.0）、[docs/release-checklist.md](docs/release-checklist.md)（v0.1 时代清单）
- [docs/release-notes-v0.2.0.md](docs/release-notes-v0.2.0.md)、[docs/release-checklist-v0.2.0.md](docs/release-checklist-v0.2.0.md)
- [docs/release-notes-v0.2.1.md](docs/release-notes-v0.2.1.md)、[docs/release-checklist-v0.2.1.md](docs/release-checklist-v0.2.1.md)
- [docs/release-notes-v0.2.2.md](docs/release-notes-v0.2.2.md)、[docs/release-checklist-v0.2.2.md](docs/release-checklist-v0.2.2.md)
- 调研/参考记录：[docs/panel-v2-proposal.md](docs/panel-v2-proposal.md)（已采纳的调研记录）

> 版本关系：`v0.1.0` 未单独打 tag；`v0.2.0` 为首个正式发布（同步器 + 面板 P0–P8）；`v0.2.1`（P8.5/P8.6）、`v0.2.2`（P8.7）已发布；`v0.3.0` 为当前发布候选（含 2026-12-15 第一/二轮），尚未打 tag。历史发布说明/清单中的「待办」「验证结果」均为当时记录，最新状态以本文件、[AGENTS.md](AGENTS.md)、[发布清单](docs/release-checklist-v0.3.0.md) 为准。
> 旧 `/home/Mirage` 目录下的非 git 部署文档（`README-DEPLOY.md`、`README-PANEL.md` 等）与 `/root` 下的临时文档已随旧布局归档，**不在本仓库维护范围、未修改**；其中旧路径/nginx/timer 描述已过时，以本仓库文档为准。

## 反馈与贡献

- Bug/需求：GitHub Issues <https://github.com/cmsolcn/Mirage/issues>
- 提交前请阅读 [AGENTS.md](AGENTS.md)（协作公约，含 CI 与安全红线），并保证相关检查全绿：`make check`、涉及 Xray/并发时补 `go test -tags xray ./...` / `go test -race ./...`、前端改动补 `cd web && npm test` 与 `make web-check`。

## 许可证

本项目采用 [MIT License](LICENSE)，Copyright (c) 2026 [cmsolcn](https://github.com/cmsolcn)。

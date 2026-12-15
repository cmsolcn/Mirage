# Mirage Panel v2 —— 自研 mihomo / Xray 控制面板：调研、架构与路线图

> 状态：**调研/参考记录（已采纳并实现，2026-12-14）**：并入 Mirage 仓库、统一重构、Xray 直连；P0–P14 与 O1–O5 已落地，当前实现与验收以 [design.md](design.md) §16、[panel-ui.md](panel-ui.md) 与 [plan.md](plan.md) §11 为准。本文保留调研、架构草案、路线图与历史决策，**不再作为当前实现依据**；文中 v0.2/v0.3 计划、P0–P8 路线图与 2026-12-10 实测数据均属历史记录。
> 关系：**并入 Mirage 仓库**，Mirage 重构为「面板 + 同步器」统一项目；原 D5"不常驻"仅保留给 sync 子命令（见 design D12）。
> 最后更新：2026-12-15（仅补充状态与落地对照，核心取证内容未改；2026-12-15 第二轮已进一步落地 Kumo Charts、D18 原生 HTTPS/内置调度/两服务与 D17 通用订阅格式，详见 [design.md](design.md) §16.20 与 [kumo-reference.md](kumo-reference.md)）。

---

## 0. TL;DR（结论先行）

- **不复用、不 fork MetaCubeXD**：它是 Nuxt 3 重度前端（实测包体：`ui/` 目录 8.2 MB，JS+CSS gzip ≈ **2.0 MB**），功能多但内存/包体不适合我们的目标。
- **做独立新项目 `mirage-panel`**：Go 单二进制后端（嵌入式前端）+ **SolidJS + Vite** 前端 + **uPlot** 图表 + 虚拟化表格。
- **统一核心适配层（Core Adapter）**：mihomo 走 REST（含 `/traffic`、`/memory`、`/connections?interval=` 的 HTTP 流）与 WebSocket；Xray 走 **gRPC API**（StatsService/HandlerService）+ 配置文件管理 + 访问日志 tail（连接视图）。
- **内存/体积预算**（硬门槛，进 CI）：
  - 前端首屏 JS gzip **≤ 120 KB**，CSS ≤ 15 KB，首载资源 ≤ 250 KB；
  - 浏览器标签 JS 堆 **≤ 25 MB @ 500 条连接**（当前类面板 ~40–50 MB @ 100 条）；
  - 后端常驻 RSS **≤ 80 MB @ 5k 活跃连接**（含历史缓冲）；
  - 空闲 CPU ≤ 1%，后台标签自动降频。
- **路线图 8 个阶段、约 5–6 周工作量**（单人节奏，见 §8），每阶段有可验收证据和内存基线；P1 就能跑通「mihomo 总览 + 连接」最小闭环。

---

## 1. 调研基线

### 1.1 现有面板对比（社区资料 + 本机实测）

| 面板 | 技术栈 | 包体（参考） | 运行时内存（~100 连接） | 结论/可借鉴点 |
|---|---|---|---|---|
| MetaCubeXD | Nuxt 3 + Vue 3（monorepo） | ~1.5 MB 资源；本机实测 JS+CSS gzip ≈ 2.0 MB | ~50 MB | 功能最全、PWA 好；Nuxt/字体/PWA 偏重，**不采用**；借鉴其连接表信息架构、代理组交互 |
| Zashboard | Vue 3 + Vite + ECharts + three.js + 多套字体 | ~1.2 MB | ~40 MB | 交互清爽；ECharts/three/字体是包体与内存大头，**不采用**；借鉴虚拟列表与移动端布局 |
| YACD | React | ~500 KB | 较低 | 老牌稳定，功能少；借鉴连接表/规则页设计 |
| 3x-ui | Go + SQLite + Xray API | 服务端面板 | — | Xray 管理事实标准：配置落盘 + Xray 重启/热操作；借鉴其 inbound/user 数据模型与 HTTP API 设计 |

> 数据来源见 §11。包体/内存为社区对比数据与本机实测（`/home/Mirage/mihomo/ui` 8.2 MB；`find … -name '*.js' -o -name '*.css' | xargs gzip | wc -c` ≈ 2 000 976 B）。

### 1.2 本机 mihomo API 实测（v1.19.34，只读探测）

| 端点 | 行为 | 面板用途 |
|---|---|---|
| `GET /version` | JSON，`meta`/`version` | 连接探测、版本展示 |
| `GET /traffic` | **HTTP 流**，每秒一行 `{up,down,upTotal,downTotal}` | 实时速率/累计（后端消费一次，SSE 分发给所有客户端） |
| `GET /memory` | HTTP 流，每秒 `{inuse,oslimit}`；单次 GET 也可能返回快照 | 内存曲线 |
| `GET /connections?interval=ms` | **HTTP 流**（也支持单次 GET），每行完整快照；含 `downloadTotal/uploadTotal/memory/connections[]` | 连接列表；注意快照会随连接数变大，**不要在浏览器侧按秒拉全量** |
| `GET /proxies`、`/proxies/:name/delay`、`PUT /proxies/:name` | 代理/组查询、测速、切换 | 代理页核心 |
| `GET /providers/proxies`(+healthcheck/update) | provider 管理 | 订阅/provider 页 |
| `GET /rules`、`PATCH /rules/disable` | 规则列表、临时禁用 | 规则页 |
| `GET /configs`、`PUT /configs?force=true`、`PATCH /configs` | 运行配置读取/重载/热更新 | 配置页（仅基础项） |
| `GET /logs`（GET/WS，`?level=&format=structured`） | 实时日志 | 日志页 |
| `DELETE /connections[/:id]` | 关闭连接 | 连接页操作 |
| `GET /group/:name/delay`、`/dns/query`、`/cache/*/flush`、`/restart`、`/upgrade*` | 组测速/DNS/缓存/内核升级 | 运维页 |

要点：mihomo 的**流量与连接是"服务端推送式 HTTP 流"**。面板后端应**只开一条上游流**，解析后统一 fan-out；绝不能让每个浏览器标签各开一条 `/connections` 流（快照体积与 GC 压力会线性放大）。

### 1.3 Xray API 能力与限制（XTLS 官方文档）

- Xray 只有 **gRPC API**（无 HTTP 控制面）：`HandlerService`（新增/删除 inbound/outbound、给 inbound 增删用户）、`RoutingService`（增删/替换路由、断开某源 IP、balancer 统计）、`LoggerService`（重启日志，配合 logrotate）、`StatsService`（统计）。
- 统计口径（需在 `stats` + `policy` 开启）：`user>>>[email]>>>traffic>>>uplink/downlink`、`inbound>>>[tag]>>>traffic>>>...`、`outbound>>>[tag]>>>traffic>>>...`，另有 `GetSysStats`（uptime/goroutine/heap 等）。
- **Xray 没有"连接列表"API**：只能做「按 inbound/outbound/user 的流量统计」；若要做连接级视图，需要 tail access log（zap JSON）解析成会话（实验性、受日志格式/性能影响）。
- 配置校验：`xray run -test -c config.json`（离线校验）；配置热加载能力有限，通常落盘 + 受控重启（systemd reload/restart）或 HandlerService 增量操作。
- 若目标是"兼容 3x-ui 生态"，3x-ui 本身有 REST API（v3 起含 scoped Bearer token），可做可选适配器（路线图 v1.2）。

### 1.4 前端技术选型调研

| 方案 | 运行时体积（参考） | 说明 |
|---|---|---|
| **SolidJS** | 核心 ~7 KB gzip；同规格应用 gzip 8.33 KB（−83% vs React） | 细粒度响应式、无 VDOM，列表高频更新开销低 → **推荐** |
| Svelte 5 | 低端 2–3 KB 起 | 编译式、模板简洁；生态/表格虚拟化组件略少 |
| Vue 3 | ~29 KB gzip（同规格对比） | 生态最好，但运行时开销更大 |
| React 18 | ~49 KB gzip（同规格对比） | 不必要 |
| uPlot | ~50 KB min | Canvas 时序图，内存/CPU 优于 ECharts（ECharts 数百 KB + 大量对象）→ **推荐** |
| ECharts / three.js | 数百 KB～1 MB+ | 明确不用（Zashboard 的包体/内存教训） |

其他：SSE 每连接服务端开销约 2–4 KB（WebSocket 8–16 KB），且 SSE 走普通 HTTP、自动重连简单 → 面板推送用 **SSE**（下行单向足够；上行操作走普通 REST）。

---

## 2. 目标与非目标

### 2.1 目标

1. 一个二进制/一个进程：`mirage-panel`（Go 后端 + 内嵌前端静态资源），systemd 常驻。
2. 统一管理 **mihomo** 与 **Xray**：总览、流量、连接（mihomo 完整；Xray 按统计/日志降级）、代理/出站、规则/路由、配置编辑、日志、内核状态与重载。
3. **配置界面合理**：表单化 + 高级原文双模式、字段级校验、变更 diff 预览、原子应用与回滚；绝不把未通过核心校验的配置写入 live。
4. **低内存**：文档化的内存/包体预算 + CI 门槛 + 压测报告。
5. 单管理员开箱即用，可选 TOTP；默认只监听 127.0.0.1，配反向代理上 TLS。

### 2.2 非目标（v1）

- 不做多租户/计费/流量配额销售面板（那是 3x-ui 类产品）。
- 不内置代理内核；不自带节点协议实现；不自建订阅转换器。
- 不做 Clash/Mihomo 全部 YAML 的原生 GUI 重写（高级配置用「表单覆盖常用项 + 原文编辑器」）。
- 不绑定特定 UI 框架生态，不追求插件市场。

### 2.3 与 Mirage 的边界

- Mirage 继续负责「3x-ui 订阅 → mihomo live 配置」的安全同步（oneshot + timer）。
- Panel 负责「运行时可视 + 交互 + 核心配置编辑」，也可展示 Mirage 的 `state.json`/`last-good`，并提供「立即同步」按钮调用 `mirage sync`（可选集成，v1.1）。
- 二者通过文件/子进程解耦，不共享 daemon 生命周期；若未来要合并，需要正式修订 Mirage design D5（不做 daemon），属于独立决策。
- **落地（2026-12-15）**：O1 已实现面板只读 `state.json`（总览同步器状态卡）与固定 argv 手动触发 `mirage sync`，仍为独立进程、不共享生命周期；见 [design.md](design.md) §16.15。

---

## 3. 总体架构

```
┌──────────────────────────── Browser (SPA) ────────────────────────────┐
│ SolidJS + Vite + uPlot + 虚拟表格   ·   单页多 Tab   ·   SSE 订阅        │
│ 设置/主题/i18n(zh,en) 存 localStorage（<20KB，无业务数据）               │
└───────────────▲───────────────────────────────────────┬──────────────┘
                │ HTTPS/HTTP（同源）                     │ REST 操作
┌───────────────┴───────────────────────────────────────▼──────────────┐
│                        Go 单二进制后端（常驻）                          │
│  internal/http     路由/鉴权/CSRF/限流/静态资源(embed)                  │
│  internal/hub      上游流单例消费 + 环形历史 + SSE fan-out（marshal 一次）│
│  internal/core     Adapter 接口（统一模型；能力位 capability flags）      │
│    ├─ adapter/mihomo   REST + HTTP 流/WS；连接级数据全量                 │
│    ├─ adapter/xray     gRPC(Stats/Handler/Routing)；配置校验/重启         │
│    └─ adapter/mirage   （可选）读 state.json / 调用 mirage sync          │
│  internal/configstore  版本化配置、原子写、校验、diff、rollback、审计      │
│  internal/auth     argon2id 口令 + session + 可选 TOTP + 登录限流        │
│  internal/state    面板自身状态（SQLite 可选/纯 JSON 起步）              │
│  internal/obs      pprof/内存指标/结构化日志（脱敏）                      │
└──────────┬──────────────────────────────┬─────────────────────────────┘
           │ Unix socket/TCP              │ gRPC / 文件 / 日志 tail
     ┌─────▼─────┐                  ┌─────▼─────┐
     │  mihomo   │                  │   xray    │
     └───────────┘                  └───────────┘
```

### 3.1 模块职责

| 模块 | 职责 | 关键约束 |
|---|---|---|
| `internal/http` | 路由、鉴权中间件、CSRF、静态资源、SSE | 不写业务；所有 handler 有超时 |
| `internal/hub` | 上游流单例：mihomo `/traffic`、`/memory`、`/connections`、`/logs`；Xray stats 轮询；环形缓冲；向所有 SSE 客户端广播 | **每个上游数据源只开一条连接**；广播前 marshal 一次 |
| `internal/core` | `Adapter` 接口与统一模型 | 能力位：`Connections`/`LiveRules`/`ProxyGroups`/`ConfigApply`/`Logs`… |
| `adapter/mihomo` | REST/流/WS 客户端；错误分类；secret 脱敏 | 支持 unix socket（若内核支持）与 TCP |
| `adapter/xray` | gRPC Stats/Handler/Routing；`xray -test` 校验；配置读写 | gRPC 依赖较重 → 用独立子包，可编译期裁剪 |
| `configstore` | 配置草稿/版本/校验/应用/回滚；文件权限 | 原子写 + fsync；失败不动 live；审计日志 |
| `auth` | 单管理员账号、session、TOTP（可选） | 口令 argon2id；cookie HttpOnly/Secure/SameSite=Strict；登录限流 |
| `web/`（前端） | SPA；`vite build` 产物 `dist/` 被 Go embed | 无外部 CDN、无字体文件、无 PWA SW（可后续加） |

### 3.2 Core Adapter 接口（草案）

```go
type Capability uint32
const (
    CapTraffic Capability = 1 << iota
    CapConnections
    CapProxies
    CapProviders
    CapRules
    CapLogs
    CapConfigApply      // 支持在线应用配置
    CapCoreRestart
)

type Adapter interface {
    Kind() Kind                       // mihomo | xray
    Capabilities() Capability
    Version(ctx) (CoreVersion, error)
    Overview(ctx) (Overview, error)   // 启动时间/内存/goroutine/TUN/DNS 摘要
    StreamTraffic(ctx) (<-chan TrafficSample, error)
    StreamMemory(ctx) (<-chan MemorySample, error)
    Connections(ctx) ([]Connection, error)   // Xray 返回 nil + Cap 关闭
    Proxies(ctx) ([]ProxyOrGroup, error)
    Rules(ctx) ([]Rule, error)
    Logs(ctx, LogQuery) (<-chan LogLine, error)
    Reload(ctx) error                 // 校验后由 configstore 触发
}
```

### 3.3 统一 API（浏览器 ↔ 后端）

```
GET  /api/v1/meta                 → 版本、能力位、双核是否都可用
GET  /api/v1/overview             → 核心/系统/TUN/内存/累计流量
GET  /api/v1/traffic?window=3600  → 历史环形缓冲（首屏一次性）
GET  /api/v1/connections          → 当前快照（服务端已裁剪）
GET  /api/v1/events?topics=traffic,connections,memory,logs  → SSE
GET  /api/v1/proxies · /providers · /rules
POST /api/v1/proxies/:name/select · GET /proxies/:name/delay
POST /api/v1/connections/close · DELETE /connections/:id
GET/PUT /api/v1/config/{mihomo,xray}   → 草案/原文/校验结果
POST /api/v1/config/{mihomo,xray}/validate → {ok, errors[], diff}
POST /api/v1/config/{mihomo,xray}/apply   → {version, appliedAt, reloaded}
POST /api/v1/core/{kind}/restart
GET  /api/v1/logs?level=&limit=
GET  /api/v1/status/mirage         → 可选：Mirage state.json/last-good 摘要
```

SSE 消息使用**紧凑数组**（如连接行 `[id,host,rule,chains,dlSpeed,ulSpeed,dl,ul,src,dst]`），减少序列化字节与浏览器解析内存；服务端每 tick 只 marshal 一次，按客户端缓冲区分优先级（慢客户端丢弃中间帧，只保最新快照 + 累积 delta）。

---

## 4. 内存优化设计（重点）

### 4.1 后端

1. **单例上游流 + fan-out**：每主题（traffic/memory/connections/logs/xray stats）一个 goroutine；客户端订阅只复制最新帧，避免 N 倍上游压力与 N 倍 JSON。
2. **固定容量环形缓冲**：traffic 3600 点（1s）≈ 3600×~48B；logs 默认 500 行；connections 快照服务端上限 **2000**（可配），按最近活跃裁剪；Xray 用户/入站统计只保留聚合值。
3. **序列化一次**：广播使用预序列化的 `[]byte`（`sync.Pool` 复用 buffer），不使用 `encoding/json` 逐客户端 marshal。
4. **连接列表增量**：以 `id` 为键维护 map，向客户端发送「新增/更新/删除」差异（含全量快照兜底），降低每 tick 字节数与 GC。
5. **GC/时间开销**：避免频繁 map 分配（预分配 + 复用 slice）；时间统一用单调时钟采样；日志异步写、限速。
6. **配置应用**：配置解析/校验在临时目录完成，失败即弃；不把配置树常驻在内存（只在应用期间持有）。
7. **CI 门禁**：`go test -bench` + 合成 5k 连接压测（`/api/v1/connections` 与 SSE 端到端），断言 RSS/alloc/帧大小低于预算；提供 `make bench-mem` 与 pprof 报告。

### 4.2 前端

1. **SolidJS 细粒度更新**：连接行只用 signal 更新变化字段，无 VDOM diff。
2. **uPlot（Canvas）+ 环形数据**：图表数据复用 TypedArray；窗口滚动；标签隐藏（`visibilitychange` / IntersectionObserver）时暂停重绘与降频（1s → 10s）。
3. **虚拟表格**：只渲染视口内行（~40 行 DOM），滚动/筛选不随数据量增长；连接数在客户端上限 2000。
4. **单 SSE 连接**：所有 tab 共用一条 EventSource；断线指数退避 + 全量快照恢复。
5. **无重资源**：不打包字体（系统字体栈）、不用 ECharts/three.js、不做 PWA service worker（避免缓存层的隐蔽内存与调试负担，可后续按需加）。
6. **设置最小化**：localStorage 只存 UI 偏好（主题/列宽/语言，<20KB），不存连接/日志历史。
7. **首屏预算**：路由级代码分割（overview/connections/config 分 chunk），首屏 gzip ≤ 120KB；CI 用 `vite build` 产物体积断言（`size-limit` 或自定义脚本）。

### 4.3 预算与验收

| 指标 | 目标 | 测量方式 |
|---|---|---|
| 首屏 JS gzip | ≤ 120 KB | `vite build` + gzip 统计（CI 断言） |
| 首屏 CSS gzip | ≤ 15 KB | 同上 |
| 标签内存 @500 连接 | ≤ 25 MB JS heap | Chrome DevTools Memory / CDP `Performance.getMetrics` |
| 后端 RSS @5k 连接 | ≤ 80 MB | 压测进程 `ps`/pprof |
| SSE 每客户端内存 | ≤ 4 KB 缓冲 | 代码 review + 压测 |
| 空闲 CPU（面板） | ≤ 1%（后端）/ ≤ 2%（前台标签） | `pidstat` / DevTools Performance |
| 长稳 | 24h soak 无泄漏（RSS 斜率 ≈ 0） | soak 脚本 + 内存曲线 |

对比基线：当前 MetaCubeXD 包体 gzip ≈ 2.0 MB、运行内存 ~50 MB @ 100 连接；目标相对其**包体 −90%+、内存 −50% 以上**。

---

## 5. 配置界面设计

### 5.1 双模式

- **表单模式**：按 `mihomo`/`Xray` 的 schema 生成分组表单（常用项优先）：运行（端口/TUN/DNS）、入站/出站、代理组/路由、规则/订阅、日志/控制器。
- **原文模式**：YAML（mihomo）/ JSON（Xray）编辑器，实时语法/字段校验；适合高级用户与 provider/rule-provider 配置。
- 两种模式共享同一份「草稿」；切换时保留未保存内容（draft 存后端内存 + 本地 sessionStorage 兜底）。

### 5.2 变更流水线（安全不变量）

```
编辑草稿 → L1 Schema/字段校验 → 核心原生校验（mihomo -t / xray run -test，临时目录）
        → Diff 预览（按 section 高亮） → 显式 Apply → 原子写 live（0600/0640 + fsync）
        → 触发重载/重启 → 探测（controller/version）→ 失败自动回滚 last-good
```

- 任何一步失败 **live 不变**；回滚失败返回可操作错误（保留旧文件与恢复命令）。
- 复用 Mirage 已验证的安全模式：`WriteTemp` + fsync + rename；`last-good` 版本；校验超时；日志脱敏。
- 危险操作（重启内核、清空缓存、关闭全部连接、改监听地址）二次确认 + 审计记录。

### 5.3 页面信息架构

1. **总览**：状态卡（核心版本/运行时长/内存/连接数/累计流量）、实时图、当前 IP/延迟。
2. **连接**：虚拟表格（时间/主机/规则/链路/速率/累计/来源/目标/归属），过滤、暂停、关闭单条/全部。
3. **代理**：代理组与节点（延迟测试、切换、provider 更新）。
4. **规则**：规则列表（类型/内容/目标/命中统计），临时禁用。
5. **配置**：双模式编辑器 + 校验/应用/回滚 + 历史版本。
6. **内核**：mihomo/Xray 版本、重启、升级（mihomo `/upgrade`）、Xray 配置校验。
7. **日志**：级别过滤、搜索、暂停/继续、导出。
8. **设置**：账号/认证、监听地址、TLS/反代提示、主题/i18n、数据保留策略。

---

## 6. Xray 适配方案（分阶段）

| 阶段 | 能力 | 实现 |
|---|---|---|
| v1（P4） | 版本、运行状态、按 inbound/outbound/user 流量、按 tag 统计 | gRPC `StatsService.QueryStats`/`GetStats` + `GetSysStats`；开启 `stats` + `policy` 的 user 流量项；前端聚合展示 |
| v1（P4） | 配置查看/编辑/校验/应用 | 配置文件 + `xray run -test -c` 校验 + systemd 重启（可配置 reload 命令）；原子写+回滚 |
| v1.1 | inbound/user 热管理 | 启用 API + `HandlerService.AlterInbound`（增加用户等），需要用户开启 Xray API 并写 routing；提供一键生成 API 配置片段 |
| v1.1（实验） | 连接视图 | tail access log（zap JSON）解析为会话：来源/目标/时间/规则（可用字段随 Xray 版本而异），标注"实验" |
| v1.2（可选） | 3x-ui 兼容 | 通过 3x-ui REST API 适配，适配已有面板用户 |

**能力位驱动 UI**：例如 Xray 无连接 API 时，连接页显示"Xray 仅支持流量统计"并隐藏连接表；避免"看似可用实则空"的糟糕体验。

**落地（2026-12-15）**：P4/P4.2 已实现 gRPC 统计（inbound/outbound/user 标签，排除 api 入站）与配置校验/应用/重启/回滚；Xray 仅 `-tags xray` 构建启用，连接/代理/规则/日志/DNS 返回 501、前端只保留总览/流量/订阅/配置/设置；本机与生产当前未启用 Xray，能力经 Xray-core v26.11.9 沙盒验证。v1.1 的 HandlerService 热管理、access log 连接视图与 v1.2 的 3x-ui 适配**未实现**（后续可选）。

---

## 7. 安全设计

- 认证：单管理员（用户名+argon2id 口令）→ 服务端 session（HttpOnly+Secure+SameSite=Strict）；可选 TOTP；登录失败限流（IP+账号，指数退避）；会话空闲超时。
- 网络：默认 `127.0.0.1:8081`；仅监听公网需显式 `--listen`+警告；内置自签 TLS 可选，推荐 nginx/caddy 反代并强制 HTTPS。
- 请求：所有变更走 POST/PUT/PATCH + CSRF token；CSP 严格（`script-src 'self'`）；无内联脚本（构建期注入 nonce 或外链）；安全响应头（X-Frame-Options/nosniff/Referrer-Policy）。
- 密钥：controller secret/口令 hash 存 `0600`；日志/错误统一脱敏（复用 Mirage `log.RedactURL` 思路）；审计日志不含敏感值。
- 执行：调用 `mihomo -t`/`xray run -test`/`systemctl restart` 使用参数数组 + 超时 + 绝对路径校验；不拼接 shell。
- 权限：面板自身以 root（需要写 `/etc/mihomo`、重启服务）或通过受限 sudoers/专用 systemd unit 提升；最少权限文档化。

---

## 8. 路线图（P0–P8，约 5–6 周，单人节奏）

> **历史路线图**：实际实施为 P0–P14 + O1–O5；发布为 v0.2.0（2026-12-14）、v0.2.1、v0.2.2，v0.3.0 为发布候选（tag 待用户确认）。P8 所写「发布 v1.0」未发生；落地差异见 §12。

| 里程碑 | 内容 | 交付/验收 | 估时 |
|---|---|---|---|
| **P0 立项与 POC** | 仓库/模块初始化；API 契约（OpenAPI）；mihomo mock server；前端脚手架 + 体积基线；内存预算写进文档 | `make dev` 起 mock；CI 空跑通过；体积/内存测量脚本可用 | 1–2d |
| **P1 核心底座 + mihomo 只读** | Go server（鉴权骨架、embed、SSE hub、环形缓冲）；mihomo adapter（version/overview/traffic/memory/connections/proxies/rules）；前端总览+连接最小页 | 真实 mihomo 下总览/连接/流量可用；预算：JS gzip ≤120KB、RSS ≤80MB；SSE 断线重连 | 3–4d |
| **P2 交互操作** | 关闭连接、代理组切换、节点测速、provider 更新/健康检查、规则禁用、日志页 | 每个操作有确认/回滚；操作后 UI 状态一致；e2e 测试 | 3–4d |
| **P3 配置编辑与安全下发（mihomo）** | 表单+原文双模式；schema 校验；`mihomo -t`；diff；apply/reload；last-good 回滚；审计 | 故障注入：非法配置/校验超时/reload 失败 → live 不变；应用成功探测通过 | 4–5d |
| **P4 Xray 适配 v1** | gRPC Stats（inbound/outbound/user）、GetSysStats；配置读/校验/应用/重启；按 tag 流量 UI；能力位降级 | Xray 沙盒容器（v25.x）跑通统计与配置应用；无 API 时 UI 明确降级 | 4–5d |
| **P5 体验/国际化** | 主题（明/暗/跟随系统）、i18n（zh/en）、移动端适配、可访问性、空状态/错误态、全局搜索 | 无功能回归；Lighthouse a11y ≥ 90；主题/语言持久化 | 2–3d |
| **P6 安全与运维** | 口令/TOTP、session、CSRF/限流、审计、systemd unit、install.sh、备份恢复、升级路径 | 安全 checklist；安装脚本幂等；卸载保留配置 | 2–3d |
| **P7 性能与内存专项** | 5k 连接压测、24h soak、SSE fan-out 优化、GC/分配剖析、前端堆分析、包体门禁收紧 | 达到 §4.3 全部指标；报告进仓库 `docs/perf-report.md` | 2–3d |
| **P8 发布 v1.0** | 文档（架构/部署/FAQ/安全）、截图、CHANGELOG、Release 流程、CI 矩阵（amd64/arm64） | GitHub Release + 单二进制（linux amd64/arm64）+ 安装文档 | 1–2d |

**总估时**：约 22–31 人日（单人 5–6 周；可与 Mirage VPS 验收并行）。

**里程碑门禁**：每个 P 结束需：`make check` 全绿、体积/内存预算未回退、文档更新、本地提交（沿用 Mirage 的 Conventional Commits 规范）。

---

## 9. 风险与缓解

| 风险 | 影响 | 缓解 |
|---|---|---|
| Xray 无连接 API | 连接页功能不完整 | 能力位降级 + access log（实验）+ 文档明确边界 |
| Xray gRPC 依赖重（grpc-go/xray-core protos） | 二进制变大、编译慢 | 独立子包 + 裁剪 + 懒加载；用 `buf` 生成精简 protos；必要时拆可选构建标签 |
| mihomo `/connections` 快照大（数千连接） | 后端/浏览器压力 | 服务端上限+裁剪、增量 diff、SSE 合并、慢客户端丢帧 |
| 配置 schema 复杂（mihomo YAML / Xray JSON） | 表单难覆盖、误配置风险 | 表单覆盖常用 20%，高级项走原文 + 原生校验；永不写未校验配置 |
| 内存回归 | 长期运行 OOM | CI 预算门禁 + soak + pprof 审计 |
| 面板暴露公网 | 安全风险 | 默认 127.0.0.1 + TLS 反代指南 + 强口令/限流/TOTP |
| 与 Mirage 职责重叠/漂移 | 维护成本 | 明确边界：面板只管运行时与核心配置；订阅→mihomo 仍由 Mirage 负责 |

**备选技术路线**：若团队希望更快出活，可用 SvelteKit/纯 Svelte 替代 SolidJS（包体相近、生态组件略少）；不建议回到 Nuxt/Vue+ECharts（包体/内存教训）。

---

## 10. 决策与结论（2026-12-14 已确认；历史决策记录）

1. **仓库形态** ✅ **并入 Mirage 仓库**（用户确认 2026-12-14），作为统一项目的新子命令/子包；不新建 mirage-panel 仓库。
2. **"重写该项目"的范围** ✅ **Mirage 一起重构**为「面板 + 同步器」统一项目（design D12）。
3. **Xray 接入形态** ✅ **直连 xray-core**（gRPC + 配置文件校验/应用/重启；design D16），3x-ui API 适配留到 v0.2 之后。
4. **部署目标**：v0.1 先 VPS（Debian 12 arm64 / systemd）；路由器/NAS/容器镜像留到 v0.3，内存经 P7 调优后再评估。
5. **认证**：默认**单管理员**；只读账号作为 P6 可选项。
6. **双核形态**：默认**单核（mihomo）在线**；P4 决定是否允许 mihomo+Xray 同时管理（面板支持"资产切换"）。
7. **视觉偏好**：偏**运维控制台（信息密度高）**；默认中文，P5 做中英双语；明/暗/跟随系统。

**决策落地状态（2026-12-15 核对）**：1–3 已落地（仓库并入、统一重构、Xray 直连）；4 的容器/路由器/NAS 镜像未做；5 的只读账号未做（当前单管理员 + 可选 TOTP）；6 双核并存/`mirage-xray` 变体是否单独发布仍待确认（本机与生产当前只运行 mihomo，Xray 仅可选构建）；7 已按 Kumo 路线落地（P8.5/P10/O2）；3x-ui API 适配未做（后续可选）。

---

## 11. 参考资料

- mihomo RESTful API（官方文档）：https://github.com/MetaCubeX/meta-docs/blob/main/docs/api/index.md
- MetaCubeXD（Nuxt 3 monorepo）：https://github.com/MetaCubeX/metacubexd
- Zashboard（Vue 3 + ECharts + three.js）：https://github.com/Zephyruso/zashboard
- 面板对比（体积/内存数据）：https://2clash.com.cn/clash-dashboard-comparison/
- Xray API 接口（gRPC / 服务列表）：https://xtls.github.io/en/config/api.html
- Xray 统计口径：https://xtls.github.io/en/config/stats.html
- Xray API 示例（HandlerService/AddInbound 等）：https://github.com/XTLS/Xray-API-documents
- 3x-ui API（v3，scoped token）：https://docs.sanaei.dev/docs/reference/api/server
- uPlot（~50KB、内存友好时序图）：https://github.com/leeoniya/uPlot
- SolidJS 体积对比案例（同规格 8.33 KB gzip）：https://github.com/sen-ltd/portfolio-app-solid
- 《Svelte vs Vue vs SolidJS: Bundle Size & DX》2026：https://arc.dev/employer-blog/svelte-vs-vue-vs-solidjs/
- SSE vs WebSocket 服务端内存对比：https://vercel.com/docs/vercel-functions/websockets-vs-server-sent-events （及 SSE 2–4 KB/conn 参考）
- 列表虚拟化原理与代价：https://github.com/ualiyou/frontend-engineering/blob/main/docs/03-application-architecture/data-server-state/list-virtualization.md

---

### 附：本机实测数据（2026-12-10，历史取证）

```
mihomo v1.19.34 RSS: 43,408 KB (VSZ 1,402,008 KB)
当前 MetaCubeXD UI 目录: 8.2 MB
UI 内 JS+CSS gzip 合计: 2,000,976 B
mihomo /traffic: HTTP 流，1 行/秒 {up,down,upTotal,downTotal}
mihomo /memory: HTTP 流，1 行/秒 {inuse,oslimit}
mihomo /connections?interval=500: HTTP 流快照；单次 GET 也可
mihomo /logs: GET/WS，?level=&format=structured；info 级别下 3s 内无推送（取决于日志）
Xray: 本机未安装（P4 用容器/沙盒验证）
```
---

## 12. 落地对照（2026-12-15 补充）

| 提案/草案 | 实际落地与差异 |
|---|---|
| 并入 Mirage 仓库、统一项目 | ✅ 单仓库、单二进制两种角色：\`mirage serve\` + \`mirage sync\`；D12/D16 见 [design.md](design.md) |
| SolidJS + Vite + uPlot、无运行时依赖 | ✅ 当前预算 JS gzip 75.0KB / CSS gzip 12.6KB（上限 120/15）；vitest 7 文件 33 用例 |
| Core Adapter 统一接口 | ✅ \`internal/panel/core\` + mihomo / mock / xray 适配；xray 仅 \`-tags xray\` 构建 |
| SSE 单例上游流 + 发布端一次序列化 | ✅ P7 修复并保留；\`connections\` 仍发完整 JSON 对象 \`{"connections":[...]}\`，**未采用**草案的紧凑数组/增量 diff 广播 |
| 服务端连接上限 2000 / 增量广播 | 未实现该上限：支持 5000 连接 mock 压测（约 1.78MB 快照，前端虚拟化 + 慢客户端丢旧帧）；预算实测 RSS 23.6MB@5k |
| Xray inbound/user 热管理（HandlerService） | 未实现；当前为 gRPC 统计 + 配置安全下发/重启/回滚；无连接/代理/规则/日志/DNS（501 降级） |
| Xray 连接视图（access log tail，实验） | 未实现（后续可选） |
| 配置表单 + 原文双模式 | 实际：运行时设置表单（mihomo，P8.6）+ 原文 YAML/JSON 编辑 + 校验/diff/安全下发（P3；Xray P8.7）；未做通用 YAML 表单生成器 |
| 3x-ui API 适配（v1.2） | 未实现（后续可选） |
| 多用户/只读角色、审计轮转 | 未实现：单管理员 + 可选 TOTP；审计为环形 200 + actions.jsonl，无轮转/远程汇聚 |
| 24h soak、浏览器堆@5000、Debian 12 arm64 真机 | 仍待目标机/用户环境回填（未完成）；2026-12-15 有开发机 5k 压测与沙箱 E2E，见 [perf-report.md](perf-report.md) |
| 发布版本 | v0.2.0（2026-12-14）、v0.2.1、v0.2.2 已发布；v0.3.0 为发布候选（tag 待确认）；未发布 v1.0 |

相关记录：[design.md](design.md) §16 · [plan.md](plan.md) §11 · [panel-ui.md](panel-ui.md) · [panel-parity.md](panel-parity.md) · [optimization-roadmap.md](optimization-roadmap.md) · [kumo-reference.md](kumo-reference.md) · [screenshots/README.md](screenshots/README.md)

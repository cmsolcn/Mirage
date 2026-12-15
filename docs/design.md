# Mirage 设计方案（同步器 + 面板 v0.3）

> 状态：**2026-12-15 第五轮收口** · 同步器（v0.1 规范冻结）+ 面板 v0.3（P0–P14、O1–O5 全部完成）+ 第一/二轮（D17 通用订阅格式、D18 简化部署、Kumo 图表、本机真机验收）+ 第三轮 UI v3 + 第四轮（表单/单节点/代理页、内核内存说明、一条命令安装/彻底卸载）+ **第五轮**（生产迁移自包含 `/home/Mirage`、README 精简/文档清理、installer 新布局、面板额外节点自动应用、总览 v3.2 精简与快捷切换）· 最新正式 tag **v0.2.2**；**v0.3.0 候选 tag 待用户确认** · **代码 HEAD 与生产 = `5159466`（`mirage 0.3.4-dev`，built 2026-12-15T08:52:19Z = 16:52 +08，2026-12-15 16:52 部署于 `/home/Mirage`）** · 文档提交由 lead 随后收口（docs-only）· 最后更新 2026-12-15
>
> 阶段二决策与架构见 **§16**（决策 D12–D18；D17 通用格式、D18 简化部署与安装/卸载）；v0.1 行为规范（§1–§15）继续有效，冲突处以 §16 与 D12–D18 为准。
> **2026-12-15 第五轮记录见 §16.20.10（当前）**；§16.20.9 为第四轮、§16.20.8 为第三轮、§16.20.1–§16.20.7 为第二轮（历史）；**§16.19 为第一轮收尾（历史：旧 `/home/Mirage` www/nginx 布局、`ec5e061`/`c022916`、上游证书事件；该旧布局及归档已清理）**；TLS 证书分类见 **§7.2**（由提交 `cb4bc6c` 落地）。
>
> 本文档是本项目的**架构与行为事实来源（source of truth）**。代码与本文冲突时，先改本文、再改代码；
> 任何对 CLI、退出码、配置模型、同步顺序的改动都必须同步更新本文与 [CHANGELOG](../CHANGELOG.md)。
>
> 相关文档：[面板 UI 规范](panel-ui.md) · [截图索引](screenshots/README.md) · [运维手册](ops-runbook.md) · [运行时架构](runtime-architecture.md) · [性能报告](perf-report.md) · [安全/TOTP](security-totp.md) · [AGENTS.md](../AGENTS.md) · [项目 README](../README.md) · [CHANGELOG](../CHANGELOG.md)

---

## 1. 问题定义

### 1.1 背景

典型自建场景由两个成熟件组成：

- **3x-ui**：远端节点面板。负责 inbound/client、流量统计、订阅输出（原生支持 Clash/Mihomo 订阅，见 `subClashEnable` / `subClashPath`）。
- **mihomo**：本机内核。负责 TUN 接管、DNS、分流规则、`external-controller` API，以及 metacubexd 之类的静态面板。

两者各自完整，中间却缺一层：**把订阅内容安全地变成"本机可加载的配置"并下发**。
手工维护 `config.yaml` 的常见后果：节点换名/换端口后失效、Reality 字段缺失导致连不上、改配置重启内核时配错把网络打崩。

### 1.2 定位

v0.1 的 Mirage 是「3x-ui 订阅 → mihomo 本地配置」的安全编排器（sync 器），不是订阅转换器。

它以 **oneshot CLI**（`mirage sync`）运行，由 systemd timer 周期性触发，
完整流水线固定为：**拉取 → 合并覆盖层 → 打补丁 → 本地校验 → 内核校验 → 原子写入 → 热重载 → 探测 → 失败回滚**。

**2026-12-14 起（阶段二）**：Mirage 重构为「**面板 + 同步器**」统一项目（用户确认并入本仓库）——
新增常驻子命令 `mirage serve` 提供自研 mihomo / Xray 管理面板；sync 路径与全部安全不变量保持不变。
架构、决策与路线图见 **§16**（D12–D16 取代原 D5 与阶段一非目标 N1、N4 中关于"不做面板/daemon"的部分）。

**2026-12-15 第一轮收尾（历史）**：面板 v0.3 的 P0–P14 与 O1–O5 全部完成；旧生产 `/home/Mirage` 升级并验证为 `0.3.4-dev`（commit `ec5e061`，收尾提交至 `c022916`）；该布局与记录已归档（§16.19）。

**2026-12-15 第二轮（历史）**：完成 D17 通用订阅/节点格式、D18 简化部署（原生 HTTPS + 内置调度 + 两服务 + 一条命令安装）、Kumo 风格图表/布局、本机真机验收；生产迁移到标准布局，曾运行 `mirage 0.3.4-dev`（commit `3c439d8`，built 2026-12-15T05:05:28Z）；旧 `/home/Mirage` 停用归档（§16.20.1–§16.20.7）。

**2026-12-15 第三轮（历史）**：完成 UI v3（Cloudflare 风格左侧分组导航/顶栏面包屑/⌘K 命令面板/移动抽屉、代理/订阅/规则增强）、浏览器 JS 堆减负（5000 连接总览 4137→2154KiB 等）与面板 RSS 修复（登录后 `debug.FreeOSMemory`，15–17MB）；生产 14:51 重部署 `b543ef6`；19 张截图重拍（§16.20.8）。

**2026-12-15 第四轮（历史）**：修复 Dialog 逐字输入失焦与单节点/节点 URI 添加；代理页按内核分组 `all` 重构（隐藏内置伪节点/GLOBAL、当前分组/节点切换/自动组只读解析）；澄清 mihomo 内核内存并把总览改为「内核内存」；`install.sh` 支持一条命令安装与彻底卸载；生产 15:56 重部署 `d5a1d23` 并完成 CDP/安装卸载隔离复核（§16.20.9）。

**2026-12-15 第五轮（当前）**：生产迁移为自包含 `/home/Mirage`（旧 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 www/nginx 归档与 `/root` 旧备份清理）；`8c9900b` installer/units 新布局；`11e2394` 面板额外节点自动应用到内核（`source.extra_proxies_file`）；`5159466` 总览 v3.2（流量图缩小、移除内核内存趋势图/内存 SSE、新增快捷切换卡、订阅变更自动同步）；README 精简与文档 25→10 MD；16:52 部署 `5159466` 并完成生产 E2E/CDP 复核（7 真实节点、PROXY all=9/自动 all=7、模式/节点快捷切换、console 0/溢出 0；§16.20.10）。v0.3.0 为发布候选（`v0.2.2` 仍是最新正式 tag，`v0.3.0` tag 待用户确认）；Debian 12 arm64 VPS/TUN、24h soak 与浏览器 JS 堆@5000 目标机复测仍待用户环境回填（§14、§16.20.10）。

### 1.3 能力边界（哪些不做）

| 能力 | 现成方案 | Mirage 的态度 |
|---|---|---|
| 3x-ui 节点 → Mihomo YAML | 3x-ui 原生 Clash 订阅输出（完整 profile） | **不重写转换器**，直接消费其输出 |
| 节点切换 / 延迟测速 / 连接列表 / 日志 | mihomo `external-controller`；metacubexd / zashboard 等社区面板 | **阶段二自研**：`mirage serve` 内置面板（§16），不再依赖 metacubexd |
| 静态面板托管 | mihomo `external-ui: ./ui` | 阶段二：面板静态资源由 `mirage serve` 内嵌为单二进制资源 |
| 热重载不断连 | `PUT /configs?force=true`（POC-3 已复核，见 §12） | 内核自带 |
| **订阅拉取、覆盖层合并、按节点打补丁、校验、原子下发、失败回滚** | **没有现成方案** | ✅ **Mirage 的全部价值** |
| 订阅档案 / 内置订阅输出 / 备份恢复 | 3x-ui 或外部工具 | 阶段二自研（P9/P11/P12），输出可回灌 `sources.yaml`；**仍不替代 sync 安全下发** |

结论：v0.1 只做最后一行的编排层，其余能力复用上游；阶段二在编排层之上新增自研面板（消费 mihomo/Xray 官方 API，不重写协议栈）。

---

## 2. 目标与非目标

### 2.1 v0.1 目标（可验收）

| ID | 目标 | 验收口径 |
|---|---|---|
| G1 | 一条命令完成同步 | `mirage sync` 从订阅生成 live 配置（默认 `/home/Mirage/mihomo/config.yaml`）并热重载，退出码语义见 §13 |
| G2 | 失败不炸线 | 任一步失败时线上配置保持原样或回滚到 `last-good`；未经校验的配置绝不落到 live 路径 |
| G3 | Reality 适配 | patch 规则引擎可按名称/协议/端口等匹配节点并注入字段（至少覆盖 MLKEM、servername、flow、udp 四类，POC-2 已回填） |
| G4 | sync 路径零常驻 | `mirage sync/init/status/rollback` 仍为 oneshot，不监听端口、不建数据库；常驻仅由阶段二 `mirage serve` 承担（D12） |
| G5 | 开箱交付 | `init` 模板 + systemd unit + `install.sh`，按文档安装后 timer 自动工作 |
| G6 | 可诊断 | `mirage status` / 状态文件 / journald 日志能定位"上次为什么失败、当前用的哪份配置、是否待重载" |

**阶段二（统一面板）目标**（P 系列里程碑，验收见 §16.7 与 [CHANGELOG](../CHANGELOG.md)）：

| ID | 目标 | 验收口径 |
|---|---|---|
| G7 | 单二进制统一交付 | `mirage serve` 内嵌前端资源，无外部 UI 文件依赖；`mirage sync` 行为与退出码不变 |
| G8 | mihomo 面板 | 总览/流量/连接/代理/规则/日志/配置/订阅/设置；关连接、代理切换、测速、provider 更新；配置编辑走校验→应用→回滚 |
| G9 | Xray 面板 | gRPC 统计（inbound/outbound/user）、配置查看/校验/应用/重启；无连接 API 时明确降级；xray 能力仅在 xray build tag 构建中编译 |
| G10 | 低内存与体积预算 | 首屏 JS gzip ≤120KB；CSS gzip ≤15KB；浏览器堆 ≤25MB@500 连接；后端 RSS ≤80MB@5k 连接；24h soak 无泄漏（§16.4） |

> 验收状态（2026-12-15）：G1–G9 已通过单测、沙箱 E2E/真实内核与生产验证；G10 的体积、5k 压测与浏览器堆预算已达标，**24h soak 与浏览器堆@5000 复测仍待用户环境**（§14、§16.19）。

### 2.2 非目标

- ~~N1 不做 Web UI / 前端（面板用 metacubexd，mihomo 托管）~~ → **2026-12-14 由 G7/D12 取代**：阶段二自研面板并入 Mirage；仍不重写协议栈、不接管节点协议生成。
- N2 不做通用订阅转换器（不引入 subconverter / Sub-Store / cuttle）。
- N3 v0.1 不做多面板/多 client 编排（API 模式见 v0.2+）。
- ~~N4 不做 daemon、不监听端口、不实现控制协议~~ → **2026-12-14 由 D12 取代**：sync 子命令仍零常驻；新增 `mirage serve` 常驻面板进程（仅本机管理面，见 §16）。
- N5 不接管系统路由（不写 iptables/nftables；流量交给 mihomo TUN）。
- N6 v0.1 仅支持 Linux + systemd（amd64 / arm64）；不支持 Windows / macOS。
- N7 不自动下载 mihomo 内核或 UI 包（安装文档提示；阶段二内嵌自研 UI，不再下载第三方 UI）。
- N8 不管理 3x-ui 侧（节点增删、用户管理属于 3x-ui 面板职责）——阶段二同样不接管 3x-ui。
- N9 阶段二不把面板做成多租户/计费/流量售卖系统（默认单管理员，按需少量只读账号尚未实现）。
- N10 阶段二不重写 mihomo/Xray 协议栈与订阅转换器，只消费官方 API 与配置文件格式。

### 2.3 平台与版本假设

| 项 | 假设 | 状态 |
|---|---|---|
| OS | Linux + systemd；目标 VPS **Debian 12 arm64**（用户确认 2026-12-04）；开发/现有生产实例为 Debian 13 系 amd64 | ✅ 已确认；arm64 真机验收待回填 |
| 架构 | linux/amd64、linux/arm64 | ✅ 两种架构静态/交叉构建均通过；2026-12-15 生产为 linux/amd64 |
| Go | **1.24+**（开发机 go1.24.4；CI 使用 1.24） | ✅ 已确认 |
| mihomo | **v1.19.34**（POC-3 实测；2026-12-15 生产同为 v1.19.34） | ✅ 已确认 |
| 3x-ui | 订阅路径 `/mihomo/<sub-id>`；POC-1 面板未回显版本号，具体版本仍待确认 | ✅ 路径已确认；版本未回显 |
| Xray（可选） | 沙盒实测 Xray-core v26.11.9；仅 xray build tag 构建启用 | ✅ 沙盒验证；生产未启用 |

---

## 3. 术语

| 术语 | 定义 |
|---|---|
| **subscription（订阅）** | 3x-ui 输出的 Mihomo profile，Mirage 的**底座配置**（base） |
| **base** | 订阅解析后的 YAML 配置树（`map[string]any`），协议字段全部原样保留 |
| **overlay（覆盖层）** | 用户手写的 Mihomo 配置片段（TUN/DNS/控制器/分组/规则等），由 Mirage 深合并到 base |
| **patch（补丁）** | 对**已合并配置中的每个 proxy** 按规则注入/修改/删除字段，用于协议级修正 |
| **candidate** | 拉取+合并+补丁+规范化之后、尚未落盘的候选配置（字节序列） |
| **live config** | mihomo 实际加载的配置路径（标准布局默认 `/home/Mirage/mihomo/config.yaml`；生产布局为 `/home/Mirage/mihomo/config.yaml`，见 §6.1） |
| **last-good** | 最近一次**通过内核校验且热重载成功**的配置备份，回滚依据 |
| **reload** | 通过 controller API 让运行中的 mihomo 换配置；不是重启进程 |
| **probe** | 重载后的验证：controller 健康检查 +（可选）经代理的连通性探测 |
| **no-op** | 候选配置与上次成功配置内容一致且无需重载时，跳过写入与重载 |
| **panel / serve** | 阶段二常驻面板进程（`mirage serve`），HTTP/SSE + 内嵌前端；与 sync 为两个独立进程（D12） |
| **profile（订阅档案）** | 面板内管理的订阅/手动节点快照（P9），与 sync 输入层 `sources.yaml` 解耦 |
| **O 系列** | v0.2.2 之后的面板能力补齐与交互优化（P9–P14、O1–O5），v0.3.0 发布候选内容 |

---

## 4. 架构

### 4.1 部署视图（当前：同步器 + 面板 + 内核；D18 两服务拓扑见 §16.2 与 [runtime-architecture.md](runtime-architecture.md)）

```
┌─ 订阅来源（远端或内联）───────────────────────────┐
│  HTTP 订阅：Clash YAML / Xray base64 URI / 明文 URI │
│  或 source.nodes / 单节点 URI（跳过 HTTP 拉取）    │
└───────────────────────┬───────────────────────────┘
                        │ ① HTTP 拉取（超时/重试/脱敏日志）
┌───────────────────────▼───────────────────────────┐
│  mirage（oneshot，单静态二进制）                   │
│  ② merge overlay ③ patch ④ 本地校验               │
│  ⑤ mihomo -t ⑥ 原子写 ⑦ PUT /configs             │
│  ⑧ 探测 ⑨ 失败回滚                                │
└───────────────────────┬───────────────────────────┘
                        │ ⑦ 热重载（localhost API）
┌───────────────────────▼───────────────────────────┐
│  mihomo（systemd 常驻，TUN）                       │
│  ├─ 127.0.0.1:9090 external-controller（示例）     │
│  ├─ /home/Mirage/mihomo/ui → 可选第三方静态页（非必需）     │
│  └─ /home/Mirage/mihomo/config.yaml（live config）         │
└───────────────────────────────────────────────────┘
```

> **当前部署（D18；第五轮迁移后生产 = `/home/Mirage` 自包含布局）**：只有两个常驻服务——`mirage-kernel.service`（mihomo，带 `ExecStartPre` 预同步）与 `mirage-panel.service`（`mirage serve --panel-config /home/Mirage/config/panel.yaml`，原生 HTTPS 直接对外，默认 `0.0.0.0:8443`）；定时同步由面板内置调度 `sync.auto_interval`（默认 30m）负责，不再需要 nginx 反代或 `mirage-sync.timer`。**同步流水线不依赖面板**；sync-only 安装仍使用 `mirage-sync.service/.timer`。旧 `/home/Mirage` www/nginx/timer 归档与 `/opt/mirage` 等标准布局目录均已清理（§6.1）；`mirage serve` 单独使用时默认仍仅监听 `127.0.0.1:8081`。

### 4.2 进程模型与启动时序

| 单元 | 类型 | 职责 |
|---|---|---|
| `mirage-kernel.service`（D18 标准模板，替代已删除的 `deploy/mihomo.service.example`） | `Type=simple`，常驻 | `ExecStartPre=/home/Mirage/bin/mirage sync --no-reload` → `/home/Mirage/bin/mihomo -d /home/Mirage/mihomo`；root + `CAP_NET_ADMIN/RAW/BIND`，`DeviceAllow=/dev/net/tun`；`ProtectSystem=strict` + 只读 `/home/Mirage/config` + 可写 `/home/Mirage/mihomo`/`/home/Mirage/state` |
| `mirage-panel.service` | `Type=simple`，常驻 | `/home/Mirage/bin/mirage serve`（读取 `/home/Mirage/config/panel.yaml`，0600）；`After/Wants=mirage-kernel.service`；原生 HTTPS 直接对外（默认 `0.0.0.0:8443`）或仅 loopback；内置定时同步由 `sync.auto_interval` 启动；不直接写 live（面板配置下发走 D15） |
| `mirage-sync.service` + `mirage-sync.timer` | oneshot + timer | **仅 sync-only 安装使用**（`install.sh` 不带 `--panel`）：`SuccessExitStatus=0 75`；`OnBootSec=45s`、`OnUnitActiveSec=30min`、`Persistent=true`。面板部署模式不安装/启用，安装脚本会停用并移除旧 timer |
| 旧 TLS 反代（`mirage-dashboard.service`，nginx） | 历史 | **已随 D18 退役并清理**：原生 HTTPS 替代；旧 unit/nginx 配置/证书已随旧归档删除（迁移快照在 `/home/Mirage/backup/`） |

时序（面板部署，D18）：

1. **开机**：`mirage-kernel` 的 `ExecStartPre` 跑一次 `mirage sync --no-reload`（live 已存在时上游/面板不可达保留旧配置并退出 0，见 §7.3）→ `mihomo` 启动加载 live config；`mirage-panel` 在其后启动。
2. **每 30 分钟**：面板内置调度（`sync.auto_interval`）触发固定 argv 的 `mirage sync` 子进程，走完整流水线；与手动触发/上一轮并发时跳过（`ErrBusy`）；无变化则 no-op。**首次触发在 interval 之后**。
3. **失败**：已验证的候选才替换；替换后重载/探测失败则回滚 `last-good` 并再次重载（与旧 timer 模式共用同一条 sync 流水线）。
4. **面板**：独立常驻；只读上游内核流、按需读取 `state.json` 展示同步状态，并可配置固定 argv 手动触发一次 sync（O1）。面板不可用不影响内核，但面板部署模式下内置调度随面板停止（需要无面板的定时同步时用 sync-only 安装）。

**为什么不是 daemon（sync 侧）**：3x-ui 没有 webhook，常驻只能轮询；而 daemon 会引入控制面、内存泄漏、崩溃自愈、升级不中断等一整套故障面，收益为零。oneshot + timer 是此场景的最小正确解（决策 D5）。面板进程由 D12 引入，与 sync 解耦。

### 4.3 组件与职责

| 组件 | 职责 | 规划包 |
|---|---|---|
| CLI | 子命令/参数解析、退出码、人类可读输出 | `internal/cli` |
| 编排器 | 串起流水线、失败策略、状态提交 | `internal/app` |
| 输入加载 | `sources.yaml` / `overlay.yaml` / `patches.yaml` 严格解析与校验 | `internal/config` |
| 拉取 | HTTP GET 订阅、超时重试、响应头元数据、错误分类（含 TLS 证书细分）、URL 脱敏 | `internal/fetch` |
| 订阅规范化（D17） | 识别 Clash YAML（原字节透传）/ base64 URI 列表 / 明文 URI 列表或单 URI；URI→mihomo proxies；确定性命名/去重；错误脱敏；`source.nodes` 合并追加 | `internal/subconv` |
| 合并 | base ⊕ overlay 深合并、特殊指令（prepend/append）、默认分组生成 | `internal/merge` |
| 补丁 | patch 规则匹配与字段注入/删除 | `internal/patch` |
| 校验 | 本地结构检查 + 调用 `mihomo -t` 内核校验 | `internal/validate` |
| 下发 | 原子写、controller 热重载、探测、回滚 | `internal/deploy` |
| 状态 | `state.json` 读写、文件锁、幂等判定 | `internal/state` |
| 基础设施 | 原子文件操作、日志与脱敏、版本常量 | `internal/fsutil`、`internal/log`、`internal/version` |
| 面板（阶段二） | `serve`、HTTP/SSE、auth、configstore、profiles、syncview、audit、adapters、内嵌前端 | `internal/panel/**`、`internal/cli`（见 §16.3） |

**依赖方向（D17 更新）**：

```
cmd/mirage → internal/cli → internal/app → {config, fetch, subconv, merge, patch, validate, deploy, state} → internal/model
                       ↘ internal/panel → {server, hub, core, adapters, configstore, profiles, syncview, audit, panelcfg, mock, webui} → internal/model
                                                ↘ internal/fsutil · internal/log · internal/version
```

- 功能包之间不互相依赖；共享类型放 `internal/model`。`internal/subconv` 只依赖标准库与 `gopkg.in/yaml.v3`，被 `internal/config`（校验）、`internal/app`（同步规范化）与 `internal/panel/profiles`（面板写路径）调用；`model` 不依赖 `subconv`（`NodeURIList` 自带严格解码）。
- 所有需要"外部副作用"的能力（HTTP、执行内核、文件写）通过小接口注入，便于单测与 E2E 用假实现替换。
- 阶段二：`cli → panel → {server, hub, core, adapters, configstore, profiles, syncview, audit, panelcfg, mock, webui} → model`；同步流水线不得反向依赖面板。

### 4.4 主流水线（概览）

```
sources.yaml ─┐
overlay.yaml ─┼→ 0. 加载并校验输入
patches.yaml ─┘        │
                       ├→ 1. 拉取订阅（HTTP）────────── 失败 → 不触碰 live，见 §7 失败矩阵
                       ├→ 2. 解析并做上游健全性检查
                       ├→ 3. 合并 overlay（含默认分组生成）
                       ├→ 4. 应用 patches
                       ├→ 5. 本地校验 + 规范化渲染 → candidate
                       ├→ 6. 幂等判定（hash 相同且无 pending → no-op 退出 0）
                       ├→ 7. 临时文件写入 + mihomo -t 内核校验 ── 失败 → 保留 live，退出 78
                       ├→ 8. 原子 rename 替换 live config
                       ├→ 9. PUT /configs?force=true 热重载 ── 失败 → 回滚 last-good + 重载
                       ├→ 10. 探测（controller；可选连通性）
                       └→ 11. 成功：更新 last-good 与 state
```

**不变量（G2）**：

> live config 要么保持原样，要么是一份已通过 `mihomo -t` 的候选；
> 内存中运行的配置在重载失败后要么保持原样，要么被明确回滚到 `last-good`。
> 任何路径都不允许把"未校验的字节"写到 live 路径。

面板配置下发（D15/§16.5）复用同一不变量：校验 → 备份 → 原子写 → 重载/重启 → 探测 → 失败回滚。

---

## 5. 关键决策

> 格式：**决策 / 理由 / 被否方案 / 验证方式**。变更决策必须更新本节并在提交信息中注明。

### D1｜节点源：订阅 URL 优先，面板 API 兜底
- **决策**：v0.1 只消费 3x-ui 的 Clash/Mihomo 订阅输出（`/mihomo/<sub-id>`），它本身就是完整 profile；同时读取响应头 `Profile-Update-Interval`（小时）与 `Subscription-Userinfo` 作为元数据。阶段二订阅档案（P11）同样解析这两个头，其中 `Profile-Update-Interval` 于 2026-12-15 起落库为 `interval_hours`（§16.12.1）。
- **理由**：协议字段由上游生成器维护，Mirage 不必追 3x-ui 的 inbound 字段演进（XHTTP、MLKEM、AmneziaWG…）；HTTP 拉取是最小依赖。
- **被否**：直接调 `/panel/api/inbounds/list`（Bearer token）自己拼 YAML —— 字段追不完，且需要解析 3x-ui 内部结构；v0.2 可作为"按 inbound/client 精细编排"的补充。
- **验证**：POC-1（§12.2）。

### D2｜配置合成：覆盖层 merge，不做协议转换
- **决策**：`final = deep_merge(subscription_base, overlay)`，协议部分完全跟随订阅输出；Mirage 只维护自己关心的配置项（TUN/DNS/控制器/分组/规则）与按节点补丁。
- **理由**：这是整个设计最重要的取舍。自己拼协议 = 永远追着上游字段演进跑；merge 让新协议字段天然透传。
- **被否**：从订阅重建整份配置（丢字段、易漂移）；用 `proxy-providers` 完全替代本地合并（**无法逐节点 patch**，见 D8 与附录 A）。
- **验证**：golden 测试覆盖深合并语义；POC-1 对比原始输出与合并结果。

### D3｜更新协议：校验 → 原子写 → 热重载 → 探测 → 回滚
- **决策**：固定顺序，不得省略或调换：`mihomo -t` 通过 → 同目录临时文件 → `rename()` 原子替换 → `PUT /configs?force=true` → `GET /version`（+ 可选连通性探测）→ 失败则恢复 `last-good` 并重载。
- **理由**：配置坏掉不能把线上打崩，这是本工具存在的主要理由；顺序保证任何单点失败都停在"已知可用"状态。
- **被否**：先重载再校验（内核可能拒绝并保持旧配置，但无法区分部分失败）；直接覆盖再重启（断流 + 无回滚）。
- **验证**：E2E 用假 controller 覆盖每一步失败注入（M6）；面板 configstore 用同一模式覆盖（§16.5）。

### D4｜流量接管：TUN + capabilities，不碰 iptables
- **决策**：mihomo 配置 `tun: {enable: true, stack: system, auto-route: true, auto-detect-interface: true, dns-hijack: ["any:53"]}`；systemd 只给 `CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`，不 root 运行。
- **理由**：TUN 是内核原生能力，无需维护 iptables 规则和回滚脚本（NixOS 的 mihomo 模块同样只加 `CAP_NET_ADMIN`）。
- **被否**：iptables/nftables REDIRECT（规则多、易残留、IPv6/DNS 处理复杂）。
- **验证**：POC-5（目标机 TUN 冒烟）；截至 2026-12-15 仍待 Debian 12 arm64 真机回填（§12.5、§14）。
- **2026-12-15 第二轮补充（D18）**：生产部署默认 `--no-tun`（TUN 关闭），本机真机验收也在 TUN 关闭下执行；TUN 仍是可选能力，由 `overlay.yaml` `tun.enable` 与内核 unit 的 capabilities/DeviceAllow 决定，不因默认关闭而删除。

### D5｜进程模型：sync 不常驻
> **2026-12-14 由 D12 取代（仅针对阶段二面板）**：`sync/init/status/rollback` 仍保持 oneshot；新增 `mirage serve` 常驻面板。
- **决策**：`mirage` 的同步路径只有 oneshot 用法；调度交给 systemd timer（默认 30 分钟，预留自适应）。
- **理由**：3x-ui 无 webhook；轮询一次进程起停成本可忽略；daemon 只会增加故障面。
- **被否**：常驻 daemon（内存/控制面/自愈/升级复杂度）；cron（systemd 的 `Persistent`、日志、沙箱更好）。
- **验证**：M7 起在真实 systemd 环境跑通 boot + timer；旧生产 2026-12-15 曾以四服务 active（已归档）。
- **2026-12-15 第二轮补充（D18）**：面板部署模式下定时同步改由 `mirage serve` 内置调度（`sync.auto_interval`）负责，不再安装 `mirage-sync.timer`；sync-only 安装继续使用 systemd timer。

### D6｜凭证与最小暴露
- **决策**：视 sub-id 为密码。`/home/Mirage/config` 目录 0700、`sources.yaml` 0600；live config 含节点凭证，属主 `root:mihomo`、0640；controller 只绑 `127.0.0.1` 并设置随机 `secret`；日志与状态文件对 sub-id/secret 脱敏。
- **理由**：订阅默认裸 HTTP 明文、sub-id 即凭据；配置泄露等于节点泄露。
- **被否**：把订阅地址写进 systemd 命令行（`ps` 可见）；把配置设成 0644。
- **验证**：M6 的脱敏单测 + 发布前 `ps`/`journalctl`/`state.json` 人工检查；2026-12-15 生产检查未发现凭据进入日志/命令行。

### D7｜依赖策略：标准库优先，白名单依赖
- **决策**：Go + 标准库；CLI 用 `flag` 手写子命令；HTTP、JSON、日志（`log/slog`）、文件操作全部标准库；v0.1 唯一第三方依赖为 `gopkg.in/yaml.v3`。
- **阶段二增补（AGENTS.md 红线 6）**：`golang.org/x/crypto`（argon2id，P6）；`google.golang.org/grpc` + `google.golang.org/protobuf`（仅 xray build tag，P4）；前端依赖由 `web/package-lock.json` 锁定并纳入预算门禁。
- **理由**：单静态二进制（`CGO_ENABLED=0`）、可审计、无供应链膨胀、便于 GitHub 发布。
- **被否**：cobra/viper（重、隐式全局配置）；subconverter 类外部二进制（多一跳依赖且照样丢 Reality 字段）；依赖 xray-core Go 模块（GPL + 依赖面过大，P4 改为手写最小 wire-compatible proto）。
- **验证**：`go.mod` 白名单审查；默认构建不含 Xray 依赖；体积/预算门禁。

### D8｜合并语义：深合并 + 数组替换 + 显式 prepend/append 指令
- **决策**：
  - map 递归深合并，overlay 的标量覆盖 base；
  - **数组默认整体替换**（可预测优先）；
  - 需要追加时使用 overlay 顶部的显式指令：`prepend-rules` / `append-rules` / `prepend-proxies` / `append-proxies` / `prepend-proxy-groups` / `append-proxy-groups`；
  - `overlay.proxies` 直接写属于错误（必须用指令，避免歧义）；
  - `overlay.proxy-groups` 存在则整体替换 base 的分组。
- **理由**：语义简单可预测；借鉴桌面端 "Merge Profile" 的成熟交互；用户能完全掌控路由，同时不丢订阅节点。
- **被否**：按名称智能合并数组（歧义多、难调试）；纯替换整个文件（overlay 要重复所有配置）。
- **验证**：M3 golden 测试矩阵（map/array/指令/冲突）。

### D9｜默认分组生成（零配置也能跑）
- **决策**：若合并后没有 `proxy-groups`，按节点名单生成：
  - `PROXY`（select）：`[自动, DIRECT, <所有节点>]`
  - `自动`（url-test）：`<所有节点>`，`url=http://www.gstatic.com/generate_204`，`interval=300`，`tolerance=50`
  若最终也没有 `rules`，生成 `[{MATCH, PROXY}]`。
- **理由**：订阅输出的分组可能引用订阅内节点名，用户 overlay 往往不写分组；没有默认分组会出现"节点在但无法选"或规则引用悬空。
- **被否**：强制用户手写分组（首次使用门槛高）；用正则 `include` 动态展开（尚未实现，见 §14）。
- **验证**：M3 单测 + POC 后真实配置目检。

### D10｜幂等：内容未变不写入、不重载
- **决策**：候选配置的 sha256 与 `state.last_config_sha256` 相同、`reload_pending=false`、controller 健康时 → no-op 退出 0；`--force` 可强制重写重载。
- **理由**：30 分钟一次的频繁热重载没有收益，且每次都引入一次"重载失败"的不必要风险；日志也干净。
- **被否**：每次无脑重载（风险/噪声）；仅比较文件 mtime（不可靠）。
- **验证**：M6 单测（含 pending 场景）。

### D11｜输出规范化（deterministic render）
- **决策**：候选配置统一用固定规则渲染：YAML 2 空格缩进、UTF-8、末尾换行、稳定键序（base 相对顺序 + 合并后补充键按稳定顺序），不输出锚点/别名；同一输入两次渲染字节一致。
- **理由**：幂等 hash 依赖确定性；可读 diff 便于人工审查与回滚演练。
- **被否**：直接透传订阅原始字节（无法合并）；随机 map 序（hash 抖动）。
- **验证**：M3/M5 渲染两次比对字节。

### D12｜统一项目与进程模型（2026-12-14，取代 D5 与 N1/N4 中"不做面板/daemon"部分）
- **决策**：面板并入本仓库，交付**单二进制 `mirage`**，多子命令并存：
  - `sync/init/status/rollback/version`：保持 v0.1 oneshot 行为与退出码不变；
  - `serve`：新增常驻面板进程，默认 `127.0.0.1:8081`，HTTP/SSE + 内嵌前端；对外暴露必须经原生 HTTPS（`panel.yaml tls.*`，D18）或 TLS 反代（§11.4）。
  - `serve` 可选 `--pprof`（仅 127.0.0.1:6060，压测/soak 用，默认关闭；生产不启用）；`--mock-core` / `--mock-connections` 仅供开发/演示/压测。
- **理由**：统一交付（一个二进制、一份文档、一套 CI）；面板与同步器共享模型/校验/状态，避免双仓库版本漂移。
- **被否**：独立 `mirage-panel` 仓库（版本漂移）；旁路复制一份 sync 逻辑（重复实现）。
- **验证**：`mirage sync` 现有测试全绿；`serve` 可独立启停，不启动 sync、不触碰 live；2026-12-15 生产升级验证通过。

### D13｜面板技术栈
- **决策**：后端 Go 标准库为主（`net/http` + `embed`）；前端 SolidJS + Vite + uPlot + 自写虚拟列表；不引入 Nuxt/Vue/ECharts/three.js/第三方字体/PWA；Node 仅构建期依赖，`package-lock.json` 锁定并审计。面板前端产物经 `make web-build` 生成到 `internal/panel/webui/dist` 并以 `embed` 内嵌；产物不入库。
- **理由**：包体/内存预算（§16.4）的前提；Solid 细粒度更新适合高频流量/连接表。
- **被否**：fork metacubexd（Nuxt 体量与内存超预算）；React+Vite（同规格包体约为 Solid 的 2–6 倍）。
- **验证**：`make web-check` 把首屏 gzip 体积写入 CI 门禁；2026-12-15 实测 JS 75.0KB / CSS 12.6KB。

### D14｜数据通道与内存策略
- **决策**：面板进程对每个上游内核**只开一条流式连接**（mihomo `/traffic`、`/connections?interval`、`/memory`、`/logs`），由 hub 解析、环形缓冲、**单次序列化**后经 SSE 推给所有客户端；高频数据用定长结构 + 增量 diff；隐藏标签页降频。
- **预算**：首屏 JS gzip ≤120KB、CSS ≤15KB；浏览器 JS 堆 ≤25MB@500 连接；后端 RSS ≤80MB@5k 连接；空闲 CPU ≤1%；24h soak 无泄漏（§16.4/P7）。
- **被否**：每客户端独立轮询内核（连接多时内存/GC 爆炸）；WebSocket（SSE 足够且每连接开销更低）。
- **验证**：P1 起 `/api/v1/events` 只建立一条上游流；P7 压测/soak 门禁；2026-12-15 复测（§16.11/§16.19）。
- **2026-12-15 第三轮补充（UI v3 内存策略，无新决策编号）**：浏览器侧——Overview 不再持有完整连接数组，只消费 `summarizeConnections()` 聚合摘要（协议计数 + Top N 代理）；完整 `connections` 数组仅在 Connections tab 活跃时保留、离开即清空；Logs 仅在 Logs tab 活跃时拉取/保留；Proxies 节点表、Rules 规则表、Subscriptions 节点管理统一固定行高虚拟化（`virtualRange`）；新增纯函数 `web/src/summary.ts`（`summarizeConnections`/`summarizeEgress`/`topRulesByHits`，vitest 4 例）。后端——登录校验的 argon2id 临时约 64MiB 内存在登录处理完成后调用 `debug.FreeOSMemory()` 归还 OS（`b543ef6`；不改变哈希参数/会话/CSRF 语义），避免面板常驻 RSS 因登录瞬时峰值长期偏高。详见 §16.20.8。

### D15｜面板配置安全下发
- **决策**：配置编辑（表单 + 原文双模式）必须依次走：L1 结构校验 → 内核原生校验（mihomo `-t`；Xray `run -test -c`）→ 差异预览 → 同目录原子写 → 重载/重启 → 探测 → 失败自动回滚 last-good；面板不得绕过。
- **实现现状（2026-12-15 核对）**：配置页提供**运行时设置表单**（`PATCH /api/v1/configs/runtime`，只改内核运行态、不落盘、不走 D15、不进 last-good/回滚）与 **live 原文编辑**（`/api/v1/config/*`，严格走 D15）。live 配置的完整结构化表单编辑尚未实现；若后续补充，必须接入同一条安全流水线。
- **理由**：复用 v0.1"失败不炸线"不变量（§8），面板只是编排入口。
- **被否**：面板直接写 live / 跳过内核校验（违反红线）。
- **验证**：P3/P4 故障注入（坏 YAML、重载失败、回滚失败）与 sync 路径同一套模式；2026-12-15 核对回滚/状态码语义见 §16.5。

### D16｜Xray 接入边界
- **决策**：直连 xray-core gRPC：`StatsService`（inbound/outbound/user 流量）、`HandlerService`/`RoutingService` 热操作、配置文件查看/`run -test -c`/应用/重启；无连接列表 API 时连接视图降级为 tag 级聚合，access log tail 标记实验性。可选 3x-ui REST 适配留到 v0.2 之后。
- **依赖**：`google.golang.org/grpc` + `google.golang.org/protobuf` **仅在 xray build tag 下编译**。
- **已定（2026-12-14/15）**：默认构建不含 Xray；`make build-xray` 与发布产物 `mirage-linux-<arch>-xray` 提供 Xray 能力；CI 增加 `go build/vet -tags xray` 与 `go test -tags xray ./...`；单二进制同一时刻只配置一个 `core.kind`（mock/mihomo/xray），不做双核并存。
- **被否**：通过 3x-ui 间接控制（能力受 UI 限制、多一跳、版本耦合）；依赖 xray-core Go 模块。
- **验证**：P4 沙盒 gRPC + 配置校验/应用/回滚（Xray-core v26.11.9）；2026-12-15 xray 标签测试与 CI 补齐（`d1b6afc`）。

### D17｜通用订阅与节点格式（`internal/subconv`；2026-12-15 第二轮）
- **决策**：新增纯 Go 包 `internal/subconv`（标准库 + `gopkg.in/yaml.v3`，**无新依赖**），作为同步器与面板共用的“任意订阅输入 → mihomo Clash YAML”规范化层：
  1. **输入识别**（自动，无需用户声明格式）：
     - **Clash YAML**：顶层含 `proxies` 映射 → **原字节透传**（不重排、不改写，旧行为完全不变）；
     - **base64 URI 列表**：标准 / URL-safe、带/不带 padding、可含换行（兼容 Xray/V2Ray 订阅输出）；
     - **明文 URI 列表或单个节点 URI**（含 BOM/空白/注释行容错）。
  2. **支持协议**：`ss`（legacy `base64(method:pass@host:port)`、SIP002、明文，`obfs-local`/`simple-obfs` 与 `v2ray-plugin`）、`vless`（`tls`/`reality`/`none`；`tcp`/`ws`/`grpc`/`http`/`h2`；`flow`、`sni`、`fp`、`pbk`、`sid`、`spx`、`alpn`、`packetEncoding`）、`vmess`（base64 JSON）、`trojan`、`hysteria2`/`hy2`、`tuic`、`socks5`/`socks`。
  3. **节点命名与确定性**：名称取 fragment（URL 解码）；缺失时按协议/主机/端口生成确定性名称；重名按 `"name 2"`、`"name 3"` 确定性去重，并避开默认分组保留名（`PROXY`、`自动`、`DIRECT` 等）；单次上限 **5000 节点**、输入上限 8MiB；URI 列表输出含 `proxies`、默认分组与 `rules`，同一输入两次输出字节一致（延续 D11）。
  4. **Clash 透传与追加**：Clash YAML 保持原字节；若同时配置 `source.nodes`，则在解析后把 URI 节点追加进 `proxies`（重名去重），不改写既有节点内容。
  5. **配置面**：`sources.yaml` 的 `source.url` 接受 http(s) 订阅地址、**单个节点 URI**（跳过 HTTP 拉取）；新增可选 `source.nodes`（节点 URI 列表，与 url 拉取结果合并追加；无 url 仅 nodes 时跳过 fetch，`Metadata.ReceivedBytes` 为内联文本字节数）；`mirage init --url` 同样接受节点 URI；严格校验（未知字段/类型错误报错），`source.nodes` 错误只报索引/协议/字段名。
  6. **面板写路径**：订阅档案（远程订阅、手动粘贴、节点导入、备份导入）统一经 `subconv.Normalize` 规范化为 Clash YAML 后落库；内置 `/sub/{token}` 输出、节点导出、用量/到期与 `Profile-Update-Interval` 语义保持不变；节点导入仍走冲突/覆盖校验（重名由面板流程处理）。
  7. **失败语义**：HTTP 拉取失败保持 `fetch` 分类（持久 69 / 临时 75），**不因配置了 `source.nodes` 而降级为仅用 nodes**；内容为空、HTML 页面、无法识别、URI 字段非法、超节点/字节上限均包装为 `ErrUpstream` → 退出 **69**，live 不变（失败不炸线）；`ErrNotURIList` 仅用于面板回退到 YAML 节点解析。
  8. **错误与日志脱敏**：规范化错误只含**行号、协议、字段名**（如「第 2 行 vless：sni 字段无效」）；不支持的协议只报 scheme；**绝不回显 URI、UUID、密码、公钥或节点名**；`source.url` 为节点 URI 时配置错误只报协议/字段名，未知 scheme 只报 scheme；`sources.yaml` URL 解析错误不再带原始值；同步 warnings 经既有 `SyncResult.Warnings` 透出。
  9. **`allowInsecure` 语义与安全边界**：`allowInsecure`/`insecure`/`skip-cert-verify` 是**节点自身**的 TLS 校验开关（仅 URI 节点、仅对 mihomo 生效）：`security=tls` 时映射为 `skip-cert-verify: true` 并产生“跳过证书校验、存在中间人风险”警告；`reality` 不使用 CA 校验、`security=none` 未启用 TLS，二者出现该参数时忽略并提示；非法布尔值报错。它与**订阅拉取**的 TLS 校验是两层：Mirage 拉取订阅始终校验证书、不跳过（§7.2），也不因节点配置 `allowInsecure` 改变。生产验收样本未设置 `allowInsecure`。
- **理由**：用户需要任意 Clash YAML / Xray（base64 或明文 URI）/ 可解析节点地址都能作为来源与节点输入；把识别与转换收敛到一个无 I/O 的纯函数包，同步器与面板共用，避免两套解析漂移；Clash 透传保证既有 3x-ui 用户零回归。
- **被否**：继续只支持 3x-ui Clash 订阅（不满足用户需求）；引入 subconverter 外部二进制或第三方解析库（多一跳依赖、供应链/网络/内存面扩大，违背 D7）；把订阅输入重写成整份配置（丢失 Clash 透传语义，过度加工）。
- **验证**：`internal/subconv` 表驱动单测（协议字段/边界/错误脱敏/去重/base64/Clash 透传/allowInsecure）与 fuzz 式异常输入；`internal/config` `source.nodes`/节点 URI 校验；`internal/app` 同步测试（URI/base64/直接节点/source.nodes/失败不炸线）；`internal/panel/profiles` 与 server 集成测试；真实样本（1 旧式 SS + 5 VLESS Reality，6 行 base64）仅本地验证：mihomo v1.19.34 `-t` 通过、6/6 节点 delay 可达（见 §12.5/§16.20）。真实节点信息不入库。

### D18｜简化部署：原生 HTTPS + 内置定时同步 + 两服务（2026-12-15 第二轮）
- **决策**：把“面板对外 + 定时同步”从“nginx 反代 + systemd timer + 面板 loopback HTTP”收敛为单二进制内的原生能力，标准部署只需 **两个常驻服务**：
  1. **原生 HTTPS**：`panel.yaml` 新增 `tls: {cert_file, key_file}`（严格模式：必须成对、绝对路径）；`mirage serve` 启动时加载证书，缺失/不可读/无效 → 配置类错误退出 **78**（不降级为 HTTP）；启用后 `listen` 可直接为 `0.0.0.0:8443`，TLS 1.2+、`ServeTLS` 启用 HTTP/2；启动/停止日志记录 `scheme`；`/ui` 与 `/ui/` 由 server 302 到 `/`（替代 nginx redirect）；`tls.*` 且 `auth.enabled=true` 时**强制** `auth.cookie_secure=true`，否则启动失败。
  2. **内置定时同步**：`panel.yaml` 新增 `sync.auto_interval`（duration；默认 0 关闭；>0 时要求 `sync.run_command` 非空）；`syncview.StartScheduler` 首次在 interval 之后触发、此后每 interval 一次；复用既有固定 argv（绝对路径、不经 shell）、`sync.timeout` 与互斥锁；与手动触发/上一轮定时并发时跳过（`ErrBusy`）、不排队；随 `serve` 的 ctx 取消停止并等待在途同步结束；**定时触发不写 actions 审计、不更新 `last_run`**（`GET /api/v1/sync` 仍只投影最近一次手动触发，语义不变）；日志只记退出码/耗时/错误，不记命令输出。标准安装写入 `auto_interval: 30m`。
  3. **两服务模板**：`deploy/mirage-kernel.service`（替代已删除的 `deploy/mihomo.service.example`；root + `CAP_CHOWN`+`CAP_NET_ADMIN/RAW/BIND`、`DeviceAllow=/dev/net/tun`、`ExecStartPre=/home/Mirage/bin/mirage sync --no-reload`、`ExecStart=/home/Mirage/bin/mihomo -d /home/Mirage/mihomo`、只读 `/home/Mirage/config`、可写 `/home/Mirage/mihomo`/`/home/Mirage/state`；`CAP_CHOWN` 用于 `ExecStartPre` 把 live 属组设为 `mihomo`，见 `3c439d8`）与 `deploy/mirage-panel.service`（`After/Wants=mirage-kernel`、`ExecStart=/home/Mirage/bin/mirage serve`、`Restart=always`）。面板模式不再安装 nginx、`mirage-dashboard.service` 或 `mirage-sync.timer`；`mirage-sync.service/.timer` 仅保留给 sync-only 安装。
  4. **一条命令安装**：`scripts/install.sh` 支持 `--panel --enable --init --url <订阅URL或节点URI> --mihomo-bin <mihomo> --geodata <Country.mmdb> --listen <addr> --tls|--tls-cert/--tls-key --admin-password <pw> --auto-interval 30m --no-tun`：安装二进制/内核/geodata/unit、初始化输入配置、按 overlay 生成 `panel.yaml`（0600）、写用户文件（argon2id 哈希经 stdin，不进入 argv/日志）、启用两个服务并输出面板 URL/用户名/健康检查/同步状态。幂等：不覆盖已有 sources/overlay/patches 与 panel-users（显式 `--admin-password` 可重写，旧文件先备份）；变更 panel.yaml/users 前自动备份；检测到旧 active 实例时显式 restart；`--tls` 自签 10 年（SAN 含主机名、本机 IPv4、`127.0.0.1`、`localhost`，可加 `--tls-san`）或复用/复制已有证书；`--no-auth` 仅允许 loopback，非 loopback 必须 HTTPS；`--uninstall` 删除 units 与二进制软链、保留配置/状态/内核。面板模式会停用并移除旧 `mirage-sync.*` 与 `mirage-dashboard.service`（旧 nginx 配置/证书不删），不触碰 `/home/Mirage`。
  5. **标准布局为唯一运行基线**：`/home/Mirage/bin/mirage`、`/usr/local/bin/{mirage,mihomo}`、`/home/Mirage/config/{sources,overlay,patches,panel,panel-users}.yaml` + `tls/panel.{crt,key}`、`/home/Mirage/mihomo/{config.yaml,Country.mmdb}`、`/home/Mirage/state/{state.json,last-good.yaml,panel-history/,panel-profiles/}`；服务仅 `mirage-kernel` + `mirage-panel`；端口 8443（原生 HTTPS）、7891（mixed）、9091（controller）、日志走 journald。旧生产 `/home/Mirage`（www + nginx + timer）已在第五轮清理（迁移快照/回滚备份在 `/home/Mirage/backup/`）。
- **理由**：用户要求部署机制更简单；原生 TLS 与内置调度把 nginx、timer 两个附加组件收敛进已交付的单二进制，减少证书、反代、端口、SSE/Origin、CSRF 配置面与升级步骤；同时保留 sync-only timer 兼容纯同步/旧部署。
- **被否**：继续强制 nginx/Caddy 反代（多组件、SSE 缓冲与 Origin 透传易错）；默认同时安装内置调度与 timer（重复触发、互抢文件锁）；证书生成/续期与调度放外部脚本（运维面更大）。
- **安全边界**：原生 TLS 只负责传输加密与 `Secure` Cookie；认证、CSRF、Origin、限流、TOTP 不因 TLS 而减弱；明文 HTTP 仅允许 loopback 且 `--no-auth` 仅 loopback；生产 TUN 默认关闭（`--no-tun`，见 D4 补充）；订阅拉取仍始终校验证书（与节点自身 `allowInsecure` 分层，见 D17）；管理员口令仅由部署者设置（`--admin-password` 或随机生成），不写入仓库/文档/日志，安装输出仅在随机生成时显示一次；旧 www/nginx/timer 归档与旧标准布局目录已在第五轮清理，不再作为运行/回滚基线（迁移快照在 `/home/Mirage/backup/`）。
- **验证**：`panelcfg` TLS/`auto_interval` 单测；`internal/cli/serve_tls_test.go`（HTTPS 启动、证书失败退出 78、`cookie_secure` 强制、`/ui` 重定向）；`internal/panel/panel_test.go`、`syncview/scheduler_test.go`（定时触发/互斥跳过/取消/不更新 last_run）、`ui_redirect_test.go`；`bash -n scripts/install.sh` 与 `--help`；本机真实迁移验收与回滚见 §12.5、§16.20、[ops-runbook.md](ops-runbook.md)。
- **2026-12-15 第四轮补充（一条命令安装/彻底卸载，`95e5469`）**：
  - **一条命令安装**：`sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<pw>']` 在“给了 `--url` 且未显式 `--panel/--init/--sync-only`”时触发，等价默认 `--panel --enable --init --tls` 自签、`0.0.0.0:8443`、内置 30m、`--no-tun`；自动定位/构建 `mirage`（`--no-build` 可禁）；自动发现 `mihomo`（`--mihomo-bin` > `/home/Mirage/bin/mihomo` > 旧归档）否则下载官方 **v1.19.34** linux-amd64/arm64 资产并校验 **SHA256（内嵌）+ gzip -t + `mihomo -v`**；自动发现/下载 geodata（`--geodata` > 标准路径 > 旧归档；否则 MetaCubeX/meta-rules-dat 最新 country.mmdb，校验大小/MMDB/sidecar SHA256，失败仅警告）；密码未传且无用户文件时随机生成仅打印一次；已有 sources/overlay/patches/users/证书不覆盖（`panel.yaml` 变化前备份）；启用两服务并等待 healthz/state。新增 `--with-tun`/`--no-tls`/`--no-download`/`--no-build`/`--sync-only` 与 `MIRAGE_MIHOMO_URL/SHA256`、`MIRAGE_GEODATA_URL/SHA256/SHA256SUM_URL` 覆盖；显式 `--panel`/`--init`（旧 sync-only）保持旧行为。
  - **一条命令卸载**：`sudo ./scripts/install.sh --uninstall` 默认彻底清理：停用/禁用/reset-failed 并删除 `mirage-kernel/panel/sync/dashboard` units 与 enable 软链、`daemon-reload`、删除 `/home/Mirage`（含备份二进制）、`/home/Mirage/config`、`/home/Mirage/state`、`/home/Mirage/mihomo`、`/home/Mirage/bin/mihomo`、`/home/Mirage/bin/mirage` 软链；幂等。`--keep-data` 保留配置/状态/mihomo；`--purge-legacy` 额外删除旧 `/home/Mirage`（默认不碰旧归档、`/root` 备份、nginx 系统配置）。**注意**：默认会删除 `/home/Mirage/bin/mihomo`（即使安装前已存在）；旧归档清理需显式 `--purge-legacy` 或手动 `rm -rf /home/Mirage`。
  - **验证**：`bash -n`/`--help`；隔离场景 S1–S16（一条命令安装、幂等、自动下载/校验、clean uninstall、keep-data、purge-legacy、sync-only、旧显式 `--panel`、非法参数、非 root、生产路径快照、真实 amd64 资产 SHA256/`mihomo -v`、真实 MMDB sidecar、真实 `make build`）通过；lead 复核一条命令安装/卸载隔离 smoke（exit 0；清理 root 内资产、保留 `/home/Mirage` 与 `/root` 备份、幂等）。生产未执行安装/卸载（保留现状），旧 `/home/Mirage` 未动。
- **2026-12-15 第五轮补充（自包含 `/home/Mirage` 布局，取代旧 `/opt/mirage` 等标准布局）**：
  - **默认根 `/home/Mirage`**：`bin/{mirage,mihomo}`、`config/{sources,overlay,patches,panel,panel-users}.yaml` + `config/tls/`、`mihomo/{config.yaml,Country.mmdb,cache.db}`、`state/{state.json,last-good.yaml,lock,panel-history/,panel-profiles/,panel-extra-nodes.yaml,panel-extra-manifest.json}`、`backup/`；`/usr/local/bin/{mirage,mihomo}` 软链；两服务直接指向 `/home/Mirage`（`ProtectHome=no`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`）；`panel.yaml` 与 `sources.yaml` 全部使用 `/home/Mirage/...` 路径。
  - **安装/卸载**：一条命令安装行为保留（自动构建/下载校验 mihomo v1.19.34 + geodata、自签 TLS、随机密码、healthz）；自动发现 mihomo 顺序为 `--mihomo-bin` > 已有 `/home/Mirage/bin/mihomo` > 旧 `/usr/local/bin/mihomo`（只读复制）；`--uninstall` 默认删除 `/home/Mirage` 全部（含 `backup/`）、两 units/enable 软链与 `/usr/local/bin/{mirage,mihomo}` 软链；`--keep-data` 保留 `config/`、`mihomo/`、`state/` 与 `bin/mihomo`（移除 `bin/mirage`、`backup/`、units、软链）；`--purge-legacy` 已废弃（仅兼容，无额外效果）；覆盖旧 `mirage` 前自动备份到 `backup/mirage-<时间>.bak`。
  - **生产迁移（2026-12-15 16:28 迁移；16:52 部署 `5159466`）**：旧 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 `/home/Mirage` www/nginx/timer 归档与 `/root` 旧备份清理；`/code/tools/Mirage` 仅开发仓库；两服务 active、`/healthz` commit `5159466`；7 真实节点（订阅 6 + 旧手动档案 B 导入 1）、PROXY all=9/自动 all=7、live=`last-good`（4116 字节）、`last_result=ok`；`backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、迁移快照。生产安装/卸载脚本本身未在迁移中执行（迁移由 lead 按备份/替换步骤完成）；隔离测试继续用 `MIRAGE_ROOT`。
  - **验证**：`install.sh --help` / `bash -n`、隔离安装/卸载 smoke（新布局：默认清理、`--keep-data` 保留项、单元/软链/备份）由 deploy/lead 复核；生产只读复核（两服务/端口/healthz/7 节点/CDP/额外节点自动应用/快捷切换）已完成（§16.20.10）；发布构建仍须在最终 tag 提交重建。

---

## 6. 配置模型

### 6.1 文件布局

**标准布局（D18；`scripts/install.sh` / 仓库模板，当前生产与文档默认值均以此为准）**：

| 路径 | 属主/权限 | 用途 |
|---|---|---|
| `/home/Mirage/bin/mirage` | root:root 0755 | 单静态二进制（sync + serve，含内嵌前端） |
| `/usr/local/bin/mirage` | symlink → `/home/Mirage/bin/mirage` | 命令入口（install.sh 创建，uninstall 删除） |
| `/home/Mirage/bin/mihomo` | root:root 0755 | 内核二进制（`--mihomo-bin` 安装或自动下载；`mirage-kernel.service` 直接执行） |
| `/usr/local/bin/mihomo` | symlink → `/home/Mirage/bin/mihomo` | 内核命令入口（install.sh 创建，uninstall 删除） |
| `/home/Mirage/config/` | root:root 0700 | 输入配置目录（含密钥） |
| `/home/Mirage/config/{sources,overlay,patches}.yaml` | root:root 0600 | 同步输入（订阅/节点源、覆盖层、节点补丁） |
| `/home/Mirage/config/panel.yaml` | root:root 0600 | 面板配置（tls/auth/config/profiles/sync；含 controller secret） |
| `/home/Mirage/config/panel-users.yaml` | root:root 0600 | 面板用户/argon2id 哈希（`auth.enabled=true` 时必需；可含 TOTP 密钥） |
| `/home/Mirage/config/tls/` | root:root 0700 | 原生 HTTPS 证书目录（`--tls` 自签或 `--tls-cert/--tls-key` 复制） |
| `/home/Mirage/config/tls/panel.crt` / `panel.key` | 0644 / **0600** root:root | 面板证书链 / 私钥（PEM） |
| `/home/Mirage/mihomo/` | root:mihomo 0750 | 内核工作目录；mirage 以 root 写入/替换 |
| `/home/Mirage/mihomo/config.yaml` | **root:mihomo 0640** | live config（mihomo 读取） |
| `/home/Mirage/mihomo/Country.mmdb`（或 `geoip.metadb`） | root:root 0644 | geodata（`--geodata` 安装；GEOIP 规则需要时） |
| `/home/Mirage/mihomo/.config.yaml.tmp-*` | root:mihomo 0640 | 候选临时文件（必须与 live 同目录，保证 `rename` 原子） |
| `/home/Mirage/mihomo/ui/`、`cache.db` | mihomo:mihomo | 内核工作目录（`-d /home/Mirage/mihomo`） |
| `/home/Mirage/state/` | root:root 0700 | 状态目录 |
| `/home/Mirage/state/state.json` | root:root 0600 | 最近同步状态（不含密钥） |
| `/home/Mirage/state/last-good.yaml` | root:root 0600 | 最近一次校验+重载成功的配置备份 |
| `/home/Mirage/state/lock` | root:root 0600 | `flock` 排它锁（防并发 sync，含内置定时调度与手动触发） |
| `/home/Mirage/state/panel-history/` | root:root 0700 | 配置备份、`audit.jsonl`、`actions.jsonl` |
| `/home/Mirage/state/panel-profiles/` | root:root 0700 | 订阅档案 JSON（0600） |
| `/home/Mirage/state/panel-extra-nodes.yaml` + `panel-extra-manifest.json` | root:root 0600 | 面板自动维护的额外节点（手动档案全部节点 + 远程档案导入节点）与远程导入清单；同步器经 `source.extra_proxies_file` 合并 |
| `/home/Mirage/backup/` | root:root 0700 | 回滚备份/迁移快照（旧二进制、`pre-home-migration-*.tar.gz` 等）；升级前自动备份旧 mirage |
| systemd units | root:root 0644 | **面板模式**：`mirage-kernel.service` + `mirage-panel.service`（无 nginx、无 sync timer）；**sync-only**：`mirage-sync.service` + `mirage-sync.timer`（内核 unit 可另装 `deploy/mirage-kernel.service` 或由外部管理） |
| 日志 | journald | `journalctl -u mirage-kernel`、`journalctl -u mirage-panel`（sync-only 另看 `-u mirage-sync.service`）；无独立日志文件与 nginx 日志 |

> 为什么 mirage 以 root 运行：需要写 `/home/Mirage/mihomo`（所在目录需可写以完成原子 rename）、执行内核校验、调用 localhost controller；内核还需 TUN 所需 capabilities。标准 unit 使用 `ProtectSystem=strict` + `ReadOnlyPaths=/home/Mirage/config` + 最小 `ReadWritePaths` 收敛权限（面板 unit 同样只写 `/home/Mirage/mihomo`、`/home/Mirage/state`）；rootless 模式列入后续候选。
> 二进制本身监听端口：面板模式监听 `0.0.0.0:8443`（原生 HTTPS，默认）或 `127.0.0.1:8081`（仅本机）；配置目录 0700、文件 0600/0640。
> **生产与文档默认一致**：2026-12-15 第二轮迁移后，生产实例即采用本表标准布局（见下）；旧 `/home/Mirage` 布局已停用归档。

**当前生产（2026-12-15 第五轮迁移后：自包含 `/home/Mirage` 布局）**：

| 项 | 值 |
|---|---|
| 布局 | 自包含 `/home/Mirage`：`bin/{mirage,mihomo}`、`config/{sources,overlay,patches,panel,panel-users}.yaml` + `config/tls/`、`mihomo/{config.yaml,Country.mmdb,cache.db}`、`state/{state.json,last-good.yaml,lock,panel-history/,panel-profiles/,panel-extra-nodes.yaml,panel-extra-manifest.json}`、`backup/`；`/usr/local/bin/{mirage,mihomo}` 为软链；`mihomo` 系统组 |
| 服务 | 仅 `mirage-kernel.service` + `mirage-panel.service`（`ProtectHome=no`、只读 `/home/Mirage/config`、可写 `/home/Mirage/mihomo`/`/home/Mirage/state`）；无 nginx、无 `mirage-dashboard`、无 `mirage-sync.timer`；日志 journald |
| 端口 | `0.0.0.0:8443`（面板原生 HTTPS）、`127.0.0.1:7891`（mihomo mixed）、`127.0.0.1:9091`（controller）；**无 8081、无 6060、无 nginx** |
| TLS | `/home/Mirage/config/tls/panel.crt|key`（复用/自签；SAN 含主机名/本机 IP/127.0.0.1/localhost）；证书轮换见 [ops-runbook.md](ops-runbook.md) |
| 调度 | 面板内置 `sync.auto_interval: 30m`（首次触发在 30m 后；可手动触发）；生产 `--no-tun`（TUN 关闭） |
| 版本 | `mirage 0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08，linux/amd64，2026-12-15 16:52 部署）；内核 mihomo v1.19.34；7 真实节点（订阅 6 + 旧手动档案 B 导入 1），PROXY all=9/自动 all=7，live=`last-good` 4116 字节，`last_result=ok` |
| 备份 | `/home/Mirage/backup/`：`mirage-b543ef6.bak`、`mirage-d5a1d23.bak` 回滚备份 + `pre-home-migration-20261215-1628.tar.gz` 迁移快照；升级覆盖旧二进制前自动备份 `mirage-<时间>.bak` |
| 旧布局 | `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 `/home/Mirage` www/nginx/timer 归档与 `/root` 旧备份均已清理；不再作为运行/回滚基线 |

> 生产地址、订阅 URL、controller secret、面板口令/哈希、TLS 私钥等凭据不入库；上述路径与端口为通用描述。完整拓扑、启停、验收与回滚见 [runtime-architecture.md](runtime-architecture.md) 与 [ops-runbook.md](ops-runbook.md)。
> 迁移记录：第二轮先迁到 `/opt/mirage` 等标准布局（历史）；第五轮按要求改为自包含 `/home/Mirage`，旧目录/归档已删除，迁移前快照仅保存在 `/home/Mirage/backup/`。

### 6.2 `sources.yaml`

严格解析（未知字段报错），`version` 固定为 1。`source.url` 支持 **http(s) 订阅地址**、**单个节点 URI**（跳过 HTTP 拉取）；`source.nodes` 为可选节点 URI 列表（与 url 拉取结果合并追加；无 url 可单独使用）。格式识别与协议支持见 D17/§7.5。

```yaml
version: 1

source:
  type: subscription            # 保留字段；当前取值仍为 subscription
  url: "https://panel.example.com:2096/mihomo/SUB_ID"
  # url 也可以是单个节点 URI（跳过 HTTP 拉取），例如：
  # url: "vless://00000000-0000-0000-0000-000000000000@node.example.com:443?security=reality&sni=www.example.com&pbk=REPLACE&sid=aa&fp=chrome#node-1"
  # 也可以拆开写（二选一；同时给 url 时以 url 为准并警告）：
  # panel_url: "https://panel.example.com:2096"
  # sub_id: "SUB_ID"
  # 可选附加节点 URI 列表：与 url 拉取的节点合并追加；仅写 nodes 时跳过 HTTP 拉取（D17）
  # nodes:
  #   - "ss://<base64(method:password@host:port)>#ss-node"
  #   - "vless://00000000-0000-0000-0000-000000000000@node2.example.com:443?security=tls&sni=node2.example.com#vless-node"
  timeout: 20s                  # 连接+读取总超时（仅 HTTP 拉取）
  retries: 2                    # 仅对网络错误/5xx 重试
  user_agent: "mirage/0.1"      # 可选；默认 mirage/<version>
  allow_insecure_http: false    # http:// 且非 loopback 时必须显式 true，否则拒绝（防误配）

mihomo:
  binary: "mihomo"              # PATH 查找或绝对路径；标准安装为 /home/Mirage/bin/mihomo
  config_path: "/home/Mirage/mihomo/config.yaml"
  group: "mihomo"               # live config 属组（存在则 chown root:<group>）

validate:
  timeout: 10s                  # mihomo -t 超时

reload:
  mode: controller              # controller | none（none 表示只写文件，适合手工/测试环境）
  timeout: 10s
  probe:
    controller: true            # GET /version 必做
    connectivity:
      enabled: false            # 默认关闭：避免受限网络/上游抖动导致误回滚
      url: "http://www.gstatic.com/generate_204"
      timeout: 8s

state:
  dir: "/home/Mirage/state"
```

- `source.url` 与 `source.nodes` 合计上限 5000 节点；输入上限 8MiB。`source.url` 为节点 URI 时错误只报协议/字段名，不回显 URI；`source.nodes[i]` 错误只报索引/协议/字段名。
- HTTP 拉取失败仍按 §7.2 分类（69/75），**不会**因为同时配置了 `source.nodes` 而退化为只用内联节点。
- 仅 `source.nodes` 或 `source.url` 为节点 URI 时跳过 HTTP 拉取；`SyncResult.Warnings` 会提示“已跳过 HTTP 拉取”，`Metadata.ReceivedBytes` 为内联文本字节数。
- 节点 URI 自身 `allowInsecure` 只影响 mihomo 对该节点的 TLS 校验（产生警告）；订阅拉取的 TLS 校验始终开启（D17/§7.2）。
- 时长字段使用 Go duration 字符串（`20s`、`1m30s`）；所有路径必须为绝对路径。
- 示例见 [deploy/sources.example.yaml](../deploy/sources.example.yaml)（含节点 URI / `source.nodes` 注释）；`mirage init --url` 同样接受节点 URI。

### 6.3 `overlay.yaml`

overlay 是"Mihomo 配置片段 + 少量指令键"。除下列指令外，其余键按 §6.5 深合并进 base：

| 指令键 | 类型 | 语义 |
|---|---|---|
| `prepend-rules` | `[]string` | 插到最终 `rules` 最前面 |
| `append-rules` | `[]string` | 追加到最终 `rules` 末尾 |
| `prepend-proxies` | `[]map` | 插入到 `proxies` 前部 |
| `append-proxies` | `[]map` | 追加到 `proxies` 末尾 |
| `prepend-proxy-groups` | `[]map` | 插入到 `proxy-groups` 前部 |
| `append-proxy-groups` | `[]map` | 追加到 `proxy-groups` 末尾 |

指令键在最终输出中必须被移除（不能透传给 mihomo）。

示例（init 生成模板的核心内容）：

```yaml
# 端口与控制器
mixed-port: 7890
allow-lan: false
mode: rule
log-level: warning
external-controller: 127.0.0.1:9090
secret: "<init 生成的 32 位随机 hex>"
# 阶段二起面板由 mirage serve 内嵌，不再配置 external-ui；
# 如仍想挂 metacubexd 可显式加 external-ui: ./ui 并把静态文件放到 mihomo -d 目录下。

# 流量接管
tun:
  enable: true
  stack: system
  auto-route: true
  auto-detect-interface: true
  dns-hijack:
    - "any:53"

dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  nameserver:
    - "https://1.1.1.1/dns-query"
    - "223.5.5.5"

# 分组与规则（用户掌控分流；节点列表由 Mirage 在需要时生成）
proxy-groups:
  - name: PROXY
    type: select
    proxies: [自动, DIRECT, "*"]   # "*" 展开为全部节点（§6.7）
  - name: 自动
    type: url-test
    url: "http://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
    proxies: []                    # 空数组 = 全部节点（§6.7）

rules:
  # GEOIP 依赖 geoip.dat（mihomo 可自动下载或手动放置）；不需要就删掉这一行
  - GEOIP,CN,DIRECT
  - MATCH,PROXY
```

> 说明：overlay 中的 `proxy-groups[].proxies: []` 是一个约定占位——合并阶段会把"空数组"解释为"全部节点"（见 §6.7）。显式写出的节点名则原样保留。
> 这样即使用户写了分组，也不用手工维护节点名单。按地区正则自动分组（`include`）尚未实现，列入 §14。

### 6.4 `patches.yaml`

```yaml
version: 1
patches:
  - name: reality-x25519mlkem768        # 仅用于日志定位
    enabled: true
    match:
      type: vless
      tls: true
      # 可选匹配字段：type/server/port/network/tls/servername/flow/name/...
      # 字符串按 Go regexp 子串匹配（要精确匹配可写 ^...$）；bool/number 精确相等
    set:
      reality-opts.support-x25519mlkem768: true
      udp: true
    # delete: []                        # 可选：删除字段（支持点路径）

  - name: vision-flow
    match:
      flow: "^xtls-rprx-vision"          # 或按 name 匹配
    set: {}
```

规则语义（规范性）：

1. 按数组顺序**依次应用**，每条规则对**所有**匹配的节点生效，后者覆盖前者。
2. `match` 各键之间为 **AND**；空 `match` 匹配全部节点（允许但会在日志中警告）。
3. `match` 的字符串值为 Go 正则（`regexp.MatchString`，**子串匹配**）；数字/布尔精确比较；缺失字段视为不匹配。
4. `set` 的键支持点路径（`reality-opts.support-x25519mlkem768`），中间层不存在则创建 map；标量/数组值直接赋值。
5. `delete` 支持点路径；删除不存在的字段为 no-op 并记录 debug 日志。
6. 加载时编译全部正则，非法正则 → 本地输入错误（退出码 65）。
7. 补丁只作用于 `proxies`，不作用于分组/规则。

> **POC 结论**：POC-2 证明该 3x-ui 输出的 Reality 字段已齐全（§12.3），`patches.yaml` 可留空；补丁引擎仍是产品能力（字段缺失/想调参时用）。

### 6.5 合并算法

输入：`base`（订阅解析结果）、`overlay`（去掉指令键后的树）、指令集合。

```
merge(base, overlay):
  for k, ov in overlay:
    if k not in base: base[k] = ov                      # 新增键（含嵌套 map 整体新增）
    elif both are map: base[k] = merge(base[k], ov)     # 递归
    else: base[k] = ov                                  # 标量/数组/类型冲突 → overlay 覆盖

final = merge(base_copy, overlay_without_directives)
final["proxies"]       = prepend_proxies + base.proxies + append_proxies   # overlay 中禁止直接写 proxies
final["rules"]         = prepend_rules + (overlay 定义过 rules ? overlay.rules : base.rules) + append_rules
final["proxy-groups"]  = prepend_groups + (overlay 定义过 proxy-groups ? overlay.proxy_groups : base.proxy_groups) + append_groups
```

边界：

- overlay 中出现 `proxies` 键 → 输入错误（提示改用 `prepend-proxies`/`append-proxies`）。
- overlay 中出现 `proxy-providers` 键 → 输入错误（与"本地完整配置"模式冲突；Route A 场景见附录 A）。
- `rules` / `proxies` / `proxy-groups` 在 base 中缺失时按空数组处理，但 `proxies` 最终为空 → 上游错误（退出码 69）。
- 数组替换是默认行为；不要发明"按名称合并"。

### 6.6 补丁算法

```
for rule in patches (按顺序):
  if !rule.enabled: continue
  for proxy in final.proxies:
    if matches(proxy, rule.match):
      apply_set(proxy, rule.set)
      apply_delete(proxy, rule.delete)
```

匹配函数对 `match` 的每个键：取 proxy 中的同名字段（顶层字段；点路径允许），按上述规则比较；任一不满足则整条规则不匹配。

### 6.7 分组与节点占位规则

合并完成后、渲染前，执行"分组占位填充"：

1. 节点名单 = `final.proxies` 的 `name`（保序、去重；重名 → 本地错误，退出码 78）。
2. 对 `final.proxy-groups` 中每一项：
   - `proxies` 为空数组 `[]` → 替换为全部节点名；
   - `proxies` 中出现的 @"*"@ / @"$ALL"@ 占位 → 展开为全部节点名（提供更细粒度插入位置，如 `[自动, "*"]`）；
   - 其他项原样保留（节点名或分组名）。
3. 若 `final.proxy-groups` 缺失/为空 → 按 D9 生成默认分组。
4. 若 `final.rules` 缺失/为空 → 生成 `[MATCH, PROXY]`。

校验：`rules` 中引用的分组/策略名必须存在于 `proxy-groups`、`proxies` 或内置策略（`DIRECT`/`REJECT`/`REJECT-DROP`/`PASS`/`COMPATIBLE` 等）；否则退出码 78（错误信息给出悬空名称与修复建议）。

### 6.8 输出规范化

- YAML：`gopkg.in/yaml.v3` 渲染，2 空格缩进，UTF-8，末尾换行。
- 键序：尽量保持 base 中原始相对顺序；合并新增键在其父 map 末尾按字典序追加（实现上可用 `yaml.Node` 保留顺序；若选择 `map[string]any` 则接受稳定排序，需保证两次渲染一致）。
- 不输出任何 `prepend-*` / `append-*` 指令键。
- 生成文件权限 0640、属组 `mihomo`（组存在时），写入后 `fsync`。

---

## 7. 执行与失败语义

### 7.1 同步步骤（规范性）

| # | 步骤 | 关键动作 | 失败时 |
|---|---|---|---|
| 0 | 加载输入 | 严格解析三个 YAML；检查路径/权限；获取排它文件锁（`flock`，非阻塞） | 输入错误 65；锁被占 75 |
| 1 | 获取来源（拉取或内联） | http(s) URL：GET，超时/重试；记录状态码与响应头；限制响应体大小（3 MiB）。节点 URI 或仅 `source.nodes`：跳过 HTTP 拉取，内联文本直接进入规范化 | 见 §7.2 分类；配置期非法节点 URI → 65 |
| 1.5 | 规范化（D17） | `subconv.Normalize`：Clash YAML 原字节透传；base64 URI 列表/明文 URI 列表/单 URI → proxies + 默认分组/规则；若配置 `source.nodes` 则解析后追加；warnings 透出（`allowInsecure`/未知参数等） | 无法识别/HTML/空内容/非法 URI/超上限 → 69，live 不变 |
| 2 | 解析上游 | Clash YAML→树；要求 `proxies` 为非空数组 | 69 |
| 3 | 合并 | overlay 深合并 + 指令 + 分组占位 + 默认分组 | 78（语义错误） |
| 4 | 补丁 | 应用 patches | 65（加载期正则错误）/ 78（运行时冲突） |
| 5 | 本地校验 → 渲染 | 结构检查（§9.1）→ 规范化渲染为 candidate bytes | 78 |
| 6 | 幂等判定 | sha256 相同且 `reload_pending=false` 且 controller 健康 → no-op | controller 不可达 → 继续（需重载） |
| 7 | 写临时文件 | 同目录 `CreateTemp`，写入、chmod/chown、fsync | 74 |
| 8 | 内核校验 | `mihomo -t -f <tmp>`（超时 10s；捕获 stderr 摘要） | 删除 tmp，78，live 不变 |
| 9 | 原子替换 | `rename(tmp, live)`；fsync 目录 | 74；保留 tmp 供排查 |
| 10 | 热重载 | `PUT /configs?force=true`，body `{"path":"<live 绝对路径>"}`；期望 204 | 回滚（§8.2） |
| 11 | 探测 | `GET /version` 200；可选经 mixed-port 请求 `probe.url` 期望 2xx | 回滚（§8.2） |
| 12 | 提交 | 更新 state；`last-good.yaml` ← 新配置 | — |

> POC-3 实测：`PUT /configs` 的 `path` 必须位于 mihomo `-d` 工作目录内（否则 400 `path is not subpath of home directory or SAFE_PATHS`）。因此 live config 必须放在 `-d` 目录下；默认 `/home/Mirage/mihomo` 满足。
>
> 步骤 1.5 的输入识别、协议支持、命名/去重、错误脱敏与 `allowInsecure` 语义见 §7.5（D17）。Clash YAML 透传路径与旧行为字节级一致；只有 base64/明文 URI 输入会生成 `proxies`/默认分组/默认规则。

### 7.2 拉取失败分类

| 情形 | 处理 | 退出码 |
|---|---|---|
| 连接超时 / DNS 失败 / 5xx | 重试（默认 2 次）后临时失败；若 live config 存在且未改动 → 75 | 75 |
| 401 / 403 | 认证/订阅失效，永久失败，不重试 | 69 |
| 404 | 订阅路径错误（注意 3x-ui `subClashPath` 配置） | 69 |
| 返回内容为空 / 是 HTML 页面 / 无法识别为 Clash YAML、base64 或节点 URI 列表 | 上游内容不可用（错误只报“内容为空/HTML 页面/无法识别的订阅内容”等类别，不回显正文）。**HTML 以 body 为准**（trim 后以 `<` 开头）；仅 `Content-Type: text/html` 但正文为 base64/URI/YAML 时放行（2026-12-15 第二轮修复） | 69 |
| Clash YAML 语法错误 / 缺少 `proxies` / 解析失败 | 上游不可用（YAML 行号定位，不回显内容） | 69 |
| base64 解码失败 / 节点 URI 列表含非法节点 / 不支持协议 / 超过 5000 节点或 8MiB | 上游内容不可用；错误只含行号、协议、字段名（或 scheme），**不回显 URI/UUID/密码/公钥** | 69 |
| `proxies` 为空数组 | 上游配置问题 | 69 |
| 响应体超过大小上限 | 防止异常大文件 | 69 |
| HTTP 拉取失败但配置了 `source.nodes` | **不降级**为只用 nodes；按原分类（69/75）失败，live 不变 | 69 / 75 |
| TLS 证书已过期 | `x509.CertificateInvalidError`（`Reason=Expired` 且已过 `NotAfter`）；永久失败不重试；提示「TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）」 | 69 |
| TLS 证书尚未生效 | `NotBefore` 未到；Go 1.24/1.25 实际返回 `Reason=Expired` + `Detail: current time ... is before ...`（golang/go#76020），Mirage 按证书有效期窗口/`Detail` 识别；提示「TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）」 | 69 |
| TLS 证书不受信任 | `x509.UnknownAuthorityError`；提示「TLS 证书不受信任（自建面板请把 CA 加入系统信任库，或通过 SSL_CERT_FILE 指定）」 | 69 |
| TLS 证书与主机名不匹配 | `x509.HostnameError`；提示「TLS 证书与主机名不匹配（检查订阅 URL 主机名与证书 SAN）」 | 69 |
| 其它 TLS 证书无效 | 其它 `x509.CertificateInvalidError` 或被 `*tls.CertificateVerificationError` 包装的证书校验失败；提示「TLS 证书无效（请检查上游证书配置）」 | 69 |

> TLS 证书校验失败均为永久失败（退出码 69、不重试）；错误链经 `errors.As` 穿透 `*url.Error` 与 `*tls.CertificateVerificationError`，写入 `fetch.Error` 前剥离 `*url.Error`；错误文本中的 URL 仍经 `log.RedactURL` 脱敏（不含 sub-id/完整路径）。非证书网络错误（连接超时/DNS/5xx/非证书 TLS 握手错误）仍按临时失败重试并映射 75。
>
> 2026-12-15 提交 `cb4bc6c` 落地上述五类文案与确定性单测（`internal/fetch/fetch_test.go`）；生产 2026-12-14/15 的上游证书过期事件即命中「已过期」分类，退出 69、live 不变（§16.19）。
>
> 75 被 `mirage-sync.service` 的 `SuccessExitStatus` 视为成功（不标红、不告警风暴），但 `mirage status` 与日志会显示临时失败；
> 69/78 会标记 unit 失败，促使运维介入。设计意图：**网络抖动不打扰人，配置/凭证问题必须被看见。**
>
> **配置期与运行期边界（D17）**：`sources.yaml` 中 `source.url` 为节点 URI、或 `source.nodes[i]` 格式非法/协议不支持，属于本地输入错误（**65**，只报协议/字段名/索引）；HTTP 拉取回来的内容无法规范化或内联规范化失败，属于上游不可用（**69**）。两者都不触碰 live；错误文本均不得回显 URI 内容、UUID、密码或公钥（单测断言 secret/UUID/公钥不出现）。

### 7.3 `--no-reload` 语义（开机预同步用）

- 完整执行到步骤 9（原子替换 live config），跳过 10–12；`reload.mode: none` 与此同义。
- 失败策略：
  - **live config 已存在且可读**：任何失败都保持原样并退出 0，避免开机因面板/环境故障起不来；state 仍记录失败原因供 `mirage status` 查看。
  - **live config 不存在**（首次安装）：按失败类型返回 65/69/71/74/78，让 mihomo 启动失败、问题暴露，而不是带着空配置跑。
- 不更新 `last-good`（无法证明内核能加载）；但若 `last-good` 不存在，用当前候选做种子（见 §8.1）以保证之后有回滚目标。
- 成功写入时 `state.reload_pending=true`，等下一次正常 `sync` 重载成功后清除。

### 7.4 CLI 表面

| 子命令 | 用途 | 主要参数 |
|---|---|---|
| `mirage init` | 生成输入模板（sources/overlay/patches） | `--url`（订阅 URL **或节点 URI**）/ `--panel-url` / `--sub-id` / `--mihomo` / `--dir` / `--force` / `--non-interactive` |
| `mirage sync` | 主流水线 | `--dry-run` / `--output PATH` / `--no-reload` / `--force` / `--dir` / `--config` / `--state-dir` / `--mihomo` / `--verbose` |
| `mirage status` | 查看最近同步状态与 controller 健康 | `--json` + 路径类参数同上 |
| `mirage rollback` | 恢复 `last-good` 并重载 | 路径类参数同上 |
| `mirage version` | 版本 / commit / 构建时间 | — |
| `mirage serve`（阶段二，D12/D18） | 启动常驻面板（HTTP/HTTPS + SSE + 内嵌前端 + 可选内置定时同步） | `--listen`（默认取 `panel.yaml`，缺省 `127.0.0.1:8081`）/ `--panel-config`（默认 `/home/Mirage/config/panel.yaml`）/ `--mock-core`（开发/演示）/ `--mock-connections`（默认 2）/ `--hash-password`（stdin 读密码，输出 argon2id PHC 哈希后退出）/ `--pprof`（可选，仅 `127.0.0.1:6060`，默认关闭；生产不启用）/ `--verbose`。原生 HTTPS 由 `panel.yaml` 的 `tls.*` 启用（无 `--tls` 命令参数） |

- 默认值：`--dir=/home/Mirage/config`、`--config=/home/Mirage/mihomo/config.yaml`、`--state-dir=/home/Mirage/state`；`--mihomo` 缺省时按 `sources.yaml` → `PATH` 解析。
- `serve` 的鉴权由 `panel.yaml` 的 `auth` 段配置（`auth.enabled`/`auth.file`/`session_ttl`/`cookie_secure`/`totp`），**没有** `--auth-file` 参数；`--hash-password` 仅用于生成用户口令哈希。
- `--dry-run`：执行到渲染 + 内核校验（二进制可用时），候选 YAML 输出到 stdout（或 `--output` 指定文件），**不写 live、不重载**；二进制不可用时降级为仅 L1 检查并给出警告。
- `--json` 仅用于 `status`（稳定 schema 供脚本消费）；`sync` 的人类摘要与日志写 stderr。
- 帮助与命令清单以 `mirage --help` / `mirage <cmd> -h` 为准。

### 7.5 订阅格式与节点规范化（D17）

**输入识别顺序**（`internal/subconv.Normalize`，纯函数、无 I/O、确定性）：

1. 预处理：去 UTF-8 BOM/首尾空白；空内容 → `ErrEmpty`；HTML 页面（**以 body 为准**：trim 后以 `<` 开头即判定 HTML，`ErrHTML`）→ 拒绝。**不凭 `Content-Type: text/html` 拒绝**——部分订阅服务错误返回 `text/html` 但正文是 base64/URI 列表，应放行给识别层（2026-12-15 第二轮真实订阅即此情况，见 §16.20.2）。
2. **Clash YAML**：顶层为映射且含 `proxies`（数组）→ 原字节透传（不重新排序/改写、不校验每个节点字段；节点数仅作统计）。若 YAML 是映射但缺 `proxies` 且不是 URI 列表 → `ErrUnrecognized`（提示缺少 proxies）。**不支持 base64(Clash YAML)**：base64 只用于 URI 列表。
3. **base64 URI 列表**：标准/raw/URL-safe、带/不带 padding、可含空白与换行；解码后须为 URI 行列表。另有“看起来是 base64 但解码失败/内容不合法”的明确错误（不输出原值）。
4. **明文 URI 列表/单 URI**：按行（忽略空行/注释）解析；每行必须是受支持 scheme 的节点 URI。`source.url` 只接受**单个**节点 URI；多个节点请用 `source.nodes` 或放到 URI 列表订阅中。

**协议与字段映射**（摘要，完整映射见 `internal/subconv/uri.go` 与表驱动测试）：

| 协议 | 支持要点 |
|---|---|
| `ss` | legacy `base64(method:pass@host:port)`、SIP002、明文 userinfo；`obfs-local`/`simple-obfs`（`obfs`/`obfs-host`）与 `v2ray-plugin`（`mode`/`host`/`path`/`tls`）；拒绝未知 plugin（错误不含凭据） |
| `vless` | `security=tls|reality|none`；`type/network=tcp|ws|grpc|http|h2`（`raw` 归一为 `tcp`）；`flow`、`sni`、`fp`、`pbk`、`sid`、`spx`、`alpn`、`packetEncoding`；Reality 写 `reality-opts`（`public-key`/`short-id`），`spx` 写 `spider-x` 并提示 mihomo 版本兼容性；未知参数提示忽略；**xhttp/kcp 等传输方式报错**（`type/network 字段不受支持`） |
| `vmess` | base64 JSON（`add`/`port`/`id`/`aid`/`scy`/`net`/`type`/`host`/`path`/`tls`/`sni`/`alpn`/`fp` 等）；`net` 仅 tcp/ws/grpc/http/h2，**kcp/quic 等报错**；未知字段提示 |
| `trojan` | `security=tls|reality|none`、`type`、`sni`、`fp`、`pbk`/`sid`、`alpn`、`allowInsecure`；不支持 `security=xtls` 等（明确字段错误） |
| `hysteria2`/`hy2` | 密码、`sni`、`alpn`、`obfs=salamander`+`obfs-password`、`up`/`down` 带宽、`insecure`；**端口跳跃 `ports`/`mport` 不支持**（作为未知参数警告并忽略，不静默） |
| `tuic` | 需 `uuid:password`（**TUIC v4 等非 uuid:password 形式报错**）；`sni`、`alpn`、`congestion-controller`、`udp-relay-mode`、`reduce-rtt`、`disable-sni`、`allowInsecure` 等 |
| `socks5`/`socks` | 用户名/密码（可选）、`tls`、`sni`、`skip-cert-verify` |

**节点名与去重**：名称来自 fragment（URL 解码）；缺失时按协议/主机/端口生成确定性名称；与默认分组保留名（`PROXY`、`自动`、`DIRECT`、`REJECT`、`REJECT-DROP`、`PASS`、`COMPATIBLE`、`GLOBAL`）或已出现名称冲突时，确定性追加 `" 2"`、`" 3"`…；单次最多 5000 节点、输入最大 8MiB；URI 输入生成的配置包含 `proxies`、默认 `PROXY`/`自动` 分组与 `MATCH,PROXY` 规则，输出字节确定性（D11）。

**错误与日志脱敏**（规范性）：
- 节点级错误只含**行号 + 协议 + 字段名/原因**（例：`第 3 行 vless：sni 字段无效`）；不支持的协议只含 scheme；未知 plugin/字段只报名称；
- 任何错误文本**不得**包含 URI、UUID、密码、公钥、节点名或原始配置片段；`source.url` 配置错误只报协议/字段，未知 scheme 只报 scheme；`validateSourceURL` 不再回显原始 URL；
- warnings 同样只含行号/协议/字段名/参数名（如 `第 2 行 vless：allowInsecure=1 跳过证书校验，存在中间人风险`），经 `SyncResult.Warnings` 输出到 CLI/状态/日志；CLI 警告输出仍遵循 D6 脱敏。

**`allowInsecure` 语义**：见 D17；仅作用于 URI 节点自身的 TLS 校验（`security=tls` → mihomo `skip-cert-verify: true` 并警告；`reality`/`none` 下忽略并提示；非法值报错）。订阅拉取始终校验证书（§7.2），两者不混用；生产验收样本未开启 `allowInsecure`。

**面板写路径**：`profiles.Create/Update/Import/AddNodes/ReplaceContent` 均先经 `subconv.Normalize`（备份导入走同一校验）；对已规范化的 Clash YAML 保持原字节；节点导入额外支持 `proxies:` 映射、裸节点数组、YAML/JSON 字符串数组形式的 URI 列表；重名/冲突仍由面板流程校验并返回 `400`（`ErrInvalid`），错误不含凭据。内置 `/sub/{token}`、导出、用量、`Profile-Update-Interval` 行为不变。

### 7.6 内置定时同步（D18）

- 配置：`panel.yaml` `sync.auto_interval`（Go duration 字符串或 `0`；默认 0 关闭；>0 时必须配置 `sync.run_command`）。标准安装写入 30m。
- 触发：`serve` 启动后创建调度器；**首次在 interval 之后**触发，此后每 interval 一次（不是启动即跑；首轮由 `mirage-kernel` 的 `ExecStartPre` 或手动触发完成）。
- 执行：复用 `syncview.View.Run` 同一路径——固定 argv（绝对路径、不经 shell）、`sync.timeout`、进程内互斥锁与 sync 自身文件锁；与手动触发/上一轮定时并发时直接跳过（`ErrBusy`，不排队、不重叠）；ctx 取消即停止并等待在途同步终止。
- 状态与审计：定时触发**不写** `actions.jsonl`、**不更新** `last_run`（`last_run` 与 `GET /api/v1/sync` 仍只表示最近一次手动触发）；同步结果仍由 sync 写入 `state.json`，总览同步卡片展示最新状态。
- 日志：由 `syncview` 记录退出码/耗时/错误，不记录命令输出，避免上游错误文本中的敏感信息落日志；跳过/失败分别记 info/warn。
- sync-only 安装不受影响：仍由 `mirage-sync.service/.timer` 触发；面板部署模式不再安装 timer（安装脚本会停用并移除旧 timer unit）。

---

## 8. 回滚与恢复

### 8.1 `last-good` 更新规则

- 正常 `sync`：仅当重载成功且（若启用）连通性探测通过，才将新配置写入 `last-good.yaml`（原子写）。
- `--no-reload`：不更新（除非 `last-good` 不存在，则用当前候选做种子，保证之后可回滚）。
- `last-good` 内容与 live config 可能短期不一致（live 新、last-good 旧），这是有意的：last-good 代表"最后一份被内核接受过的配置"。

### 8.2 自动回滚流程

触发：热重载 HTTP 非 204 / 超时，或探测失败。

1. 读取 `last-good.yaml`（不存在 → 无法回滚，进入"人工介入"）。
2. 校验其 YAML 可解析（不重复跑内核校验，它已被接受过）。
3. 原子写回 live config 路径。
4. 再次 `PUT /configs?force=true`。
5. 成功 → 退出码 75（临时失败/已回滚），state 记录 `rolled_back`，日志提示"新配置被拒绝，已回滚"。
6. 回滚后重载仍失败 → 退出码 70（人工介入），日志给出恢复命令。

### 8.3 人工恢复手段

- `mirage status`：查看上次结果、配置 hash、是否待重载。
- `mirage rollback`：手动把 `last-good` 写回并重载（用于排查后恢复）。
- 兜底：直接 `systemctl restart mihomo`（mihomo 会加载 live config；若 live 损坏则回到手工编辑/恢复备份）。
- `--no-reload` 可在 mihomo 停止时安全地只更新文件。

### 8.4 启动安全

`mihomo.service` 的 `ExecStartPre=/home/Mirage/bin/mirage sync --no-reload`：
首次安装时若面板不可达，没有可用配置 → 退出 78 → mihomo 不启动（问题暴露，而不是带着空配置跑）。
已运行时面板故障 → 保留旧配置退出 0 → mihomo 正常启动。

---

## 9. 校验策略

两层，职责不同：

### 9.1 L1 本地结构校验（Mirage 自己，快、无外部依赖）

- 三个输入 YAML 可解析、schema 合法、正则可编译、路径绝对。
- 上游配置：`proxies` 非空；每个 proxy 有 `name` 且唯一；`proxy-groups[].name` 唯一。
- 规则引用完整：`rules` 引用的策略/分组存在（§6.7）。
- overlay 禁止键检查（`proxies`、`proxy-providers`）。
- 输出可被 YAML 重新解析（round-trip）。
- 注意：L1 **不**判断协议字段是否正确、端口是否可用、密码是否有效——那是内核/网络的事。

### 9.2 L2 内核校验（权威）

- 执行 `mihomo -t [-d <mihomo 工作目录>] -f <candidate>`；退出码 0 才允许替换 live。`-d` 使相对资源（`geoip.dat`、`external-ui` 等）的解析与运行期一致；具体参数组合以 POC-3 实测为准。
- 二进制解析顺序：`--mihomo` 参数 > `sources.yaml mihomo.binary` > `PATH`；均失败 → 环境错误 71。
- 超时（默认 10s）视为校验失败（78），stderr 截断（前后各 2 KiB）写入日志。
- 面板配置下发复用同一校验：mihomo 用 `mihomo -t`；Xray 用 `xray run -test -c <tmp>.json`（§16.6）。

### 9.3 探测（下发后）

- Controller：`GET /version` 200 即认为内核存活且新配置已接受（mihomo 重载是同步完成的）。
- 连通性（默认关闭）：经 `mixed-port` 对 `probe.url` 发 GET，期望 2xx/204；失败视为配置不可用 → 回滚。
  默认关闭的理由：受限网络、上游假死、探测目标不可达都会造成误回滚，把好配置换回旧配置。
- `mirage sync` 输出中必须明确标注本次是否执行了连通性探测。

---

## 10. 状态、日志与可观测性

### 10.1 `state.json`（不含密钥）

```json
{
  "schema": 1,
  "last_attempt_at": "2026-12-04T17:00:00+08:00",
  "last_success_at": "2026-12-04T17:00:02+08:00",
  "last_result": "ok | no-op | invalid | source-unavailable | rolled-back | io-error | ...",
  "last_error": "简短错误（已脱敏）",
  "last_config_sha256": "…",
  "last_good_sha256": "…",
  "reload_pending": false,
  "source": {
    "http_status": 200,
    "profile_update_interval_hours": 6,
    "subscription_userinfo_raw": "upload=…; download=…; total=…; expire=…",
    "proxy_count": 3
  },
  "controller": { "address": "127.0.0.1:9090", "version": "v1.19.x" },
  "mihomo": { "binary": "mihomo", "validate_ok": true }
}
```

- 写入使用原子写；文件锁保证同一时刻只有一个 sync。
- `Subscription-Userinfo` 原样保存供 `status` 展示流量/到期；sync 侧 `Profile-Update-Interval` 仍仅记录（timer 固定 30 分钟），面板订阅档案已把该头落库为 `interval_hours`（§16.12.1）。自适应调度未实现（§14）。
- 面板通过 `syncview` 只读投影安全子集（不含 `subscription_userinfo_raw` 原文）；`state.json` 缺失/损坏时展示不可用而非报错（§16.15）。

### 10.2 日志

- 使用 `log/slog`，默认输出到 stderr（systemd 收集到 journald）；`--verbose` 提升为 debug。
- 每次 sync 输出固定摘要行：`sync ok: 3 proxies, sha=ab12cd, reloaded`。
- **脱敏铁律**：URL 中的 sub-id、`secret`、UUID/密码一律打码（如 `…/mihomo/ab12***`）；错误信息中不得出现完整订阅 URL。
- 失败时日志必须包含：失败步骤、原因、退出码、是否已回滚、排查建议（例如 `mirage sync --dry-run`）。

### 10.3 `mirage status` 输出（人类可读）

```
Mirage status
  last attempt : 2026-12-04 17:00:00 +0800 (ok)
  last success : 2026-12-04 17:00:02 +0800
  config sha   : ab12cd34 (last-good: ab12cd34)
  reload       : not pending
  controller   : 127.0.0.1:9090 (mihomo v1.19.x)
  subscription : 3 proxies, expires 2027-01-01, traffic 12.3/100 GiB
  pending      : -
```

`--json` 输出稳定 schema（供脚本/监控用），字段与 `state.json` 对齐。

---

## 11. 安全设计

### 11.1 资产与威胁

| 资产 | 风险 | 缓解 |
|---|---|---|
| sub-id（即密码）与节点 URI 凭据（UUID/密码/公钥） | 泄露 → 节点被白嫖/被墙 | `/home/Mirage/config` 0700、`sources.yaml` 0600、日志/状态脱敏、不写入 unit 命令行；`source.url` 为节点 URI 或 `source.nodes` 时错误/日志**不回显** URI 内容（D17） |
| 节点凭据（UUID/密码） | live config 泄露 | 0640 `root:mihomo`；`/home/Mirage/mihomo` 0750（mihomo:mihomo），仅 root 与 mihomo 用户可访问 |
| controller API | 本地任意进程可改配置 | 只绑 `127.0.0.1`；随机 `secret`（32 hex，init 生成）；systemd 用户隔离 |
| 订阅传输 | 明文 HTTP 被旁路/篡改 | 默认要求 HTTPS；`http` 非 loopback 必须显式 `allow_insecure_http: true`（init 警告）；订阅拉取始终校验证书、失败不重试不跳过（§7.2）；节点自身 `allowInsecure` 仅影响 mihomo 对该节点的 TLS 校验并产生警告（D17），与订阅拉取分层 |
| 内核/二进制的供应链 | 恶意替换 | 源码构建；发布提供 SHA-256 校验和；systemd 限制写路径 |
| 面板会话/口令 | 弱口令/未授权访问/CSRF | 默认仅 `127.0.0.1`；argon2id + 内存 session + CSRF/Origin + 限流 + 可选 TOTP；原生 HTTPS（D18）或 TLS 反代；TLS 启用时强制 `cookie_secure=true`；见 §11.4/§16.10 |
| 订阅档案/备份 | 节点凭据落盘/导出泄露 | 档案与备份目录 0700/文件 0600；导出需鉴权；备份提示含节点凭据、不入库；审计/日志不写凭据；面板写路径规范化错误不回显凭据 |
| 面板 TLS 私钥 | 私钥泄露 → 中间人/会话劫持 | `/home/Mirage/config/tls/panel.key` 0600、目录 0700；证书轮换流程见 [ops-runbook.md](ops-runbook.md)；旧自签证书仅归档，不因迁移复制到仓库 |

### 11.2 systemd 加固（模板）

`mirage-sync.service`：

```ini
[Service]
Type=oneshot
ExecStart=/home/Mirage/bin/mirage sync
SuccessExitStatus=0 75
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=no
ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state
ReadOnlyPaths=/home/Mirage/config
NoNewPrivileges=yes
```

`mirage-kernel.service`（D18 模板，替代旧 `mihomo.service.example`）：`ExecStartPre=/home/Mirage/bin/mirage sync --no-reload`、`ExecStart=/home/Mirage/bin/mihomo -d /home/Mirage/mihomo`；`AmbientCapabilities/CapabilityBoundingSet=CAP_CHOWN CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`（`CAP_CHOWN` 用于 `ExecStartPre` 把 live 属组设为 `mihomo`，见 `3c439d8`）、`DeviceAllow=/dev/net/tun rw`、`LimitNOFILE=1000000`、`NoNewPrivileges=yes`、`ProtectSystem=strict`、`ProtectHome=no`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`、日志走 journald。
`mirage-panel.service`：`After/Wants=mirage-kernel.service`、`ExecStart=/home/Mirage/bin/mirage serve`、`Restart=always`、`NoNewPrivileges=yes`、`ProtectSystem=strict`、`ProtectHome=no`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`；`ExecStartPre` 检查 `/home/Mirage/config/panel.yaml` 存在。
`mirage-sync.service`（仅 sync-only）：见上；`mirage-sync.timer` 仍为 `OnBootSec=45s`/`OnUnitActiveSec=30min`/`Persistent=true`。生产（标准布局）直接使用这些模板；旧 `/home/Mirage` 的 unit 已归档（§6.1）。

### 11.3 3x-ui 侧注意事项（运维文档必须写）

- 3x-ui 仍是受支持的来源之一（Clash 订阅经 D17 透传）；也可使用通用 Clash YAML、Xray base64/明文 URI 订阅或节点 URI / `source.nodes`。
- `subHwidRejectWithConfig`：HWID 设备数超限时 3x-ui 可能返回"能连上但不可用"的配置而不是 404，导致 Mirage 静默拉到废节点。**给服务端单独建 client/sub，不与手机复用**；连通性探测默认关闭，开启后也无法区分"节点坏"与"线路坏"，需配合面板侧观察。
- 订阅路径 `/mihomo/<sub-id>` 是固定别名；`subClashEnable` 关闭时该路径不可用（404）。
- Reality 四坑见 §12.3。
- 上游面板的 HTTPS 证书过期会直接导致每次同步 69（§16.19 生产事件）；证书续期后下一轮同步（内置调度或 timer）自动恢复，不应通过跳过 TLS 校验规避。
- 通用订阅的常见问题：base64 解码失败、URI 列表含不支持协议、节点 URI 缺少必填字段、订阅返回 HTML 登录页；均按 §7.2 报错且不回显凭据（D17）。

### 11.4 阶段二：面板进程安全（2026-12-14 新增；2026-12-15 第二轮按 D18 更新）

- **监听与原生 HTTPS**：`mirage serve` 默认只监听 `127.0.0.1:8081`；对外暴露必须启用原生 HTTPS（`panel.yaml tls.*`，D18）或经 TLS 反代。启用 `tls.*` 时证书在启动时加载，缺失/不可读/无效/不成对/非绝对路径 → 启动失败退出 **78**，不降级为 HTTP；TLS 1.2+，`ServeTLS` 启用 HTTP/2；启动日志记录 `scheme`；`/ui` 与 `/ui/` 由 server 302 到 `/`。**生产（2026-12-15 第二轮迁移后）为面板原生 HTTPS `:8443`**，不再有 nginx/`mirage-dashboard.service`；`--pprof` 未启用（6060 不监听）。
- **TLS 与 Cookie**：`tls.*` 且 `auth.enabled=true` 时强制 `auth.cookie_secure=true`（否则启动失败）；对外禁止明文 HTTP。`scripts/install.sh` 强制：非 loopback 监听必须提供 `--tls` 或 `--tls-cert/--tls-key`；`--no-auth` 仅允许 loopback。原生 HTTPS 由部署者使用自签证书（`--tls`，10 年、SAN 含主机名/本机 IPv4/127.0.0.1/localhost/`--tls-san`）或受信任证书；自签需客户端手动信任或使用内网 CA，轮换见 [ops-runbook.md](ops-runbook.md)。
- **认证**：默认单管理员；口令 argon2id 哈希存用户文件（`panel.yaml` 的 `auth.file`，0600）；新部署由 `install.sh --admin-password` 经 stdin 生成哈希（不进入 argv/日志；不传时生成随机强密码仅输出一次）或部署者手工设置；**仓库/文档不写任何真实口令**。session cookie `mirage_session`（`HttpOnly`、`SameSite=Lax`、`Path=/`；`Secure` 由 `auth.cookie_secure` 控制，TLS 下强制 true）+ CSRF token；可选 TOTP；登录失败限流（令牌桶 10/min、连续失败 5 次锁 5 分钟）。
- **鉴权中间件挂载**：仅在 `auth.enabled=true` 时挂载 `/api/v1/auth/*` 并保护全部 `/api/v1/*`；未启用时这些路径落入 SPA 回退（GET 返回 HTML），非 GET 不校验 CSRF。默认仍仅本机监听；`--no-auth` 仅 loopback 且不建议对外。
- **授权面**：面板 API 全部要求会话（`/healthz` 与静态资源、`/sub/{token}` 例外）；SSE 同样鉴权；危险操作（关闭全部连接、覆盖配置）需二次确认；写操作成功/失败均写操作审计（O4）。
- **前端**：无外链 CDN/字体；构建产物内嵌；当前**未设置 CSP 响应头**（也无外链资源）；如将面板暴露到更大范围，建议在反代层补充 CSP。未实现 SRI（单二进制内嵌静态资源）。图表全部本地 uPlot+SVG，不引入 ECharts/运行时图表库（D13）。
- **密钥**：mihomo Secret、Xray API 凭据、TLS 私钥只存服务端文件（0600）；前端永不接触 secret（同源后端代理）；日志/审计/错误响应统一脱敏；`source.url` 节点 URI 与 `source.nodes` 不进入日志/错误回显（D17）。
- **审计**：配置 apply 写 `history_dir/audit.jsonl`（time/actor/action/result/sha/diff/message）；17 类写操作写 `history_dir/actions.jsonl`（环形 200 条 + 追加文件；不含请求体/凭据/配置内容）；定时同步不写 actions 审计（D18）；登录等认证事件写结构化 slog。内核切换/双核并存未实现。
- **部署安全边界**：标准 unit 以 root 运行但启用 `ProtectSystem=strict` + 最小 `ReadWritePaths`（内核需 TUN capabilities 与 `DeviceAllow=/dev/net/tun`）；生产 TUN 默认关闭（`--no-tun`）；旧 `/home/Mirage` 归档目录不对外服务，仅用于追溯/回滚，其中非 git 部署文档与初始密码文件处置仍待用户确认（§14）。
- **不做**：不自建用户体系（多租户/计费）、不开放匿名只读、不把面板端口默认暴露到公网、不做只读账号/角色（仍待确认，§14）。

---

## 12. 兼容性与 POC 验证清单

> POC 依赖真实 3x-ui/mihomo 环境，是 M8（真机验收）的前置项；POC-1/2/3 已回填，POC-4/5 的沙箱部分已完成，真机部分待用户环境。

### 12.1 POC-0 开发环境

- [x] 安装 Go 1.24+，`go version` 通过。
- [x] 获取 mihomo 目标版本二进制（linux/amd64），`mihomo -v` 通过。

实测（2026-12-04）：Go `go1.24.4`（Debian 13 apt）；mihomo `v1.19.34`（linux/amd64, compatible 版）。POC 文件在临时目录，未入库。

### 12.2 POC-1 订阅输出形态（阻塞 M2 及以后）

```bash
# 在能访问面板的机器上执行；注意 sub-id 不要贴到公开 issue
curl -fsS -D /tmp/xui-headers.txt -o /tmp/sub.yaml   'https://panel.example.com:2096/mihomo/<sub-id>'
grep -iE 'profile-update-interval|subscription-userinfo|content-type' /tmp/xui-headers.txt
head -40 /tmp/sub.yaml
```

**实测记录（2026-12-04，凭据已脱敏）**：

- 响应头：`Content-Type: application/yaml; charset=utf-8`、`Profile-Update-Interval: 12`（小时）、`Subscription-Userinfo: upload=…; download=…; total=…; expire=0`；TLS 证书验证通过（无需 `-k`）。
- 输出 top-level 仅 `proxies` / `proxy-groups` / `rules`；**无** `mixed-port`/`dns`/`tun`/`external-controller`。
- 1 个 vless+Reality 节点；`proxy-groups` 仅 `PROXY`（select，含节点与 DIRECT）；`rules` 仅 `MATCH,PROXY`。
- 节点名形如 `<随机串>|<emoji>2.00TB`（带流量后缀）——可能随流量变化，D10 幂等判定需容忍不必要的重载。

**结论**：必须使用 overlay 提供运行配置；base 只提供节点与最简分组，符合 D2/D8/D9 假设。

### 12.3 POC-2 Reality 字段核查（阻塞补丁模板定稿）

逐项检查 reality 节点的字段，若缺失则用 patch 补：

| # | 字段 | 期望/后果 | 若缺失 |
|---|---|---|---|
| 1 | `reality-opts.support-x25519mlkem768: true` | 新版 Xray 的 Reality 强制后量子 key share，缺失常表现为 Timeout 而非明文报错 | 必须用 patch 补 |
| 2 | `servername` + `client-fingerprint` | 必须等于面板 inbound 配置；写错会被中间设备识别/握手失败 | patch 从 inbound 值注入 |
| 3 | `flow: xtls-rprx-vision` | 仅 TCP+TLS+Reality 组合有效；配错直接连不上 | 按 inbound 判断后 patch |
| 4 | `udp: true`（+ `packet-encoding: xudp`） | 模板默认可能关 UDP，影响 DNS/QUIC | patch 补 |

**实测记录（2026-12-04）**：该面板输出已包含表中 1–4 全部字段：`support-x25519mlkem768: true`、`servername`、`client-fingerprint: chrome`、`flow: xtls-rprx-vision`、`udp: true`。
**结论**：对该面板 `patches.yaml` 可留空；补丁引擎仍保留。另观察：share-link 订阅解出的 `sid` 与 Clash 输出的 `short-id` 不同（inbound 配置了多个 shortId），均可用；Mirage 只信订阅输出本身，不从 share-link 反推。

### 12.4 POC-3 内核校验与重载（阻塞 M5/M6）

```bash
mihomo -v
mihomo -t -f /tmp/sub.yaml; echo "exit=$?"      # 确认 -t 参数形式
# 启动测试实例（独立目录与端口，勿动生产）
mihomo -d /tmp/mihomo-test -f /tmp/sub.yaml &
curl -sS -H 'Authorization: Bearer <secret>' http://127.0.0.1:9090/version
curl -sS -X PUT -H 'Authorization: Bearer <secret>' -H 'Content-Type: application/json'   -d '{"path":"/tmp/mihomo-test/config.yaml"}'   'http://127.0.0.1:9090/configs?force=true' -w '%{http_code}
'
```

**实测记录（2026-12-04，mihomo v1.19.34）**：

- `mihomo -t -f <file>` 与 `mihomo -d <dir> -t -f <file>` 均可用；合法配置 exit 0（`configuration file ... test is successful`），坏 YAML exit 1（`test failed`）。
- `PUT /configs?force=true`：`path` 在 `-d` 工作目录之外 → **400** `path is not subpath of home directory or SAFE_PATHS: ...`；在 `-d` 内 → **204**（带与不带 `force=true` 均 204）。
- `-d` 内坏 YAML → 400（`yaml: ... did not find expected node content`），运行中实例不受影响（`/version` 仍 200、代理仍可连）。
- 直连与经代理的 `generate_204` 均返回 204（< 1s），节点可用。

**设计含义**：live config 必须位于 mihomo `-d` 目录内（§7.1 步骤 10 的注记成立）；重载返回 4xx/5xx 一律按"重载失败 → 回滚"处理。

### 12.5 真机验收（本地参考 + 目标 VPS）

**POC-4 TUN 冒烟**（历史 gate）：在目标 VPS（或同发行版虚拟机）验证 mihomo 以非 root + `CAP_NET_ADMIN` 能创建 TUN、`auto-route` 生效、DNS 劫持生效、经 `mixed-port` 与直连两条路径的连通性。目标 VPS 确认为 **Debian 12 arm64**，仍待用户执行 `scripts/e2e-real.sh --with-tun` 后回填 §12.7 与 [CHANGELOG](../CHANGELOG.md)（**⏳，TUN 未验证**）。

**2026-12-15 第二轮：本机真机验收（参考，不替代 VPS/TUN）**：用户要求以本机环境作为真机验收参考——Debian 13 amd64 + 真实 mihomo v1.19.34 + 真实订阅（base64 URI，1 个旧式 SS + 5 个 VLESS Reality，共 6 节点；真实凭据仅写入生产 0600 配置）+ 标准布局生产部署；**TUN 关闭**（`--no-tun`，符合生产默认）。验收覆盖：`scripts/e2e-real.sh`（真实订阅 + 真实 mihomo，临时沙箱）、真实同步（exit 0、`proxy_count=6`、live/last-good 更新、controller 6 节点）、节点延迟探测、经 mixed-port 的代理连通性、面板原生 HTTPS 登录/9 tab/API、旧 `/home/Mirage` 归档与回滚保留。完整结果见 §16.20；**TUN 路径与 Debian 12 arm64 VPS 安装/重启/timer 仍为 ⏳**，不得用本机参考验收替代。

### 12.6 POC-5 故障演练（M8 验收时执行）

- 面板不可达 → sync 退出 75/0（按模式），live config 不变。
- 上游返回坏 YAML → 退出 69，live 不变。
- 手工造一份 `mihomo -t` 不通过的候选（如 patch 注入非法字段）→ 退出 78，live 不变，unit 标红。
- 重载时把 controller 指向错误端口 → 触发回滚，退出 75。
- 日志/`state.json`/`ps` 检查无 sub-id 泄露。

交付物：`scripts/e2e-real.sh`（默认关闭 TUN、只在临时目录操作、含首项故障演练与 `--no-reload` 语义检查；`--url` 接受订阅 URL 或节点 URI）。2026-12-15 第一轮在开发机（Debian 13）以**合成订阅 + 真实 mihomo v1.19.34** 沙箱重跑 **PASS=13 / FAIL=0**（未触碰生产，TUN 未启用）。2026-12-15 第二轮在本机以**真实订阅（6 节点 base64 URI，1 SS + 5 VLESS Reality）+ 真实 mihomo v1.19.34** 再次执行（TUN 未启用；真实凭据不入库）；PASS/FAIL 与覆盖项见 §16.20。Debian 12 arm64 VPS 安装/重启/timer 的真机执行仍待用户（⏳，见 [AGENTS.md](../AGENTS.md) §11）。

### 12.7 兼容性矩阵（POC 已回填）

| 组件 | 记录值 | 备注 |
|---|---|---|
| 3x-ui 版本 | 未回显（POC-1 未拿到版本号） | 3x-ui Clash 订阅仍受支持（D17 透传）；版本仍待确认 |
| mihomo 版本 | v1.19.34（linux/amd64, compatible） | POC-3 实测；2026-12-15 第二轮生产仍为 v1.19.34；支持 MLKEM 字段 |
| mihomo `-t` 参数 | `-t -f <file>`（可选 `-d <dir>`） | exit 0 通过 / 1 失败 |
| 订阅来源（第一轮） | 3x-ui Clash 订阅（https，默认 2096；TLS 验证通过） | 响应头 `Profile-Update-Interval: 12` 小时；2026-12-14 旧生产上游证书过期（历史事件，§16.19.4） |
| 订阅来源（第二轮，通用格式） | base64 URI 列表（1 个旧式 SS + 5 个 VLESS Reality，6 节点；无 `Subscription-Userinfo` 头） | 真实凭据仅本地/生产 0600 配置；mihomo `-t` 通过、6/6 节点延迟可达（约 0.3–1.7s）；详见 §16.20，真实节点信息不入库 |
| 目标发行版 | **Debian 12 arm64**（用户 VPS，2026-12-04 确认）；开发/本机参考环境 Debian 13 amd64 | 本机参考验收已执行（2026-12-15 第二轮，TUN 关闭）；Debian 12 arm64 VPS 安装/重启/timer/POC-4 仍 ⏳ |
| Mirage 自身验证环境 | Debian 13 trixie + Go 1.24.4 | 真实 E2E 使用真实 mihomo v1.19.34；2026-12-15 第二轮生产为 linux/amd64（版本/commit 见 §16.20） |
| Xray（可选） | Xray-core v26.11.9（沙盒） | 仅 `-tags xray` 构建；生产未启用；统计需在 Xray 配置开启 `policy.system.stats*`（§16.6） |

---

## 13. 退出码

| 码 | 名称 | 含义 | unit 视为成功？ |
|---|---|---|---|
| 0 | OK | 成功，或 no-op | ✅ |
| 64 | EX_USAGE | 参数/用法错误 | ❌ |
| 65 | EX_DATAERR | 本地输入（sources/overlay/patches，含 `source.url` 节点 URI 与 `source.nodes` 非法）不合法 | ❌ |
| 69 | EX_UNAVAILABLE | 订阅源不可用/认证失败/上游内容不可解析（含 base64/URI 规范化失败）/TLS 证书校验失败 | ❌ |
| 70 | EX_SOFTWARE | 内部错误，或回滚也失败需人工介入 | ❌ |
| 71 | EX_OSERR | 环境问题（mihomo 二进制缺失、目录不存在等） | ❌ |
| 74 | EX_IOERR | 本地读写/rename/fsync 失败 | ❌ |
| 75 | EX_TEMPFAIL | 临时失败（网络/controller 不可达/重载失败已回滚/锁占用） | ✅（`SuccessExitStatus=0 75`） |
| 78 | EX_CONFIG | 候选配置被本地检查或 `mihomo -t` 拒绝；live 未被替换。**`mirage serve` 启动配置错误同样返回 78**（`panel.yaml` 非法、`auth.enabled=true` 缺 `auth.file`、`tls.*` 证书加载失败、TLS+auth 未设 `cookie_secure` 等） | ❌ |

`--no-reload` 下的映射见 §7.3（可恢复失败在 live 存在时退出 0）。面板手动同步（`POST /api/v1/sync/run`）原样透传 sync 的退出码语义（§16.15）。内置定时同步只是以子进程执行同一 `mirage sync` 命令，不改变退出码/状态语义（§7.6）。

---

## 14. 未决问题与待回填（2026-12-15 第二轮后）

**已解决（历史记录）**

1. ✅ POC-1：输出仅 `proxies`/`proxy-groups`/`rules`，无运行配置 → overlay 必需；节点名含流量后缀，可能变化（§12.2）。
2. ✅ POC-2：该面板输出已含 MLKEM 等四字段 → `patches.yaml` 可留空，引擎能力保留（§12.3）。
3. ✅ POC-3：mihomo v1.19.34 实测；`-t` 与 `PUT /configs` 的路径限制已记录（§12.4/§12.7）。
4. ✅ Git 身份：owner=`cmsolcn`、module path=`github.com/cmsolcn/mirage`、LICENSE=MIT（2026-12-04）。
5. ✅ metacubexd 分发：2026-12-14 由自研面板取代。
6. ✅ 阶段二认证形态：单管理员 + 可选 TOTP 已实现（[security-totp.md](security-totp.md)）；只读账号/多用户角色仍未实现。
7. ✅ 面板↔同步器联动：O1 已实现（总览同步卡片 + 手动触发 + `/healthz`）。
8. ✅ 双核形态：按 `panel.yaml core.kind` 三选一（mock/mihomo/xray），不做双核并存；发布产物同时提供普通与 xray 变体（`make release`）。
9. ✅ `Profile-Update-Interval` 落库：订阅档案已同步该头为 `interval_hours`（2026-12-15，`715400b`；§16.12.1）。
10. ✅ 通用订阅/节点格式（D17）：2026-12-15 第二轮新增 `internal/subconv`，支持 Clash YAML / base64 URI / 明文 URI / 节点 URI / `source.nodes`（§7.5、§16.20）。
11. ✅ 简化部署（D18）：原生 HTTPS + 内置定时同步 + 两服务 + 一条命令安装；旧 `/home/Mirage` + nginx + timer 布局归档（§6.1、§16.20）。
12. ✅ 本机真机验收参考：2026-12-15 第二轮在本机以真实订阅 + 真实 mihomo + 标准布局生产完成（TUN 关闭）；见 §12.5/§16.20（不等同 Debian 12 arm64 VPS/TUN 验收）。

**仍待确认 / 待用户环境回填（不阻塞 v0.3.0 候选判定，但发布前须确认）**

1. **v0.3.0 tag 与 Release**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` 候选已扩展为 P9–P14 + O1–O5 + 2026-12-15 第二轮（通用订阅格式 D17、简化部署 D18、UI/图表优化、本机真机验收参考），tag 待用户确认。最终 tag 确认后需在最终 tag 提交上重新执行 `make release RELVER=0.3.0` 重建并上传 4 二进制 + SHA256SUMS；**构建产物不入库**；GitHub Release 需在网页上传附件（本机无 gh/token）。
2. **Debian 12 arm64 真机验收**：VPS 上的安装 → 重启 → 内置调度/同步连续成功、POC-4 TUN、POC-5 真机故障演练仍 ⏳（本机参考验收已执行但 TUN 关闭，见 §12.5/§16.20）。
3. **24h soak**：待目标机执行 `scripts/perf.sh --connections 5000 --soak 86400` 并回填 [perf-report.md](perf-report.md)；2026-12-15 完成的是 10s 压测与 120–300s 级别 soak（历史 P7）。
4. **浏览器 JS 堆 @5000 连接复测**：2026-12-15 第二轮截图/浏览器验证为演示数据 24 连接、堆见 §16.20；@500 的 2.4 MiB 与 @5000 的 5.2 MiB 为 2026-12-14 开发机实测（历史）；最终 @5000 复测待目标机 Chrome CDP。
5. **真实订阅与旧上游证书事件**：旧生产 3x-ui 上游证书过期（2026-12-14/15，69）已作为历史事件保留（§16.19.4）；2026-12-15 第二轮起生产使用通用格式真实订阅（base64 URI，6 节点）并完成真实同步/延迟/代理验证（§16.20）。真实节点信息/订阅地址不入库；如后续再次出现 TLS 证书过期仍按 §7.2 处理，不跳过校验、当前无自定义 CA 配置项。
6. **自适应同步周期**：`Profile-Update-Interval` 已在订阅档案落库并展示，但同步仍为固定 30 分钟（内置 `auto_interval` 配置或 sync-only timer）；按订阅间隔自适应调度未实现（候选）。
7. **节点自动分组**：`include` 正则自动分组未实现（v0.1 用 `*`/`$ALL` 手动布局；候选）。
8. **多用户/只读账号/角色**：未实现；当前单管理员 + 可选 TOTP。是否增加只读账号待确认。
9. **3x-ui 版本**：未回显；如需精确兼容性记录，待面板确认。
10. **其它部署目标**：路由器/NAS/OpenWrt、容器镜像与 rootless 模式未实现；列为后续候选（标准 unit 以 root 运行并用 systemd 沙箱收敛写路径；旧 `www` 布局已归档）。
11. **面板 live 配置结构化表单**：未实现（当前为运行时设置表单 + 原文编辑；见 D15 实现现状与 §16.5）。
12. **旧归档/旧布局处置**：旧 www/nginx 归档、旧标准布局目录（`/opt/mirage` 等）、旧 unit/nginx 配置/证书与非 git 文档已在第五轮清理；迁移快照/回滚备份存于 `/home/Mirage/backup/`；旧初始管理员密码文件已删除。
13. **TUN 真机**：生产与本次本机验收均 `--no-tun`；TUN 能力保留但真机路径仍待目标 VPS 验证（§12.5）。

---

## 15. 调研参考

> 以下为立项调研来源，外部信息需经 POC 复核后采信。

| 主题 | 链接 |
|---|---|
| mihomo API（`PUT /configs?force=true`、`SAFE_PATHS`） | https://github.com/metacubex/meta-docs/blob/master/docs/api/index.md |
| NixOS mihomo 模块（systemd capabilities 模板） | https://github.com/NixOS/nixpkgs/blob/master/nixos/modules/services/networking/mihomo.nix |
| 3x-ui issue：对 `proxy-providers` 支持不完整 | https://github.com/MHSanaei/3x-ui/issues/6363 |
| proxy-fleet（最接近的前作：从节点 API 生成 YAML） | https://github.com/imraywang/proxy-fleet |
| clash-for-linux（部署脚本/架构识别/端口冲突/systemd 封装） | https://github.com/hhk0571/clash-for-linux |
| Reality 适配踩坑记录（MLKEM 等） | https://bbs.huaweicloud.com/blogs/526766 |
| 3x-ui 项目 | https://github.com/MHSanaei/3x-ui |
| mihomo 项目 | https://github.com/MetaCubeX/mihomo |

### 附录 A：Route A（零代码快速验证）

在写代码之前，可用 mihomo 的 `proxy-providers` 直接消费 3x-ui 订阅，10 分钟内验证"节点 + 链路"是否可用：

```yaml
proxy-providers:
  xui:
    type: http
    url: "http://panel.example.com:2096/mihomo/<sub-id>"
    interval: 21600
    path: ./providers/xui.yaml
    health-check: { enable: true, url: "http://www.gstatic.com/generate_204", interval: 300 }
proxy-groups:
  - { name: PROXY, type: select, use: [xui] }
```

Route A 的缺口：**provider 不支持逐节点打补丁**（Reality 字段缺失时无解），也无法在本地 overlay 中控制节点名/分组细节。
因此：**先 A 后 B**——A 用来验证基础设施与节点，B（本项目）用来长期维护与纠偏。若 POC 证明 A 完全够用，B 的价值就只剩 overlay 合并与安全下发，届时再决定是否继续投入。

---

## 16. 统一面板（Panel v2，阶段二）

### 16.1 结论与范围（2026-12-14 用户确认；2026-12-15 收尾）

- 面板**并入 Mirage 仓库**，Mirage 重构为「面板 + 同步器」统一项目。
- 沿用历史调研（panel-v2-proposal，已删除，查 git 历史）的结论与架构；**本章为阶段二唯一事实来源**。
- 后端采用 Go 单二进制：`mirage serve` 常驻面板；`sync/init/status/rollback/version` 保持 oneshot（D12）。
- 前端 SolidJS + Vite + uPlot + 虚拟表格（D13）；通道/内存策略见 D14；配置安全下发见 D15；Xray 直连见 D16。
- **范围**：mihomo 面板（P1–P3）+ Xray 面板（P4）+ 体验/安全/性能（P5–P7）+ 订阅档案/用量/备份/设置/DNS（P9–P14）+ 同步联动与交互/功能补齐（O1–O5）+ **2026-12-15 第二轮**：通用订阅/节点格式（D17）、简化部署（D18）、UI 布局与 Kumo 风格图表优化、本机真机验收参考；不做多租户/计费/订阅转换器（N9/N10）。
- **当前状态（2026-12-15 第二轮）**：P0–P14、O1–O5 全部完成；`v0.2.0/v0.2.1/v0.2.2` 为已发布正式 tag，`v0.3.0` 候选（含第二轮）待用户确认，最新正式 tag 仍为 `v0.2.2`。`mirage serve` 的 UI 规范、组件与截图见 [panel-ui.md](panel-ui.md) 与 [screenshots/README.md](screenshots/README.md)；第二轮验收见 §16.20。

### 16.2 进程与打包

| 项 | 决策 |
|---|---|
| 二进制 | 单静态二进制 `mirage`；`serve` 前端资源用 `embed` 内嵌（`internal/panel/webui`）；`make build` 默认不含 Xray，`make build-xray` / 发布 xray 变体启用 |
| 监听 | 默认 `127.0.0.1:8081`；`--listen` 覆盖；`panel.yaml tls.*` 启用**原生 HTTPS**（D18，如 `0.0.0.0:8443`；TLS 1.2+、HTTP/2；证书加载失败退出 78）；对外必须原生 HTTPS（§11.4）或 TLS 反代；生产为面板原生 HTTPS :8443，**无 nginx** |
| 调试端口 | `--pprof` 可选，仅 `127.0.0.1:6060`，默认关闭；生产未启用；压测脚本用临时 mock 实例自行开启 |
| systemd | 标准部署两个常驻服务：`deploy/mirage-kernel.service`（mihomo；`ExecStartPre` 预同步）与 `deploy/mirage-panel.service`（`serve`，原生 HTTPS + 内置定时同步）；`mirage-sync.service/.timer` 仅 sync-only 安装使用；旧 `mirage-dashboard.service`（nginx）已退役（D18） |
| 配置 | `panel.yaml`（监听/TLS/认证/内核地址/配置下发/订阅档案/同步联动含 `sync.auto_interval`），与三份输入配置分离；0600 |
| 定时同步 | 面板部署：内置 `sync.auto_interval`（标准安装 30m；首次在 interval 后触发；与手动触发互斥跳过；不写 actions 审计/不更新 `last_run`；§7.6）；sync-only：`mirage-sync.timer` |
| 兼容 | `mirage sync` 的 CLI/退出码/状态文件不变（回归测试门禁） |
| 开发模式 | `--mock-core --mock-connections N` 使用确定性假内核；不连接真实 mihomo、不触碰 live；用于 UI/压测/截图 |

### 16.3 目录与依赖方向

```
cmd/mirage
internal/cli            → internal/panel, internal/app
internal/subconv        通用订阅/节点 URI 规范化（D17；config/app/profiles 共用，无 I/O）
internal/panel
  server/               路由、中间件、静态资源、SSE、config/apply 进度
  hub/                  单例上游流、环形缓冲、fan-out
  core/                 统一 Core 接口与数据模型（Connection/Stats/Proxy/Rule/Config 等）
  adapters/mihomo/      REST + HTTP 流（/traffic /connections /memory /logs）
  adapters/xray/        gRPC（build tag xray）+ 配置校验/应用
  configstore/          草稿、校验、diff、apply、last-good、审计（FileStore/MockStore/XrayStore）
  profiles/             订阅档案、内置订阅、用量解析、备份 bundle；写路径经 subconv 规范化（D17）
  syncview/             state.json 安全子集投影（O1）
  audit/                写操作审计（O4；环形 200 + actions.jsonl）
  auth/                 argon2id、session、TOTP、CSRF、限流
  panelcfg/             panel.yaml 严格解析与默认值
  mock/                 确定性假内核（UI/压测/截图）
  webui/                内嵌前端资源（make web-build 生成 dist，产物不入库）
web/                    SolidJS 源码（Vite；构建到 internal/panel/webui/dist）
api/openapi.yaml        HTTP/SSE 契约（v0.3.0 全量：56 ops / 50 paths / 69 schemas）
```

依赖方向：`cli → panel → {server, hub, core, adapters, configstore, profiles, syncview, audit, auth, panelcfg} → model`；`profiles` → `subconv`；面板可复用 `validate/fsutil/deploy/state/log` 的既有安全模式；**同步流水线不得反向依赖面板**。同步侧：`cli → app → {config, fetch, subconv, merge, patch, validate, deploy, state} → model`；`config` → `subconv`（节点 URI 校验）。

### 16.4 数据通道与内存预算

- mihomo：`/traffic`、`/connections?interval=ms`、`/memory`、`/logs` 各一条上游流；`/connections` 全量快照由 `core` 转为增量事件。
- Xray：`StatsService` 1s 轮询聚合 + `Handler/Routing` 按需调用；不做流式连接列表。
- SSE 事件：`traffic`（1s）、`connections`（增量+周期全量）、`logs`（tail）、`state`（sync/内核状态）；`/api/v1/events` 单条上游流。
- 预算（CI / 压测门禁）：

| 指标 | 上限 | 测量方式 | 2026-12-15 状态 |
|---|---|---|---|
| 首屏 JS gzip / CSS gzip | 120KB / 15KB | Vite 构建报告脚本（`make web-check`） | ✅ **94.3KB / 14.6KB**（2026-12-15 第五轮 v3.2；第四轮 93.0/14.5KB、第三轮 89.4/14.3KB、第二轮 80.3/13.9KB；CSS 余量约 0.4KB） |
| 浏览器 JS 堆 @500 连接 | 25MB | Chrome CDP `HeapProfiler.collectGarbage` 后 `Runtime.getHeapUsage` | ✅ 2026-12-15 第五轮 v3.2（mock 5000 连接）：各页 **2.0–4.3MiB**（总览 2055KiB/442 DOM、连接 4220KiB/469、代理 2156/349、订阅 2171/257、规则 2218/307、日志 2180/218、流量 2310/213、离开连接页回总览 2543KiB/442）；24 连接采集 3.3–4.8MiB；@5000 目标机复测仍 ⏳ |
| 面板后端 RSS @5k 连接 | 80MB | 压测 + `ps`/pprof | ✅ 5k 压测负载 23.6MB（第一轮数据，未重跑）；**生产面板 RSS 15–28MB（当前 ≈17MB）**；mihomo 内核 RSS 58.5–73MB（当前 ≈58.5MB，迁移后新进程；RssAnon≈33MB、RssFile≈37.6MB 映射；最小合成配置≈45.9MB、加 GEOIP≈46.9MB）属内核进程、不计入 |
| 空闲 CPU | 1% | 24h soak | ⏳ 待 24h soak |
| 24h 内存漂移 | +5% 内 | soak 报告 | ⏳ 待 24h soak（120–300s 采样无泄漏迹象） |

> 预算口径：面板后端 RSS 不含 mihomo 内核自身内存（生产 mihomo 58.5–73MB 属内核进程，第五轮当前 ≈58.5MB；RssAnon≈33MB、RssFile≈37.6MB 含二进制/geodata 映射；同机最小合成配置 1 节点无 GEOIP≈45.9MB、加 GEOIP+Country.mmdb≈46.9MB；旧归档 mihomo 曾≈109MB）；生产面板 RSS 15–28MB（第五轮当前≈17MB；第三轮登录修复前曾≈98MB、旧面板≈20.5MB）。任何一项超预算：先优化，不得直接放宽阈值；不建议随意调 `GOGC/GOMEMLIMIT`（`GOMEMLIMIT` 可限制但增加 GC/CPU，当前未改动）。浏览器 JS 堆第三/四/五轮对比（同一 mock 5000 连接、CDP GC 后）见 §16.20.8/§16.20.9/§16.20.10/[perf-report.md](perf-report.md)。

### 16.5 配置下发与安全（P3，2026-12-14 落地；2026-12-15 核对行为差异）

- 流程（D15）：表单/原文 → L1 → 内核原生校验 → diff → 原子写 → 重载/重启 → 探测 → 失败回滚 last-good。
- 认证：默认单管理员；argon2id 口令 + 签名 session cookie（`HttpOnly`/`SameSite=Lax`/`Secure` 可选）+ 可选 TOTP；登录限流；CSRF token；无外链资源（见 §11.4）。
- 密钥：mihomo Secret / Xray API 凭据只存服务端 0600 文件；前端永不接触 secret；日志/审计全脱敏。
- 危险操作（关闭全部连接、覆盖配置等）需要二次确认；所有 apply 写审计（who/when/diff hash/result）。

**P3 落地与当前行为**：

- 目标文件：`mirage serve` 面板编辑**当前 mihomo live 配置**（`config.live_path`，默认 `/home/Mirage/mihomo/config.yaml`），不是订阅输入层；面板 apply 后若下次 `mirage sync` 运行会按输入重新渲染覆盖——P3 明确此边界，输入层编辑留待后续。
- 端点（`/api/v1/config/*`）：`GET edit`（live 原文 + sha256 + 路径）、`POST validate`（L1 + `mihomo -t`，错误返回可读 stderr 摘要）、`POST diff`（行级近似 diff：公共前后缀 + 变更块，返回 unified 文本与 added/removed 计数）、`POST apply`（校验→备份→原子写→重载→探测，失败自动回滚）、`GET apply/progress`（应用阶段）、`GET history`（最近审计，默认 20 条，最大 200）。
- **状态码与回滚语义（按 2026-12-15 代码实测）**：
  - 内容与当前 live 相同 → 200 `applied=false`（no-op，不重载）；
  - L1 或 `mihomo -t` 失败 → **400** `invalid=true`、`rolled_back=false`，live 字节不变；
  - 重载/探测失败且**回滚成功** → **500** 且 `rolled_back=true`（已回滚到应用前版本，前端提示“配置被内核拒绝，已回滚”）；
  - **回滚也失败** → **500** 且 `rolled_back=false`（需人工介入；旧稿在 P3/P4 处写 `rolled_back=true` 有误，已修正）；
  - 其它 apply 失败（读 live/备份/写临时文件/原子写/无 controller 等）→ 500，`rolled_back=false`；
  - 未配置 `config.live_path` 时配置写接口返回 **501**。
- **应用进度**：`GET /api/v1/config/apply/progress` 返回 `{stage, finished, started_at?, error?}`，阶段为 `idle/validating/writing/reloading/probing/done/failed`。mihomo `FileStore` 通过 `SetOnStage` 报告真实阶段；`MockStore` 仅报告 `validating/writing`；**`XrayStore` 未实现 `SetOnStage`，Xray apply 期间进度可能停留在 `validating` 直到 `done/failed`**（已知差异，前端轮询失败不阻塞应用）。
- apply 写入前把当前 live 备份到 `config.history_dir`（默认 `/home/Mirage/state/panel-history`，0600）；原子写（0640、属组 `config.group`）；随后 `PUT /configs?force=true` 重载并探测 `GET /version`；失败用备份回滚并再次重载（复用 `internal/deploy`）。
- 审计：`history_dir/audit.jsonl`（0600，每次 append 一行 JSON：time、actor（P6 前固定 `local`）、action、result（applied|rolled-back|rollback-failed|no-op|invalid）、sha256 前后、diff hash、message），日志/审计不写入配置内容。
- 开发模式：`--mock-core` 使用内存 Store（走校验但不调用 mihomo，便于 UI 开发）；真实模式未配置 `config.live_path` 时写接口返回 501。
- 校验工作目录：`config.workdir` 必须是 mihomo 实际工作目录（含 `geoip.dat`/`geosite.dat`/`country.mmdb` 等），标准布局为 `/home/Mirage/mihomo`（实际布局见 §6.1）；若指向空目录，`mihomo -t` 可能尝试联网下载 geo 文件而超时（P3 实测）。
- **配置编辑形态**：当前为「运行时设置表单（`PATCH /api/v1/configs/runtime`，只改运行态、不落盘、不写 live、不进 last-good/审计；Xray 模式隐藏）+ live 原文编辑器（走 D15）」。live 的结构化表单编辑未实现；D15 的“表单+原文”在现版本体现为这两条路径，若后续新增结构化表单须接入完整安全流水线。
- 安全边界：P3 起「面板不得直接写 live」由 `configstore` 单测覆盖（坏配置 live 不变、重载失败回滚）；P6 加鉴权/CSRF 后开放远程监听。

### 16.6 Xray 适配（v1 边界，P4/P4.2；2026-12-15 核对）

- 能力：统计（inbound/outbound/user；tag 形如 `<level>>>>[name]>>>traffic>>>uplink|downlink`）、配置查看/校验/应用/重启、Handler/Routing 热操作（按 xray-core 版本做能力位探测）。
- 降级：无连接列表 → 只展示按 tag 聚合；`/logs` 无推送 → 轮询 journal（当前日志页在 Xray 模式不显示，见下）。
- 配置应用：`xray run -test -c <tmp>.json` → 备份 → 原子写 → 重启（`config.restart_argv`，默认 `systemctl restart xray`，参数数组不拼 shell）→ 健康探测（gRPC `GetSysStats`）→ 失败回滚并再次重启/探测。
- 构建：xray build tag 引入 grpc/protobuf；无 tag 构建时面板显示"未编译 Xray 支持"；`make build-xray` 或发布 xray 变体。
- **当前页面集（2026-12-15）**：Xray 模式可见 **总览 / 流量 / 订阅 / 配置 / 设置** 5 个 tab；连接/代理/规则/日志返回 501 并在前端隐藏。总览以「标签流量」表替代热门代理/规则命中/延迟卡。
- **标签聚合**：`GET /api/v1/xray/tags` 返回 `[{kind,tag,up,down}]`（inbound/outbound/user，排除 `api`）；mihomo 或不支持的内核返回 501；前端总览页在 xray 模式展示「标签流量」表（5s 刷新）。
- **统计前置条件（实测）**：Xray-core v26.11.9 需在核心配置显式开启 `policy.system.statsInboundUplink/statsInboundDownlink/statsOutboundUplink/statsOutboundDownlink`；未开启时 `QueryStats` 返回空、面板总览流量恒为 0；前端在标签为空时展示提示（i18n zh/en）。
- **状态码与回滚语义**：校验失败 → 400 且 live 不变；重启/探测失败且回滚成功 → 500 `rolled_back=true`（`ErrRolledBack`）；回滚也失败 → **500 `rolled_back=false`**（`ErrRollbackFailed`，message 提示人工介入；旧稿写 `rolled_back=true` 有误，已修正）；所有结果写审计。
- **进度差异**：XrayStore 未实现 `SetOnStage`，apply 进度可能停在 `validating` 直到 `done/failed`（§16.5）。
- 验证：configstore 单测（注入 Runner/Restart/Probe）覆盖 no-op、成功、校验失败、重启失败回滚、探测失败回滚、回滚失败；Xray-core v26.11.9 沙盒实测 validate 200/400、真实 apply 触发重启并通过探测、相同内容 no-op、注入重启失败后 500 `rolled_back=true` 且 live 字节不变、xray 存活、审计完整。
- P8.7 交互：provider 详情 `GET /api/v1/providers/{name}`、连接详情只读 Dialog；Xray 模式开放「配置」tab（复用 `XrayStore` 安全下发，隐藏 mihomo 专属运行时设置/缓存清理）。

### 16.7 里程碑 P0–P14 / O1–O5（全部完成；验收证据见 §16 与 CHANGELOG）

| 里程碑 | 交付摘要 | 状态 | 关键验收/证据 |
|---|---|---|---|
| P0 | OpenAPI、mihomo mock、`internal/panel` 骨架、`serve` 空壳、web 脚手架、预算脚本 | ✅ 2026-12-14 | `make check`；`serve --mock-core` 启动；`make web-check` 门禁 |
| P1 | hub + mihomo 只读（总览/流量/连接/代理/规则/日志）+ SSE + 前端三页 | ✅ 2026-12-14 | 单上游流；500 连接渲染；mock 集成测试 |
| P2 | 交互：关连接、切换、测速、provider、规则禁用、日志级别 | ✅ 2026-12-14 | 操作幂等/错误可读；mock 状态机 |
| P3 | mihomo 配置安全下发：校验/diff/apply/reload/回滚/审计 | ✅ 2026-12-14 | 坏配置不落 live；回滚场景测试；§16.5 |
| P4 | Xray v1：gRPC 统计、tag 聚合、配置校验/应用/重启、降级 | ✅ 2026-12-14 | Xray-core v26.11.9 沙盒；xray build tag；§16.6 |
| P5 | 主题/i18n/移动端/可访问性 | ✅ 2026-12-14 | 主题/语言持久化；AA 对比度抽检；5 个 vitest |
| P6 | 认证/TOTP/CSRF/限流/审计、systemd、install.sh 扩展 | ✅ 2026-12-14 | 安全清单；未登录 401、CSRF 403；systemd verify |
| P7 | 性能专项：5k 压测、soak、预算门禁、连接通道放大修复 | ✅ 2026-12-14 | RSS@5k 23–39MB；JS/CSS 预算；§16.11 |
| P8 | v0.2.0 发布（随后 v0.2.1/v0.2.2 增量发布） | ✅ 2026-12-14 | tag `v0.2.0/v0.2.1/v0.2.2` 已推送；发布说明/清单/CHANGELOG |
| P8.5 | Kumo 参考 UI 重构（token/组件/总览/列表页/移动端/可访问性） | ✅ 2026-12-14 | token/组件规范；截图与预算；见 [panel-ui.md](panel-ui.md) |
| P8.6 | 运行时设置、缓存清理、规则命中/Provider、分组测速、日志运维 | ✅ 2026-12-14 | 7 条新路由；运行时 PATCH 不落盘 |
| P8.7 | Provider/连接详情、Xray 配置下发页与进度提示 | ✅ 2026-12-14 | `/providers/{name}`、XrayStore、详情 Dialog |
| P9 | 订阅档案与节点管理、内置订阅 `/sub/{token}` | ✅ 2026-12-14 | profiles 包/server 测试；订阅页 |
| P10 | 除总览外页面统一改造（page-head/card/工具栏/表格/移动端） | ✅ 2026-12-14 | 预算不超；当前截图集 |
| P11 | 订阅用量与到期展示（`Subscription-Userinfo`） | ✅ 2026-12-14 | usage 解析/持久化/刷新；用量条；§16.12.1 |
| P12 | 订阅档案整包备份/恢复（merge/replace） | ✅ 2026-12-14 | bundle/server 测试；设置页备份卡片；§16.12.2 |
| P13 | 设置页与面板信息 `GET /api/v1/panel` | ✅ 2026-12-14 | 设置页；Xray 允许 settings/subscriptions；§16.13 |
| P14 | DNS 查询测试（经内核 `/dns/query`） | ✅ 2026-12-14 | adapter/mock/server 测试；Xray 501 降级；§16.14 |
| O1 | 同步器状态与手动触发（总览同步卡、`/healthz`、`/api/v1/sync*`） | ✅ 2026-12-14 | syncview/server 测试；生产验证；§16.15 |
| O2 | 4 强调色、i18n 残留清理、死代码、加载骨架 | ✅ 2026-12-14 | 17 vitest；JS 71.7KB；§16.16 |
| O3 | hash 路由、持久化、未保存守卫、diff 预览、快捷键、CSV | ✅ 2026-12-14 | 28 vitest；CDP e2e；§16.17 |
| O4 | 订阅复制、全局节点导出、写操作审计、错误文案 | ✅ 2026-12-14 | audit/profiles/server 测试；§16.18 |
| O5 | 运维手册、v0.3.0 发布说明/清单、升级→回滚→再升级演练 | ✅ 2026-12-14 | [ops-runbook.md](ops-runbook.md)、[CHANGELOG](../CHANGELOG.md)（历史发布说明/清单已删除） |

> 注：P8.5–P8.7 为 v0.2.1/v0.2.2 内容；P9–P14、O1–O5 为 v0.3.0 候选内容。各里程碑原始输出摘要与部署记录查 git 历史与 [CHANGELOG](../CHANGELOG.md)；关键命令与数值在 §16.11/§16.19 保留复测结果。

### 16.8 与 v0.1 的关系与版本线

- v0.1 的 sync 能力与发布流程不变；**`v0.1.0` 未单独打 tag**，其同步器内容并入 **`v0.2.0`**（2026-12-14 annotated tag 并推送）；真机验收/24h soak 仍为发布后回填项（§14、[AGENTS.md](../AGENTS.md) §11）。
- 版本线：`v0.2.0`（统一项目首版）→ `v0.2.1`（Kumo 参考 UI、运行时设置、规则命中/Provider、分组测速、日志运维）→ `v0.2.2`（P8.7 Provider/连接详情、Xray 配置下发页）→ **`v0.3.0` 候选**（P9–P14 + O1–O5；tag 待用户确认）。
- 阶段二开发期间 `main` 保持可发布；`web/` 构建产物只进二进制、不进仓库（`.gitignore`）。
- 生产版本记录：2026-12-14 的 0.2.x/0.3.x-dev 部署属历史（查 git 历史与 CHANGELOG）；**当时（第一轮收尾）生产运行 `0.3.4-dev`（commit `ec5e061`）**；收尾 HEAD 为 `c022916`（仅依赖整理，不改变生产二进制）。该旧布局与回滚点已随第五轮清理。
- 文档：本章为阶段二事实来源；[panel-ui.md](panel-ui.md) 为当前 UI 规范；历史发布说明/清单/调研已删除（查 git 历史）。

### 16.9 体验与可访问性（P5；O2 补充）

目标：在不引入额外运行时依赖、不回退体积预算的前提下，完成主题、i18n、移动端与基本可访问性。

- **主题**：`ThemeMode = auto | light | dark`，持久化 `localStorage("mirage.theme")`；`auto` 通过 `prefers-color-scheme` 实时解析，`<html data-theme>` + `color-scheme` 双写；浅/深主题均以 CSS 变量实现，无内联硬编码颜色（代码块/日志等复用 `--code-bg`）。初始化/监听在 `web/src/theme.ts`，纯函数 `resolveTheme(mode, prefersDark)` 单测覆盖。
- **强调色（O2）**：`Accent = orange|blue|green|violet`，`data-accent` 驱动 `--brand*` 亮/暗调色板；默认橙；持久化 `localStorage("mirage.accent")`；设置页单选卡；不改变图表/状态色。
- **i18n**：自研轻量字典（`web/src/i18n.ts` + `i18n-extra.ts`，zh/en 全量 key 对齐，`t(key, vars)` 支持 `{name}` 插值），无第三方 i18n 运行时；locale 持久化 `localStorage("mirage.locale")`，缺省按 `navigator.language` 判定，`<html lang>` 同步；`ruleZh`/`fmtTime` 随 locale 切换（英文保留内核原始类型名）。
- **移动端**：≤860px 头部换行、标签横向滚动；≤720px 指标卡两列、连接表隐藏次要列、日志行可换行；表格与虚拟列表保持可用（不引入横向页面滚动）。响应式断点与移动端截图见 [panel-ui.md](panel-ui.md) 与 [screenshots/README.md](screenshots/README.md)。
- **可访问性**：跳转主内容链接（skip-link）、`role=tablist/tab` + `aria-selected` + ←/→ 键盘切换、`:focus-visible` 全局焦点环、表单 `label` 关联、表格 `scope="col"`、日志 `role="log" aria-live="polite"`、错误 `role="alert"`、`prefers-reduced-motion` 关闭动画；浅色主题对比度按 WCAG AA 选色；Dialog 焦点陷阱与 Esc/遮罩关闭、关闭后焦点还原。
- **加载态（O2）**：`SkeletonRows`（`role=status` + `aria-label`）用于代理/规则/配置/订阅页首次加载；空态只在 `!loading()` 后出现。
- **边界**：服务端错误文案仍为中文（英文界面可能显示中文后端错误）；未引入自动化 axe 审计；uPlot 图表内部 DOM 的可访问性有限，以数据表/文本摘要作为替代信息；不提供多用户偏好同步。

> 2026-12-15 真实浏览器回归发现并修复了登录页与 Icon 渲染问题（§16.19）；当前 UI 截图见 `panel-overview.png`、`panel-settings.png` 等，索引见 [screenshots/README.md](screenshots/README.md)。

**2026-12-15 第二轮 UI/图表优化（§16.20）**：在 Kumo 语义 token 基础上重做图表与页面布局——Kumo Charts 语义色/分类色、渐变面积、平滑线、淡网格、无重轴边框、hover 十字线与 tooltip、可交互图例（当前值/点击隐藏）、阈值参考线（内存上限）、连接趋势柱状、Donut 重做、加载骨架/空态；9 页 + 登录 + 顶栏的图标/文案/内容对齐与间距统一，清理历史冗余 CSS（`style.css` 缩减 + `styles/polish.css`）。不引入 ECharts/新依赖/CDN，继续 uPlot+SVG；保留 i18n/主题/4 强调色/移动端/性能预算。规范见 [panel-ui.md](panel-ui.md)，取证与差异记录见 git 历史（kumo-reference 已删除）。

### 16.9.1 UI 参考落地（Kumo 参考）

> 按 `@cloudflare/kumo@2.20.0`（MIT）取证，重做语义 token（canvas/base/elevated/recessed/tint、line/hairline、focus、阴影档位、圆角 4/6/8/10/12）与组件配方（按钮/输入/徽章/表格/segmented tabs/dialog/switch/tooltip/toast/empty），登记差异（保留 Mirage 橙品牌、SolidJS+CSS 变量替代 Tailwind/React、内联 SVG 图标）。取证记录查 git 历史（kumo-reference 已删除）；当前 UI 规范与组件清单见 [panel-ui.md](panel-ui.md)；页面在 `web/src/styles/{tokens,ui}.css` 与 `web/src/components/ui/`。
>
> **2026-12-15 第二轮**：新增 [Kumo Charts](https://kumo-ui.com/charts/) 参考（语义色 Attention/Warning/Success/Neutral/Disabled/Skeleton、分类调色板、面积渐变/平滑/网格/tooltip/图例/阈值/柱状/骨架），落地于 `web/src/components/charts.tsx`、`Donut.tsx`、`Overview/Traffic`；仅参考公开视觉规范，不引入依赖；差异登记（品牌橙保留、uPlot+SVG 自研替代图表库）记录在 git 历史（kumo-reference 已删除）。

### 16.9.2 P8.6 页面能力增强（2026-12-14）

在不改变 D15 安全下发边界的前提下，把面板从"只读 + 少量操作"扩展为"可运维"：

- **运行时设置（不落盘）**：`GET/PATCH /api/v1/configs/runtime`，白名单字段 `mode`、`log-level`、`mixed-port`、`allow-lan`、`ipv6`、`bind-address`、`tcp-concurrent`、`unified-delay`、`find-process-mode`、`interface-name`、`routing-mark`、`tun.enable`；PATCH 经 `PATCH /configs` 立即生效，**不写 live 配置文件**，内核重启后恢复文件配置；非法字段/取值 400，未知能力 501。前端配置页当前展示 8 个常用字段（mode/log-level/mixed-port/bind-address/allow-lan/ipv6/tcp-concurrent/unified-delay）。
- **缓存运维**：`POST /api/v1/cache/fakeip/flush`、`POST /api/v1/cache/dns/flush`。
- **规则可观测/可操作**：`/rules` 透出 `hit_count/hit_at/miss_count/miss_at`；页面支持搜索、启用/禁用过滤、按命中排序、规则 Provider 更新（`GET /api/v1/rule-providers`、`PUT /api/v1/rule-providers/{name}`）。
- **代理运维**：`GET /api/v1/groups/{name}/delay` 全组测速；代理页支持节点搜索、按延迟排序、可用数统计。
- **连接运维**：按流量/建立时间排序、筛选结果流量合计、关闭筛选结果/关闭全部（Dialog 确认）；**没有**逐行勾选多选。
- **日志运维**：级别过滤、关键字搜索、暂停/继续、清空、自动滚动、CSV 导出；内存保留最近 500 条（初始回填 200 条）。
- **总览**：新增「规则命中 Top5」；同步器状态卡（O1）。
- 所有写操作沿用 P6 鉴权 + CSRF；运行时设置与规则临时禁用均属"内核运行态"，**不是**配置下发，不进入 last-good/回滚；但写操作审计会记录 `runtime.patch`/`rules.disable`（§16.18）；配置下发仍走 §16.5/D15。

### 16.9.3 UI v3：Cloudflare 风格壳层与三页增强（2026-12-15 第三轮）

- **壳层**：参考 Cloudflare Dashboard 控制台的左侧分组导航 + 顶栏模式：侧栏按「概览 / 网络 / 策略与系统」分组 9 个 tab（总览/流量；连接/代理/订阅；规则/日志/配置/设置），当前项浅底 + 品牌色标记；顶栏含面包屑（Mirage / 分组 / 页面）、`⌘K` 命令面板（页面跳转 + 主题/语言命令，支持过滤、↑↓、Enter、Esc/遮罩）、内核状态 chip（kind/version/mode）、主题/语言 segmented、用户 chip/退出；细边框 + 无重阴影 + 更多留白；移动端（≤1080px）侧栏变抽屉（菜单/遮罩/Esc/导航后自动关闭）。保留 `#tab-* id`、`role=tablist/tab`、`aria-selected`、←/→ 键盘切换与 `#/<tab>` hash 路由；命令面板 `Ctrl/Cmd+K`；`/`、`Esc` 语义保留。样式新增 `web/src/styles/shell.css`，`ui.css`/页面样式收敛。
- **代理**：KPI（分组/节点/可用/中位延迟）+ 分组卡（切换/全组测速/当前出口）+ 虚拟化节点表（搜索/类型筛选/收藏 localStorage/排序：默认收藏+延迟、延迟、名称、类型/多选/并发 4 批量测速带进度/节点详情/单测速）+ Provider 表/详情/更新/健康检查。
- **订阅**：KPI（档案/节点/平均用量/临近到期）+ 类型筛选/排序（更新时间/名称/节点数）+ 顺序批量刷新远程档案 + 档案卡用量/到期/节点类型分布 + 虚拟化节点管理（搜索/类型筛选/全选/批量删除/导入导出）+ 全局导出与复制订阅链接；新建/编辑/删除/备份恢复保持。
- **规则**：KPI（总数/启用/禁用/累计命中）+ 搜索/状态/类型筛选/排序（默认/命中）+ 虚拟化规则表（复选框/开关/命中条形图/详情/复制 payload）+ 批量启停（`PATCH /api/v1/rules/disable` 一次提交 map）+ 规则 Provider 更新；无 Xray 规则页。
- **内存/数据生命周期**：见 D14 补充与 §16.20.8；连接/日志按 tab 活跃持有，Overview 只保留摘要。
- **不变量**：不新增运行时依赖/API 路由/OpenAPI 变更（批量规则复用现有 `PATCH /api/v1/rules/disable` map）；不改变 D15 安全下发、鉴权/CSRF、审计与 Xray 降级；预算不回归。

### 16.10 安全运维（P6 落地）

目标：面板具备可上线的最小安全能力；默认保持"仅本机、无需登录"的开发体验，开启鉴权后 API/SSE/静态资源行为明确。

- **鉴权开关与配置**（`panel.yaml`）：
  ```yaml
  auth:
    enabled: true
    file: /home/Mirage/config/panel-users.yaml   # 0600，仅存 argon2id 哈希
    session_ttl: 12h                    # 可选，默认 12h
    cookie_secure: true                 # 原生 HTTPS（tls.*）或 HTTPS 反代时必须 true；tls.* + auth 启用时强制为 true
    totp: false                         # 可选；用户文件含 totp_secret 时启用
  ```
  `auth.enabled=false`（默认）时行为与 P5 完全一致，但 `serve` 启动日志明确打印 `WARN auth disabled`；`auth.enabled=true` 时必须显式配置 `auth.file`，文件缺失/格式错误启动即失败（**78 EX_CONFIG**，不静默降级）。启用 `tls.*` 且 `auth.enabled=true` 时若 `cookie_secure=false` 同样启动失败（78）；`tls.*` 证书加载失败亦为 78（D18/§13）。
- **用户文件**：YAML `users: [{username, password_hash, totp_secret?}]`，`password_hash` 为 PHC 字符串（`$argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>`）。提供 `mirage serve --hash-password` 辅助生成（stdin 读密码，避免出现在 shell 历史/进程参数）；`golang.org/x/crypto/argon2` 为白名单依赖。详见 [security-totp.md](security-totp.md)。
- **会话与 CSRF**：登录成功签发随机 32 字节 session（内存表，带过期），Cookie `mirage_session`：`HttpOnly; SameSite=Lax; Path=/; Secure=<cookie_secure>`；登录响应同时返回 `csrf_token`，之后所有非 GET 请求必须携带 `X-CSRF-Token` 且与会话绑定（双重校验：Origin/Host 校验 + token 匹配）。SSE（GET）依赖 Cookie，不受 CSRF header 限制。
- **登录内存归还（2026-12-15 第三轮，`b543ef6`）**：argon2id 校验按 `m=64MiB` 临时分配，Go 可能长期保留堆页；登录处理完成后调用 `debug.FreeOSMemory()` 归还 OS（登录频率低，代价可接受），避免面板常驻 RSS 因登录瞬时峰值长期偏高（修复前实测登录后 ≈98MB；修复后 15–17MB，低于旧面板约 20.5MB）。仅影响内存归还，不改变哈希参数/会话/CSRF/限流语义。
- **TOTP（可选）**：RFC 6238 SHA-1 / 30s / 6 位，允许 ±1 窗口；仅当用户配置 `totp_secret` 且 `auth.totp=true` 时登录要求 `totp` 字段。标准库 `crypto/hmac`，不引入额外依赖。
- **限流与锁定**：登录接口按来源 IP 令牌桶（默认 10 次/分钟）；连续失败 5 次锁定 5 分钟（内存计数，重启复位）。所有 API 统一 JSON 错误，401 不泄漏"用户是否存在"。
- **审计**：登录成功/失败、登出、配置 apply（`audit.jsonl`）与 17 类写操作（`actions.jsonl`，O4）结构化记录；不含密码/token/配置内容。
- **端点与挂载**：`POST /api/v1/auth/login`、`POST /api/v1/auth/logout`、`GET /api/v1/auth/session`（返回 `authenticated/user/csrf_token`，未登录 401）；**仅当 `auth.enabled=true` 时挂载 `/api/v1/auth/*` 并保护全部 `/api/v1/*`**（login/session 除外），未认证返回 401 JSON；静态资源不保护（登录页需要加载）；`/healthz` 与 `/sub/{token}` 免鉴权。
- **systemd 与安装（D18 更新）**：`deploy/mirage-panel.service`（`Type=simple`、`Restart=always`、`After/Wants=mirage-kernel.service`、`ProtectSystem=strict`、读写 `/home/Mirage/mihomo /home/Mirage/state`、`ReadOnlyPaths=/home/Mirage/config`）与 `deploy/mirage-kernel.service` 组成两服务部署；`scripts/install.sh --panel --enable --init ...` 一条命令完成安装/配置/启用：`--admin-password` 经 stdin 生成 argon2id 哈希写入 `panel-users.yaml`（0600；不传时生成随机密码仅打印一次；不写仓库/文档），`--tls` 自签或 `--tls-cert/--tls-key` 复用证书，`--auto-interval` 写入内置调度，`--no-tun` 关闭 TUN，`--no-auth` 仅 loopback。旧 `--panel-user` 占位流程已被一条命令安装取代。`systemd-analyze verify` 纳入验收（若环境提供）。
- **安全清单（P6 验收 + D18）**：默认仅 127.0.0.1 监听；开启 auth 后未登录 API 全部 401；CSRF 缺失的非 GET 请求 403；登录暴力尝试触发限流/锁定；日志不含密码/token/secret；TLS 启用时 Cookie `Secure` 且强制 `cookie_secure=true`；非 loopback 禁止明文 HTTP（installer 强制）；`--no-auth` 仅 loopback；面板配置下发仍走 D15；`mirage-panel.service` 沙盒下可启动。2026-12-15 第二轮生产复核：原生 HTTPS `:8443` 登录成功、9 tab、未登录 API 401、会话 Cookie `HttpOnly; Secure`；详见 §16.20。

### 16.11 性能验证（P7 落地；2026-12-15 复测）

- **环境**：Debian 13（kernel 6.12, 6 vCPU / i7-12700H）、Go 1.24.4；mock 内核（`--mock-core --mock-connections N`），前端资源同一 commit 构建。2026-12-15 复测同环境 mock 压测。
- **基准测试**（`go test ./internal/panel/server -run '^$' -bench . -benchmem`，5k 连接、单次 10 迭代；2026-12-14）：

  | 基准 | 耗时/op | 分配/op |
  |---|---|---|
  | `BenchmarkListConnections5000`（完整快照 HTTP） | 5.37 ms | 5.51 MB |
  | `BenchmarkListConnections5000Filtered`（search+limit） | 3.61 ms | 4.20 MB |
  | `BenchmarkOverview5000` | 0.97 ms | 1.80 MB |
  | `BenchmarkEncodeConnections5000`（纯序列化） | 3.92 ms | 2.45 MB |

- **端到端压测**（`scripts/perf.sh`：10 个 SSE 客户端 + ~10 rps REST 轮询）：

  | 场景 | 完整连接接口 p50/p95 | overview p50/p95 | 进程 RSS（负载） | goroutine | CPU |
  |---|---|---|---|---|---|
  | 500 连接（2026-12-14） | 0.86 / 1.22 ms | 0.28 / 0.50 ms | 16.4 MB | 15 | 2.0% |
  | 5000 连接（2026-12-14） | 6.09 / 8.71 ms | 1.58 / 2.77 ms | 22.7–38.6 MB | 15 | 8.4% |
  | 5000 连接（2026-12-15 复测，10s） | **6.58 / 9.77 ms**（body 1.78MB） | **1.45 / 2.29 ms** | 基线 25.3MB / 负载 23.6MB（波动） | 15 | 8.2% |

  2026-12-15 复测 filtered 路径 p50 **3.90ms**；完整数值与历史记录见 [perf-report.md](perf-report.md)。
- **发现并修复的通道放大（P7 历史）**：`connections` SSE 快照（5k 连接约 1.78 MB）原先由每个订阅者各自 `json.Marshal`，10 客户端下 RSS 峰值 99–114 MB。改为**发布端只序列化一次、订阅者共享同一份字节**，`connections` 通道缓冲降为 1（慢客户端丢旧帧），并分块写响应避免整块拷贝；修复后同场景 RSS 稳定在 23–39 MB。协议不变（仍为 `{"connections":[...]}`，由 `TestConnectionsEventPayload` 守护）。
- **soak**：`perf.sh --soak SEC` 保持 10 个 SSE 客户端并每 5s 采样 RSS/goroutine；2026-12-14 的 120–300s 数据显示 RSS 不随采样点单调增长、goroutine 回落至 15、inuse heap ≈ 3.6–4.1 MB，无泄漏迹象。**24h 长跑由 `scripts/perf.sh --soak 86400` 在目标机执行，仍待回填**（§14）。
- **预算对照（2026-12-15 第三轮，UI v3）**：`make web-check`：JS gzip **89.4 KB**（≤120 KB）、CSS gzip **14.3 KB**（≤15 KB；第二轮 80.3/13.9KB，第一轮 75.0/12.6KB）；浏览器 JS 堆（mock 5000 连接，CDP GC 后）：v3 各页 **2.15–4.15 MiB**（总览 2154KiB、连接 4148KiB、代理 2199KiB、订阅 2247KiB、规则 2308KiB、日志 2317KiB、流量 2384KiB、离开连接页回总览 2674KiB），对比 v2 基线 4084–4507KiB；总览/非连接页降约 44–48%，连接页 -1%（完整列表为功能所需，虚拟列表只渲染 19 行）；500 连接 v3 2.15–3.16MiB；24 连接演示 3.5–4.7MiB；DOM 213–469（v2 147–426，功能增多）；**@5000 目标机复测仍 ⏳**。后端 RSS：5k 压测 23.6MB（第一轮数据，第三轮未重跑）；**生产面板登录后 15–17MB**（旧面板约 20.5MB；第三轮修复前登录后曾 98MB，`b543ef6` 登录后 `debug.FreeOSMemory` 归还 argon2id 约 64MiB 临时分配）；mihomo 62.5MB 属内核进程、不计入面板预算。详见 [perf-report.md](perf-report.md)。
- **复现**：

  ```bash
  make build && bash scripts/perf.sh --connections 5000 --duration 10 --soak 300
  go test ./internal/panel/server -run '^$' -bench . -benchmem
  ```

### 16.12 订阅档案与节点管理（P9，2026-12-14）

目标：面板内完成「订阅 URL / 手动节点 → 节点快照 → 内置订阅链接 / 导入导出」闭环，作为 MetaCubeXD Profiles 能力的对等实现；**不改变 sync 的安全边界**：节点快照只是数据文件，写 live 仍必须走 sync 流水线（D3/D5）或面板配置安全下发（D15）。

- **数据模型**：`Profile{id,name,type,url,user_agent,interval_hours,updated_at,created_at,last_error,node_count,sub_path,nodes[]}`；`type=remote|manual`。快照内容为完整 YAML（含 proxies/proxy-groups/rules 等），节点导入/导出只操作 `proxies` 列表。
- **存储**：`profiles.dir`（默认 `/home/Mirage/state/panel-profiles`，0700；单档案 JSON 0600，原子写）。`profiles.disabled=true` 关闭能力（接口 501）。
- **校验与规范化（D17 更新）**：写路径（远程拉取、手动粘贴、节点导入、备份导入）先经 `subconv.Normalize` 规范化为 Clash YAML：Clash YAML 原字节保留；base64 URI/明文 URI/单 URI 转为含 proxies/默认分组/规则的 YAML。之后仍校验：内容 ≤5 MiB、`proxies` 非空、每个节点有 `name`+`type`、节点名唯一、节点数 ≤5000、URL 仅 http(s)；节点导入接受 `proxies: [...]`、裸节点数组、YAML/JSON 字符串数组形式的 URI 列表或明文/base64 URI 列表；重名节点默认拒绝（409），可选 `replace=true` 覆盖。规范化错误统一为 `ErrInvalid`（400），只含行号/协议/字段名，不回显 URI/凭据；`source` 类内容失败不影响已有档案。
- **API**（除 `/sub/{token}` 外均需鉴权）：
  - `GET/POST /api/v1/profiles`、`GET/PATCH/DELETE /api/v1/profiles/{id}`
  - `POST /api/v1/profiles/{id}/refresh`（remote 重新拉取，失败保留旧快照）
  - `POST /api/v1/profiles/{id}/nodes`（导入，body `{yaml,replace}`）
  - `DELETE /api/v1/profiles/{id}/nodes/{name}`（删除节点）
  - `GET /api/v1/profiles/{id}/nodes/export?format=yaml|json`
  - `POST /api/v1/profiles/{id}/duplicate`（O4 复制）、`GET /api/v1/profiles/export?format=yaml|json`（O4 全局节点导出）
  - `GET /api/v1/profiles/{id}/subscription`（YAML 预览）
  - `GET /sub/{token}`（内置订阅输出；不做鉴权，token 即凭证，`Cache-Control: no-store`）
- **安全**：订阅拉取限制 20s 超时、5 MiB 上限、拒绝 HTML、错误信息脱敏 URL；公开订阅 token 为 32 位 hex；建/改订阅需管理员会话（P6）；节点内容属于敏感数据，不写日志。SSRF 边界：只允许 http(s)，管理员可填内网地址（自建面板/私有订阅场景），面板默认仅监听 127.0.0.1。
- **与 sync 的关系**：内置订阅链接（输出规范化后的 Clash YAML）可直接填入 `sources.yaml` 的 `source.url`（本机/反代均可）；本地面板档案也可作为外部客户端的通用订阅源（`/sub/{token}` 已输出 Clash YAML）。sync 仍是唯一写 live 的入口（面板配置下发除外）；O1 已实现「面板内触发 sync」与订阅用量展示，D18 增加内置定时调度。
- **测试**：profiles 包（CRUD/持久化权限/导入去重与覆盖/导出/内置 token/内容校验/远程拉取错误分类）、server 层（列表/创建/节点导入冲突 409/导出/公开订阅/未启用 501/刷新失败 502 且快照不变）。

#### 16.12.1 订阅用量、到期与同步间隔（P11，2026-12-14；2026-12-15 修复）

- **来源**：远程订阅响应头 `Subscription-Userinfo: upload=…; download=…; total=…; expire=…`（字节；expire 为 Unix 秒）；`Profile-Update-Interval`（小时）同步为 `interval_hours`。
- **间隔落库（2026-12-15 修复，`715400b`）**：此前远程创建/刷新虽解析 `Profile-Update-Interval`，但未写入档案（`interval_hours` 停留在请求值/默认值）。现：
  - 创建时：请求未给 interval → 取响应头，否则默认 12 小时；
  - 刷新（`ReplaceContent`）时：响应头存在且 >0 → 更新 `interval_hours`；响应头缺失 → 保留原值；
  - `Store.ReplaceContent` 增加 `intervalHours` 参数；新增存储层与 server 测试 `TestProfileIntervalFromUpstream`；OpenAPI 描述同步。
  - 该值目前仅作为档案元数据展示/后续调度输入，**sync timer 仍固定 30 分钟**，自适应调度未实现（§14）。
- **用量解析**：解析失败/缺失不影响订阅本身，`usage` 字段省略；manual 档案不携带 usage。
- **持久化**：原始头值存入档案记录 `userinfo`（0600 文件内）；刷新（`ReplaceContent`）时随正文一起替换，无头则清空；读取时解析为 `Summary.usage`（`upload/download/total/expire`）。
- **前端**：订阅卡片展示用量条（已用%/进度、已用/总量、剩余天数或已过期、上传/下载），≥80% 橙色、≥95% 或已过期红色；`total=0` 仅显示已用；`expire=0` 显示"长期有效"。
- **安全/边界**：只读取与展示，不参与 sync/配置下发；用量值仅来自订阅端声明，不做计费/配额判断。

#### 16.12.2 全局备份与恢复（P12，2026-12-14）

- **范围**：备份/恢复「订阅档案」整包（`profiles` 仓库）：名称、类型、URL、User-Agent、同步间隔、内置订阅 token、原始 `Subscription-Userinfo`、内容快照。**不包含**面板密钥、用户账户/哈希、controller secret、live 配置与审计日志。
- **格式**：`Bundle{Schema:1, Kind:"mirage-panel-backup", ExportedAt, Profiles[]}`；JSON 文件，含节点凭据，按敏感文件保管（0600，不入库）。
- **API**：`GET /api/v1/backup/export`（`Content-Disposition: attachment`，文件名 `mirage-backup-YYYYMMDD-HHMMSS.json`）；`POST /api/v1/backup/import?mode=merge|replace`（默认 merge；请求体上限 64MiB）。
- **语义**：merge=保留已有、同名跳过（结果含 `skipped_names`）；replace=先清空再导入；导入前整包预校验（schema/kind/名称唯一/类型/URL/内容），任何非法则不产生变更；档案 token 视为偏好值，非法/冲突时回退为新生成（`Create` 内校验 32 位小写 hex 与占用）；`/sub/{token}` 与用量随档案恢复。
- **安全**：导出/导入均要求已鉴权会话（P6 middleware）；未启用鉴权时按其余 API 同等对待（仅本机监听建议）；错误信息不包含档案内容；审计走服务端日志（imported/skipped/mode）。
- **测试**：`profiles/bundle_test.go`（导出、merge/replace、非法零变更、token 冲突回退、SubToken 校验）；`server/backup_test.go`（导出头/内容不含敏感字段、merge/replace、公开订阅 token、非法请求 400、未启用档案 501）。
- **前端**：备份/恢复入口已从配置页迁至设置页（§16.13）；导出下载、导入文件选择 → 合并/替换 Dialog（替换为危险确认）→ 结果 Toast/跳过名单。当前截图见 `panel-settings.png`。

### 16.13 设置页与面板信息（P13，2026-12-14）

- **定位**：新增独立「设置」tab（`settings`），集中展示「外观与语言」「网络工具」「备份与恢复」「操作审计」「关于」；配置页保留运行时设置、配置编辑、下发审计等高频运维操作。
- **后端**：`GET /api/v1/panel`（无缓存）返回 `PanelInfo{version, commit, started_at, auth_enabled, totp_enabled}`；`started_at` 为面板进程启动时间（serve 启动时注入，测试/未注入时回退 server 创建时间）；`PanelInfo` 由 `cli/serve` 通过 `panel.Options.Panel` 透传 `version.Version/Commit` 与 `cfg.Auth.Enabled/TOTP`。不包含任何密钥/用户/节点信息。
- **前端**：
  - 外观与语言：主题三选一（跟随系统/浅色/深色，`option-card` 单选，写入 `mirage.theme`，立即生效）；强调色四选一（O2）；语言二选一（中文/English，写入 `mirage.locale`，立即生效）。
  - 网络工具：DNS 查询测试（P14）。
  - 备份与恢复：由配置页迁移而来（行为与 API 不变，见 §16.12.2）。
  - 操作审计（O4）：最近 30 条写操作（时间/操作者/操作/目标/结果/详情）。
  - 关于：面板版本、commit、内核类型与版本、面板运行时长（前端按 `started_at` 计算，30s 刷新）、访问认证状态、TOTP 状态、当前用户、资源预算声明。
  - Xray 模式允许 `settings` 与 `subscriptions` 标签（P13 修复此前被重置回总览的问题）；Xray 也允许 `config`（P8.7）。
- **测试**：`server/panel_test.go`（字段解析、默认 StartedAt 回退、鉴权/TOTP 布尔）；`make check` 全绿；当前 vitest 33 passed；`make web-check` JS 75.0KB / CSS 12.6KB（gzip，上限 120/15）。
- **截图**：`panel-settings.png`、`panel-dark-settings.png`、`panel-mobile-settings.png`、`panel-en-settings.png`（当前 UI，索引见 [screenshots/README.md](screenshots/README.md)）。

### 16.14 DNS 查询测试（P14，2026-12-14）

- **定位**：只读诊断能力——通过内核 DNS 模块发起一次查询（不是系统解析），用于验证 fake-ip/nameserver/fallback 等配置是否按预期工作；入口在「设置 → 网络工具」，不改变任何内核状态。
- **后端**：
  - `core` 新增 `DNSAnswer{name, type, ttl, data}`、`DNSResult{status, rcode, answers}` 与可选能力接口 `DNSTester{ DNSQuery(ctx, name, qtype string) (*DNSResult, error) }`（与 `TagReader`/`Controller` 同一能力探测模式）。
  - mihomo adapter 调 `GET /dns/query?name=<name>&type=<qtype>`（v1.19.34 实测可用，响应 `{Status, Answer[{name,type,TTL,data}], Question, AD, RA, RD, TC}`）；DNS 记录类型数字映射：1→A、28→AAAA、5→CNAME、2→NS、12→PTR、15→MX、16→TXT、6→SOA、33→SRV、64→SVCB、65→HTTPS、257→CAA，未知→`TYPE<n>`；RCode 映射：0→NOERROR、1→FORMERR、2→SERVFAIL、3→NXDOMAIN、4→NOTIMP、5→REFUSED，其他→`RCODE<n>`。支持查询类型白名单：`A, AAAA, CNAME, MX, NS, PTR, TXT, SRV, HTTPS, SVCB, CAA`（不暴露 ANY）。
  - 输入校验：`name` 去空白后 1–253 字符，仅允许字母/数字/`-`/`.`/`_`（IDN 需先转 punycode，面板不代转）；`type` 默认 `A`。上游返回非 200 → 可读错误（500，含状态码与脱敏摘要）。
- **API**（需鉴权）：`GET /api/v1/dns/query?name=&type=` → 200 `{name, type, rcode, status, answers}`；参数非法 400；内核不支持（Xray / 未实现 `DNSTester`）501；上游失败 500。`Cache-Control: no-store`，查询内容不写日志。
- **mock**：确定性内置回答（`example.com` → A `203.0.113.10`、`203.0.113.11`；`github.com` → `140.82.112.3`；`ipv6.example.com` → AAAA `2001:db8::1`；`nxdomain.invalid` → NXDOMAIN；其它 → `203.0.113.1`）。
- **前端**：设置页「网络工具」卡片（DNS 查询测试）：域名输入 + 类型 Select + 查询按钮；结果区展示 RCode 徽标（NOERROR=ok、NXDOMAIN=neutral、其余=danger）与答案表格（类型/名称/TTL/值），空结果显示提示；Xray 模式显示「当前内核不支持 DNS 查询测试」并隐藏表单；回车即查询，按钮带 search 图标与忙碌态。
- **边界**：只读；不提供自定义 DNS 服务器/代理参数；不经面板自身解析（必须经内核）；鉴权沿用 P6；不改变预算（JS 增量 < 3KB gzip）。
- **测试**：adapter（fake mihomo `/dns/query`、类型/状态映射、非 200、坏响应）；mock；server（200/400 非法 name/非法 type/501/上游错误）；i18n key 对齐由既有测试保证。

### 16.15 同步器状态与手动触发（O1，2026-12-14）

- **定位**：统一项目里 sync 与面板是两个进程（D12），面板此前不感知同步器状态。O1 让面板只读 `state.json` 并在总览展示同步状态；配置 `sync.run_command` 后可在面板手动触发一次 `mirage sync`（仍是独立进程，不由面板 daemon 内嵌执行）。
- **配置**（`panel.yaml`，0600）：`sync.state_dir`（默认 `/home/Mirage/state`，必须绝对路径）、`sync.run_command`（可选，固定 argv 数组、首元素绝对路径、不经 shell）、`sync.timeout`（默认 120s）、`sync.auto_interval`（D18；默认 0 关闭；>0 需 `run_command`；标准安装 30m，由 `syncview.StartScheduler` 复用同一固定 argv/超时/互斥执行；首次在 interval 后触发；定时触发不写 actions 审计、不更新 `last_run`）。`state_dir` 不存在时 `GET /api/v1/sync` 返回 `available=false` 且不报错。
- **状态快照**：`internal/panel/syncview` 读取 state.json 并投影为安全子集：`last_attempt_at/last_success_at/last_result/last_error/last_config_sha256/last_good_sha256/reload_pending/proxy_count/http_status/profile_update_interval_hours/controller_address/controller_version/mihomo_binary/validate_ok`；**不返回** `subscription_userinfo_raw` 等原文；state 缺失/损坏/格式不符时降级为 `available=false` 或空 `state`。
- **API**：
  - `GET /healthz`（**免鉴权**）：`{status:"ok",version,commit,time}`，供原生 HTTPS/监控探活；不含路径、节点、凭据。内置调度启动/停止日志见 §7.6。
  - `GET /api/v1/sync`（鉴权）：`{available,state_dir,can_run,running,state?,last_run?,error?}`；`last_run` 为当前面板进程内最近一次手动触发（`exit_code/output/duration_ms/at/error`）。
  - `POST /api/v1/sync/run`（鉴权 + CSRF；请求体忽略）：未启用/未配置 501、并发执行 409、超时 504、正常执行（含非零退出码）200 + `{result,status}`。`exit_code` 与 CLI 语义一致（0 成功、75 临时失败、69 源不可用、78 配置拒绝等），前端按码提示；`run_command` 为服务端固定 argv，不接受任何请求参数、不经 shell。
- **总览卡片**：`overview.sync.*`（zh/en）；展示结果 Badge（成功/无变更/已写入未重载/已回滚/校验拒绝/订阅源不可用/读写失败/环境错误/配置错误/失败）、最近尝试/成功、节点数、配置 SHA、last-good SHA、待重载、状态目录、`last_error`、`last_run`；动作：刷新、立即同步（未配置或不可用时显示提示）；15s 轮询（`?offline=1` 跳过，手动触发运行期间不轮询）。
- **安全/边界**：手动同步不改变面板的安全下发路径（仍由 `mirage sync` 自己校验/回滚）；不提供任意命令；`run_command` 以面板进程用户运行（生产为 `www`，需对 `--dir/--state-dir/--config` 有写权限，与 `mirage-sync.service` 一致）；与 timer 并发时依赖 sync 自身 state 文件锁（`ErrLocked` → 退出 75，面板按临时失败提示）。
- **测试**：panelcfg（默认/自定义/校验）、syncview（无 state/快照/坏 JSON/未配置/成功/非零退出/超时/并发忙/输出截断）、server（healthz、未启用 501、状态投影、执行、语义退出码）。
- **生产配置（2026-12-15）**：`sync.state_dir=/home/Mirage/state`；`run_command` 为固定 argv 的 `/home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo`；`sync.timeout=120s`。生产已验证手动触发与真实 state 展示（2026-12-14）；2026-12-15 上游证书过期期间 state 为 `source-unavailable`（§16.19）。

### 16.16 O2：UI 一致性、强调色主题与加载态（2026-12-14）

- **范围**：U1 i18n 残留、U2 死代码、U3 强调色主题、U4 加载/空态（后续优化项，历史路线图已删除）。
- **强调色主题**：`web/src/theme.ts` 增加 `Accent = orange|blue|green|violet`（`ACCENT_OPTIONS`、`normalizeAccent`、`accent` 信号、`setAccent`、`initTheme` 应用 `data-accent`）；`tokens.css` 为 blue/green/violet 提供亮/暗两套 `--brand/--brand-hover/--brand-fg/--brand-soft` 覆盖；默认 `orange` 保持 Mirage 品牌橙。持久化 `localStorage["mirage.accent"]`；设置页「外观与语言」新增强调色单选卡（色点 + `aria-pressed`），即时生效。不改动图表/状态色（up/down/memory）与预算。
- **i18n 补全**：`charts.tsx` 系列 label 改用 `chart.up/down/memory`；`Donut.tsx` aria-label 改 `chart.share`；`Dialog` 默认文案改 `dialog.close/cancel/confirm`；`i18n-extra` 新增 `common.loading`、`accent.*`、`settings.accent*`、`chart.*`（zh/en）。英文界面不再出现硬编码中文。
- **死代码清理**：删除无引用的 `web/src/components/Card.tsx` 与 `web/src/components/UPlotChart.tsx`（统一使用 Kumo 组件与 `charts.tsx`）。
- **加载态**：新增 `SkeletonRows({rows?,height?})`（`role=status`、`aria-label=t("common.loading")`）；Proxies/Rules/Config/Subscriptions 增加 `loading` 信号，加载期间显示骨架、空态仅在 `!loading()` 时出现；加载失败仍保留错误条。
- **验证**：`npx tsc --noEmit`、`npm test`（17 用例，当时）、`make web-check`（JS 71.7KB / CSS 12.5KB gzip，当时值）、`make check` 全绿；当前最终值为 JS 75.0KB / CSS 12.6KB、vitest 33。
- **当前外观截图**：`panel-settings.png`（云橙）、`panel-en-overview.png`（英文）、`panel-dark-overview.png`（暗色）、`panel-dark-settings.png`；索引见 [screenshots/README.md](screenshots/README.md)。
- **代理页分组（2026-12-15 第四轮）**：后端 adapter 将 mihomo 分组的可选成员 `all` 暴露到 API（OpenAPI 增加字段；mock 对齐真实内核内置策略与 GLOBAL）；前端隐藏 GLOBAL 与 DIRECT/REJECT/REJECT-DROP/PASS/PASS-RULE/COMPATIBLE/DNS/BLOCK 等内置伪节点，selector 下拉只列 `all`，url-test 等自动组只读并沿 `now` 解析最终出口，新增当前分组/节点「使用·切换」/高亮/并发测速；判定逻辑收敛到 `proxy-utils.ts` + 6 例 vitest。

### 16.17 O3：交互体验（2026-12-14；保留规范）

- **范围**：I1 hash 路由与筛选/排序持久化、I2 未保存守卫与应用前 diff 预览、I3 快捷键、I4 连接/日志导出（后续优化项，历史路线图已删除）。
- **hash 路由**：`web/src/persist.ts` 的 `readHashTab` 解析 `#/<tab>`；`App` 初始化从 `location.hash` 读取 tab；点击/键盘切换通过 `history.replaceState` 同步 hash，浏览器前进/后退由 `hashchange` 处理；非法或 Xray 不可用 tab 回退 `overview`；`skip-link` 的 `#main` 不参与路由。
- **持久化**：`persistedChoice(key, fallback, allowed)` 带白名单校验写 `localStorage`（存储不可用/非法值静默回退）：连接排序 `mirage.connections.sort`、规则过滤/排序 `mirage.rules.filter` / `mirage.rules.sort`、代理排序 `mirage.proxies.sort`、日志级别 `mirage.logs.level`。
- **未保存守卫**：`web/src/guard.ts` 模块级 `unsaved` 信号；配置页 `dirty = content() !== original()` 同步到守卫；切 tab（点击、键盘、hashchange）时若有未保存修改，弹出确认 Dialog（留在本页 / 放弃并离开）；`beforeunload` 同时拦截刷新/关闭；放弃离开后重置 dirty 与原文。
- **应用前 diff 预览**：配置页点击「应用并热重载」时先请求 `POST /api/v1/config/diff`，在确认 Dialog（`size="lg"`）内展示 `+N / -M` 与 unified diff（`.apply-preview` / `.apply-diff`）；diff 获取失败不阻塞确认，仍由服务端校验兜底。
- **快捷键**：`/` 聚焦当前页搜索框（`#page-search`；输入框/下拉/文本域内不触发，当前页无搜索框则忽略）；配置页 `Ctrl/Cmd+S` 触发校验（不应用，避免误触；弹窗/忙碌/加载中忽略）。
- **导出**：`web/src/export.ts`（RFC4180 转义、UTF-8 BOM、`connections-YYYYMMDD-HHMMSS.csv` 文件名）；连接页导出当前筛选/排序结果（时间/主机/规则/链路/来源/目标/流量），日志页导出当前级别/搜索过滤结果（时间/级别/消息）；导出后 Toast 提示条数，不落盘、不上传。
- **i18n**：新增 `unsaved.*`、`config.unsaved`、`config.previewDiff`、`connections.export/exported/thSource/thTarget/exportUp/exportDown`、`logs.export/exported/thTime/thLevel/thMessage`（zh/en）。
- **测试**：`web/src/export.test.ts`、`web/src/persist.test.ts`（O3 时合计 11 用例，vitest 当时 28；2026-12-15 共 7 文件 33 用例）；CDP e2e 验证直达 hash、刷新保留 tab、未保存拦截（留/离）、`/` 聚焦、排序持久化、导出 CSV（BOM+中文表头）、应用前 diff 预览。
- **验证（O3 当时）**：`npx tsc --noEmit`、`npm test`（28）、`make web-check`（JS 73.6KB / CSS 12.6KB gzip，≤120/15）、`make check` 全绿；当前最终预算为 JS 75.0KB / CSS 12.6KB。
- **当前 UI 参考**：配置页/编辑器/审计见 `panel-config.png`；连接页工具栏（排序/导出/关闭全部）见 `panel-connections.png`；日志页导出见 `panel-logs.png`；索引见 [screenshots/README.md](screenshots/README.md)。

### 16.18 O4：功能补齐（2026-12-14；保留规范并修正行为差异）

- **范围**：F4 订阅复制与全局节点导出、F5 写操作审计、F6 错误文案补漏（后续优化项，历史路线图已删除）。
- **订阅复制**：`POST /api/v1/profiles/{id}/duplicate` → 201 返回新 Detail（新 ID `p-<8hex>`、新内置订阅 token、名称追加 ` (副本)`；复制内容/类型/URL/UA/更新间隔/userinfo，创建与更新时间取当前，`last_error` 清空；副本与原件互不影响）。`profiles.Store` 增加 `Duplicate(id)`。
- **全局节点导出**：`GET /api/v1/profiles/export?format=yaml|json`（默认 yaml）→ attachment `profiles-nodes.yaml|json`、no-store；结构 `NodesExport{Schema:1, Kind:"mirage-profiles-nodes", ExportedAt, Profiles:[{name,type,proxies}]}`；**只含节点 proxies**，不含订阅 URL、内置 token、用量与其它配置；空库返回空 `profiles: []`；非法格式 400。
- **写操作审计**：新包 `internal/panel/audit`（`Entry{Time,Actor,Action,Target,Result,Detail}`；环形缓冲 200 条；`history_dir` 可用时追加 `actions.jsonl`（0600，重启后读尾部回显）；`Detail` ≤200、`Target` ≤120 rune，去换行；不记录请求体、凭据、配置内容）。
  - 记录点：`connection.close`/`connection.close_all`、`proxy.select`、`provider.update`/`provider.healthcheck`、`rules.disable`、`configs.patch`、`runtime.patch`、`rule_provider.update`、`cache.flush`、`profile.create/update/delete/refresh/import_nodes/remove_node/duplicate`、`backup.import`、`config.apply`、`sync.run`；失败同样记录（result=error，detail 追加 ` | 错误原因`）。
  - 操作者：已鉴权用户（auth 中间件写入 context）；未启用鉴权（本机直连）时为 `local`。
  - 读取：`GET /api/v1/audit/actions?limit=50`（最大 200，新→旧）；鉴权保护；Xray 模式同样可用。旧的 `GET /api/v1/config/history` 保留为配置下发专用审计。
- **F6 错误文案与状态码（2026-12-15 核对）**：
  - `PATCH /api/v1/rules/disable`：key 非数字 → 400；负下标 → 400；**越界下标**由内核/mock 返回可读错误 → **500**（如「规则下标 9 越界」）；空对象在真实 mihomo 适配器报「禁用规则集合为空」→ 500（mock 为空操作 204）。前端正常操作不会发送空对象。
  - `PATCH /api/v1/configs`：非 `log-level` 键 → 400；`log-level` 非字符串/空 → 400；**非法 log-level 取值**由内核/mock 拒绝 → **500**（可读错误，如「不支持的日志级别」）。
  - `GET /api/v1/providers/{name}`：未知 provider → **500**（adapter/mock 返回普通 error，未映射为 404）；不支持 provider 详情的核心 → 501；`PUT /providers/{name}` 未知 provider 同样 500。
  - 其余写操作沿用既有可读映射（400/404/409/501）；配置 apply 的回滚语义见 §16.5（`rolled_back=true` 已回滚 / `false` 回滚失败）。
  - 上述 500 均为"上游内核/适配器返回可读错误、服务端未细分 4xx"的已知行为差异，记录于此；若后续需要细分状态码，须同步更新 [OpenAPI 契约](../api/openapi.yaml) 与前端提示。
- **前端**：订阅页工具栏「导出全部节点」（格式选择 YAML/JSON + 空态提示 + Toast）与卡片「复制」图标按钮（复制后刷新列表 + Toast）；设置页新增「操作审计」卡片（最近 30 条：时间/操作者/操作/目标/结果 Badge/详情；刷新、空态、骨架、错误 banner；不展示请求体与凭据）。
- **测试**：`audit_test.go`（Record/Recent/limit/默认值/截断/文件持久化/重启重载/环形上限）；`profiles/export_test.go`（复制独立性与写盘重读、全局导出 YAML/JSON 不含 URL/token/userinfo、空库、非法格式）；`server/audit_test.go`（写操作审计 ok/error、鉴权上下文 actor、复制/导出/审计、凭据不落审计、导出不泄露 token/URL）。CDP 核对截图与 mock 冒烟。
- **当前 UI 参考**：`panel-subscriptions.png`（复制/导出全部节点/用量条）、`panel-settings.png`（操作审计）；索引见 [screenshots/README.md](screenshots/README.md)。
- **边界**：审计为单机轻量（内存 200 条 + 可选 JSONL，无 rotation/远程汇聚）；全局导出不导入（节点回灌通过单档案导入或备份导入）；订阅复制不做名称唯一性约束；不改变既有安全下发与鉴权边界。

### 16.19 2026-12-15 收尾（第一轮）：文档 / 清理 / 修复 / 验证

> 本节记录 v0.3.0 发布候选收尾的最终事实。生产地址、上游 URL、controller secret、面板口令/哈希等不入库。历史过程细节与旧生产版本查 git 历史与 CHANGELOG；当前状态以本节为准。

#### 16.19.1 收尾提交（6 个：5 个代码/契约 + 1 个依赖整理，至 `c022916`）

| 提交 | 内容 |
|---|---|
| `715400b` | `fix(panel)`：登录页回归、Icon 渲染回归、`Profile-Update-Interval` 落库 |
| `cb4bc6c` | `fix(fetch)`：TLS 证书校验失败细分五类 + 确定性测试（§7.2） |
| `d1b6afc` | `test(cli)`：serve 测试按 xray build tag 拆分；CI 增加 xray 测试与前端测试；Makefile 默认 `VERSION=0.3.4-dev`、`RELVER=0.3.0` |
| `9521b86` | `docs(api)`：OpenAPI v0.3.0 全量契约（56 ops / 50 paths / 69 schemas） |
| `ec5e061` | `docs`：CHANGELOG Unreleased 同步 2026-12-15 修复与契约补齐 |
| `c022916` | `chore(deps)`：`go mod tidy` 将 `golang.org/x/crypto` 标为直接依赖（仅 `go.mod`/`go.sum`，无代码/二进制变化） |

> 6 个收尾提交 = 5 个代码/契约提交 + 1 个依赖整理提交；**生产运行二进制与 `make release RELVER=0.3.0` 验证构建仍基于 `ec5e061`**（`c022916` 仅依赖标记，不改变代码/二进制；tag 确认后在包含依赖整理的最终 tag 提交上重建）。文档重写与截图替换作为**独立 docs 提交**由 lead 收口（不包含在上述 6 个提交内）；本轮不修改代码/二进制，不提交 git，不触碰非 git 文档。

#### 16.19.2 修复与契约

1. **登录页回归（`715400b`）**：P12 引入的 `authAPI.session()` 逻辑把"JSON 可解析"当作会话；鉴权启用时未登录的 `401 {"error":…}` 被误判为已登录，登录表单不出现。新增纯函数 `parseSessionResponse`（200 会话 / 200 SPA 回退匿名 / 401 抛 `ApiError`），5 个 vitest；真实 Chromium 验证登录页出现 → 登录成功 → 9 个 tab 正常。
2. **Icon 回归（`715400b`）**：`Icon` 的 `PATHS` 原为模块级静态 JSX 节点，同一图标复用时 Solid 搬移 DOM，导致头部 tab/主题图标缺失；改为**工厂函数**，每次渲染创建独立节点；头部与设置页图标恢复。
3. **Profile-Update-Interval（`715400b`）**：远程创建/刷新时把响应头写入档案 `interval_hours`（缺失保留原值；创建缺省补 12）；`Store.ReplaceContent` 增加参数；新增 `TestProfileIntervalFromUpstream`；OpenAPI 描述同步（§16.12.1）。
4. **TLS 诊断（`cb4bc6c`）**：五类文案（过期/尚未生效/不受信任/主机名不匹配/其它无效），均永久失败（69、不重试）、URL 脱敏；兼容 Go 1.24 将 NotYetValid 报为 Expired 的行为（golang/go#76020）；`fetch` 新增表驱动与确定性证书单测；§7.2 已同步。
5. **xray 标签测试与 CI（`d1b6afc`）**：`serve_test.go` 拆分 `serve_noxray_test.go`（`!xray` 未编译断言）与 `serve_xray_test.go`（xray 构建验证初始化并走到 auth 文件校验，不绑定 8081/6060）；CI `check` job 增加 `go test -tags xray ./... -count=1`，`web` job 增加 `cd web && npm test`；当前 CI 另有 xray build/vet 与 linux/arm64 交叉构建。
6. **Makefile 默认版本（`d1b6afc`）**：`VERSION ?= 0.3.4-dev`、`RELVER ?= 0.3.0`（可命令行覆盖）。
7. **OpenAPI 全量（`9521b86`）**：`api/openapi.yaml` 重写为 v0.3.0 全量契约（56 ops / 50 paths / 69 schemas；`servers=[/]`；cookieAuth + csrfToken；覆盖 profiles/backup/sync/audit/dns/runtime/config apply progress/auth/healthz/sub 等；P9–P14/O1–O4 端点此前未覆盖的限制已解决）。YAML 解析与路由差集校验通过（一次性校验，未纳入 CI 常驻门禁）。
8. **已知行为差异**：统一记录于 §16.5/§16.6/§16.18（`rolled_back=true` = 已回滚 vs `false` = 回滚失败；rules disable 越界 500；providers 未知 500；Xray apply 进度可能停在 validating；configs/rules 状态码；auth 未启用时 `/api/v1/auth/*` 落入 SPA 回退）。

#### 16.19.3 本地验证（2026-12-15）

- **后端**：`make check` 全绿（build/vet/test/gofmt）；`go test -race ./...` 全绿；`go test -tags xray ./...` 全绿；`go build -tags xray ./...`、`go vet -tags xray ./...` 通过；linux/arm64 交叉构建通过；Go 测试函数 365 个（当前工作树统计）。
- **前端**：`vitest` **7 文件 / 33 passed**（较 O4 的 28 增加登录/认证 5 个）；`tsc --noEmit` 通过；`make web-check`：JS gzip **75.0KB**（≤120）、CSS gzip **12.6KB**（≤15）。
- **OpenAPI**：56 ops / 50 paths / 69 schemas；YAML 解析与路由差集校验通过。
- **真实内核 E2E（沙箱，未触碰生产）**：`scripts/e2e-real.sh`（合成订阅 + 真实 mihomo v1.19.34）**PASS=13 / FAIL=0**；覆盖 dry-run/`-t`、首写、热重载、no-op、面板不可达 75、`--no-reload` 失败 0、恢复、无 secret 泄露；TUN 未启用。
- **性能（2026-12-15，mock，5000 连接 / 10s）**：connections p50 **6.58ms** / p95 **9.77ms**（body 1.78MB）；overview p50 **1.45ms** / p95 **2.29ms**；filtered p50 **3.90ms**；RSS 基线 25.3MB / 负载 23.6MB（波动）；goroutines 15；CPU 8.2%。历史 P7 数据保留在 [perf-report.md](perf-report.md) 与 §16.11。
- **真实浏览器 UI 验证**：mock 与生产两种环境；登录页 → 登录 → 9 个 tab 渲染正常无错误横幅；设置页主题/图标与总览 tab 图标修复后均显示；固定截图见 [screenshots/README.md](screenshots/README.md)（19 张，浏览器 JS 堆约 2.4–4.2 MiB@演示数据 24 连接）。
- **发布产物验证**：`make release RELVER=0.3.0` 从 `ec5e061` 成功构建 4 个二进制（linux/amd64+arm64 × 普通/xray，`version=0.3.0`）+ `SHA256SUMS`；`c022916` 仅整理 `go.mod`/`go.sum`，不改变构建产物。**构建产物收尾时清理、不入库；v0.3.0 tag 确认后需在最终 tag 提交（含依赖整理与 docs 收尾）上重新执行 `make release RELVER=0.3.0`**（不得把收尾时的 dist 当作最终上传物，也不虚构最终 tag 提交 hash）。

#### 16.19.4 生产升级、清理与事件（2026-12-15）

- **生产升级**：`/home/Mirage` 由 `0.3.3-dev`（commit `c5fe4bb`，上一运行版本）升级为 `0.3.4-dev`（commit `ec5e061`，linux/amd64，plain 构建含内嵌前端）；回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`。面板/内核/反代/timer 四服务 active；`/healthz` 返回 `{"status":"ok","version":"0.3.4-dev","commit":"ec5e061",...}`；未登录 `/api/v1/meta` → 401；真实 Chromium（忽略自签证书）登录成功，9 个 tab 可切换、无错误横幅，会话 Cookie `HttpOnly`。
- **systemd/配置调整**：`mirage-panel.service` 移除 `--pprof`（6060 不再监听；`--pprof` 仍为可选开发/压测开关），Description 更新；`mirage-sync.timer` 的 `OnBootSec` 由 60s 对齐仓库模板 45s；`panel.yaml` 配置 `sync.state_dir`/`run_command`/`timeout` 与 `config.live_path/history_dir`、`profiles.dir`（生产布局见 §6.1）。
- **部署清理**：`/home/Mirage` **260MB → 85MB**。删除 22 个旧版本/临时二进制（0.1.0–0.3.2 各备份、arm64 临时件等）、测试产物/旧截图目录、overlay/panel 旧备份、旧日志与临时脚本；保留当前二进制、mihomo、回滚备份 `mirage-0.3.3.bak`、当前配置/状态/live/last-good、`panel-history`、`panel-profiles`、日志、nginx 配置/TLS、脚本、deploy、LICENSE 与**全部非 git MD 文档**。**非 git MD（如历史部署文档、测试报告、历史发布粘贴稿）按用户约束未修改/未删除**；其中部分内容已过时（systemd 化/新版本），以 git 文档为准。
- **仓库截图替换**：删除旧的分阶段验收截图 **97 张**（sprint-a/b/c、kumo-fidelity、p8-6/p8-7/p8-8/p8-9、p9–p14、o1–o4、旧 panel-*.png、xray-*.png），替换为当前 UI 截图 **19 张** + [screenshots/README.md](screenshots/README.md)（合成数据、mock 内核 + `*.example.com`、全零 UUID、临时 state；采集日期 2026-12-15）。构建产物（`dist/`、根 `mirage`/`mirage-xray`、`web/dist`、`internal/panel/webui/dist` 资产）收尾清理、不入库；`web/node_modules` 保留作开发依赖。
- **生产同步失败事件（上游证书过期）**：
  - 现象：`mirage-sync` 自 2026-12-14 23:19 左右起每 30 分钟失败，退出码 **69**（source-unavailable），journald 每轮 ERROR；
  - 根因：上游 3x-ui 面板 HTTPS 证书（Let's Encrypt IP 证书）于 **2026-12-14T15:19:02Z（北京时间 23:19:02）过期**；本机系统时间正确；不是 Mirage 缺陷；
  - 行为验证（2026-12-15，新二进制）：手动 sync 退出 69；**live 与 last-good sha 不变**（`579bb8bd…`；失败不炸线）；state 记录 `last_error` 含新文案「TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）」；`last_success_at` 保持 2026-12-14T23:10:09+08:00；`reload_pending=false`；
  - 处置：在上游面板续期证书（或检查其 ACME/反向代理）；恢复后下一轮 timer 或手动 sync 自动恢复，无需改 Mirage/live；**不跳过 TLS 校验**；当前无自定义 CA 配置项（系统信任库或 `SSL_CERT_FILE` 可影响 Go 根证书）。截至 2026-12-15 收尾核验仍待上游恢复。README 故障排查与运维文档记录该处理步骤；release notes 仅写一般性 TLS 诊断改进。
- **资源观测（2026-12-15 10:59）**：面板（0.3.4-dev，无 pprof）RSS ≈ **14.8MB**（重启后完成一次浏览器登录；argon2id 登录校验有 64MiB 瞬时峰值，非常驻）；mihomo v1.19.34 RSS ≈ 109MB（内核自身，不计入面板后端预算）；预算口径见 §16.4 / [perf-report.md](perf-report.md)。

#### 16.19.5 后续（第一轮结束时未完成项；第二轮进展见 §16.20）

> 以下为 2026-12-15 第一轮收尾时的遗留项，保留原记录；第二轮（§16.20）已在通用订阅、简化部署、本机真机验收上推进，tag/soak/VPS/TUN 等仍 ⏳。

1. **v0.3.0 tag / GitHub Release**：待用户确认后打 annotated tag 并推送；tag 确认后在最终 tag 提交上重新执行 `make release RELVER=0.3.0`，上传 4 二进制 + SHA256SUMS 与发布说明。
2. **24h soak**：目标机执行 `scripts/perf.sh --connections 5000 --soak 86400`，回填 [perf-report.md](perf-report.md)。
3. **Debian 12 arm64 真机验收**：安装/重启/timer/POC-4 TUN/POC-5 故障演练，回填 §12.5/§12.7 与 [AGENTS.md](../AGENTS.md) §11。
4. **浏览器堆@5000 复测**：目标机 Chrome CDP `Runtime.getHeapUsage`；历史 5.2MiB@5000（2026-12-14）待复核。
5. **上游证书续期**：恢复生产同步（自动恢复，无需改配置）；可选检查上游 ACME/反代证书续期机制。
6. **其它已列候选**：自适应同步周期、节点自动分组、只读账号/多用户、live 配置结构化表单、3x-ui 版本确认（§14）。

### 16.20 2026-12-15 第二轮：通用订阅格式 / 简化部署 / UI 与图表优化 / 真机验收（本机参考）

> 本节记录 2026-12-15 第二轮用户需求收口（D17/D18 + Kumo Charts + 本机真机验收参考），并包含 **第三轮 UI v3（§16.20.8）**、**第四轮（§16.20.9）** 与 **第五轮（§16.20.10：生产迁移自包含 `/home/Mirage`、文档精简、额外节点自动应用、总览 v3.2）**。生产地址、真实订阅/节点信息、controller secret、面板口令/哈希、证书私钥均不入库。第一轮收尾记录保留在 §16.19（其旧 www/nginx 布局与归档已清理）。**当前生产运行 `0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08，2026-12-15 16:52 部署于自包含 `/home/Mirage`；7 真实节点、PROXY all=9/自动 all=7）；第三轮生产曾为 `b543ef6`、第二轮 `3c439d8`（历史）。**

#### 16.20.1 提交与版本

| 提交 | 内容 |
|---|---|
| `7bd6ed4` | `feat(subconv)`：通用订阅与节点 URI 输入（D17）；fetch/HTML body-first 判定；openapi 描述与 `sources.example.yaml`；subconv/config/app/profiles/server 测试 |
| `d76b661` | `feat(panel)`：原生 HTTPS、内置定时同步、两服务模板与一条命令安装（D18）；`mirage-kernel.service` 新增、`mihomo.service.example` 删除 |
| `52c0fe5` | `test(e2e)`：真实订阅适配——geodata 小写 `country.mmdb` 规范为 `Country.mmdb`、步骤 1 `mihomo -t` 使用 `-d HOME_DIR`（与 sync 校验一致）；真实订阅 E2E PASS=13 |
| `03cffdb` | `feat(web)`：Kumo 风格图表、面板布局对齐优化、19 张新截图、`screenshots/README.md` 更新（历史 kumo-reference 已删除） |
| `3c439d8` | `fix(deploy)`：内核 unit 增加 `CAP_CHOWN`（生产迁移实测 `ExecStartPre` 同步无法 chown live 属组 mihomo → 退出 74；补能力后 sync 成功、mihomo 正常启动） |
| `b3ff71f` | `feat(web)`：**第三轮 UI v3**——Cloudflare 风格左侧分组导航/顶栏面包屑/⌘K 命令面板/移动抽屉；代理/订阅/规则增强；浏览器内存优化（Overview 聚合摘要、连接/日志按 tab 持有、长列表虚拟化）；19 张截图重拍 + `screenshots/README.md`（历史 kumo-reference 已删除）；JS 89.4KB/CSS 14.3KB；vitest 8 文件 37 passed |
| `b543ef6` | `fix(panel)`：登录后调用 `debug.FreeOSMemory()` 归还 argon2id 临时内存（约 64MiB），面板 RSS 登录后 15–17MB；不改变认证语义 |
| `e5f1ca5` | `feat(panel)`：**第四轮**代理分组暴露可选成员 `all`（mihomo adapter + core + mock + OpenAPI），mock 对齐内置策略/GLOBAL |
| `95e5469` | `feat(install)`：**第四轮**一条命令安装/彻底卸载（自动构建/发现/下载并校验 mihomo v1.19.34 + geodata；`--keep-data`/`--purge-legacy`） |
| `d5a1d23` | `fix(web)`：**第四轮**表单失焦与单节点/节点 URI 导入修复、代理页分组/切换/测速重构、内核内存说明、19 张截图 v3.1 重拍 |
| `8c9900b` | **第五轮** `feat(install)`：生产布局迁移自包含 `/home/Mirage`（installer/units 新默认、卸载/keep-data 新语义、备份目录） |
| `11e2394` | **第五轮** `feat(panel)`：`source.extra_proxies_file` 面板额外节点自动应用到内核（手动档案全部节点 + 远程导入节点；删除/刷新回收；重名跳过；旧手动档案迁移并入；失败 69 不动 live） |
| `5159466` | **第五轮** `feat(web)`：总览 v3.2（流量图缩小、移除内核内存趋势图/内存 SSE、快捷切换：代理模式/节点；订阅变更自动同步） |
| （lead docs 提交） | 第五轮文档精简（25→10 MD）与最终事实回填 |
| （lead 收尾 docs 提交） | 本轮文档与验收回填（README/AGENTS/CHANGELOG/design/plan/ops/runtime/panel-ui/perf/…；docs-only） |

- 生产运行（第五轮）：自包含 `/home/Mirage`，**`mirage 0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08）**，2026-12-15 16:28 迁移、**16:52 部署 `5159466`**；`/healthz` 返回 version=`0.3.4-dev`、commit=`5159466`；两服务 active；7 真实节点、PROXY all=9/自动 all=7、live=`last-good`（`4c9b4dae…`，4116 字节）、`last_result=ok`；`/home/Mirage/backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak` 与 `pre-home-migration-20261215-1628.tar.gz`。旧布局、旧归档与 `/root` 旧备份已清理。文档收尾提交仅 docs、不改代码/二进制。最终 `v0.3.0` tag 仍待用户确认，最新正式 tag 仍为 `v0.2.2`（本轮不创建 tag/Release）；最终 tag 确认后在其提交上重新执行 `make release RELVER=0.3.0`（**注意：现有发布验证构建在 `3c439d8` 上，早于第三/四/五轮；最终构建须包含 `b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`/`8c9900b`/`11e2394`/`5159466` 并在最终 tag 提交上重新验证**）。
- 历史基线：第二轮代码 HEAD `3c439d8`（生产曾运行，built 2026-12-15T05:05:28Z）；第一轮旧 `/home/Mirage` 曾运行 `0.3.4-dev`（`ec5e061`；归档时二进制保留），旧回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）；上一基线 HEAD 为 `c13aaff`。

#### 16.20.2 通用订阅/节点格式（D17）

- 新增 `internal/subconv`（纯 Go + yaml.v3，无新依赖）：Clash YAML 原字节透传；base64 URI 列表（标准/URL-safe、有/无 padding、换行）；明文 URI 列表/单 URI；协议 ss/vless/vmess/trojan/hysteria2/hy2/tuic/socks5；命名/去重/上限 5000；错误与警告只含行号/协议/字段名（§7.5）。
- `sources.yaml`：`source.url` 支持订阅 URL 或单节点 URI；新增 `source.nodes`（URI 列表；仅 nodes 或 url 为节点 URI 时跳过 HTTP 拉取；与 url 结果合并追加）；`mirage init --url` 支持节点 URI；配置严格校验；错误不回显 URI/凭据；`deploy/sources.example.yaml` 增注释说明。
- 面板 profiles 写路径（远程/手动/节点导入/备份导入）统一规范化；`/sub/{token}`、导出、用量、`Profile-Update-Interval` 行为不变；`api/openapi.yaml` 格式描述同步（由 subconv agent 维护）。
- **真实订阅适配（52c0fe5）**：真实样本的响应头为 `Content-Type: text/html`，但正文是 base64 URI 列表（6 行：1 个旧式 SS + 5 个 VLESS Reality，无 `Subscription-Userinfo` 头）。为避免误判，fetch/HTML 判定改为 **body-first**：trim 后以 `<` 开头才拒绝；仅 `text/html` 但正文为 base64/URI/YAML 时放行（真 HTML 仍拒绝，单测 `internal/fetch/html_body_test.go`）。面板远程拉取同样规范化（`FetchSubscription` 返回 Clash YAML；无法识别 → `ErrInvalid`/400，远程拉取失败语义不变）。
- **真实样本验证**：base64 解码 6 行 URI = 1 个旧式 SS + 5 个 VLESS Reality；真实 mihomo v1.19.34 下 6 节点解析、`-t` 通过，临时沙箱 delay 6/6 通过（**346–1735ms**）。真实节点名/域名/IP/端口/凭据不入库、不进截图；文档仅记录数量与协议类型。
- **E2E 环境修复（52c0fe5）**：`--geodata` 指向小写 `country.mmdb` 时安装为 `Country.mmdb`（mihomo v1.19 在 Linux 按大小写查找，否则尝试联网下载并超时）；步骤 1 `mihomo -t` 使用 `-d HOME_DIR` 与 sync 校验工作目录一致。旧生产 `/home/Mirage/mihomo/country.mmdb` 实际无效（mihomo 报 MMDB invalid），已换有效 geodata。
- **协议边界**：`source.url` 仅接受单个节点 URI（多节点用 `source.nodes` 或 URI 列表订阅）；不支持 base64(Clash YAML)；vless xhttp/kcp、vmess kcp/quic 等传输报错；hysteria2 端口跳跃 `ports`/`mport` 等未知参数警告并忽略；TUIC 需 uuid:password；spx 写入 `reality-opts.spider-x` 并提示兼容性。均明确报错/警告，不静默。
- **测试**：`internal/subconv` 表驱动（协议/参数/错误脱敏/base64 变体/Clash 透传/去重/5000 上限/AppendNodes）；`internal/config` 节点 URI/nodes/脱敏/上限；`internal/app` 节点 URI/仅 nodes/base64/Clash+nodes/失败保 live/幂等/init；`internal/panel/profiles` 手动/远程/节点导入/备份/HTML；server httptest（text/html + base64 远程创建/刷新、`/sub`、节点导入、备份、错误映射）；统计见 §16.20.6。

#### 16.20.3 简化部署（D18）与生产迁移

- **原生 HTTPS**：`panel.yaml tls: {cert_file,key_file}`（成对、绝对路径；启动加载失败退出 78；TLS 1.2+、HTTP/2）；`tls.*` + `auth.enabled=true` 强制 `cookie_secure=true`；`/ui`、`/ui/` 302 到 `/`；启动/停止日志带 `scheme`。
- **内置定时同步**：`panel.yaml sync.auto_interval`（默认 0；标准安装 30m）；`syncview.StartScheduler` 首次在 interval 后触发；固定 argv/超时/互斥；并发时跳过；不写 actions 审计、不更新 `last_run`；ctx 停止；日志只记退出码/耗时/错误（§7.6）。
- **两服务与模板**：`deploy/mirage-kernel.service`（新增；替代删除的 `deploy/mihomo.service.example`）与 `deploy/mirage-panel.service`（原生 HTTPS + 内置调度）；`deploy/mirage-sync.service/.timer` 仅 sync-only；`deploy/panel.example.yaml` 增 `tls`/`auto_interval` 注释。
- **一条命令安装**：`scripts/install.sh --panel --enable --init --url '<订阅URL或节点URI>' --mihomo-bin <mihomo> --geodata <Country.mmdb> --mixed-port 7891 --controller-port 9091 --listen 0.0.0.0:8443 --tls-cert/--tls-key 或 --tls --admin-password '<pw>' --auto-interval 30m --no-tun`；幂等、备份、复用/自签证书、密码经 stdin 哈希、输出面板 URL/用户名/健康检查/同步状态；面板模式停用并移除旧 sync timer 与 `mirage-dashboard.service`（旧 nginx 配置/证书不删），不触碰 `/home/Mirage`；`--uninstall` 保留配置/状态/内核。
- **安装脚本验证**：`MIRAGE_ROOT` + stubs 下场景 A/B/B2/B3/D/E/F/G/G2/H 全绿（幂等、证书复用/自签/复制、用户保留/重写、旧 unit 清理、端口/TUN/调度改写、卸载等）；`bash -n scripts/install.sh` 与 `--help` 通过；生产真实 systemd 迁移已完成，且幂等重跑 install.sh（exit 0，保留 users/配置、重启 active 服务）确认运行 `3c439d8`（见 §16.20.5）。
- **生产迁移（2026-12-15 第二轮，已完成）**：从旧 `/home/Mirage`（www + nginx + timer）迁移到标准布局（`/home/Mirage`、`/home/Mirage/config`、`/home/Mirage/mihomo`、`/home/Mirage/state`）；系统组 `mihomo`；复用旧自签证书到 `/home/Mirage/config/tls/panel.{crt,key}`（SAN 含主机名/本机 IP/127.0.0.1/localhost）；保留端口 7891（mixed）/9091（controller）；`--no-tun`；`--auto-interval 30m`；管理员 `admin`（口令由部署者设置，不写入仓库/文档）。服务仅 `mirage-kernel` + `mirage-panel`，面板原生 HTTPS `:8443`，无 nginx、无 timer、无 8081/6060。旧 `/home/Mirage`（www + nginx + timer）随后在第五轮清理（迁移快照 `/home/Mirage/backup/pre-home-migration-20261215-1628.tar.gz` 保留旧布局内容）；旧初始管理员密码文件已删除。迁移实测发现内核 unit 缺 `CAP_CHOWN` 导致 `ExecStartPre` 同步 chown 失败（退出 74），已由 `3c439d8` 修复并重新部署；生产构建 `mirage 0.3.4-dev`（commit `3c439d8`，built 2026-12-15T05:05:28Z）。
- **回滚/归档**：旧 `/home/Mirage` 与备份 tar 作为回滚参考；标准布局回滚备份/证书轮换/旧布局回滚步骤见 [ops-runbook.md](ops-runbook.md)。回滚思路：停新两服务 → 恢复旧 unit/配置/二进制或解包迁移前备份 → 启动旧服务；具体见 ops-runbook §4。

#### 16.20.4 UI 布局与 Kumo 风格图表

- 参考 [Kumo Charts](https://kumo-ui.com/charts/)：语义色 Attention #FC574A、Warning #F8A054、Success #00A63E、Neutral #B9D6FF、Disabled #CBCBCB、Skeleton #DDDDDD（暗色适配）+ 分类调色板；渐变面积、平滑线、极淡水平网格、无重轴边框、muted 轴标签；hover 十字线 + HTML tooltip（时间+各系列值）；图例当前值与点击隐藏/隔离；内存阈值参考线；连接趋势柱状；Donut 重做；加载骨架/空态。
- 实现：`web/src/components/charts.tsx`（TimeChart：Traffic/Memory/ConnTrend 支持面积渐变、平滑、阈值、柱状、tooltip、图例交互、响应式、空/加载）、`Donut.tsx`、`Overview/Traffic` 接入、sparkline 对齐；**未引入 ECharts/新依赖/CDN**，继续 uPlot+SVG；保留 i18n/主题/4 强调色/移动端/预算。
- 布局：9 页 + 登录 + 顶栏的页头/卡片头/工具栏/stat 卡片/同步卡片（移动端换行）/表格数字对齐/间距节奏统一；清理历史冗余 CSS（`style.css` 缩减 + `styles/polish.css`）；深浅/4 强调色/移动端/英文保持；Kumo 参考与差异查 git 历史（kumo-reference 已删除），UI 规范见 [panel-ui.md](panel-ui.md)。
- 截图与验收（第二轮）：19 张截图用 mock 内核 + 合成数据重拍（2026-12-15 12:50–12:55 CST；总览 1440×1420、登录 1440×1000、其余桌面 1440×1100、移动端 390×844；参见 [screenshots/README.md](screenshots/README.md)）；采集时 console 错误/警告 0、横向溢出 0；24 连接演示数据 JS 堆 **3.4–4.4 MiB**，500 连接 CDP 实测 **总览 ≈4.7 MiB / 连接页 ≈4.3 MiB**（虚拟列表仅渲染 19 行）；JS gzip **80.3KB** / CSS gzip **13.9KB**（`make web-check`）；@5000 复测仍 ⏳。
- **第三轮 UI v3（§16.20.8）**：Cloudflare 风格壳层、代理/订阅/规则增强、浏览器内存减负（5000 连接总览 4137→2154KiB 等）与面板 RSS 修复；19 张截图再次重拍（2026-12-15 14:34–14:47 CST；总览 1440×1450）；JS 89.4KB / CSS 14.3KB。

#### 16.20.5 本机真机验收（用户要求：本机环境作为参考；TUN 关闭）

- **环境**：本机 Debian 13 amd64 + 真实 mihomo v1.19.34 + 真实订阅（base64 URI，1 SS + 5 VLESS Reality，6 节点；无 `Subscription-Userinfo`）+ 标准布局生产（原生 HTTPS 8443 + 内置 30m 调度 + 两服务）；TUN 关闭（`--no-tun`）。真实凭据仅写入生产 0600 配置，不入库/不进文档/不进截图。
- **真实内核 E2E**：`scripts/e2e-real.sh --url '<真实订阅>' --mihomo /home/Mirage/bin/mihomo --geodata <有效 Country.mmdb>`（临时沙箱、真实 mihomo v1.19.34、TUN 未启用、不进 CI）：**PASS=13 / FAIL=0**。覆盖：真实订阅（`text/html` + base64 URI 6 行：1 SS + 5 VLESS Reality）规范化 6 节点、`mihomo -t` 成功、`--no-reload` 首次写入、controller 就绪、完整同步 reloaded、state ok、幂等 no-op、面板不可达 69/75 且 live 不变、`--no-reload` 失败保留旧 live、恢复后 live 与候选一致、日志无 secret 泄露。
- **真实同步（生产）**：`/home/Mirage/state/state.json`：首次完整同步 `last_result=reloaded`，其后为 `no-op`；`source.proxy_count=6`、`source.http_status=200`、`controller.version=v1.19.34`、`mihomo.validate_ok=true`、`reload_pending=false`、`last_error` 为空；live 与 `last-good` sha 均为 `22079a39292ca5e627ba0e2e8e88e4ec92f292880c4558da97caebc14e4265f1`（live 字节 3612）；`last_success_at=2026-12-15T13:06:22+08:00`；无凭据进入日志。内核：`/home/Mirage/mihomo/config.yaml` 6 proxies、`mihomo -t` 通过、controller `/proxies` 含 6 个节点 + 分组 `PROXY`/`自动`。
- **节点延迟与代理**：生产 6/6 节点 delay 测试通过，**102–192ms**（临时沙箱早期为 346–1735ms，以生产复测为准）；经 mixed-port `127.0.0.1:7891` 访问 `http://www.gstatic.com/generate_204` 返回 **204，约 48ms**。
- **面板与认证**：原生 HTTPS `https://<host>:8443/`（自签证书）；`/healthz` 200（`version=0.3.4-dev`、`commit=3c439d8`）；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；`POST /api/v1/auth/login`（admin）200；`GET /api/v1/auth/session` 200；无 CSRF 的 `POST /api/v1/sync/run` → **403**，带 CSRF → **200**（`result.exit_code=0`、no-op、`duration_ms≈901`）；真实 Chromium（CDP，生产 HTTPS）登录页出现 → 登录成功 → 9 个 tab（overview/connections/traffic/proxies/subscriptions/rules/logs/config/settings）全部可切换；无 console error/exception（仅登录前预期 401 `/auth/session`）；无横向溢出；overview 2 个 uPlot canvas 渲染；页面内存约 52MB（浏览器进程侧，非后端 RSS）。
- **服务/端口（实测）**：`mirage-kernel`、`mirage-panel` 均 active；监听 `*:8443`（mirage 原生 HTTPS）、`127.0.0.1:7891`（mihomo mixed）、`127.0.0.1:9091`（controller）；无 8081、无 6060、无 nginx；旧 `mirage-sync.timer`/`mirage-dashboard` 已停用移除；日志走 journald；旧 `/home/Mirage` 目录/二进制/配置/证书保留归档。
- **边界**：本机参考验收**不等于** Debian 12 arm64 VPS 真机验收，**未验证 TUN**；VPS 安装/重启/调度/POC-4 仍 ⏳。

#### 16.20.6 第二轮本地验证

- 后端（最终树，2026-12-15 13:01）：`make check` 全绿；`go test -tags xray ./...` 全绿；`go test -race ./...` 全绿；`go vet -tags xray ./...` 通过；xray 构建、linux/arm64 交叉构建通过；`gofmt -l` 为空。Go 测试函数 **425 个** `func Test`；默认构建 `-list` **412**、`-tags xray` **423**。
- 前端（第二轮）：`cd web && npm test`：vitest **7 文件 33 passed**；`make web-check`：JS gzip **80.3KB**（≤120KB）、CSS gzip **13.9KB**（≤15KB）；`tsc --noEmit` 与 Vite 构建通过；真实 Chromium 截图/交互验证（hover 十字线/tooltip、图例隐藏/恢复、环形图联动、移动端与英文）通过。**第三轮更新：vitest 8 文件 37 passed；JS 89.4KB / CSS 14.3KB（见 §16.20.8）。**
- 安装脚本：`bash -n scripts/install.sh`、`scripts/install.sh --help` 通过；`MIRAGE_ROOT` + stubs 隔离场景 A/B/B2/B3/D/E/F/G/G2/H 全绿（生产真实 systemd 迁移另见 §16.20.5）。
- 性能：5000 连接/10s **未重跑**；沿用 2026-12-15 第一轮数据（connections p50/p95 6.58/9.77ms、overview 1.45/2.29ms、RSS 23.6–25.3MB、goroutine 15、CPU 8.2%；见 §16.11/[perf-report.md](perf-report.md)）；24h soak 仍 ⏳。
- 截图/浏览器 JS 堆：19 张重拍（浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100，总览/深色总览/英文总览 1440×1420，login 1440×1000，移动 390×844；合成 mock 数据）；24 连接演示数据 JS 堆 3.4–4.4MiB；mock 500 连接约 4.8MiB（总览）/4.3MiB（连接页），虚拟列表渲染 19 行（≤25MB 预算）；5000 连接复测仍 ⏳。

#### 16.20.8 第三轮 UI v3：Cloudflare 风格壳层、三页增强与内存减负（2026-12-15 14:48–14:51）

> 用户第三轮需求：**参考 Cloudflare 控制台进一步美化 UI、降低内存占用**，重点丰富 **代理 / 订阅 / 规则** 三页功能。无 Go 路由/API/OpenAPI 变更、无新依赖；浏览器端仅 `web/**` 与截图/参考文档（UI agent 负责）；后端仅 `b543ef6` 的登录内存归还 4 行。真实数据/凭据不入库；截图全部 mock + 合成数据。

**提交与部署**

| 提交 | 内容 |
|---|---|
| `b3ff71f` | `feat(web)`：Cloudflare 风格壳层 + 三页增强 + 浏览器内存优化 + 19 张截图重拍 + `kumo-reference.md` §8 / `screenshots/README.md`；JS 89.4KB / CSS 14.3KB；vitest 8 文件 37 passed |
| `b543ef6` | `fix(panel)`：登录后调用 `debug.FreeOSMemory()` 归还 argon2id 临时内存（约 64MiB）；不改变哈希参数/会话/CSRF/限流语义 |
| （lead docs 提交） | 第三轮文档回填（仅文档；不改代码/二进制） |

- 生产已重新部署为 **`mirage 0.3.4-dev`（commit `b543ef6`，built 2026-12-15T06:51:48Z = 14:51 +08）**；`/healthz` 返回 `version=0.3.4-dev`、`commit=b543ef6`；两服务 active、端口/配置/状态不变（`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`）；面板 RSS 登录后约 15–18MB（见下）。最新正式 tag 仍 `v0.2.2`；`v0.3.0` tag/Release 仍待确认。**发布验证构建此前在 `3c439d8` 上完成（早于第三轮）；最终构建须包含 `b3ff71f`/`b543ef6` 并在最终 tag 提交上重新执行/验证。**

**壳层（参考 Cloudflare Dashboard 控制台；`web/src/App.tsx` + `styles/shell.css`）**

- 左侧固定分组导航（236px）：**概览**（总览、流量）/ **网络**（连接、代理、订阅）/ **策略与系统**（规则、日志、配置、设置）；当前项浅底 + 品牌色标记；组标题小号大写。
- 顶栏：移动端菜单按钮 + 面包屑（Mirage / 分组 / 页面）+ 搜索入口（`⌘K` 命令面板）+ 内核状态 chip（kind/version/mode）+ 主题 segmented + 语言 segmented + 用户 chip/退出。
- 命令面板：页面跳转（按 Xray 可见 tab 过滤）+ 主题（auto/light/dark）+ 语言（中文/English）命令；输入过滤、↑↓ 选择、Enter 执行、Esc/遮罩关闭、`role=dialog/listbox`。
- 视觉：细边框（1px hairline）+ 无重阴影 + 更多留白；表头/数据行同列对齐、数字 `tabular-nums` 右对齐；沿用既有语义 token、亮/暗、4 强调色。
- 移动端（≤1080px）：侧栏变抽屉（`translateX(-100%)` + scrim；菜单打开、导航后关闭、Esc/遮罩关闭）；390×844 截图覆盖。
- 兼容：9 tab 全部可达；保留 `#tab-*` id、`role=tablist`（`aria-orientation=vertical`）/`role=tab`/`aria-selected`、←/→ 键盘切换（自动聚焦）、`#/<tab>` hash 路由；`/` 聚焦页内搜索、`Ctrl/Cmd+K` 命令面板、`Esc` 关闭；截图脚本的 tab 定位兼容；页脚保留预算提示。

**三页增强**

| 页面 | v3 能力（保留既有能力） |
|---|---|
| 代理 | KPI 4 卡（分组/节点/可用/中位延迟）；分组卡（当前出口、Select 切换、分组测速）；**虚拟化节点表**（搜索、类型筛选、收藏 localStorage `mirage.proxies.favorites`、排序：默认收藏+延迟/延迟/名称/类型、全选/多选、**并发 4 批量测速**带进度与分批写入、节点详情 Dialog、单测速）；Provider 表 + Provider 详情 Dialog（类型/vehicle/test_url/更新时间/节点列表）+ 更新 + 健康检查 |
| 订阅 | KPI 4 卡（档案/节点/平均用量/临近到期）；类型筛选（全部/远程/手动）+ 排序（更新时间/名称/节点数）；**顺序批量刷新远程档案**（进度/完成 Toast）；档案卡用量/到期/节点类型分布；**虚拟化节点管理**（搜索/类型筛选/全选/批量删除/导入导出）；全局导出 YAML/JSON、复制订阅链接、新建/编辑/删除、备份入口（设置页） |
| 规则 | KPI 4 卡（总数/启用/禁用/累计命中）；搜索 + 状态筛选 + 类型筛选 + 排序（默认/命中）；**虚拟化规则表**（复选框/开关/命中条形图/详情 Dialog/复制 payload（双击或按钮，`navigator.clipboard` 失败回退 `prompt`））；**批量启停**（一次 `PATCH /api/v1/rules/disable` 提交 `{index: disabled}` map）；规则 Provider 更新（`PUT /api/v1/rule-providers/{name}`）；无 Xray 规则页 |

- 新 API 辅助仅 `api.setRulesDisabled(patch)`（复用现有 `PATCH /api/v1/rules/disable` map；`openapi.yaml` 无需变更）；批量测速/批量刷新/批量删除均为客户端顺序/受限并发调用现有单资源端点，失败逐项提示/保留旧状态，不改变服务端语义与审计边界（写操作仍由服务端写 `actions.jsonl`）。

**浏览器内存减负（Chromium CDP，`HeapProfiler.collectGarbage` 后 `Runtime.getHeapUsage`；mock 5000 连接）**

| 页面 | v2 基线（`9ad2b0c`） | v3（`b3ff71f`） | 变化 |
|---|---:|---:|---:|
| 总览 | 4137 KiB | 2154 KiB | **-48%** |
| 连接（完整列表仅此页保留；虚拟渲染 19 行） | 4208 KiB | 4148 KiB | -1%（完整列表仍在） |
| 代理 | 4084 KiB | 2199 KiB | **-46%** |
| 订阅 | 4119 KiB | 2247 KiB | **-45%** |
| 规则 | 4136 KiB | 2308 KiB | **-44%** |
| 日志（仅活跃时保留） | 4162 KiB | 2317 KiB | -44% |
| 流量 | 4251 KiB | 2384 KiB | -44% |
| 离开连接页回总览 | 4507 KiB | 2674 KiB | **-41%** |

- 500 连接同口径：总览 2297→2153 KiB、连接 2752→2390 KiB，其余页面 2.2–2.7 MiB；24 连接演示数据（截图）3.5–4.7 MiB；全部远低于 25MB@500 预算；**@5000 目标机复测仍 ⏳**。
- DOM 节点：v2 147–426 → v3 213–469（功能/KPI/工具栏增多，但长列表虚拟化；5000 连接仍只渲染 19 行）。
- 实现：纯函数 `web/src/summary.ts`（`summarizeConnections`：TCP/UDP/其他计数 + Top N 代理；`summarizeEgress`：PROXY 当前出口与延迟；`topRulesByHits`：Top N 命中规则；不保留输入对象；新增 `summary.test.ts` 4 例）；`App.prepareTab` 进入 Connections/Logs 时按需加载，离开时清空完整数组；SSE `connections` 仅更新摘要/峰值，且仅当 `tab()==="connections"` 时写完整列表；`logs` 事件仅在 Logs tab 活跃时追加（上限 200）；Overview 只消费摘要与 Top N（不再长期持有完整连接/规则列表）；Proxies/Rules/Subscriptions 节点管理统一 `virtualRange` 固定行高虚拟化。
- 基线测量：用 git worktree 从 `9ad2b0c` 重建同一脚本/环境（Chromium 156 headless、1440×1100；遍历 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview）；未引入新运行时依赖。

**面板后端 RSS 修复（`b543ef6`）**

- 现象：旧面板 RSS 约 20.5MB；新面板（含原生 HTTPS/内嵌前端等）登录后 RSS 曾膨胀至 **≈98MB**——argon2id 校验按 `m=64MiB` 临时分配，Go 堆页未及时归还 OS。
- 修复：`internal/panel/auth/middleware.go` 在 `VerifyPassword` 后调用 `debug.FreeOSMemory()`（登录低频，代价可接受）；不改变密码哈希参数、会话、CSRF、限流与审计语义（登录失败路径同样归还）。
- 结果：登录后生产面板 RSS **15–17MB**（部署后实测；当前观测约 18MB 随运行波动），低于旧面板约 20.5MB；mihomo 约 62.5MB（当前 65.6MB 波动）属内核进程，不计入面板 80MB 预算。
- 说明：RSS 为 OS 视角，Go 运行时归还后仍可能随负载波动；不以单次采样替代 24h soak（仍 ⏳）。

**验证与预算（第三轮）**

- 前端：vitest **8 文件 37 passed**（新增 `summary.test.ts` 4 例）；`make web-check`：JS gzip **89.4KB**（≤120）、CSS gzip **14.3KB**（≤15）；`tsc --noEmit` 与 Vite 构建通过；交互抽样：`Ctrl/Cmd+K` 命令面板打开/过滤/↑↓/Enter 跳转、移动端抽屉打开/导航后关闭/Esc/遮罩、图表沿用 hover/tooltip/图例。
- 截图：19 张全部重拍（2026-12-15 14:34–14:47 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1450、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` 下 console 错误/警告 0、横向溢出 0；mock 24 连接 JS 堆 3.5–4.7MiB；`screenshots/README.md` 与 `kumo-reference.md` §8 已由 UI agent 更新。
- 后端：仅 `b543ef6` 4 行（`runtime/debug`）；Go 测试函数基线仍为 425（默认 412 / xray 423；第三轮未新增 Go 测试，最终树已由 lead 复核通过）；API 路由/OpenAPI/部署脚本/配置无变更。
- 生产已复核：重部署 `b543ef6`（`/healthz` commit=`b543ef6`）、登录 200（journal `login ok`）；真实 Chromium CDP：登录 200、9 个 tab 全部存在且可切换（overview/traffic/connections/proxies/subscriptions/rules/logs/config/settings）、总览/代理/订阅/规则正常渲染、console error/warning 0、横向溢出 0；面板 RSS 约 17.8MB；两服务 active、端口/同步状态不变（`no-op`/live 与 `last-good`=`22079a39…`）；`⌘K` 命令面板在 mock 浏览器验证筛选/Enter 跳转。详见 [CHANGELOG](../CHANGELOG.md) 与 [perf-report.md](perf-report.md)。
- 未完成项与第二轮相同（tag/Release、24h soak、Debian 12 arm64 VPS/TUN、JS 堆@5000 目标机、Xray 真机、回滚演练），保持 ⏳。

#### 16.20.7 未完成项（保持 ⏳，不得写成已完成）

1. `v0.3.0` annotated tag 与 GitHub Release（最新正式 tag 仍 `v0.2.2`；tag 确认后在最终 tag 提交上重建发布产物并上传 4 二进制 + SHA256SUMS）。旧生产 `ec5e061`、第二轮代码提交（`3c439d8`）上的发布验证构建均不替代最终 tag 提交重建；**第三轮 `b3ff71f`/`b543ef6` 尚未合并进任何发布验证构建，最终构建必须包含它们**。
2. Debian 12 arm64 VPS 真机验收（安装/重启/内置调度/POC-4 TUN/POC-5）；本机参考验收（TUN 关闭）不替代。
3. 24h soak（`scripts/perf.sh --connections 5000 --soak 86400`）。
4. 浏览器 JS 堆@5000 复测（Chrome CDP `Runtime.getHeapUsage`；预算 25MB@500）。
5. TUN 真机路径（生产与本机验收均 `--no-tun`）。
6. Xray 真机/生产启用（本机与生产未安装 xray-core；仅沙盒验证）。
7. 旧归档/旧布局/旧备份已按第五轮要求清理（不再作为回滚依赖）；新布局回滚备份在 `/home/Mirage/backup/`（当前 `mirage-b543ef6.bak` + 迁移快照），回滚演练待用户确认。
8. 自适应同步周期、节点自动分组、只读账号/多用户、live 配置结构表单、审计轮转等既有候选（§14）。

---

#### 16.20.9 第四轮：表单失焦/单节点导入、代理页重构、内核内存说明、一条命令安装/卸载（2026-12-15 15:05–15:56）

> 用户第四轮反馈 5 项：① 新建/编辑对话框输入逐字失焦；② 单节点添加失败；③ 代理页分组/切换/测速体验；④ mihomo 内存疑问；⑤ 安装/卸载需一条命令。无新运行时依赖；后端仅 `e5f1ca5`（Proxy.all 映射+测试）；脚本 `95e5469`；前端 `d5a1d23`。真实数据/凭据不入库；截图全部 mock + 合成数据。

**提交与生产**

| 提交 | 内容 |
|---|---|
| `e5f1ca5` | `feat(panel)`：mihomo 分组暴露 `all` 可选成员（adapter/core/mock/OpenAPI 5 文件）；mock 对齐真实内核内置策略与 GLOBAL |
| `95e5469` | `feat(install)`：`install.sh` 一条命令安装/彻底卸载；自动构建 mirage、自动发现/下载并校验 mihomo v1.19.34 与 geodata；`--keep-data`/`--purge-legacy`；兼容旧旗标与 sync-only |
| `d5a1d23` | `fix(web)`：Dialog 失焦修复、单节点/节点 URI 导入、代理页重构、总览「内核内存」文案、19 张截图 v3.1、`kumo-reference.md`/`screenshots/README.md` |
| （lead docs 提交） | 第四轮文档回填 |

- 生产：`mirage 0.3.4-dev`（`d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08）已重部署；`/healthz` commit=`d5a1d23`；两服务 active；`last_result=no-op`、6 节点、live=`last-good`=`22079a39…`；面板 RSS ≈24MB、mihomo ≈73MB；`/home/Mirage` 仅当前 + `mirage-b543ef6.bak`；旧 `/home/Mirage` 归档保留未动。

**① Dialog 逐字失焦**

- 根因：`Dialog open={form() !== null}` 每次输入替换 form 对象，Solid 的 `createEffect` 重跑打开逻辑并再次 `panelRef.focus()`，抢回输入焦点。
- 修复：`open` 改为 `createMemo` 布尔（仅在 false↔true 边沿触发）；打开后微任务校验 `document.activeElement` 仍在面板内，否则聚焦首个可聚焦元素；关闭仅当触发元素仍连接时恢复焦点。CDP 实测名称/间隔/URL/内容/节点搜索/代理搜索逐字符 0 失焦，关闭焦点回触发按钮。

**② 单节点/节点 URI 添加**

- 新建订阅来源类型：**远程订阅 / 手动导入·节点 URI**；订阅页工具栏新增「导入节点」；manual 模式隐藏 URL、显示内容提示（可粘贴多条 URI）。
- `profile-utils.ts` 纯函数 `resolveProfileSubmission`：识别 `vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5` URI → manual（content 取 content 或 URL）；manual 内容必填；URL 为空但内容非空自动纠正为 manual；remote 仅接受 http(s)；空 URL/空内容返回明确错误 key；编辑 manual 仅更新元数据；5 例 vitest。
- 节点管理支持单条/多条 URI 导入；生产 CDP「导入节点」输入合成 vless URI（名称/内容逐字符 0 失焦）创建成功（手动导入/节点 1），节点管理显示 1 节点，删除后档案恢复 1 个。

**③ 代理页分组与切换**

- 后端：mihomo adapter 将 `/proxies` 中的分组 `all`（可选成员）暴露到 API（core 类型 + OpenAPI 字段；mock 增加 GLOBAL + 6 个内置伪节点）；测试覆盖 `all` 透传。
- 前端 `proxy-utils.ts`：过滤内置伪节点（type/name 双判定：direct/reject/rejectdrop/pass/passrule/compatible/dns/block）；隐藏 GLOBAL（仅剩 GLOBAL 时回退）；selector 组可切换、url-test 等自动组只读；分组下拉只用 `all`（缺失回退当前项）；沿 `now` 链路解析最终出口（带环路保护）；默认当前分组为首个 selector（PROXY）；6 例 vitest。
- UI：新增当前分组（点分组卡选中）、节点行「使用/切换」、当前项高亮、自动组禁切、测速全部/选中并发进度；保留收藏/搜索/排序/详情/Provider/虚拟化。生产 CDP：分组 2、真实节点 6（原 12，GLOBAL/COMPATIBLE 等 6 个内置伪节点不出现）、PROXY 下拉恰为 `all` 8 项、自动组无下拉、搜索 0 失焦、console 0/overflow 0；节点切换（PUT now=node-b、回切）与测速在 mock 验证。

**④ mihomo 内核内存说明**

- 实测：生产 mihomo RSS **62.5–73MB（当前 73MB）**，其中 RssAnon≈33MB、RssFile≈37.6MB（二进制/geodata 映射）；同机最小合成配置（1 节点、无 GEOIP）≈45.9MB，加 GEOIP+Country.mmdb≈46.9MB；旧归档 mihomo 曾≈109MB；面板进程 15–28MB（当前 24MB）。
- 结论：60–70MB 是 mihomo Go 运行时 + 规则/geodata/映射的正常量级，不是面板泄漏/UI 造成；不建议随意调 `GOGC/GOMEMLIMIT`（`GOMEMLIMIT` 可限制但增加 GC/CPU，当前未改动）。
- UI：总览「内存占用」改为「内核内存」并注明「内核进程，不含面板；面板进程约 15–20MB」（中英文）；生产 CDP 确认新文案存在、旧“内存占用”不存在。

**⑤ 一条命令安装/彻底卸载（`95e5469`）**

- 一条命令安装：`sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<pw>']` → 默认 `--panel --enable --init --tls` 自签（自动 SAN）、`0.0.0.0:8443`、内置 30m、`--no-tun`；自动定位/构建 mirage；自动发现/下载 mihomo v1.19.34（SHA256 内嵌 + gzip + 版本校验）；自动发现/下载 geodata（大小/MMDB/sidecar SHA256；失败仅警告）；密码未传随机生成仅打印一次；已有配置/证书/users 不覆盖；兼容旧完整旗标与 `--sync-only`；新增 `--with-tun/--no-tls/--no-download/--no-build` 与下载 URL/SHA 覆盖。
- 一条命令卸载：`--uninstall` 默认彻底清理（units/软链/`/home/Mirage`/`/home/Mirage/config`/`/home/Mirage/state`/`/home/Mirage/mihomo`/`/home/Mirage/bin/mihomo`）；`--keep-data` 保留配置/状态/mihomo；`--purge-legacy` 额外删除旧 `/home/Mirage`（默认不碰旧归档/`/root` 备份/nginx 系统配置）；幂等。**注意**：默认会删 `/home/Mirage/bin/mihomo`（即使安装前已存在）。
- 验证：隔离场景 S1–S16 全过（一条命令安装/幂等/自动下载校验/clean uninstall/keep-data/purge-legacy/sync-only/旧显式 `--panel`/非法参数/非 root/生产路径快照/真实 amd64 资产 SHA256 与 `mihomo -v`/真实 MMDB sidecar/真实 `make build`）；lead 复核 `bash -n`/`--help` 与安装/卸载隔离 smoke（exit 0；清理 root 内资产、保留 `/home/Mirage` 与 `/root` 备份、幂等）。生产未执行安装/卸载（保留现状），旧 `/home/Mirage` 未动。

**验证与预算（第四轮）**

- 全量 Go 检查（`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`、xray 构建、linux/arm64 交叉构建）全绿；`gofmt -l` 为空；Go 测试函数 **425**（默认 412 / xray 423；本轮后端仅 `Proxy.all` 映射+测试）。
- 前端：vitest **10 文件 49 passed**（新增 `profile-utils` 5、`proxy-utils` 6、`summary` +1）；`make web-check` JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB）；`tsc --noEmit` 与 Vite 构建通过。
- 浏览器 JS 堆（mock，Chromium CDP GC 后）：5000 连接总览 **2126KiB**、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB。
- 截图：19 张 v3.1 重拍（2026-12-15 15:47–15:55 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1470、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` console 错误/警告 0、横向溢出 0；mock 数据：代理 2 真实节点、订阅 4 档案 8 节点；`screenshots/README.md` 与 `kumo-reference.md` 已由 UI agent 更新。
- 生产 CDP：登录 200；9 tab；表单/搜索逐字符 0 失焦；单节点创建→1 节点→删除恢复；代理页分组 2/真实节点 6/无内置伪节点/PROXY 下拉 `all` 8 项/自动组无下拉/console 0/overflow 0；总览「内核内存」新文案（旧“内存占用”不存在）。
- **发布构建**：`make release RELVER=0.3.0` 旧验证在 `3c439d8`（第二轮），不含第三/四轮 `b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`；最终 tag 提交上重建并验证。
- 未完成项：v0.3.0 tag/Release、24h soak、Debian 12 arm64 VPS/TUN、浏览器 JS 堆@5000 目标机复测、Xray 真机、新布局回滚演练/备份（当前仅一个 `mirage-b543ef6.bak` 回滚备份）、旧 `/home/Mirage` 归档与非 git 文档处置，保持 ⏳。

#### 16.20.10 第五轮：生产迁移自包含 `/home/Mirage`、文档精简、面板额外节点自动应用、总览 v3.2（2026-12-15 16:00–16:50）

> 用户要求：① README 简单化、去掉没有用的文档并提交；② 生产从标准布局迁移到自包含 `/home/Mirage`（旧 `/home/Mirage` 归档与 `/root` 旧备份删除；`/code/tools/Mirage` 仅开发目录）；③ 导入节点/手动档案自动应用到内核；④ 总览精简（流量图缩小、删除内核内存趋势图/内存 SSE、新增快捷切换）；⑤ 文档最终集为 10 个 MD。生产迁移/部署由 lead 执行，UI 由 UI agent 实现；文档由 docs 维护、lead 复核提交。真实数据/凭据不入库；`/code/tools/Mirage` 仅开发仓库。

**生产迁移（2026-12-15 16:28，lead 执行）**

- 自包含 `/home/Mirage`：`bin/{mirage,mihomo}`、`config/{sources,overlay,patches,panel,panel-users}.yaml` + `config/tls/panel.{crt,key}`、`mihomo/{config.yaml,Country.mmdb,cache.db}`、`state/{state.json,last-good.yaml,lock,panel-history/,panel-profiles/,panel-extra-nodes.yaml,panel-extra-manifest.json}`、`backup/`；`/usr/local/bin/{mirage,mihomo}` → `/home/Mirage/bin/` 软链；两服务 `mirage-kernel` + `mirage-panel` 直接指向 `/home/Mirage`（`ProtectHome=no`、只读 `/home/Mirage/config`、可写 `/home/Mirage/mihomo`/`/home/Mirage/state`）。
- 旧 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 `/home/Mirage` www/nginx/timer 归档与 `/root` 旧备份清理；`backup/` 含 `pre-home-migration-20261215-1628.tar.gz`、`mirage-b543ef6.bak`、`mirage-d5a1d23.bak`；`/code/tools/Mirage` 仅开发。
- **16:52 部署 `5159466` 后最终事实（lead 复核）**：两服务 active；原生 HTTPS `0.0.0.0:8443`、`127.0.0.1:7891/9091`、内置 30m、`--no-tun`；`/healthz` commit `5159466`；**7 真实节点**（真实订阅 6 + 旧手动档案 B 的 1 个导入节点自动并入），**PROXY `all`=9、自动 `all`=7**，live=`last-good`（`4c9b4dae…`，4116 字节）、`last_result=ok`；面板 RSS 15–28MB（当前约 17MB）、mihomo 内核 58.5–73MB（当前约 58.5MB，迁移后新进程；内核进程另计）。
- **生产 E2E（lead）**：初始同步后 7 真实节点；合成 vless 临时手动档案创建 → sync exit 0/`proxy_count=8`，删除 → sync 回 `proxy_count=7`；模式 API global→rule、节点 DIRECT→自动均通过并已恢复 rule/自动；生产 CDP：登录 200、9 tab、总览无内核内存趋势/KPI 在、快捷切换卡（规则/全局/直连 + 9 个 PROXY 选项）、模式切换 toast/真实 runtime global→rule、节点 DIRECT→自动、console error/warning 0、横向溢出 0、页面高 1273；订阅页有导入节点/自动同步提示。

**installer / units 新布局**

- `scripts/install.sh` 默认根 `/home/Mirage`（不再使用 `/opt/mirage` 等）；一条命令安装/自动构建/下载校验 mihomo v1.19.34 + geodata/自签 TLS/随机密码/healthz/幂等行为保留；`panel.yaml`、`sources.yaml` 路径全部规范化到 `/home/Mirage/...`；自动发现 mihomo：`--mihomo-bin` > 已有 `/home/Mirage/bin/mihomo` > 旧 `/usr/local/bin/mihomo`（只读复制）；geodata：`--geodata` > 已有 `/home/Mirage/mihomo/Country.mmdb`；离线 `--mihomo-bin/--geodata --no-download`；`--sync-only` 同根。
- 卸载：`--uninstall` 默认删除 `/home/Mirage` 全部（含 `backup/`）、两 units/enable 软链与 `/usr/local/bin/{mirage,mihomo}` 软链；`--keep-data` 保留 `config/`、`mihomo/`、`state/` 与 `bin/mihomo`（移除 `bin/mirage`、`backup/`、units、软链）；`--purge-legacy` 废弃（兼容保留、无额外效果）；覆盖旧 `mirage` 前自动备份到 `backup/mirage-<时间>.bak`；不触碰 `/code/tools/Mirage`、`/root` 备份（如仍存在）与已不存在的旧布局目录。**注意默认卸载会删 `backup/` 与全部数据/凭据。**
- units：`deploy/mirage-kernel.service` / `mirage-panel.service` 使用 `/home/Mirage` 路径与 `ProtectHome=no`；kernel `ExecStartPre` 显式 `--dir/--config/--state-dir/--mihomo`；panel `ExecStart=mirage serve --panel-config /home/Mirage/config/panel.yaml`。
- 验证：`bash -n`/`--help`、`MIRAGE_ROOT` 隔离安装/卸载（默认清理、`--keep-data` 保留项、软链/units/备份）由 deploy/lead 复核；生产未在迁移中执行安装/卸载脚本；生产迁移后复核见上（7 节点/E2E/CDP）。

**面板额外节点自动应用到内核（`source.extra_proxies_file`）**

- 配置：`sources.yaml` 的 `source.extra_proxies_file`（可选，**必须绝对路径**；默认生产 `/home/Mirage/state/panel-extra-nodes.yaml`，由 `serve` 在未显式配置时按 `sync.state_dir` 推导并传入面板）。
- 面板维护（`internal/panel/server/extra_nodes.go`）：`rebuildExtraNodes` 遍历订阅档案——**手动档案（manual）全部节点纳入**；**远程档案（remote）仅纳入经节点管理导入且仍存在的节点**（`panel-extra-manifest.json` 记录远程导入清单，含节点名不含凭据）；节点按 name 去重（重名只保留一次）；删除节点/档案或远程刷新后自动回收；空结果写 `proxies: []`（同步器视为不追加）；旧手动档案（如旧 B 档案）迁移后自动并入；原子写 0600，凭据只进该文件，不进日志/错误/审计。
- 触发：导入节点、新建/编辑手动档案、删除节点/档案、远程刷新后重建额外节点文件并**触发一次同步**（面板与内核配置随之更新）；若正在同步/失败，状态与错误记入 state/日志，可在总览手动重试；**失败不炸线**（live 不变）。
- 同步器（`internal/app/source.go` `applyExtraProxies`）：在订阅规范化之后、overlay 合并之前读取并追加；文件未配置/不存在/为空 → 原样返回（Clash 输入字节不变）；按 name 去重（基础配置已存在则跳过；额外文件内同名也跳过）；仅确有追加时重渲染；上限 8MiB；文件损坏/缺 `name`/`type`/基础配置缺 `proxies` → `ErrUpstream`（同步退出 **69**，不触碰 live）；节点名/凭据/URI 不进错误与警告。
- 验证（lead 已复核）：`internal/config` `extra_proxies_file` 绝对路径校验（相对路径拒绝）；`internal/app/extra_proxies_test.go`（合并/去重/空/缺失/损坏/8MiB/失败 69 不动 live）；面板 `extra_nodes.go` 单测/集成（手动全量、远程 manifest、删除回收、重名、原子写/权限）；**本轮新增 8 个 Go 测试函数（app 4、config 1、server 3），Go 测试函数总数 433**；生产同步/自动应用验证见上（7→8→7）。

**总览 v3.2（UI agent 实现；lead 复核）**

- 实时流量图表**缩小**（占位高度/视觉权重降低）；**删除内核内存趋势图**——不再保留 `memoryPoints` 信号与内存 SSE 订阅（traffic/connections/logs SSE 保留）；KPI **「内核内存」保留**（mihomo 内核 RSS，注明不含面板）。
- 新增**快捷切换卡**：代理模式（规则 / 全局 / 直连，经运行时模式切换接口）+ PROXY 节点切换（选择 PROXY 分组当前节点，经分组 now 接口）；与代理页共享状态/错误提示；操作记审计（服务端既有写操作）。
- 导入节点/手动档案创建/删除后由面板自动重建额外节点并触发同步（见上），无需手工再点同步。
- 验证（已完成）：`cd web && npm test` **10 文件 52 passed**；`make web-check` **JS 94.3KB / CSS 14.6KB**（≤120/15，CSS 余量约 0.4KB）；19 张截图 v3.2 重拍（2026-12-15 16:44–16:48；总览浅 1440×1231、深 1440×1267、英 1440×1289；桌面 1440×1100、登录 1440×1000、移动 390×844；`SHOT_STRICT` console 0/溢出 0）；浏览器 5000 连接堆：总览 2055KiB/442 DOM、连接 4220/469、代理 2156/349、订阅 2171/257、规则 2218/307、日志 2180/218、流量 2310/213、离开连接页回总览 2543/442；24 连接采集 3.3–4.8MiB；生产 CDP 见上。

**文档精简**

- 删除 15 篇历史/冗余文档：`plan.md`、`release-notes-v0.1.0/v0.2.0/v0.2.1/v0.2.2/v0.3.0.md`、`release-checklist.md` 与 v0.2.0/0.2.1/0.2.2/0.3.0、`panel-v2-proposal.md`、`kumo-reference.md`、`optimization-roadmap.md`、`panel-parity.md`；历史发布/路线图/对照/调研追溯改查 git 历史。
- 保留 10 个 MD：`README.md`（重写，约 104 行）、`AGENTS.md`、`CHANGELOG.md`、`docs/{design,ops-runbook,runtime-architecture,panel-ui,perf-report,security-totp}.md`、`docs/screenshots/README.md`；所有保留文档生产路径/链接改为 `/home/Mirage` 与保留文档；旧 `/opt/mirage` 等仅作历史说明；文档链接/围栏/敏感自检通过。

**待办（保持 ⏳）**

- **已完成**：第五轮代码/UI/installer 提交（`8c9900b`/`11e2394`/`5159466`）；全量 Go 检查（`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`）全绿、`gofmt -l` 空、Go 测试函数 433；vitest 10 文件 52 passed；JS 94.3KB/CSS 14.6KB；19 张截图 v3.2；安装/卸载隔离 smoke；生产迁移 + 7 节点/自动应用 E2E + CDP 复核。
- **仍待 ⏳**：`v0.3.0` tag/Release 待用户确认，最终 tag 提交重建产物（当前发布验证构建仍 `3c439d8`，不含第三/四/五轮）；24h soak、Debian 12 arm64 VPS/TUN、@5000 目标机堆、Xray 真机、新布局回滚演练。
- 24h soak、Debian 12 arm64 VPS/TUN、@5000 目标机堆、Xray 真机、新布局回滚演练、多用户/自适应周期等既有候选。

## 17. 文档与截图索引

**保留文档（10 个 MD；历史发布/路线图/对照/调研已删除，查 git 历史）**：

- 用户入口：[README.md](../README.md)｜协作：[AGENTS.md](../AGENTS.md)｜变更：[CHANGELOG.md](../CHANGELOG.md)
- 设计事实来源：本文档（D1–D18、§6 布局、§7.2/§7.5/§7.6、§11 安全、§13 退出码、§16 面板与历轮）
- 运维/运行态：[ops-runbook.md](ops-runbook.md)、[runtime-architecture.md](runtime-architecture.md)、[security-totp.md](security-totp.md)、[perf-report.md](perf-report.md)
- UI：[panel-ui.md](panel-ui.md)（v3.2 规范）、[screenshots/README.md](screenshots/README.md)（19 张当前截图索引；v3.2 于 2026-12-15 16:44–16:48 重拍，总览浅 1440×1231/深 1440×1267/英 1440×1289，UI 已更新）
- 契约：[api/openapi.yaml](../api/openapi.yaml)
- 截图集：`panel-overview.png`、`panel-connections.png`、`panel-traffic.png`、`panel-proxies.png`、`panel-subscriptions.png`、`panel-rules.png`、`panel-logs.png`、`panel-config.png`、`panel-settings.png`、`panel-login.png`、`panel-dark-{overview,connections,config,settings}.png`、`panel-mobile-{overview,connections,settings}.png`、`panel-en-{overview,settings}.png`；旧分阶段截图已清理，不再引用。

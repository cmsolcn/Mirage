# Mirage 设计方案（v0.1 + 统一面板 v0.2）

> 状态：v0.1 冻结（完成度见 plan）· **2026-12-14 起进入第二阶段：统一面板重构** · 最后更新 2026-12-14
>
> 阶段二决策与架构见 **§16**（决策 D12–D16）；原 v0.1 行为规范（§1–§15）继续有效，冲突处以 §16 与 D12–D16 为准。
>
> 本文档是本项目的**架构与行为事实来源（source of truth）**。代码与本文冲突时，先改本文、再改代码；
> 任何对 CLI、退出码、配置模型、同步顺序的改动都必须同步更新本文与 [开发计划](plan.md)。
>
> 相关文档：[开发计划](plan.md) · [AGENTS.md](../AGENTS.md) · [项目 README](../README.md)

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

### 1.3 能力边界（哪些不做）

| 能力 | 现成方案 | Mirage 的态度 |
|---|---|---|
| 3x-ui 节点 → Mihomo YAML | 3x-ui 原生 Clash 订阅输出（完整 profile） | **不重写转换器**，直接消费其输出 |
| 节点切换 / 延迟测速 / 连接列表 / 日志 | mihomo `external-controller`；metacubexd / zashboard 等社区面板 | **阶段二自研**：`mirage serve` 内置面板（§16），不再依赖 metacubexd |
| 静态面板托管 | mihomo `external-ui: ./ui` | 阶段二：面板静态资源由 `mirage serve` 内嵌为单二进制资源 |
| 热重载不断连 | `PUT /configs?force=true`（需 POC 复核，见 §12） | 内核自带 |
| **订阅拉取、覆盖层合并、按节点打补丁、校验、原子下发、失败回滚** | **没有现成方案** | ✅ **Mirage 的全部价值** |

结论：v0.1 只做最后一行的编排层，其余能力复用上游；阶段二在编排层之上新增自研面板（消费 mihomo/Xray 官方 API，不重写协议栈）。

---

## 2. 目标与非目标

### 2.1 v0.1 目标（可验收）

| ID | 目标 | 验收口径 |
|---|---|---|
| G1 | 一条命令完成同步 | `mirage sync` 从订阅生成 `/etc/mihomo/config.yaml` 并热重载，退出码语义见 §13 |
| G2 | 失败不炸线 | 任一步失败时线上配置保持原样或回滚到 `last-good`；未经校验的配置绝不落到 live 路径 |
| G3 | Reality 适配 | patch 规则引擎可按名称/协议/端口等匹配节点并注入字段（至少覆盖 MLKEM、servername、flow、udp 四类，具体取决于 POC-2） |
| G4 | sync 路径零常驻 | `mirage sync/init/status/rollback` 仍为 oneshot，不监听端口、不建数据库；常驻仅由阶段二 `mirage serve` 承担（D12） |
| G5 | 开箱交付 | `init` 模板 + 两个 systemd unit + `install.sh`，按文档安装后 timer 自动工作 |
| G6 | 可诊断 | `mirage status` / 状态文件 / journald 日志能定位"上次为什么失败、当前用的哪份配置、是否待重载" |

**阶段二（统一面板）目标**（P 系列里程碑，验收见 §16.7 / plan §11）：

| ID | 目标 | 验收口径 |
|---|---|---|
| G7 | 单二进制统一交付 | `mirage serve` 内嵌前端资源，无外部 UI 文件依赖；`mirage sync` 行为与退出码不变 |
| G8 | mihomo 面板 | 总览/流量/连接/代理/规则/日志；关连接、代理切换、测速、provider 更新；配置编辑走校验→应用→回滚 |
| G9 | Xray 面板 | gRPC 统计（inbound/outbound/user）、配置查看/校验/应用/重启；无连接 API 时明确降级 |
| G10 | 低内存与体积预算 | 首屏 JS gzip ≤120KB；浏览器堆 ≤25MB@500 连接；后端 RSS ≤80MB@5k 连接；24h soak 无泄漏（§16.4） |

### 2.2 非目标

- ~~N1 不做 Web UI / 前端（面板用 metacubexd，mihomo 托管）~~ → **2026-12-14 由 G7/D12 取代**：阶段二自研面板并入 Mirage；仍不重写协议栈、不接管节点协议生成。
- N2 不做通用订阅转换器（不引入 subconverter / Sub-Store / cuttle）。
- N3 v0.1 不做多面板/多 client 编排（API 模式见 v0.2+）。
- ~~N4 不做 daemon、不监听端口、不实现控制协议~~ → **2026-12-14 由 D12 取代**：sync 子命令仍零常驻；新增 `mirage serve` 常驻面板进程（仅本机管理面，见 §16）。
- N5 不接管系统路由（不写 iptables/nftables；流量交给 mihomo TUN）。
- N6 v0.1 仅支持 Linux + systemd（amd64 / arm64）；不支持 Windows / macOS。
- N7 不自动下载 mihomo 内核或 UI 包（安装文档提示；阶段二内嵌自研 UI，不再下载第三方 UI）。
- N8 不管理 3x-ui 侧（节点增删、用户管理属于 3x-ui 面板职责）——阶段二同样不接管 3x-ui。
- N9 阶段二不把面板做成多租户/计费/流量售卖系统（默认单管理员，按需少量只读账号）。
- N10 阶段二不重写 mihomo/Xray 协议栈与订阅转换器，只消费官方 API 与配置文件格式。

### 2.3 平台与版本假设

| 项 | 假设 | 状态 |
|---|---|---|
| OS | Linux + systemd；目标 VPS **Debian 12 arm64**（用户确认 2026-12-04）；开发机 Debian 13 | ✅ 已确认 |
| 架构 | linux/amd64、linux/arm64 | ✅ 已确认（两种架构静态交叉构建均通过；目标 VPS 为 arm64） |
| Go | **1.24+**（Debian trixie 的 `golang-go` 为 1.24，可直接用；或官方 tarball） | 已确认可获取 |
| mihomo | **v1.19.34**（POC-3 实测，linux/amd64）为下限；需支持 `reality-opts.support-x25519mlkem768` | ✅ 已确认（POC-3） |
| 3x-ui | 订阅路径 `/mihomo/<sub-id>`；POC-1 面板未回显版本号，具体版本随 VPS 待定 | ✅ 路径已确认；版本待 VPS 确认 |

---

## 3. 术语

| 术语 | 定义 |
|---|---|
| **subscription（订阅）** | 3x-ui 输出的 Mihomo profile，Mirage 的**底座配置**（base） |
| **base** | 订阅解析后的 YAML 配置树（`map[string]any`），协议字段全部原样保留 |
| **overlay（覆盖层）** | 用户手写的 Mihomo 配置片段（TUN/DNS/控制器/分组/规则等），由 Merage 深合并到 base |
| **patch（补丁）** | 对**已合并配置中的每个 proxy** 按规则注入/修改/删除字段，用于协议级修正 |
| **candidate** | 拉取+合并+补丁+规范化之后、尚未落盘的候选配置（字节序列） |
| **live config** | mihomo 实际加载的配置路径（默认 `/etc/mihomo/config.yaml`） |
| **last-good** | 最近一次**通过内核校验且热重载成功**的配置备份，回滚依据 |
| **reload** | 通过 controller API 让运行中的 mihomo 换配置；不是重启进程 |
| **probe** | 重载后的验证：controller 健康检查 +（可选）经代理的连通性探测 |
| **no-op** | 候选配置与上次成功配置内容一致且无需重载时，跳过写入与重载 |

---

## 4. 架构

### 4.1 部署视图

```
┌─ 3x-ui（远端节点源）──────────────────────────────┐
│  GET /mihomo/<sub-id>  → 完整 Mihomo YAML profile │
│  （备用）GET /panel/api/inbounds/list → JSON      │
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
│  mihomo.service（systemd 常驻，TUN）               │
│  ├─ 127.0.0.1:9090 external-controller            │
│  ├─ /etc/mihomo/ui → metacubexd 静态页             │
│  └─ /etc/mihomo/config.yaml（live config）         │
└───────────────────────────────────────────────────┘
```

### 4.2 进程模型与启动时序

| 单元 | 类型 | 职责 |
|---|---|---|
| `mihomo.service` | `Type=simple`，常驻 | 跑 TUN/代理内核；`ExecStartPre` 先跑一次 `mirage sync --no-reload`，保证启动前存在有效配置 |
| `mirage-sync.service` | `Type=oneshot` | 执行一次 `mirage sync`；`SuccessExitStatus=0 75`（75 = 临时失败/已回滚，不标红） |
| `mirage-sync.timer` | timer | `OnBootSec=45s`、`OnUnitActiveSec=30min`、`Persistent=true` |

时序：

1. **开机**：`mirage sync --no-reload`（面板不可达时保留旧配置并退出 0，见 §8.3）→ `mihomo` 启动加载 live config。
2. **每 30 分钟**：timer 触发 `mirage sync`，走完整流水线；无变化则 no-op。
3. **失败**：已验证的候选才替换；替换后重载/探测失败则回滚 `last-good` 并再次重载。

**为什么不是 daemon**：3x-ui 没有 webhook，常驻只能轮询；而 daemon 会引入控制面、内存泄漏、崩溃自愈、升级不中断等一整套故障面，收益为零。oneshot + timer 是此场景的最小正确解（决策 D5）。

### 4.3 组件与职责

| 组件 | 职责 | 规划包 |
|---|---|---|
| CLI | 子命令/参数解析、退出码、人类可读输出 | `internal/cli` |
| 编排器 | 串起流水线、失败策略、状态提交 | `internal/app` |
| 输入加载 | `sources.yaml` / `overlay.yaml` / `patches.yaml` 严格解析与校验 | `internal/config` |
| 拉取 | HTTP GET 订阅、超时重试、响应头元数据、错误分类、URL 脱敏 | `internal/fetch` |
| 合并 | base ⊕ overlay 深合并、特殊指令（prepend/append）、默认分组生成 | `internal/merge` |
| 补丁 | patch 规则匹配与字段注入/删除 | `internal/patch` |
| 校验 | 本地结构检查 + 调用 `mihomo -t` 内核校验 | `internal/validate` |
| 下发 | 原子写、controller 热重载、探测、回滚 | `internal/deploy` |
| 状态 | `state.json` 读写、文件锁、幂等判定 | `internal/state` |
| 基础设施 | 原子文件操作、日志与脱敏、版本常量 | `internal/fsutil`、`internal/log`、`internal/version` |

**依赖方向**：`cli → app → 各功能包 → model`。功能包之间不互相依赖；共享类型放 `internal/model`。
所有需要"外部副作用"的能力（HTTP、执行内核、文件写）通过小接口注入，便于单测与 E2E 用假实现替换。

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
                       ├→ 7. 临时文件写入 + `mihomo -t` 内核校验 ── 失败 → 保留 live，退出 78
                       ├→ 8. 原子 rename 替换 live config
                       ├→ 9. `PUT /configs?force=true` 热重载 ── 失败 → 回滚 last-good + 重载
                       ├→ 10. 探测（controller；可选连通性）
                       └→ 11. 成功：更新 last-good 与 state
```

**不变量（G2）**：

> live config 要么保持原样，要么是一份已通过 `mihomo -t` 的候选；
> 内存中运行的配置在重载失败后要么保持原样，要么被明确回滚到 `last-good`。
> 任何路径都不允许把"未校验的字节"写到 live 路径。

---

## 5. 关键决策

> 格式：**决策 / 理由 / 被否方案 / 验证方式**。变更决策必须更新本节并在提交信息中注明。

### D1｜节点源：订阅 URL 优先，面板 API 兜底

- **决策**：v0.1 只消费 3x-ui 的 Clash/Mihomo 订阅输出（`/mihomo/<sub-id>`），它本身就是完整 profile；同时读取响应头 `Profile-Update-Interval`（小时）与 `Subscription-Userinfo` 作为元数据。
- **理由**：协议字段由上游生成器维护，Mirage 不必追 3x-ui 的 inbound 字段演进（XHTTP、MLKEM、AmneziaWG…）；HTTP 拉取是最小依赖。
- **被否**：直接调 `/panel/api/inbounds/list`（Bearer token）自己拼 YAML —— 字段追不完，且需要解析 3x-ui 内部结构；v0.2 可作为"按 inbound/client 精细编排"的补充。
- **验证**：POC-1（§12）。

### D2｜配置合成：覆盖层 merge，不做协议转换

- **决策**：`final = deep_merge(subscription_base, overlay)`，协议部分完全跟随订阅输出；Mirage 只维护自己关心的配置项（TUN/DNS/控制器/分组/规则）与按节点补丁。
- **理由**：这是整个设计最重要的取舍。自己拼协议 = 永远追着上游字段演进跑；merge 让新协议字段天然透传。
- **被否**：从订阅重建整份配置（丢字段、易漂移）；用 `proxy-providers` 完全替代本地合并（**无法逐节点 patch**，见 §5 决策 D8 与 Route A）。
- **验证**：golden 测试覆盖深合并语义；POC-1 对比原始输出与合并结果。

### D3｜更新协议：校验 → 原子写 → 热重载 → 探测 → 回滚

- **决策**：固定顺序，不得省略或调换：`mihomo -t` 通过 → 同目录临时文件 → `rename()` 原子替换 → `PUT /configs?force=true` → `GET /version`（+ 可选连通性探测）→ 失败则恢复 `last-good` 并重载。
- **理由**：配置坏掉不能把线上打崩，这是本工具存在的主要理由；顺序保证任何单点失败都停在"已知可用"状态。
- **被否**：先重载再校验（内核可能拒绝并保持旧配置，但无法区分部分失败）；直接覆盖再重启（断流 + 无回滚）。
- **验证**：E2E 用假 controller 覆盖每一步失败注入（M6）。

### D4｜流量接管：TUN + capabilities，不碰 iptables

- **决策**：mihomo 配置 `tun: {enable: true, stack: system, auto-route: true, auto-detect-interface: true, dns-hijack: ["any:53"]}`；systemd 只给 `CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`，不 root 运行。
- **理由**：TUN 是内核原生能力，无需维护 iptables 规则和回滚脚本（NixOS 的 mihomo 模块同样只加 `CAP_NET_ADMIN`）。
- **被否**：iptables/nftables REDIRECT（规则多、易残留、IPv6/DNS 处理复杂）。
- **验证**：POC-5（目标机 TUN 冒烟）。

### D5｜进程模型：不常驻

> **2026-12-14 由 D12 取代（仅针对阶段二面板）**：`sync/init/status/rollback` 仍保持 oneshot；新增 `mirage serve` 常驻面板。

- **决策**：`mirage` 只有 oneshot 用法；调度交给 systemd timer（默认 30 分钟，预留自适应）。
- **理由**：3x-ui 无 webhook；轮询一次进程起停成本可忽略；daemon 只会增加故障面。
- **被否**：常驻 daemon（内存/控制面/自愈/升级复杂度）；cron（systemd 的 `Persistent`、日志、沙箱更好）。
- **验证**：M7 起在真实 systemd 环境跑通 boot + timer。

### D6｜凭证与最小暴露

- **决策**：视 sub-id 为密码。`/etc/mirage` 目录 0700、`sources.yaml` 0600；live config 含节点凭证，属主 `root:mihomo`、0640；controller 只绑 `127.0.0.1` 并设置随机 `secret`；日志与状态文件对 sub-id/secret 脱敏。
- **理由**：订阅默认裸 HTTP 明文、sub-id 即凭据；配置泄露等于节点泄露。
- **被否**：把订阅地址写进 systemd 命令行（`ps` 可见）；把配置设成 0644。
- **验证**：M6 的脱敏单测 + 发布前 `ps`/`journalctl`/`state.json` 人工检查。

### D7｜依赖策略：标准库优先，仅引入 `gopkg.in/yaml.v3`

- **决策**：Go + 标准库；CLI 用 `flag` 手写子命令；HTTP、JSON、日志（`log/slog`）、文件操作全部标准库；唯一第三方依赖为 YAML 库。
- **理由**：单静态二进制（`CGO_ENABLED=0`）、可审计、无供应链膨胀、便于 GitHub 发布。
- **被否**：cobra/viper（重、隐式全局配置）；subconverter 类外部二进制（多一跳依赖且照样丢 Reality 字段）。
- **验证**：`go.mod` 只允许白名单依赖；`go mod tidy` 后人工审查。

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
- **被否**：强制用户手写分组（首次使用门槛高）；用正则 `include` 动态展开（v0.2 增强，见开发计划 backlog）。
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
  - `serve`：新增常驻面板进程，默认 `127.0.0.1:8081`，HTTP/SSE + 内嵌前端；对外暴露必须经 TLS 反代（§11.4）。
- **理由**：统一交付（一个二进制、一份文档、一套 CI）；面板与同步器共享模型/校验/状态，避免双仓库版本漂移。
- **被否**：独立 `mirage-panel` 仓库（版本漂移）；旁路复制一份 sync 逻辑（重复实现）。
- **验证**：`mirage sync` 现有测试全绿；`serve` 可独立启停，不启动 sync、不触碰 live。

### D13｜面板技术栈

- **决策**：后端 Go 标准库为主（`net/http` + `embed`）；前端 SolidJS + Vite + uPlot + 自写虚拟列表；不引入 Nuxt/Vue/ECharts/three.js/第三方字体/PWA；Node 仅构建期依赖，`package-lock.json` 锁定并审计。
- **理由**：包体/内存预算（§16.4）的前提；Solid 细粒度更新适合高频流量/连接表。
- **被否**：fork metacubexd（Nuxt 体量与内存超预算）；React+Vite（同规格包体约为 Solid 的 2–6 倍）。
- **验证**：P0 起把首屏 gzip 体积写入 CI 门禁。

### D14｜数据通道与内存策略

- **决策**：面板进程对每个上游内核**只开一条流式连接**（mihomo `/traffic`、`/connections?interval`、`/memory`、`/logs`），由 hub 解析、环形缓冲、**单次序列化**后经 SSE 推给所有客户端；高频数据用定长结构 + 增量 diff；隐藏标签页降频。
- **预算**：首屏 JS gzip ≤120KB、CSS ≤15KB；浏览器 JS 堆 ≤25MB@500 连接；后端 RSS ≤80MB@5k 连接；空闲 CPU ≤1%；24h soak 无泄漏（§16.4/P7）。
- **被否**：每客户端独立轮询内核（连接多时内存/GC 爆炸）；WebSocket（SSE 足够且每连接开销更低）。
- **验证**：P1 起 `/api/v1/events` 只建立一条上游流；P7 压测/soak 门禁。

### D15｜面板配置安全下发

- **决策**：配置编辑（表单 + 原文双模式）必须依次走：L1 结构校验 → 内核原生校验（mihomo `-t`；Xray `run -test -c`）→ 差异预览 → 同目录原子写 → 重载/重启 → 探测 → 失败自动回滚 last-good；面板不得绕过。
- **理由**：复用 v0.1"失败不炸线"不变量（§8），面板只是编排入口。
- **被否**：面板直接写 live / 跳过内核校验（违反红线）。
- **验证**：P3/P4 故障注入（坏 YAML、重载失败、回滚失败）与 sync 路径同一套模式。

### D16｜Xray 接入边界

- **决策**：直连 xray-core gRPC：`StatsService`（inbound/outbound/user 流量）、`HandlerService`/`RoutingService` 热操作、配置文件查看/`run -test -c`/应用/重启；无连接列表 API 时连接视图降级为 tag 级聚合，access log tail 标记实验性。可选 3x-ui REST 适配留到 v0.2 之后。
- **依赖**：`google.golang.org/grpc` + `google.golang.org/protobuf` **仅在 `xray` build tag 下编译**；P4 决定是否进入默认发布二进制或分 `mirage-xray` 变体（体积受 §16.4 约束）。
- **被否**：通过 3x-ui 间接控制（能力受 UI 限制、多一跳、版本耦合）。
- **验证**：P4 沙盒 gRPC + 配置校验/应用/回滚。

---

## 6. 配置模型

### 6.1 文件布局

| 路径 | 属主/权限 | 用途 |
|---|---|---|
| `/opt/mirage/mirage` | root:root 0755 | 单静态二进制 |
| `/usr/local/bin/mirage` | symlink → `/opt/mirage/mirage` | 命令入口（install.sh 创建，uninstall 删除） |
| `/etc/mirage/` | root:root 0700 | 输入配置目录（含密钥） |
| `/etc/mihomo/` | mihomo:mihomo 0750 | 内核工作目录；mirage 以 root 写入/替换 |
| `/etc/mirage/sources.yaml` | root:root 0600 | 订阅地址 + 运行时设置 |
| `/etc/mirage/overlay.yaml` | root:root 0600 | 覆盖层（TUN/DNS/分组/规则） |
| `/etc/mirage/patches.yaml` | root:root 0600 | 节点补丁规则 |
| `/etc/mihomo/config.yaml` | **root:mihomo 0640** | live config（mihomo 以 `mihomo` 用户读） |
| `/etc/mihomo/.config.yaml.tmp-*` | root:mihomo 0640 | 候选临时文件（必须与 live 同目录，保证 `rename` 原子） |
| `/etc/mihomo/ui/`、`cache.db` | mihomo:mihomo | 内核工作目录（`-d /etc/mihomo`） |
| `/var/lib/mirage/` | root:root 0700 | 状态目录 |
| `/var/lib/mirage/state.json` | root:root 0600 | 最近同步状态（不含密钥） |
| `/var/lib/mirage/last-good.yaml` | root:root 0600 | 最近一次校验+重载成功的配置备份 |
| `/var/lib/mirage/lock` | root:root 0600 | `flock` 排它锁（防并发 sync） |

> 为什么 mirage 以 root 运行：需要写 `/etc/mihomo`（所在目录需可写以完成原子 rename）、执行内核校验、调用 localhost controller。
> 二进制本身不监听端口；配置目录 0700、文件 0600/0640。rootless 模式列入 v0.2 可选项。

### 6.2 `sources.yaml`

严格解析（未知字段报错），`version` 固定为 1。

```yaml
version: 1

source:
  type: subscription            # v0.1 唯一取值
  url: "https://panel.example.com:2096/mihomo/SUB_ID"
  # 也可以拆开写（二选一，同时给 url 时以 url 为准并警告）：
  # panel_url: "https://panel.example.com:2096"
  # sub_id: "SUB_ID"
  timeout: 20s                  # 连接+读取总超时
  retries: 2                    # 仅对网络错误/5xx 重试
  user_agent: "mirage/0.1"      # 可选；默认 mirage/<version>
  allow_insecure_http: false    # http:// 且非 loopback 时必须显式 true，否则拒绝（防误配）

mihomo:
  binary: "mihomo"              # PATH 查找或绝对路径
  config_path: "/etc/mihomo/config.yaml"
  group: "mihomo"               # live config 属组（存在则 chown root:<group>）

validate:
  timeout: 10s                  # `mihomo -t` 超时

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
  dir: "/var/lib/mirage"
```

时长字段使用 Go duration 字符串（`20s`、`1m30s`）；所有路径必须为绝对路径。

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
# 阶段二起面板由 `mirage serve` 内嵌，不再配置 external-ui；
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
> 这样即使用户写了分组，也不用手工维护节点名单。v0.2 再用 `include` 正则表达按地区分组。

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

> **POC 决策点**：若 POC-2 证明 3x-ui 输出的 Reality 字段已齐全（尤其 `support-x25519mlkem768`），`patches.yaml` 可只保留 `udp: true` 之类的少量规则，甚至为空。补丁引擎仍是产品能力（字段缺失/想调参时用），但不再是"非写不可"的理由。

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
- overlay 中出现 `proxy-providers` 键 → 输入错误（与"本地完整配置"模式冲突；Route A 场景见 §12 附录）。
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
   - `proxies` 中出现的 `"*"` / `"$ALL"` 占位 → 展开为全部节点名（提供更细粒度插入位置，如 `[自动, "*"]`）；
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
| 1 | 拉取订阅 | GET，超时/重试；记录状态码与响应头；限制响应体大小（3 MiB） | 见 §7.2 分类 |
| 2 | 解析上游 | YAML→树；要求 `proxies` 为非空数组 | 69 |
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

> POC-3 实测：`PUT /configs` 的 `path` 必须位于 mihomo `-d` 工作目录内（否则 400 `path is not subpath of home directory or SAFE_PATHS`）。因此 live config 必须放在 `-d` 目录下；默认 `/etc/mihomo` 满足。

### 7.2 拉取失败分类

| 情形 | 处理 | 退出码 |
|---|---|---|
| 连接超时 / DNS 失败 / 5xx | 重试（默认 2 次）后临时失败；若 live config 存在且未改动 → 75 | 75 |
| 401 / 403 | 认证/订阅失效，永久失败，不重试 | 69 |
| 404 | 订阅路径错误（注意 3x-ui `subClashPath` 配置） | 69 |
| 返回内容不是 YAML / 是 HTML 错误页 / 解析失败 | 上游不可用 | 69 |
| `proxies` 为空数组 | 上游配置问题 | 69 |
| 响应体超过大小上限 | 防止异常大文件 | 69 |
| TLS 证书已过期 | `x509.CertificateInvalidError`（`Reason=Expired` 且已过 `NotAfter`）；永久失败不重试；提示「TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）」 | 69 |
| TLS 证书尚未生效 | `NotBefore` 未到；Go 1.24/1.25 实际返回 `Reason=Expired` + `Detail: current time ... is before ...`（golang/go#76020），Mirage 按证书有效期窗口/`Detail` 识别；提示「TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）」 | 69 |
| TLS 证书不受信任 | `x509.UnknownAuthorityError`；提示「TLS 证书不受信任（自建面板请把 CA 加入系统信任库，或通过 SSL_CERT_FILE 指定）」 | 69 |
| TLS 证书与主机名不匹配 | `x509.HostnameError`；提示「TLS 证书与主机名不匹配（检查订阅 URL 主机名与证书 SAN）」 | 69 |
| 其它 TLS 证书无效 | 其它 `x509.CertificateInvalidError` 或被 `*tls.CertificateVerificationError` 包装的证书校验失败；提示「TLS 证书无效（请检查上游证书配置）」 | 69 |

> TLS 证书校验失败均为永久失败（退出码 69、不重试）；错误链经 `errors.As` 穿透 `*url.Error` 与 `*tls.CertificateVerificationError`，写入 `fetch.Error` 前剥离 `*url.Error`；错误文本中的 URL 仍经 `log.RedactURL` 脱敏（不含 sub-id/完整路径）。非证书网络错误（连接超时/DNS/5xx/非证书 TLS 握手错误）仍按临时失败重试并映射 75。
>
> 75 被 `mirage-sync.service` 的 `SuccessExitStatus` 视为成功（不标红、不告警风暴），但 `mirage status` 与日志会显示临时失败；
> 69/78 会标记 unit 失败，促使运维介入。设计意图：**网络抖动不打扰人，配置/凭证问题必须被看见。**

### 7.3 `--no-reload` 语义（开机预同步用）

- 完整执行到步骤 9（原子替换 live config），跳过 10–12；`reload.mode: none` 与此同义。
- 失败策略：
  - **live config 已存在且可读**：任何失败都保持原样并退出 0，避免开机因面板/环境故障起不来；state 仍记录失败原因供 `mirage status` 查看。
  - **live config 不存在**（首次安装）：按失败类型返回 65/69/71/74/78，让 mihomo 启动失败、问题暴露，而不是带着空配置跑。
- 不更新 `last-good`（无法证明内核能加载）；但若 `last-good` 不存在，用当前候选做种子（见 §8.1）以保证之后有回滚目标。
- 成功写入时 `state.reload_pending=true`，等下一次正常 `sync` 重载成功后清除。

### 7.4 CLI 表面（v0.1）

| 子命令 | 用途 | 主要参数 |
|---|---|---|
| `mirage init` | 生成输入模板（sources/overlay/patches） | `--url` / `--panel-url` / `--sub-id` / `--mihomo` / `--dir` / `--force` / `--non-interactive` |
| `mirage sync` | 主流水线 | `--dry-run` / `--output PATH` / `--no-reload` / `--force` / `--dir` / `--config` / `--state-dir` / `--mihomo` / `--verbose` |
| `mirage status` | 查看最近同步状态与 controller 健康 | `--json` + 路径类参数同上 |
| `mirage rollback` | 恢复 `last-good` 并重载 | 路径类参数同上 |
| `mirage version` | 版本 / commit / 构建时间 | — |
| `mirage serve`（阶段二，D12） | 启动常驻面板（HTTP/SSE + 内嵌前端） | `--listen`（默认 `127.0.0.1:8081`）/ `--panel-config` / `--auth-file` / `--mock-core`（开发） |

- 默认值：`--dir=/etc/mirage`、`--config=/etc/mihomo/config.yaml`、`--state-dir=/var/lib/mirage`；`--mihomo` 缺省时按 `sources.yaml` → `PATH` 解析。
- `--dry-run`：执行到渲染 + 内核校验（二进制可用时），候选 YAML 输出到 stdout（或 `--output` 指定文件），**不写 live、不重载**；二进制不可用时降级为仅 L1 检查并给出警告。
- `--json` 仅用于 `status`（稳定 schema 供脚本消费）；`sync` 的人类摘要与日志写 stderr。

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

`mihomo.service` 的 `ExecStartPre=/opt/mirage/mirage sync --no-reload`：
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
- `-t` 的具体参数形式以 POC-3 实测为准；若不同版本参数有差异，按版本探测并记录。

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
- `Subscription-Userinfo` 原样保存供 `status` 展示流量/到期；`Profile-Update-Interval` v0.1 仅记录（timer 固定 30 分钟），v0.2 用于自适应调度。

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
| sub-id（即密码） | 泄露 → 节点被白嫖/被墙 | `/etc/mirage` 0700、`sources.yaml` 0600、日志/状态脱敏、不写入 unit 命令行 |
| 节点凭据（UUID/密码） | live config 泄露 | 0640 `root:mihomo`；`/etc/mihomo` 0750（mihomo:mihomo），仅 root 与 mihomo 用户可访问 |
| controller API | 本地任意进程可改配置 | 只绑 `127.0.0.1`；随机 `secret`（32 hex，init 生成）；systemd 用户隔离 |
| 订阅传输 | 明文 HTTP 被旁路/篡改 | 默认要求 HTTPS；`http` 非 loopback 必须显式 `allow_insecure_http: true`（init 警告）；建议 TLS 反代 |
| 内核/二进制的供应链 | 恶意替换 | v0.1 源码构建；发布提供 SHA-256 校验和；systemd 限制写路径 |

### 11.2 systemd 加固（模板）

`mirage-sync.service`：

```ini
[Service]
Type=oneshot
ExecStart=/opt/mirage/mirage sync
SuccessExitStatus=0 75
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=/etc/mihomo /var/lib/mirage
ReadOnlyPaths=/etc/mirage
NoNewPrivileges=yes
```

`mihomo.service` 由用户/发行版安装方式决定，Mirage 的文档提供模板（含 `AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`、`User=mihomo`、`LimitNOFILE=1000000`）。

### 11.3 3x-ui 侧注意事项（运维文档必须写）

- `subHwidRejectWithConfig`：HWID 设备数超限时 3x-ui 可能返回"能连上但不可用"的配置而不是 404，导致 Mirage 静默拉到废节点。**给服务端单独建 client/sub，不与手机复用**；连通性探测默认关闭，开启后也无法区分"节点坏"与"线路坏"，需配合面板侧观察。
- 订阅路径 `/mihomo/<sub-id>` 是固定别名；`subClashEnable` 关闭时该路径不可用（404）。
- Reality 四坑见 §12.3。

### 11.4 阶段二：面板进程安全（2026-12-14 新增）

- **监听**：`mirage serve` 默认只监听 `127.0.0.1:8081`；对外必须经 nginx/Caddy TLS 反代（同源，不经公网直连 HTTP）。
- **认证**：默认单管理员；口令 argon2id 哈希存 `panel.yaml`（0600）；签名 session cookie（`HttpOnly`/`Secure`/`SameSite=Strict`）+ CSRF token；可选 TOTP；登录失败限流（按 IP 指数退避）。
- **授权面上**：面板 API 全部要求会话；SSE 同样鉴权；只读/只执行接口分开；危险操作（关闭全部连接、切换内核、覆盖配置）需二次确认。
- **前端**：CSP 默认 `default-src 'self'`，无外链 CDN/字体；构建产物内嵌；版本与 SRI 由构建期生成。
- **密钥**：mihomo Secret、Xray API 凭据只存服务端文件（0600）；前端永不接触 secret（同源后端代理）；日志/审计/错误响应统一脱敏。
- **审计**：config apply、内核切换、认证事件写结构化审计（时间/操作者/来源 IP/diff hash/结果），不回显敏感值。
- **不做**：不自建用户体系（多租户/计费）、不开放匿名只读、不把面板端口默认暴露到公网。

---

## 12. 兼容性与 POC 验证清单

> 以下 POC 依赖真实 3x-ui/mihomo 环境，是 M8（真机验收）的**前置阻塞项**，但 POC-1/2/3 可以尽早做（提供 fixture 供本地开发）。

### 12.1 POC-0 开发环境

- [x] 安装 Go 1.24+（`apt-get install golang-go` 或官方 tarball），`go version` 通过。
- [x] 获取 mihomo 目标版本二进制（linux/amd64），`mihomo -v` 通过。

实测（2026-12-04）：Go `go1.24.4`（Debian 13 apt）；mihomo `v1.19.34`（linux/amd64, compatible 版）。POC 文件在临时目录，未入库。

### 12.2 POC-1 订阅输出形态（阻塞 M2 及以后）

```bash
# 在能访问面板的机器上执行；注意 sub-id 不要贴到公开 issue
curl -fsS -D /tmp/xui-headers.txt -o /tmp/sub.yaml \
  'https://panel.example.com:2096/mihomo/<sub-id>'
grep -iE 'profile-update-interval|subscription-userinfo|content-type' /tmp/xui-headers.txt
head -40 /tmp/sub.yaml
```

记录并回填本文 §2.3：3x-ui 版本、订阅输出的 top-level 键（`mixed-port`/`dns`/`rules`/`proxy-groups` 是否存在）、节点名风格、`proxies[].name` 是否稳定。
**决策点**：若输出包含完整 `rules`/`proxy-groups` 且用户可接受 → overlay 可极简；否则按 D8/D9 使用覆盖层。

**实测记录（2026-12-04，凭据已脱敏）**：

- 响应头：`Content-Type: application/yaml; charset=utf-8`、`Profile-Update-Interval: 12`（小时）、`Subscription-Userinfo: upload=…; download=…; total=…; expire=0`；TLS 证书验证通过（无需 `-k`）。
- 输出 top-level 仅 `proxies` / `proxy-groups` / `rules`；**无** `mixed-port`/`dns`/`tun`/`external-controller`。
- 1 个 vless+Reality 节点；`proxy-groups` 仅 `PROXY`（select，含节点与 DIRECT）；`rules` 仅 `MATCH,PROXY`。
- 节点名形如 `<随机串>|<emoji>2.00TB`（带流量后缀）——可能随流量变化，D10 幂等判定需容忍不必要的重载。

**结论**：必须使用 overlay 提供运行配置；base 只提供节点与最简分组，符合 D2/D8/D9 假设。

### 12.3 POC-2 Reality 字段核查（阻塞补丁模板定稿）

逐项检查 reality 节点的以下字段（对比 3x-ui inbound 的 `realitySettings.serverNames[0]`、`settings.fingerprint`）：

| # | 字段 | 期望/后果 | 若缺失 |
|---|---|---|---|
| 1 | `reality-opts.support-x25519mlkem768: true` | 新版 Xray 的 Reality 强制后量子 key share，缺失常表现为 Timeout 而非明文报错 | 必须用 patch 补 |
| 2 | `servername` + `client-fingerprint` | 必须等于面板 inbound 配置；写错会被中间设备识别/握手失败 | patch 从 inbound 值注入 |
| 3 | `flow: xtls-rprx-vision` | 仅 TCP+TLS+Reality 组合有效；配错直接连不上 | 按 inbound 判断后 patch |
| 4 | `udp: true`（+ `packet-encoding: xudp`） | 模板默认可能关 UDP，影响 DNS/QUIC | patch 补 |

**决策点**：若 3x-ui 输出已包含 1–4 全部字段 → `patches.yaml` 可以留空（仅保留引擎能力）；否则把对应规则写成模板。

**实测记录（2026-12-04）**：该面板输出已包含表中 1–4 全部字段：`support-x25519mlkem768: true`、`servername`、`client-fingerprint: chrome`、`flow: xtls-rprx-vision`、`udp: true`。

**结论**：对该面板 `patches.yaml` 可留空；补丁引擎仍保留（其他面板/版本可能缺失）。另观察：share-link 订阅解出的 `sid` 与 Clash 输出的 `short-id` 不同（inbound 配置了多个 shortId），均可用；Mirage 只信订阅输出本身，不从 share-link 反推。

### 12.4 POC-3 内核校验与重载（阻塞 M5/M6）

```bash
mihomo -v
mihomo -t -f /tmp/sub.yaml; echo "exit=$?"      # 确认 -t 参数形式
# 启动测试实例（独立目录与端口，勿动生产）
mihomo -d /tmp/mihomo-test -f /tmp/sub.yaml &
curl -sS -H 'Authorization: Bearer <secret>' http://127.0.0.1:9090/version
curl -sS -X PUT -H 'Authorization: Bearer <secret>' -H 'Content-Type: application/json' \
  -d '{"path":"/tmp/mihomo-test/config.yaml"}' \
  'http://127.0.0.1:9090/configs?force=true' -w '%{http_code}\n'
```

确认：`-t` 参数与退出码；`PUT /configs` 的响应码与路径限制（`SAFE_PATHS` 相关坑）；`force=true` 是否必需；重载失败时的响应形态。
校验命令应带上运行时 `-d` 目录（相对资源解析），以 POC-3 结果为准。

**实测记录（2026-12-04，mihomo v1.19.34）**：

- `mihomo -t -f <file>` 与 `mihomo -d <dir> -t -f <file>` 均可用；合法配置 exit 0（`configuration file ... test is successful`），坏 YAML exit 1（`test failed`）。
- `PUT /configs?force=true`：`path` 在 `-d` 工作目录之外 → **400** `path is not subpath of home directory or SAFE_PATHS: ...`；在 `-d` 内 → **204**（带与不带 `force=true` 均 204）。
- `-d` 内坏 YAML → 400（`yaml: ... did not find expected node content`），运行中实例不受影响（`/version` 仍 200、代理仍可连）。
- 直连与经代理的 `generate_204` 均返回 204（< 1s），节点可用。

**设计含义**：live config 必须位于 mihomo `-d` 目录内（§7.1 步骤 10 的注记成立）；重载返回 4xx/5xx 一律按"重载失败 → 回滚"处理。

### 12.5 POC-4 TUN 冒烟（阻塞 M8）

在目标 VPS（或同发行版虚拟机）验证：mihomo 以非 root + `CAP_NET_ADMIN` 能创建 TUN、`auto-route` 生效、DNS 劫持生效、经 `mixed-port` 与直连两条路径的连通性。

目标 VPS 已确认为 **Debian 12 arm64**（用户 2026-12-04 确认），由用户执行 `scripts/e2e-real.sh --with-tun`（或按 README 手工安装）后将结果回填 §12.7 与 [release-checklist](release-checklist.md)。

### 12.6 POC-5 故障演练（M8 验收时执行）

- 面板不可达 → sync 退出 75/0（按模式），live config 不变。
- 上游返回坏 YAML → 退出 69，live 不变。
- 手工造一份 `mihomo -t` 不通过的候选（如 patch 注入非法字段）→ 退出 78，live 不变，unit 标红。
- 重载时把 controller 指向错误端口 → 触发回滚，退出 75。
- 日志/`state.json`/`ps` 检查无 sub-id 泄露。

交付物：`scripts/e2e-real.sh`（默认关闭 TUN、只在临时目录操作、含首项故障演练与 `--no-reload` 语义检查）。在开发机（Debian 13）以**假面板 + 真实 mihomo v1.19.34**沙箱运行 13/13 通过；真机执行与结果回填待用户目标 VPS（见 [release-checklist.md](release-checklist.md)）。

### 12.7 兼容性矩阵（POC 已回填）

| 组件 | 记录值 | 备注 |
|---|---|---|
| 3x-ui 版本 | 未回显（POC-1 未拿到版本号） | 订阅响应头与输出形态已记录；版本随 VPS 待确认 |
| mihomo 版本 | v1.19.34（linux/amd64, compatible） | POC-3 实测；支持 MLKEM 字段 |
| mihomo `-t` 参数 | `-t -f <file>`（可选 `-d <dir>`） | exit 0 通过 / 1 失败 |
| 面板订阅协议 | https，默认 2096；TLS 验证通过 | 响应头 `Profile-Update-Interval: 12` 小时 |
| 目标发行版 | **Debian 12 arm64**（用户 VPS，2026-12-04 确认）；开发机 Debian 13 amd64 | 待用户执行真机验收（install.sh → 重启 → timer → POC-4/POC-5）后回填 |
| Mirage 自身验证环境 | Debian 13 trixie + Go 1.24.4 | 沙箱 E2E 使用真实 mihomo v1.19.34；真机待用户 VPS |

---

## 13. 退出码

| 码 | 名称 | 含义 | unit 视为成功？ |
|---|---|---|---|
| 0 | OK | 成功，或 no-op | ✅ |
| 64 | EX_USAGE | 参数/用法错误 | ❌ |
| 65 | EX_DATAERR | 本地输入（sources/overlay/patches）不合法 | ❌ |
| 69 | EX_UNAVAILABLE | 订阅源不可用/认证失败/上游内容不可解析 | ❌ |
| 70 | EX_SOFTWARE | 内部错误，或回滚也失败需人工介入 | ❌ |
| 71 | EX_OSERR | 环境问题（mihomo 二进制缺失、目录不存在等） | ❌ |
| 74 | EX_IOERR | 本地读写/rename/fsync 失败 | ❌ |
| 75 | EX_TEMPFAIL | 临时失败（网络/controller 不可达/重载失败已回滚/锁占用） | ✅（`SuccessExitStatus=0 75`） |
| 78 | EX_CONFIG | 候选配置被本地检查或 `mihomo -t` 拒绝；live 未被替换 | ❌ |

`--no-reload` 下的映射见 §7.3（可恢复失败在 live 存在时退出 0）。

---

## 14. 未决问题（需 POC 或用户确认）

1. ✅ 已解决（POC-1）：输出仅 `proxies`/`proxy-groups`/`rules`，无运行配置 → overlay 必需；节点名含流量后缀，可能变化（见 §12.2）。
2. ✅ 已解决（POC-2）：该面板输出已含 MLKEM 等四字段 → `patches.yaml` 可留空，引擎能力保留（见 §12.3）。
3. ✅ 已解决（POC-3）：mihomo v1.19.34 实测；`-t` 与 `PUT /configs` 的路径限制已记录（见 §12.4/§12.7）。
4. **TUN 冒烟与目标 VPS**：已确认目标 VPS 为 **Debian 12 arm64**（2026-12-04）；待用户执行 `scripts/e2e-real.sh`（或手工安装）完成 POC-4/POC-5 后回填 §12.5/§12.7 与发布清单。
5. **节点命名约定**：是否需要按地区正则自动分组（v0.1 用占位 `*`/`$ALL` 手动布局，v0.2 加 `include`）。
6. ✅ 已解决（2026-12-04）：GitHub owner=`cmsolcn`，Go module path=`github.com/cmsolcn/mirage`（已全仓库替换）；许可证=**MIT**（见仓库根 `LICENSE`）。仓库创建与推送由用户在 GitHub 侧执行。
7. ~~**metacubexd 分发**~~ → **2026-12-14 已取代**：阶段二自研面板（`mirage serve` 内嵌前端），不再需要 metacubexd；mihomo `external-ui` 仅作为兼容选项保留。
8. **是否需要在 30 分钟固定周期外支持 `Profile-Update-Interval` 自适应**（v0.2，面板内可做）。
9. **阶段二待定细节**（P0 起逐步确认）：
   - 认证形态：默认单管理员；是否需要少量只读账号（填表/验收）。
   - 面板与同步器联调：是否在面板内触发 `mirage sync` 并展示 Mirage state（建议 P3 做只读展示）。
   - Xray API 开启方式：是否由面板生成 xray 配置片段（`api`/`stats`/`policy`），还是要求用户预先配置。
   - 双核形态：默认单核（mihomo）在线，Xray 与 mihomo 是否允许同时管理（P4 决定）。
10. **部署目标**：v0.1 仅 VPS（Debian/Ubuntu + systemd）；路由器/NAS/OpenWrt 与容器镜像留到 v0.3（内存经 P7 调优后再评估）。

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

### 16.1 结论与范围（2026-12-14 用户确认）

- 面板**并入 Mirage 仓库**，Mirage 重构为「面板 + 同步器」统一项目。
- 沿用 `docs/panel-v2-proposal.md` 的调研结论与架构；**本章为阶段二唯一事实来源**（与提案冲突以本章为准）。
- 后端采用 Go 单二进制：`mirage serve` 常驻面板；`sync/init/status/rollback/version` 保持 oneshot（D12）。
- 前端 SolidJS + Vite + uPlot + 虚拟表格（D13）；通道/内存策略见 D14；配置安全下发见 D15；Xray 直连见 D16。
- **范围**：mihomo 面板（P1–P3）+ Xray 面板（P4）+ 体验/安全/性能（P5–P7）；不做多租户/计费/订阅转换器（N9/N10）。

### 16.2 进程与打包

| 项 | 决策 |
|---|---|
| 二进制 | 单静态二进制 `mirage`；`serve` 前端资源用 `embed` 内嵌 |
| 监听 | 默认 `127.0.0.1:8081`；`--listen` 覆盖；对外必须 TLS 反代（§11.4） |
| systemd | 新增 `deploy/mirage-panel.service`（Type=simple、Restart=on-failure、最小权限）；`mirage-sync.timer` 不变 |
| 配置 | 新增 `panel.yaml`（监听/认证/内核地址/UI 偏好），与三份输入配置分离；0600 |
| 兼容 | `mirage sync` 的 CLI/退出码/状态文件不变（回归测试门禁） |

### 16.3 目录与依赖方向

```
cmd/mirage
internal/cli            → internal/panel, internal/app
internal/panel
  server/               路由、中间件、静态资源、SSE
  hub/                  单例上游流、环形缓冲、fan-out
  core/                 统一 Core 接口与数据模型（Connection/Stats/Proxy/Rule/Config）
  adapters/mihomo/      REST + HTTP 流/WS
  adapters/xray/        gRPC（build tag xray）+ 配置校验/应用
  configstore/          草稿、校验、diff、apply、last-good、审计
  auth/                 argon2id、session、TOTP、CSRF
  obs/                  结构化日志、脱敏、指标
web/                    SolidJS 源码（Vite；构建产物 embed 到 internal/panel/web/dist）
```

依赖方向：`cli → panel → {hub, core, adapters, configstore, auth, obs} → model`；面板可复用 `validate/fsutil/deploy/state/log` 的既有安全模式；**同步流水线不得反向依赖面板**。

### 16.4 数据通道与内存预算

- mihomo：`/traffic`、`/connections?interval=ms`、`/memory`、`/logs` 各一条上游流；`/connections` 全量快照由 `core` 转为增量事件。
- Xray：`StatsService` 1s 轮询聚合 + `Handler/Routing` 按需调用；不做流式连接列表。
- SSE 事件：`traffic`（1s）、`connections`（增量+周期全量）、`logs`（tail）、`state`（sync/内核状态）。
- 预算（CI / 压测门禁）：

| 指标 | 上限 | 测量方式 |
|---|---|---|
| 首屏 JS gzip / CSS gzip | 120KB / 15KB | Vite 构建报告脚本 |
| 浏览器 JS 堆 @500 连接 | 25MB | Chrome Memory 压测 |
| 面板后端 RSS @5k 连接 | 80MB | 压测 + pprof |
| 空闲 CPU | 1% | 24h soak |
| 24h 内存漂移 | +5% 内 | soak 报告 |

### 16.5 配置下发与安全

- 流程（D15）：表单/原文 → L1 → 内核原生校验 → diff → 原子写 → 重载/重启 → 探测 → 失败回滚 last-good。
- 认证：默认单管理员；argon2id 口令 + 签名 session cookie（`HttpOnly/Secure/SameSite=Strict`）+ 可选 TOTP；登录限流；CSRF token；CSP 无外链。
- 密钥：mihomo Secret / Xray API 凭据只存服务端 0600 文件；前端永不接触 secret；日志/审计全脱敏。
- 危险操作（关全部连接、切换内核、覆盖配置）需要二次确认；所有 apply 写审计（who/when/diff hash/result）。

P3 落地细节（2026-12-14）：

- 目标文件：`mirage serve` 面板编辑**当前 mihomo live 配置**（`config.live_path`，默认 `/etc/mihomo/config.yaml`），不是订阅输入层；面板 apply 后若下次 `mirage sync` 运行会按输入重新渲染覆盖——P3 明确此边界，输入层编辑留待 P5+。
- 端点（`/api/v1/config/*`）：`GET edit`（返回 live 原文 + sha256 + 路径）、`POST validate`（L1 + `mihomo -t`，错误返回可读 stderr 摘要）、`POST diff`（行级近似 diff：公共前后缀 + 变更块，返回 unified 文本与 added/removed 计数）、`POST apply`（校验→备份→原子写→重载→探测，失败自动回滚）、`GET history`（最近审计，默认 20 条）。
- apply 流程与失败语义：内容与当前 live 相同 → no-op（不重载）；L1 或 `mihomo -t` 失败 → 400，live 字节不变；写入前把当前 live 备份到 `config.history_dir`（默认 `/var/lib/mirage/panel-history`，0600）；原子写（0640、属组 `config.group`）；随后 `PUT /configs?force=true` 重载并探测 `GET /version`；重载或探测失败 → 用备份回滚并再次重载（复用 `internal/deploy`），返回 500 且 `rolled_back=true`；回滚也失败 → 500 并提示人工介入。
- 审计：`history_dir/audit.jsonl`（0600，每次 append 一行 JSON：time、actor（P6 前固定 `local`）、action、result（applied|rolled-back|rollback-failed|no-op|invalid）、sha256 前后、diff hash、message），日志/审计不写入配置内容。
- 开发模式：`--mock-core` 使用内存 Store（默认走校验但不调用 mihomo，便于 UI 开发）；真实模式未配置 `config.live_path` 时写接口返回 501。
- 校验工作目录：`config.workdir` 必须是 mihomo 实际工作目录（含 `geoip.dat`/`geosite.dat`/`country.mmdb` 等），生产为 `/etc/mihomo`；若指向空目录，`mihomo -t` 可能尝试联网下载 geo 文件而超时（P3 实测）。
- 安全边界：P3 无鉴权，默认仅监听 127.0.0.1；写接口要求同源 JSON、`Cache-Control: no-store`；P6 加鉴权/CSRF 后开放远程监听；P3 起「面板不得直接写 live」由 `configstore` 单测覆盖（坏配置 live 不变、重载失败回滚）。

### 16.6 Xray 适配（v1 边界）

- 能力：统计（inbound/outbound/user；tag 形如 `<level>>>>[name]>>>traffic>>>uplink|downlink`）、配置查看/校验/应用/重启、Handler/Routing 热操作（按 xray-core 版本做能力位探测）。
- 降级：无连接列表 → 只展示按 tag 聚合；`/logs` 无推送 → 轮询 journal。
- 配置应用：`xray run -test -c <tmp>` → 原子写 → `systemctl restart xray`（命令可配置）→ 健康探测 → 失败回滚。
- 构建：`xray` build tag 引入 grpc/protobuf；无 tag 构建时面板显示"未编译 Xray 支持"。

P4 落地（v1 统计，2026-12-14）：

- 依赖策略：不依赖 `xray-core` 模块（GPL + 依赖面过大）；手写最小 wire-compatible proto（`api/xray/stats/v1/stats.proto`：StatsService/QueryStats/GetStats/GetSysStats），`protoc` 生成代码并加 `//go:build xray`；仅 `google.golang.org/grpc` + `google.golang.org/protobuf` 两个直接依赖，且只在 `-tags xray` 构建中编译。默认 `make build` 保持轻量；Xray 能力构建用 `make build-xray`（或 `make build-xray BIN=mirage-xray`）。
- 统计口径：`QueryStats(pattern)` 服务端为子串匹配；汇总 `>>>traffic>>>uplink|downlink`，优先只计 `inbound>>>` 计数，**排除 `inbound>>>api>>>`**（面板轮询自身经 API 入站产生的流量，否则形成自我放大）；无 inbound 计数时回退全部。`GetSysStats` 提供 Alloc/Sys 作为内存指标。
- 版本探测：优先 `config.binary`（或 `PATH` 中的 `xray`）执行 `xray version` 取首行；失败回退 `xray(unknown)`。
- 降级：连接列表、连接流、代理分组、规则、日志推送均返回 `core.ErrUnsupported`（HTTP 501，可读错误）；前端在 `kind=xray` 时只保留「总览/流量」页并显示降级提示。
- 统计前置条件：Xray 需在配置中开启 `policy.system.statsInboundUplink/Downlink` 与 `statsOutboundUplink/Downlink`（v26.11.9 默认关闭；否则统计为空）。面板在 `kind=xray` 且标签为空时展示提示（i18n 中英文），避免误判为面板故障。
- 配置下发/重启（`xray run -test -c`、原子写、restart、探测、回滚）在 P4.2 实现；P4 v1 的 `config.live_path` 仅用于只读展示（RawConfig）。

P4.2 落地（配置下发/重启/标签聚合，2026-12-14）：

- 配置下发：`configstore.XrayStore` 实现 `Store`：JSON 解析（L1）→ `xray run -test -c <tmp>.json`（临时文件保留 `.json` 扩展名，超时默认 10s；xray 的失败信息在 stdout，错误摘取 stdout+stderr 各截断）→ 备份 `history_dir/backup-*.json`（0600）→ 原子写 live（默认 0640、属组可配）→ 重启 → 探测 → 失败回滚。内容 sha 相同直接 no-op（不校验/不重启）。
- 失败语义（D15）：校验失败 → 400 且 live 不变；重启失败或探测失败 → 用备份恢复 live 并再次重启+探测，成功则 500 `rolled_back=true`；回滚也失败 → 500 `rolled_back=true` 且 message 提示人工介入（`ErrRollbackFailed`）。所有结果写 `history_dir/audit.jsonl`（applied/no-op/invalid/rolled-back/rollback-failed）。
- 重启命令：`config.restart_argv`（默认 `["systemctl","restart","xray"]`，参数数组执行、默认超时 30s，不拼 shell）；测试可注入。
- 健康探测：默认 `xray.Probe`（gRPC `GetSysStats`，默认 3s）；探测失败视同重启失败进入回滚。
- 标签聚合：`GET /api/v1/xray/tags` 返回 `[{kind,tag,up,down}]`（inbound/outbound/user，排除 `api`）；mihomo 或不支持的内核返回 501；前端总览页在 xray 模式展示「标签流量」表（5s 刷新）。
- 验证：configstore 单测（注入 Runner/Restart/Probe）覆盖 no-op、成功、校验失败、重启失败回滚、探测失败回滚、回滚失败；Xray-core v26.11.9 沙盒实测：validate 200/400、真实 apply 触发重启并通过探测、相同内容 no-op、注入重启失败后 500 `rolled_back=true` 且 live 字节不变、xray 存活、审计记录完整。
- 统计前置条件（实测）：Xray-core v26.11.9 需在核心配置显式开启 `policy.system.statsInboundUplink/statsInboundDownlink/statsOutboundUplink/statsOutboundDownlink`；未开启时 `QueryStats` 返回空、面板总览流量恒为 0（沙盒运行配置已按此配置，README 部署说明已标注）。

P8.7 交互增强与 Xray 配置页（2026-12-14）：

- provider 详情：新增 `GET /api/v1/providers/{name}`（`core.ProviderDetailReader`）返回 provider 元信息与节点列表（name/type/alive/delay/history）；mihomo 与 mock 均实现；代理页 provider 行新增「详情」Dialog（含测速地址/更新时间/节点延迟徽标），未知 provider 返回可读错误。
- 连接详情：连接表行新增「详情」Dialog（连接 ID/建立时间/主机/类型/网络/来源/目标/链路/规则/进程/流量/速率），只读展示，不新增写接口。
- Xray 配置下发入口：Xray 模式开放「配置」tab（总览/流量/配置），复用 P3 同一套 Store 流水线（`XrayStore`：`xray run -test` 校验 → 备份 → 原子写 → 重启 → 探测 → 失败回滚 → 审计）；配置页在 Xray 模式隐藏 mihomo 专属的运行时设置/缓存清理，并提示「校验后重启 xray-core、失败自动回滚」；未配置 `config.live_path` 时写接口仍返回 501。
- 验证：Go 单测（provider 详情 adapter/server 200/501、XrayStore 7 用例）+ Xray-core v26.11.9 沙盒实测（validate 200/400、apply 触发重启并通过探测、坏 JSON 400 且 live 不变、注入重启失败 500 且 live 字节不变、审计完整）；前端 tsc/vitest/预算通过。

### 16.7 里程碑 P0–P8（合计约 22–31 人日，详见 plan §11）

| 里程碑 | 交付 | 验收 | 估时 |
|---|---|---|---|
| P0 | 立项与契约：OpenAPI、mihomo mock、Go 包骨架、`serve` 空壳、web 脚手架、预算脚本 | `go test ./...` 绿；`serve --mock-core` 可启动；CI 体积门禁可跑 | 2–3d |
| P1 | hub + mihomo 只读：overview/traffic/connections/proxies/rules/logs、SSE、前端总览/连接/流量 | 单上游流；500 连接渲染达标；mock 集成测试 | 4–5d |
| P2 | 交互：关连接、切换、测速、provider 更新、规则禁用、日志级别 | 操作幂等/错误可读；UI 状态一致 | 3–4d |
| P3 | mihomo 配置：双模式编辑、L1+`-t`、diff、apply/reload、回滚 | 坏配置不落 live；回滚三场景测试 | 4–5d |
| P4 | Xray v1：gRPC 统计、tag 聚合、配置校验/应用/重启 | 沙盒 xray-core 集成；降级提示正确 | 4–5d |
| P5 | 体验：主题/i18n/移动端/可访问性 | 移动端可用；对比度检查 | 2–3d |
| P6 | 安全运维：auth/TOTP/限流/审计、`mirage-panel.service`、install.sh 扩展 | 安全清单通过；systemd 沙盒验证 | 2–3d |
| P7 | 性能专项：5k 压测、24h soak、内存/体积达标 | 全部预算门禁 | 2–3d |
| P8 | v0.2.0 发布：文档/截图/CHANGELOG/Release（amd64+arm64） | 发布 checklist | 1d |

### 16.8 与 v0.1 的关系

- v0.1 的 sync 能力与发布流程不变；v0.1.0 tag 未单独创建，其内容并入 **v0.2.0**（2026-12-14 已打 annotated tag 并推送；真机验收/24h soak 为发布后回填项，见 plan §7.2 与发布清单）。
- 阶段二开发期间 `main` 保持可发布；`web/` 构建产物只进二进制、不进仓库（`.gitignore`）。
- 版本号：阶段二发布 `v0.2.0`；CHANGELOG 区分"同步器修复"与"面板新增"。
- 文档：本章 + plan §11 为阶段二事实来源；提案文件保留为调研记录。

### 16.9 体验与可访问性（P5 落地）

目标：在不引入额外运行时依赖、不回退体积预算的前提下，完成主题、i18n、移动端与基本可访问性。

- **主题**：`ThemeMode = auto | light | dark`，持久化 `localStorage("mirage.theme")`；`auto` 通过 `prefers-color-scheme` 实时解析，`<html data-theme>` + `color-scheme` 双写；浅/深主题均以 CSS 变量实现，无内联硬编码颜色（代码块/日志等复用 `--code-bg`）。初始化/监听在 `web/src/theme.ts`，纯函数 `resolveTheme(mode, prefersDark)` 单测覆盖。
- **i18n**：自研轻量字典（`web/src/i18n.ts`，zh/en 全量 key 对齐，`t(key, vars)` 支持 `{name}` 插值），无第三方 i18n 运行时；locale 持久化 `localStorage("mirage.locale")`，缺省按 `navigator.language` 判定，`<html lang>` 同步；`ruleZh`/`fmtTime` 随 locale 切换（英文保留内核原始类型名）。
- **移动端**：≤860px 头部换行、标签横向滚动；≤720px 指标卡两列、连接表隐藏次要列（规则/链路/操作）、日志行可换行；表格与虚拟列表保持可用（不引入横向页面滚动）。
- **可访问性**：跳转主内容链接（skip-link）、`role=tablist/tab` + `aria-selected` + ←/→ 键盘切换、`:focus-visible` 全局焦点环、表单 `label` 关联、表格 `scope="col"`、日志 `role="log" aria-live="polite"`、错误 `role="alert"`、`prefers-reduced-motion` 关闭动画；浅色主题对比度按 WCAG AA 选色。
- **预算**：P5 完成后首屏 JS gzip 39.8KB（≤120KB）、CSS 3.3KB（≤15KB）；未新增 npm 依赖（theme/i18n 自研）；新增 5 个 vitest 用例（i18n 3 + theme 2），合计 16 passed。
- **边界**：服务端返回的错误文案仍为中文（P6/P8 可按需要扩展）；未引入自动化 axe 审计（P7 性能/质量专项可选）；uPlot 图表内部 DOM 的可访问性有限，以数据表/文本摘要作为替代信息。

### 16.9.1 UI 参考落地（2026-12-14 复核）

> 按 `@cloudflare/kumo@2.20.0`（MIT）取证，重做语义 token（canvas/base/elevated/recessed/tint、line/hairline、focus、阴影档位、圆角 4/6/8/10/12）与组件配方（按钮/输入/徽章/表格/segmented tabs/dialog/switch/tooltip/toast/empty），登记差异（保留 Mirage 橙品牌、SolidJS+CSS 变量替代 Tailwind/React、内联 SVG 图标）。取证记录见 `docs/kumo-reference.md`，落地与截图见 `docs/panel-ui.md §9`，页面在 `web/src/styles/{tokens,ui}.css` 与 `web/src/components/ui/`。

### 16.9.2 P8.6 页面能力增强（2026-12-14）

在不改变 D15 安全下发边界的前提下，把面板从"只读 + 少量操作"扩展为"可运维"：

- **运行时设置（不落盘）**：`GET/PATCH /api/v1/configs/runtime`，白名单字段 `mode`、`log-level`、`mixed-port`、`allow-lan`、`ipv6`、`bind-address`、`tcp-concurrent`、`unified-delay`、`find-process-mode`、`interface-name`、`routing-mark`、`tun.enable`；PATCH 经 `PATCH /configs` 立即生效，**不写 live 配置文件**，内核重启后恢复文件配置；非法字段/取值 400，未知能力 501。
- **缓存运维**：`POST /api/v1/cache/fakeip/flush`、`POST /api/v1/cache/dns/flush`。
- **规则可观测/可操作**：`/rules` 透出 `hit_count/hit_at/miss_count/miss_at`；页面支持搜索、启用/禁用过滤、按命中排序、规则 Provider 更新（`GET /api/v1/rule-providers`、`PUT /api/v1/rule-providers/{name}`）。
- **代理运维**：`GET /api/v1/groups/{name}/delay` 全组测速；代理页支持节点搜索、按延迟排序、可用数统计。
- **连接运维**：按流量/建立时间排序、筛选结果流量合计、"关闭筛选结果"批量操作。
- **日志运维**：级别过滤、关键字搜索、暂停/继续、清空、自动滚动。
- **总览**：新增「规则命中 Top5」。
- 所有写操作沿用 P6 鉴权 + CSRF；运行时设置与规则临时禁用均属"内核运行态"，**不是**配置下发，不进入 last-good/审计；配置下发仍走 §16.5/D15。

### 16.10 安全运维（P6 落地）

目标：面板具备可上线的最小安全能力；默认保持"仅本机、无需登录"的开发体验，开启鉴权后 API/SSE/静态资源行为明确。

- **鉴权开关与配置**（`panel.yaml`）：
  ```yaml
  auth:
    enabled: true
    file: /etc/mirage/panel-users.yaml   # 0600，仅存 argon2id 哈希
    session_ttl: 12h                    # 可选，默认 12h
    cookie_secure: false                # 走 HTTPS 反代时置 true
    totp: false                         # 可选；用户文件含 totp_secret 时启用
  ```
  `auth.enabled=false`（默认）时行为与 P5 完全一致，但 `serve` 启动日志明确打印 `WARN auth disabled`；`auth.enabled=true` 时必须显式配置 `auth.file`，文件缺失/格式错误启动即失败（65），不静默降级。
- **用户文件**：YAML `users: [{username, password_hash, totp_secret?}]`，`password_hash` 为 PHC 字符串（`$argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>`）。提供 `mirage serve --hash-password` 辅助生成（stdin 读密码，避免出现在 shell 历史/进程参数）；`golang.org/x/crypto/argon2` 为白名单依赖。
- **会话与 CSRF**：登录成功签发随机 32 字节 session（内存表，带过期），Cookie `mirage_session`：`HttpOnly; SameSite=Lax; Path=/; Secure=<cookie_secure>`；登录响应同时返回 `csrf_token`，之后所有非 GET 请求必须携带 `X-CSRF-Token` 且与会话绑定（双重校验：Origin/Host 校验 + token 匹配）。SSE（GET）依赖 Cookie，不受 CSRF header 限制。
- **TOTP（可选）**：RFC 6238 SHA-1 / 30s / 6 位，允许 ±1 窗口；仅当用户配置 `totp_secret` 且 `auth.totp=true` 时登录要求 `totp` 字段。实现使用标准库 `crypto/hmac`，不引入额外依赖。
- **限流与锁定**：登录接口按来源 IP 令牌桶（默认 10 次/分钟）；连续失败 5 次锁定 5 分钟（内存计数，重启复位）。所有 API 统一 JSON 错误，401 不泄漏"用户是否存在"。
- **审计**：登录成功/失败、登出、配置 apply（已有 audit.jsonl）统一结构化日志（`slog`，含 remote、user、result；不含密码/token）。
- **端点**：`POST /api/v1/auth/login`、`POST /api/v1/auth/logout`、`GET /api/v1/auth/session`（返回 `authenticated/user/csrf_token`，未登录 401）；中间件保护全部 `/api/v1/*`（login/session 除外），未认证返回 401 JSON；静态资源不保护（登录页需要加载）。
- **systemd 与安装**：新增 `deploy/mirage-panel.service`（`Type=simple`、`ExecStart=/opt/mirage/mirage serve --listen 127.0.0.1:8081`、加固项同 mirage-sync、读写 `/etc/mirage /var/lib/mirage /etc/mihomo`）；`scripts/install.sh --panel` 安装/启用该 unit，`--panel-user` 创建 `/etc/mirage/panel-users.yaml` 占位（0600）并提示 `--hash-password` 用法；`systemd-analyze verify` 纳入验收。
- **安全清单（P6 验收）**：默认仅 127.0.0.1 监听；开启 auth 后未登录 API 全部 401；CSRF 缺失的非 GET 请求 403；登录暴力尝试触发限流/锁定；日志不含密码/token/secret；面板配置下发仍走 D15；`mirage-panel.service` 沙盒下可启动。

### 16.11 性能验证（P7 落地）

- **环境**：Debian 13（kernel 6.12, 6 vCPU / i7-12700H）、Go 1.24.4；mock 内核（`--mock-core --mock-connections N`），前端资源同一 commit 构建。
- **基准测试**（`go test ./internal/panel/server -run '^$' -bench . -benchmem`，5k 连接、单次 10 迭代）：

  | 基准 | 耗时/op | 分配/op |
  |---|---|---|
  | `BenchmarkListConnections5000`（完整快照 HTTP） | 5.37 ms | 5.51 MB |
  | `BenchmarkListConnections5000Filtered`（search+limit） | 3.61 ms | 4.20 MB |
  | `BenchmarkOverview5000` | 0.97 ms | 1.80 MB |
  | `BenchmarkEncodeConnections5000`（纯序列化） | 3.92 ms | 2.45 MB |

- **端到端压测**（`scripts/perf.sh`：10 个 SSE 客户端 + ~10 rps REST 轮询）：

  | 场景 | 完整连接接口 p50/p95 | overview p50/p95 | 进程 RSS（负载） | goroutine | CPU |
  |---|---|---|---|---|---|
  | 500 连接 | 0.86 / 1.22 ms | 0.28 / 0.50 ms | 16.4 MB | 15 | 2.0% |
  | 5000 连接 | 6.09 / 8.71 ms | 1.58 / 2.77 ms | 22.7–38.6 MB | 15 | 8.4% |

- **发现并修复的通道放大**：`connections` SSE 快照（5k 连接约 1.78 MB）原先由每个订阅者各自 `json.Marshal`，10 客户端下 RSS 峰值 99–114 MB。改为**发布端只序列化一次、订阅者共享同一份字节**，`connections` 通道缓冲降为 1（慢客户端丢旧帧），并分块写响应避免整块拷贝；修复后同场景 RSS 稳定在 23–39 MB。协议不变（仍为 `{"connections":[...]}`，由 `TestConnectionsEventPayload` 守护）。
- **soak**：`perf.sh --soak SEC` 保持 10 个 SSE 客户端并每 5s 采样 RSS/goroutine；120–300s 数据显示 RSS 不随采样点单调增长（波动受 GC 目标影响）、goroutine 回落至 15、inuse heap ≈ 3.6–4.1 MB，无泄漏迹象。**24h 长跑由 `scripts/perf.sh --soak 86400` 在目标机执行，列入 P8 发布清单**（本轮受会话时长限制未跑满）。
- **预算对照**：首屏 JS gzip 41.1 KB（≤120 KB）、CSS 3.5 KB（≤15 KB）；后端 RSS@5k ≈ 23–39 MB（≤80 MB）。**浏览器 JS 堆 ≤25 MB@500 连接**需真实浏览器测量（Chrome DevTools/Performance monitor），列入 P8 发布清单；当前前端 500 行连接列表使用固定行高虚拟化（仅渲染可视窗口约 20 行），理论驻留远低于预算。
- **复现**：

  ```bash
  make build && bash scripts/perf.sh --connections 5000 --duration 10 --soak 300
  go test ./internal/panel/server -run '^$' -bench . -benchmem
  ```

### 16.12 订阅档案与节点管理（P9，2026-12-14）

目标：面板内完成「订阅 URL / 手动节点 → 节点快照 → 内置订阅链接 / 导入导出」闭环，作为 MetaCubeXD Profiles 能力的对等实现；**不改变 sync 的安全边界**：节点快照只是数据文件，写 live 仍必须走 sync 流水线（D3/D5）或面板配置安全下发（D15）。

- **数据模型**：`Profile{id,name,type,url,user_agent,interval_hours,updated_at,created_at,last_error,node_count,sub_path,nodes[]}`；`type=remote|manual`。快照内容为完整 YAML（含 proxies/proxy-groups/rules 等），节点导入/导出只操作 `proxies` 列表。
- **存储**：`profiles.dir`（默认 `/var/lib/mirage/panel-profiles`，0700；单档案 JSON 0600，原子写）。`profiles.disabled=true` 关闭能力（接口 501）。
- **校验**：内容 ≤5 MiB、`proxies` 非空、每个节点有 `name`+`type`、节点名唯一、节点数 ≤5000、URL 仅 http(s)；导入内容接受 `proxies: [...]` 或裸节点数组；重名节点默认拒绝（409），可选 `replace=true` 覆盖。
- **API**（除 `/sub/{token}` 外均需鉴权）：
  - `GET/POST /api/v1/profiles`、`GET/PATCH/DELETE /api/v1/profiles/{id}`
  - `POST /api/v1/profiles/{id}/refresh`（remote 重新拉取，失败保留旧快照）
  - `POST /api/v1/profiles/{id}/nodes`（导入，body `{yaml,replace}`）
  - `DELETE /api/v1/profiles/{id}/nodes/{name}`（删除节点）
  - `GET /api/v1/profiles/{id}/nodes/export?format=yaml|json`
  - `GET /api/v1/profiles/{id}/subscription`（YAML 预览）
  - `GET /sub/{token}`（内置订阅输出；不做鉴权，token 即凭证，Cache-Control: no-store）
- **安全**：订阅拉取限制 20s 超时、5 MiB 上限、拒绝 HTML、错误信息脱敏 URL；公开订阅 token 为 32 位 hex；建/改订阅需管理员会话（P6）；节点内容属于敏感数据，不写日志。SSRF 边界：只允许 http(s)，管理员可填内网地址（自建面板/私有订阅场景），面板默认仅监听 127.0.0.1。
- **与 sync 的关系**：内置订阅链接可直接填入 `sources.yaml` 的 `source.url`（本机/反代均可），sync 仍是唯一写 live 的入口；下一阶段可评估「面板内触发 sync」与订阅用量展示，届时单独决策。
- **测试**：profiles 包（CRUD/持久化权限/导入去重与覆盖/导出/内置 token/内容校验/远程拉取错误分类）、server 层（列表/创建/节点导入冲突 409/导出/公开订阅/未启用 501/刷新失败 502 且快照不变）。

### 16.12.1 订阅用量与到期展示（P11，2026-12-14）

- **来源**：远程订阅响应头 `Subscription-Userinfo: upload=…; download=…; total=…; expire=…`（字节；expire 为 Unix 秒）；`Profile-Update-Interval` 同步为 `interval_hours`（缺失保留输入值）。解析失败/缺失不影响订阅本身，`usage` 字段省略。manual 档案不携带 usage。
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

### 16.13 设置页与面板信息（P13，2026-12-14）

- **定位**：新增独立「设置」tab（`settings`），集中展示「外观与语言」「备份与恢复」「关于」「高级提示」；配置页保留运行时设置、配置编辑、下发审计、diff 等高频运维操作。
- **后端**：`GET /api/v1/panel`（无缓存）返回 `PanelInfo{version, commit, started_at, auth_enabled, totp_enabled}`；`started_at` 为面板进程启动时间（serve 启动时注入，测试/未注入时回退 server 创建时间）；`PanelInfo` 由 `cli/serve` 通过 `panel.Options.Panel` 透传 `version.Version/Commit` 与 `cfg.Auth.Enabled/TOTP`。不包含任何密钥/用户/节点信息。
- **前端**：
  - 外观与语言：主题三选一（跟随系统/浅色/深色，`option-card` 单选，写入 `mirage.theme`，立即生效）；语言二选一（中文 / English，写入 `mirage.locale`，立即生效）。
  - 备份与恢复：由配置页迁移而来（行为与 API 不变，见 §16.12.2），减少配置页信息密度。
  - 关于：面板版本、commit、内核类型与版本、面板运行时长（前端按 `started_at` 计算，30s 刷新）、访问认证状态、TOTP 状态、当前用户、资源预算声明。
  - 高级提示：运行时设置/缓存清理/规则命中在「配置」页；下发审计与备份说明。
  - Xray 模式允许 `settings` 与 `subscriptions` 标签（此前会被重置回总览，本次一并修复）。
- **测试**：`server/panel_test.go`（字段解析、默认 StartedAt 回退、鉴权/TOTP 布尔）；`make check` 全绿；vitest 16 passed；`make web-check` JS 67.1KB / CSS 12.0KB（gzip，上限 120/15）。
- **截图**：`docs/screenshots/p13/settings.png`、`settings-import.png`。

### 16.14 DNS 查询测试（P14，2026-12-14）

- **定位**：只读诊断能力——通过内核 DNS 模块发起一次查询（不是系统解析），用于验证 fake-ip/nameserver/fallback 等配置是否按预期工作；入口在「设置 → 网络工具」，不改变任何内核状态。
- **后端**：
  - `core` 新增 `DNSAnswer{name, type, ttl, data}`、`DNSResult{status, rcode, answers}` 与可选能力接口 `DNSTester{ DNSQuery(ctx, name, qtype string) (*DNSResult, error) }`（与 `TagReader`/`Controller` 同一能力探测模式）。
  - mihomo adapter 调 `GET /dns/query?name=<name>&type=<qtype>`（v1.19.34 实测可用，响应 `{Status, Answer[{name,type,TTL,data}], Question, AD, RA, RD, TC}`）；DNS 记录类型数字映射：1→A、28→AAAA、5→CNAME、2→NS、12→PTR、15→MX、16→TXT、6→SOA、33→SRV、64→SVCB、65→HTTPS、257→CAA，未知→`TYPE<n>`；RCode 映射：0→NOERROR、1→FORMERR、2→SERVFAIL、3→NXDOMAIN、4→NOTIMP、5→REFUSED，其他→`RCODE<n>`。支持查询类型白名单：`A, AAAA, CNAME, MX, NS, PTR, TXT, SRV, HTTPS, SVCB, CAA`（不暴露 ANY）。
  - 输入校验：`name` 去空白后 1–253 字符，仅允许字母/数字/`-`/`.`/`_`（IDN 需先转 punycode，面板不代转）；`type` 默认 `A`。上游返回非 200 → 可读错误（500，含状态码与脱敏摘要）。
- **API**（需鉴权）：`GET /api/v1/dns/query?name=&type=` → 200 `{name, type, rcode, status, answers}`；参数非法 400；内核不支持（Xray / 未实现 `DNSTester`）501；上游失败 500。`Cache-Control: no-store`，查询内容不写日志。
- **mock**：确定性内置回答（`example.com` → A `203.0.113.10`、`203.0.113.11`；`github.com` → `140.82.112.3`；`ipv6.example.com` → AAAA `2001:db8::1`；`nxdomain.invalid` → NXDOMAIN；其它 → `203.0.113.1`）。
- **前端**：设置页新增「网络工具」卡片（DNS 查询测试）：域名输入 + 类型 Select + 查询按钮；结果区展示 RCode 徽标（NOERROR=ok、NXDOMAIN=neutral、其余=danger）与答案表格（类型/名称/TTL/值），空结果显示提示；Xray 模式显示「当前内核不支持 DNS 查询测试」并隐藏表单；回车即查询，按钮带 search 图标与忙碌态。
- **边界**：只读；不提供自定义 DNS 服务器/代理参数；不经面板自身解析（必须经内核）；鉴权沿用 P6；不改变预算（JS 增量 < 3KB gzip）。
- **测试**：adapter（fake mihomo `/dns/query`、类型/状态映射、非 200、坏响应）；mock；server（200/400 非法 name/非法 type/501/上游错误）；i18n key 对齐由既有测试保证。

### 16.15 同步器状态与手动触发（O1，2026-12-14）

- **定位**：统一项目里 sync 与面板是两个进程（D12），面板此前不感知同步器状态。O1 让面板只读 `state.json` 并在总览展示同步状态；配置 `sync.run_command` 后可在面板手动触发一次 `mirage sync`（仍是独立进程，不由面板 daemon 内嵌执行）。
- **配置**（`panel.yaml`，0600）：`sync.state_dir`（默认 `/var/lib/mirage`，必须绝对路径）、`sync.run_command`（可选，固定 argv 数组、首元素绝对路径、不经 shell）、`sync.timeout`（默认 120s）。`state_dir` 不存在时 `GET /api/v1/sync` 返回 `available=false` 且不报错。
- **状态快照**：`internal/panel/syncview` 读取 state.json 并投影为安全子集：`last_attempt_at/last_success_at/last_result/last_error/last_config_sha256/last_good_sha256/reload_pending/proxy_count/http_status/profile_update_interval_hours/controller_address/controller_version/mihomo_binary/validate_ok`；**不返回** `subscription_userinfo_raw` 等原文；state 缺失/损坏/格式不符时降级为 `available=false` 或空 `state`。
- **API**：
  - `GET /healthz`（**免鉴权**）：`{status:"ok",version,commit,time}`，供反代/监控探活；不含路径、节点、凭据。
  - `GET /api/v1/sync`（鉴权）：`{available,state_dir,can_run,running,state?,last_run?,error?}`；`last_run` 为当前面板进程内最近一次手动触发（`exit_code/output/duration_ms/at/error`）。
  - `POST /api/v1/sync/run`（鉴权 + CSRF；请求体忽略）：未启用/未配置 501、并发执行 409、超时 504、正常执行（含非零退出码）200 + `{result,status}`。`exit_code` 与 CLI 语义一致（0 成功、75 临时失败、69 源不可用、78 配置拒绝等），前端按码提示；`run_command` 为服务端固定 argv，不接受任何请求参数、不经 shell。
- **总览卡片**：`overview.sync.*`（zh/en）；展示结果 Badge（成功/无变更/已写入未重载/已回滚/校验拒绝/订阅源不可用/读写失败/环境错误/配置错误/失败）、最近尝试/成功、节点数、配置 SHA、last-good SHA、待重载、状态目录、`last_error`、`last_run`；动作：刷新、立即同步（未配置或不可用时显示提示）；15s 轮询（`?offline=1` 跳过，手动触发运行期间不轮询）。
- **安全/边界**：手动同步不改变面板的安全下发路径（仍由 `mirage sync` 自己校验/回滚）；不提供任意命令；`run_command` 以面板进程用户运行（生产为 `www`，需对 `--dir/--state-dir/--config` 有写权限，与 `mirage-sync.service` 一致）；与 timer 并发时依赖 sync 自身 state 文件锁（`ErrLocked` → 退出 75，面板按临时失败提示）。
- **测试**：panelcfg（默认/自定义/校验）、syncview（无 state/快照/坏 JSON/未配置/成功/非零退出/超时/并发忙/输出截断）、server（healthz、未启用 501、状态投影、执行、语义退出码）。
- **部署**：生产 `panel.yaml` 配 `sync.state_dir: /home/Mirage/state` 与 `run_command: ["/home/Mirage/bin/mirage","sync","--dir","/home/Mirage/config","--config","/home/Mirage/mihomo/config.yaml","--state-dir","/home/Mirage/state","--mihomo","/home/Mirage/bin/mihomo"]`。


### 16.16 O2：UI 一致性、强调色主题与加载态（2026-12-14）

- **范围**：U1 i18n 残留、U2 死代码、U3 强调色主题、U4 加载/空态（排期见 [`optimization-roadmap.md`](optimization-roadmap.md)）。
- **强调色主题**：`web/src/theme.ts` 增加 `Accent = orange|blue|green|violet`（`ACCENT_OPTIONS`、`normalizeAccent`、`accent` 信号、`setAccent`、`initTheme` 应用 `data-accent`）；`tokens.css` 为 blue/green/violet 提供亮/暗两套 `--brand/--brand-hover/--brand-fg/--brand-soft` 覆盖；默认 `orange` 保持 Mirage 品牌橙。持久化 `localStorage["mirage.accent"]`；设置页「外观与语言」新增强调色单选卡（色点 + `aria-pressed`），即时生效。不改动图表/状态色（up/down/memory）与预算。
- **i18n 补全**：`charts.tsx` 系列 label 改用 `chart.up/down/memory`；`Donut.tsx` aria-label 改 `chart.share`；`Dialog` 默认文案改 `dialog.close/cancel/confirm`；`i18n-extra` 新增 `common.loading`、`accent.*`、`settings.accent*`、`chart.*`（zh/en）。英文界面不再出现硬编码中文。
- **死代码清理**：删除无引用的 `web/src/components/Card.tsx` 与 `web/src/components/UPlotChart.tsx`（统一使用 Kumo 组件与 `charts.tsx`）。
- **加载态**：新增 `SkeletonRows({rows?,height?})`（`role=status`、`aria-label=t("common.loading")`）；Proxies/Rules/Config 增加 `loading` 信号，加载期间显示骨架、空态仅在 `!loading()` 时出现；Subscriptions 加载时显示骨架卡片；加载失败仍保留错误条。
- **截图**：`docs/screenshots/o2/{settings-default,settings-accent-blue,overview-accent-blue,overview-dark-en-green}.png`。
- **验证**：`npx tsc --noEmit`、`npm test`（17 用例）、`make web-check`（JS 71.7KB / CSS 12.5KB gzip，上限 120/15）、`make check` 全绿。


### 16.17 O3：交互体验（2026-12-14）

- **范围**：I1 hash 路由与筛选/排序持久化、I2 未保存守卫与应用前 diff 预览、I3 快捷键、I4 连接/日志导出（排期见 [`optimization-roadmap.md`](optimization-roadmap.md)）。
- **hash 路由**：`web/src/persist.ts` 的 `readHashTab` 解析 `#/<tab>`；`App` 初始化从 `location.hash` 读取 tab；点击/键盘切换通过 `history.replaceState` 同步 hash，浏览器前进/后退由 `hashchange` 处理；非法或 Xray 不可用 tab 回退 `overview`；`skip-link` 的 `#/main`→`#main` 不参与路由。
- **持久化**：`persistedChoice(key, fallback, allowed)` 带白名单校验写 `localStorage`（存储不可用/非法值静默回退）：连接排序 `mirage.connections.sort`、规则过滤/排序 `mirage.rules.filter` / `mirage.rules.sort`、代理排序 `mirage.proxies.sort`、日志级别 `mirage.logs.level`。
- **未保存守卫**：`web/src/guard.ts` 模块级 `unsaved` 信号；配置页 `dirty = content() !== original()` 同步到守卫；切 tab（点击、键盘、hashchange）时若有未保存修改，弹出确认 Dialog（留在本页 / 放弃并离开）；`beforeunload` 同时拦截刷新/关闭；放弃离开后重置 dirty 与原文。
- **应用前 diff 预览**：配置页点击「应用并热重载」时先请求 `POST /api/v1/config/diff`，在确认 Dialog（`size="lg"`）内展示 `+N / -M` 与 unified diff（`.apply-preview` / `.apply-diff`）；diff 获取失败不阻塞确认，仍由服务端校验兜底。
- **快捷键**：`/` 聚焦当前页搜索框（`#page-search`；输入框/下拉/文本域内不触发，当前页无搜索框则忽略）；配置页 `Ctrl/Cmd+S` 触发校验（不应用，避免误触；弹窗/忙碌/加载中忽略）。
- **导出**：`web/src/export.ts`（RFC4180 转义、UTF-8 BOM、`connections-YYYYMMDD-HHMMSS.csv` 文件名）；连接页导出当前筛选/排序结果（时间/主机/规则/链路/来源/目标/流量），日志页导出当前级别/搜索过滤结果（时间/级别/消息）；导出后 Toast 提示条数，不落盘、不上传。
- **i18n**：新增 `unsaved.*`、`config.unsaved`、`config.previewDiff`、`connections.export/exported/thSource/thTarget/exportUp/exportDown`、`logs.export/exported/thTime/thLevel/thMessage`（zh/en）。
- **测试**：`web/src/export.test.ts`、`web/src/persist.test.ts`（合计 11 用例，vitest 总 28）；CDP e2e 验证直达 hash、刷新保留 tab、未保存拦截（留/离）、`/` 聚焦、排序持久化、导出 CSV（BOM+中文表头）、应用前 diff 预览。
- **截图**：`docs/screenshots/o3/{config-unsaved,unsaved-dialog,apply-preview,connections-export}.png`。
- **验证**：`npx tsc --noEmit`、`npm test`（28）、`make web-check`（JS 73.6KB / CSS 12.6KB gzip，≤120/15）、`make check` 全绿。

### 16.18 O4：功能补齐（2026-12-14）

- **范围**：F4 订阅复制与全局节点导出、F5 写操作审计、F6 错误文案补漏（排期见 [`optimization-roadmap.md`](optimization-roadmap.md)）。
- **订阅复制**：`POST /api/v1/profiles/{id}/duplicate` → 201 返回新 Detail（新 ID `p-<8hex>`、新内置订阅 token、名称追加 ` (副本)`；复制内容/类型/URL/UA/更新间隔/userinfo，创建与更新时间取当前，`last_error` 清空；副本与原件互不影响）。`profiles.Store` 增加 `Duplicate(id)`。
- **全局节点导出**：`GET /api/v1/profiles/export?format=yaml|json`（默认 yaml）→ attachment `profiles-nodes.yaml|json`、no-store；结构 `NodesExport{Schema:1, Kind:"mirage-profiles-nodes", ExportedAt, Profiles:[{name,type,proxies}]}`；**只含节点 proxies**，不含订阅 URL、内置 token、用量与其它配置；空库返回空 `profiles: []`；非法格式 400。
- **写操作审计**：新包 `internal/panel/audit`（`Entry{Time,Actor,Action,Target,Result,Detail}`；环形缓冲 200 条；`history_dir` 可用时追加 `actions.jsonl`（0600，重启后读尾部回显）；`Detail` ≤200、`Target` ≤120 rune，去换行；不记录请求体、凭据、配置内容）。
  - 记录点：`connection.close`/`connection.close_all`、`proxy.select`、`provider.update`/`provider.healthcheck`、`rules.disable`、`configs.patch`、`runtime.patch`、`rule_provider.update`、`cache.flush`、`profile.create/update/delete/refresh/import_nodes/remove_node/duplicate`、`backup.import`、`config.apply`、`sync.run`；失败同样记录（result=error，detail 追加 ` | 错误原因`）。
  - 操作者：已鉴权用户（auth 中间件写入 context）；未启用鉴权（本机直连）时为 `local`。
  - 读取：`GET /api/v1/audit/actions?limit=50`（最大 200，新→旧）；鉴权保护；Xray 模式同样可用。旧的 `GET /api/v1/config/history` 保留为配置下发专用审计。
- **F6 错误文案**：规则禁用越界/非法下标可读错误（`规则下标 9 越界`）；审计失败原因带可读文案；其余写操作沿用既有可读映射（400/404/409/501）。
- **前端**：订阅页工具栏「导出全部节点」（格式选择 YAML/JSON + 空态提示 + Toast）与卡片「复制」图标按钮（复制后刷新列表 + Toast）；设置页新增「操作审计」卡片（最近 30 条：时间/操作者/操作/目标/结果 Badge/详情；刷新、空态、骨架、错误 banner；不展示请求体与凭据）。
- **测试**：`audit_test.go`（Record/Recent/limit/默认值/截断/文件持久化/重启重载/环形上限）；`profiles/export_test.go`（复制独立性与写盘重读、全局导出 YAML/JSON 不含 URL/token/userinfo、空库、非法格式）；`server/audit_test.go`（写操作审计 ok/error、鉴权上下文 actor、复制/导出/审计、凭据不落审计、导出不泄露 token/URL）。CDP 核对截图与 mock 冒烟。
- **截图**：`docs/screenshots/o4/{settings-audit,subscriptions-actions,subscription-duplicated}.png`。
- **边界**：审计为单机轻量（内存 200 条 + 可选 JSONL，无 rotation/远程汇聚）；全局导出不导入（节点回灌通过单档案导入或备份导入）；订阅复制不做名称唯一性约束；不改变既有安全下发与鉴权边界。

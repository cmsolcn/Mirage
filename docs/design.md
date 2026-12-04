# Mirage 设计方案（v0.1）

> 状态：草案 · 最后更新 2026-12-04 · 对应里程碑 M0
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

一句话：**Mirage 是「3x-ui 订阅 → mihomo 本地配置」的安全编排器（sync 器），不是面板、不是订阅转换器、不是 daemon。**

它以 **oneshot CLI** 运行（`mirage sync`），由 systemd timer 周期性触发，
完整流水线固定为：**拉取 → 合并覆盖层 → 打补丁 → 本地校验 → 内核校验 → 原子写入 → 热重载 → 探测 → 失败回滚**。

### 1.3 能力边界（哪些不做）

| 能力 | 现成方案 | Mirage 的态度 |
|---|---|---|
| 3x-ui 节点 → Mihomo YAML | 3x-ui 原生 Clash 订阅输出（完整 profile） | **不重写转换器**，直接消费其输出 |
| 节点切换 / 延迟测速 / 连接列表 / 日志 | mihomo `external-controller` + metacubexd / zashboard | **不写前端**，内核自带 |
| 静态面板托管 | mihomo `external-ui: ./ui` | 零额外进程 |
| 热重载不断连 | `PUT /configs?force=true`（需 POC 复核，见 §12） | 内核自带 |
| **订阅拉取、覆盖层合并、按节点打补丁、校验、原子下发、失败回滚** | **没有现成方案** | ✅ **Mirage 的全部价值** |

结论：v0.1 只做最后一行的编排层，其余能力一律复用上游。

---

## 2. 目标与非目标

### 2.1 v0.1 目标（可验收）

| ID | 目标 | 验收口径 |
|---|---|---|
| G1 | 一条命令完成同步 | `mirage sync` 从订阅生成 `/etc/mihomo/config.yaml` 并热重载，退出码语义见 §13 |
| G2 | 失败不炸线 | 任一步失败时线上配置保持原样或回滚到 `last-good`；未经校验的配置绝不落到 live 路径 |
| G3 | Reality 适配 | patch 规则引擎可按名称/协议/端口等匹配节点并注入字段（至少覆盖 MLKEM、servername、flow、udp 四类，具体取决于 POC-2） |
| G4 | 零常驻 | mirage 只以 oneshot 运行，不监听端口、不建数据库、不开守护循环 |
| G5 | 开箱交付 | `init` 模板 + 两个 systemd unit + `install.sh`，按文档安装后 timer 自动工作 |
| G6 | 可诊断 | `mirage status` / 状态文件 / journald 日志能定位"上次为什么失败、当前用的哪份配置、是否待重载" |

### 2.2 非目标

- N1 不做 Web UI / 前端（面板用 metacubexd，mihomo 托管）。
- N2 不做通用订阅转换器（不引入 subconverter / Sub-Store / cuttle）。
- N3 v0.1 不做多面板/多 client 编排（API 模式见 v0.2+）。
- N4 不做 daemon、不监听端口、不实现控制协议。
- N5 不接管系统路由（不写 iptables/nftables；流量交给 mihomo TUN）。
- N6 v0.1 仅支持 Linux + systemd（amd64 / arm64）；不支持 Windows / macOS。
- N7 不自动下载 mihomo 内核或 UI 包（安装文档提示；自动下载与校验和留到 v0.2）。
- N8 不管理 3x-ui 侧（节点增删、用户管理属于面板职责）。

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
external-ui: ./ui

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
7. **metacubexd 分发**：安装文档是否内置 UI 下载步骤（v0.1 不做自动下载）。
8. **是否需要在 30 分钟固定周期外支持 `Profile-Update-Interval` 自适应**（v0.2）。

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

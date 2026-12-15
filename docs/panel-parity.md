# MetaCubeXD 功能对照（Mirage 面板）

> 目的：记录 Mirage 面板（`mirage serve`）与 [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) 托管面板能力（README Features / Profiles / DNS / Kernel）的逐项对照，作为「按 MetaCubeXD 做功能全量复刻」的验收账本。
> 约束：Mirage 面板是自研 SolidJS 前端 + Go 后端（Kumo 风格 token、预算 JS gzip ≤120KB / CSS ≤15KB / 浏览器堆 ≤25MB@500 / 后端 RSS ≤80MB@5k），不引入 React/Nuxt/Monaco/ECharts/字体/CDN；不改变 D15 安全下发与「失败不炸线」不变量。
> 最后更新：**2026-12-15 第四轮**（核对 P9–P14、O1–O4、第一/二/三轮与第四轮表单/单节点/代理页修复、内核内存说明、一条命令安装/卸载后的实现；当前实现以 [design.md](design.md) §16/§16.20.9 与 [panel-ui.md](panel-ui.md) 为准）。

**口径说明（避免夸大）**

- **Xray**：仅在 `-tags xray` 构建启用；本机与生产当前只运行 mihomo。Xray 能力经 Xray-core v26.11.9 沙盒验证（统计/标签流量/配置校验与下发/重启/回滚），**未做真机部署验收**；连接、代理、规则、日志、运行时设置、DNS 查询等在 Xray 模式返回 501 或隐藏，前端只保留总览/流量/订阅/配置/设置。Xray 配置 apply 进度目前可能停留在 `validating` 至 done/failed（未实现 `SetOnStage`）。
- **TOTP**：可选（默认关闭；`auth.totp: true` 且用户配置 `totp_secret` 时生效）；当前为单管理员，只读/多用户角色未实现。鉴权默认关闭（开发模式），对外/生产应启用鉴权并置于**原生 HTTPS（`panel.yaml tls.*`，D18）**或 TLS 反代之后。
- **备份范围**：订阅档案整包（名称/类型/URL/UA/间隔/token/userinfo/内容快照），**不含**面板密钥、用户账户/哈希、controller secret、live 配置与审计日志；备份文件仍含节点凭据，按敏感文件保管（非 WebDAV）。
- **审计**：写操作审计为内存环形 200 条 + `history_dir/actions.jsonl` 追加（无自动轮转/远程汇聚，`detail` 截断 200 字符）；配置下发另有 `audit.jsonl`。不记录请求体/凭据/配置内容。

## 1. 托管面板（Hosted Panel）能力

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| 实时流量监控与统计 | ✅ | 总览实时速率/累计、Kumo 风格图表（渐变面积/平滑/阈值/柱状/hover tooltip/交互图例）、内存趋势、连接数趋势、Donut 协议分布、热门代理、规则命中、出口延迟；SSE 单例上游流（P1/P8.5/P8.6/第二轮） |
| 代理组管理与延迟测试 | ✅ | 分组切换、分组测速、节点测速、Provider 更新/健康检查与详情；第三轮 KPI/分组卡/虚拟化节点表（搜索/类型/收藏/排序/多选/并发 4 批量测速/详情）；**第四轮**：后端暴露分组 `all`、前端隐藏 GLOBAL 与 6 个内置伪节点、selector 下拉只用 `all`、自动组只读并解析最终出口、当前分组/节点「使用·切换」/高亮/并发测速（P2/P8.6/P8.7/第三/四轮） |
| 连接追踪与管理 | ✅ | 搜索/排序（默认/流量/时长）/筛选合计、单条与批量关闭、关闭全部（Dialog 确认）、连接详情、虚拟表格、CSV 导出当前筛选结果（P1/P2/P8.6/P8.7/O3）；**第三轮：完整连接列表仅 Connections tab 活跃时保留，离开释放**；Xray 无连接 API（501） |
| 规则查看与搜索 | ✅ | 搜索、按策略/类型筛选、排序、临时启停、命中计数 Top5、规则 Provider 更新与筛选持久化（P2/P8.6/O3）；**第三轮**：KPI 4 卡、搜索+状态/类型筛选+排序、虚拟化规则表（复选框/开关/命中条形图）、批量启停（一次 PATCH map）、详情与复制 payload、Provider 更新；Xray 无规则 API（501） |
| 实时日志流 | ✅ | SSE 日志、内核级别切换、级别/搜索过滤、暂停/继续、清空、自动滚动、CSV 导出（P1/P2/P8.6/O3）；Xray 无日志推送（501） |
| 32 套主题 + 自定义配色 | ⚠️ 3 模式 + 4 强调色 | 跟随系统/浅色/深色 × 橙/蓝/绿/紫强调色（O2，`data-theme`+`data-accent`）；有意取舍：不引入配色编辑器与主题市场，以 Kumo 语义 token 保证一致性与预算；更多主题留作后续 |
| 移动端响应式 | ✅ | **第三轮**：≤1080px 侧栏变抽屉（菜单/遮罩/Esc/导航后关闭）；≤720px 卡片 2 列、连接页 4 列、弹窗自适应；当前 390×844 截图见 [screenshots/README.md](screenshots/README.md) |
| 8 种语言 | ⚠️ 中文 / English | 词典 key 对齐测试；其余语言留作后续（新增语言仅需补 `i18n.ts`/`i18n-extra.ts` 字典） |
| 桌面端（内置内核/TUN/系统代理） | — 不适用 | Mirage 面板部署在服务端，内核由 systemd 管理（D12）；TUN 由 mihomo 配置负责，不做桌面端 |
| Docker 一体化 / 内置 agent | — 不适用 | 交付形态为单二进制 `mirage serve` + **一条命令安装** `install.sh --url '<subscription|node URI>'`（自动构建/发现/下载校验 mihomo/geodata、自签 TLS、两服务；第四轮**一条命令彻底卸载** `--uninstall` + `--keep-data`/`--purge-legacy`）；标准布局 `/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`，原生 HTTPS + 内置调度；旧 `/home/Mirage` 布局已归档） |

## 2. Profiles / Config Editor

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| 多 Profile：创建/复制/重命名/删除 | ✅ | 远程/手动档案创建、编辑（编辑即重命名）、删除、**复制**（O4：`POST /api/v1/profiles/{id}/duplicate`，新 ID/新 token、名称追加 ` (副本)`、副本独立；不做名称唯一性约束）；`profiles.dir` 持久化（P9） |
| 订阅 URL/通用格式导入 + 用量卡 | ✅ | 默认 `User-Agent: mirage/<version>`（可逐档案覆盖）；远程/手动内容支持 **Clash YAML / base64 URI / 明文 URI / 单节点 URI**（D17，写入时统一规范化为 Clash YAML）；`Profile-Update-Interval` 落库为 `interval_hours`（响应头缺失保留原值）；`Subscription-Userinfo` 用量/到期/上下行条（P9/P11）；真实订阅无 userinfo 头时用量条不展示；**第三轮**：KPI 4 卡、类型筛选/排序、顺序批量刷新远程、节点类型分布、虚拟化节点管理（搜索/类型/全选/批量删除）、复制订阅链接；**第四轮**：来源「手动导入·节点 URI」+ 工具栏「导入节点」+ 自动识别 vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5、节点管理单/多 URI 导入 |
| Monaco YAML 编辑器 + schema 补全 | ⚠️ 纯文本编辑器 | 不引入 Monaco（体积/依赖预算）；替代：L1 校验 + `mihomo -t` 权威校验 + diff（P3） |
| Activate：合成→`-t`→重启内核 | ✅ | 映射为「配置 → 校验 → diff → 应用」：L1 + `mihomo -t` → 写前备份 → 原子写 → controller 重载 → 探测 → 失败回滚 + 审计（P3/D15）。重载/探测失败且回滚成功 → 500 + `rolled_back=true`；回滚也失败 → 500 + `rolled_back=false` 且提示人工介入 |
| 禁用校验开关 | — 不支持（红线） | D15 要求任何 apply 必须校验；`mihomo -t` 不接受的新键应升级内核 |
| 节点导入/导出 | ✅ | YAML/JSON 导入（merge/replace、重名默认 409；第二轮支持**明文/base64 节点 URI 列表或单 URI**，也接受 `proxies` 映射/裸数组/YAML 字符串数组）、单节点删除、单档案导出、**全局节点导出**（O4：`GET /api/v1/profiles/export?format=yaml\|json`，仅 `proxies`，不含 URL/token/用量）、内置订阅 `/sub/{token}`（输出规范化 Clash YAML；P9/D17） |
| 备份/恢复 | ✅（非 WebDAV） | 订阅档案整包 JSON 导出/导入（merge 同名跳过 / replace 清空后导入，token 偏好保留；设置页操作，P12）；范围见上方口径；WebDAV 定时备份未做（后续可选） |
| 运行时设置与缓存清理 | ✅ | 配置页：模式/日志级别/混合端口/监听地址/allow-lan/IPv6/统一延迟等即时生效（不落盘，重启内核恢复 live 配置）；FakeIP/DNS 缓存清理；规则 Provider 更新（P8.6）；Xray 模式隐藏 mihomo 专属项 |
| 配置备份与下发审计 | ✅ | `config.history_dir` 保存 `backup-*`、`audit.jsonl`（applied/no-op/invalid/rolled-back/rollback-failed）；`GET /api/v1/config/history`；写操作审计另见 §5 |

## 3. DNS

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| DNS 设置表单 + 完整 YAML | ⚠️ 经配置编辑器 | mihomo `/configs` 不支持 patch DNS（MetaCubeXD 托管模式同样提示能力不足）；DNS 段通过配置编辑器修改（走 P3 安全下发） |
| DNS Query 测试 | ✅（mihomo） | 设置页「网络工具」：经内核 `/dns/query` 查询 A/AAAA/CNAME/MX/NS/PTR/TXT/SRV/HTTPS/SVCB/CAA，展示 RCode 与答案（P14）；Xray/不支持内核返回 501 并隐藏表单；不经面板自身解析 |
| DNS 缓存刷新 | ✅ | 配置页「缓存」→ FakeIP / DNS 缓存清理（P8.6）；Xray 模式隐藏 |

## 4. Kernel 版本与管理

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| 版本显示 | ✅ | 设置页「关于」：内核类型/版本、面板版本/commit、运行时长、认证/TOTP、当前用户；`GET /api/v1/panel`；`GET /healthz` 供免鉴权探活（仅状态/版本/commit/时间） |
| 自定义二进制 | ✅ | `panel.yaml` `config.binary`（mihomo）/ `core.binary`（Xray）；Xray 另有 `config.restart_argv` |
| 版本下载/切换 | — 不适用 | 内核生命周期由 systemd（`mirage-kernel.service`/`mihomo.service`）与部署脚本管理；面板不下载二进制、不重启内核（Xray 配置 apply 的 restart 属 D15 安全下发流程） |
| Xray 模式 | ⚠️ 可选构建、部分能力 | 仅 `-tags xray`；gRPC 统计（inbound/outbound/user 标签，排除 api 入站自流量）+ 配置校验/应用/重启/回滚；无连接/代理/规则/日志/DNS（501 降级）；统计需内核开启 `policy.system.stats*`；本机未启用，生产为 mihomo；双核并存/变体发布待确认 |

## 5. Mirage 独有能力（MetaCubeXD 无）

| 能力 | 说明 |
|---|---|
| 同步器 `mirage sync` | **通用订阅/节点输入（Clash YAML / base64 / 明文 URI / 节点 URI / `source.nodes`，D17）** → overlay 合并 → 节点 patch → L1+`mihomo -t` → 原子写 → 热重载 → 探测 → 回滚；与面板共享 live 配置但分别运行（D12）；「失败不炸线」与幂等 no-op |
| 简化部署与内置调度 | 面板原生 HTTPS（`tls.*`，证书失败 78、TLS 1.2+/HTTP2）+ 内置 `sync.auto_interval`（30m；与手动互斥；不写审计/不更新 `last_run`）+ 两服务 + 一条命令 `install.sh`（D18）；无需 nginx 与 sync timer |
| 同步器状态与手动同步 | 总览只读 `state.json`（结果/最近成功/节点数/SHA/last-good/待重载/错误）；配置固定 argv 后可在面板手动触发 `mirage sync`（并发锁/超时/审计）；`GET /healthz` 探活（O1） |
| Cloudflare 控制台式壳层 | 左侧分组导航（概览/网络/策略与系统）+ 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动抽屉；细边框/无重阴影/留白；保留 `#tab-*`/role=tab/键盘/hash；不引入组件库/CDN（第三轮） |
| 配置安全下发与回滚 | L1 + 内核原生校验 + diff + 写前备份 + 原子写 + 重载/重启 + 探测 + `last-good` 回滚 + `audit.jsonl`（D15）；Xray 同流水线复用 |
| 写操作审计 | `internal/panel/audit`：连接关闭/切节点/规则启停/运行时设置/Provider 更新/缓存清理/订阅与节点变更/备份导入/配置 apply/手动同步等 17 类写操作成功与失败；内存 200 + `actions.jsonl`；`GET /api/v1/audit/actions`；设置页「操作审计」（O4）；无轮转/远程汇聚 |
| Xray 适配 | 见 §4「Xray 模式」；仅 xray 构建；无连接列表/代理/规则/日志/DNS；沙盒验证，未真机；`SetOnStage` 未实现 |
| 内置订阅输出 | `GET /sub/{token}`（32 位 hex 即凭证、免鉴权、no-store）可供 `mirage sync` 或第三方客户端使用（P9） |
| 鉴权与安全 | argon2id + 内存会话（Cookie `HttpOnly; SameSite=Lax`，HTTPS 下 `Secure`）+ CSRF/Origin 双校验 + 可选 TOTP + 登录限流/锁定；默认仅本机监听；原生 HTTPS（D18）下强制 `cookie_secure=true`；单管理员（只读/多用户未实现）；`security-totp.md` |
| 备份与恢复 | 订阅档案整包 JSON（P12）；范围见口径；与 `/sub/{token}` 联动 |
| 低预算 | **2026-12-15 第四轮**：JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB）；浏览器 JS 堆（mock 5000 连接，CDP GC 后）各页 **2.13–4.11MiB**（总览 2126KiB、连接 4108、代理 2200、订阅 2218、规则 2281、日志 2263、流量 2349、离开连接页回总览 2613KiB）；500 连接 2.09–2.61MiB；24 连接 3.7–4.8MiB；面板 RSS **15–21MB（当前 ≈20.9MB；修复前 ≈98MB、旧面板 ≈20.5MB）**；mihomo 内核 RSS **62–71MB（当前 ≈71.1MB）** 属内核进程、不计入面板预算（RssAnon≈33MB、RssFile≈37.6MB；最小合成≈45.9MB、加 GEOIP≈46.9MB；旧归档 mihomo≈109MB）；后端 5k 负载 RSS 23.6MB（第一轮数据，未重跑；预算 80MB）。**@5000 目标机/真实规模复测与 24h soak 仍 ⏳**，见 [perf-report.md](perf-report.md) |

## 6. 后续可选（未做，按需排期）

- 更多 UI 主题（完整配色方案）与语言（ja/ko/ru 等）；
- WebDAV 定时备份；全局节点导入（当前回灌走单档案导入或整包备份导入）；
- DNS 表单化编辑（受 mihomo `/configs` 能力限制，需走配置文件下发）；
- 多用户/只读角色与细粒度权限；审计轮转/远程汇聚；自定义 CA 配置；
- Xray 真机验证、连接视图（access log tail 实验性）与双核并存决策；
- 错误码统一、移动端触达与可访问性系统化验收（详见 [optimization-roadmap.md](optimization-roadmap.md) §6）。

图例：✅ 已实现；⚠️ 部分实现/有意取舍；— 不适用或非目标。

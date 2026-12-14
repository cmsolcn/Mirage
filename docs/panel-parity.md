# MetaCubeXD 功能对照（Mirage 面板）

> 目的：记录 Mirage 面板（`mirage serve`）与 [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) 托管面板能力（README Features / Profiles / DNS / Kernel）的逐项对照，作为「按 MetaCubeXD 做功能全量复刻」的验收账本。
> 约束：Mirage 面板是自研 SolidJS 前端 + Go 后端（Kumo 风格 token、预算 JS gzip ≤120KB / CSS ≤15KB / 浏览器堆 ≤25MB@500 / 后端 RSS ≤80MB@5k），不引入 React/Nuxt/Monaco/ECharts/字体/CDN；不改变 D15 安全下发与「失败不炸线」不变量。
> 最后更新：2026-12-14（P14）

## 1. 托管面板（Hosted Panel）能力

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| 实时流量监控与统计 | ✅ | 总览实时速率/累计、uPlot 流量图、内存趋势、连接数趋势、SSE 单例上游流（P1/P8.5） |
| 代理组管理与延迟测试 | ✅ | 分组切换、分组测速、节点测速、provider 更新/健康检查、Provider 详情（P2/P8.6/P8.7） |
| 连接追踪与管理 | ✅ | 搜索/排序/筛选合计、单条关闭、关闭筛选、关闭全部（Dialog 确认）、连接详情抽屉、虚拟表格（P1/P2/P8.6/P8.7） |
| 规则查看与搜索 | ✅ | 搜索、按策略/类型筛选、排序、临时启停（Switch）、命中计数 Top5、规则 Provider 更新（P2/P8.6） |
| 实时日志流 | ✅ | SSE 日志、内核级别切换、级别过滤、搜索、暂停/继续、清空（P1/P2/P8.6） |
| 32 套主题 + 自定义配色 | ⚠️ 3 模式（跟随系统/浅色/深色） | 有意取舍：以 Kumo 语义 token 保证一致性，不引入配色编辑器；预算优先。更多主题留作后续 |
| 移动端响应式 | ✅ | ≤720px 断点：头部单行、tab 横滚、卡片 2 列、连接页 4 列、弹窗自适应（P5/P10） |
| 8 种语言 | ⚠️ 中文 / English | 词典 key 对齐测试；其余语言留作后续（新增语言仅需补 `i18n.ts`/`i18n-extra.ts` 字典） |
| 桌面端（内置内核/TUN/系统代理） | — 不适用 | Mirage 面板部署在服务端，内核由 systemd 管理（D12）；TUN 由 mihomo 配置负责，不做桌面端 |
| Docker 一体化 / 内置 agent | — 不适用 | 交付形态为单二进制 `mirage serve` + `install.sh --panel` + `mirage-panel.service` |

## 2. Profiles / Config Editor

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| 多 Profile：创建/复制/重命名/删除 | ✅（无独立"复制"按钮） | 订阅档案（远程/手动）的创建/编辑（含名称/URL/间隔/UA）/删除；编辑即重命名；复制可用导出+导入或新建替代 |
| 订阅 URL 导入 + 用量卡 | ✅ | `User-Agent: mirage/<version>` 拉取、`Profile-Update-Interval`、`Subscription-Userinfo` 用量/到期条（P9/P11） |
| Monaco YAML 编辑器 + schema 补全 | ⚠️ 纯文本编辑器 | 不引入 Monaco（体积/依赖预算）；替代：L1 校验 + `mihomo -t` 权威校验 + diff（P3） |
| Activate：合成→`-t`→重启内核 | ✅ | 映射为「配置 → 校验 → diff → 应用」：L1 + `mihomo -t` → 写前备份 → 原子写 → controller 重载 → 探测 → 失败回滚 + 审计（P3/D15） |
| 禁用校验开关 | — 不支持（红线） | D15 要求任何 apply 必须校验；`mihomo -t` 不接受的新键应升级内核 |
| 节点导入/导出 | ✅ | YAML/JSON 导入（merge/replace、重名 409）、单节点删除、导出 YAML/JSON、内置订阅 `/sub/{token}`（P9） |
| 备份/恢复 | ✅（非 WebDAV） | 订阅档案整包 JSON 导出/导入（merge/replace，token/用量保留），设置页操作（P12）；WebDAV 定时备份未做（待定） |

## 3. DNS

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| DNS 设置表单 + 完整 YAML | ⚠️ 经配置编辑器 | mihomo `/configs` 不支持 patch DNS（MetaCubeXD 托管模式同样提示能力不足）；DNS 段通过配置编辑器修改（走 P3 安全下发） |
| DNS Query 测试 | ✅ | 设置页「网络工具」：经内核 `/dns/query` 查询 A/AAAA/CNAME/MX/NS/PTR/TXT/SRV/HTTPS/SVCB/CAA，展示 RCode 与答案（P14） |
| DNS 缓存刷新 | ✅ | 配置页「缓存」→ FakeIP / DNS 缓存清理（P8.6） |

## 4. Kernel 版本与管理

| MetaCubeXD 能力 | Mirage 状态 | 说明 / 差异 |
|---|---|---|
| 版本显示 | ✅ | 设置页「关于」：内核类型/版本、面板版本/commit、运行时长；`/api/v1/panel` |
| 自定义二进制 | ✅ | `panel.yaml` `config.binary`（mihomo）/ `core.binary`（Xray）；Xray 另有 `config.restart_argv` |
| 版本下载/切换 | — 不适用 | 内核生命周期由 systemd（`mirage-kernel.service`/`mihomo.service`）与部署脚本管理；面板不下载二进制、不重启内核（Xray 配置 apply 的 restart 属 D15 安全下发流程） |

## 5. Mirage 独有能力（MetaCubeXD 无）

| 能力 | 说明 |
|---|---|
| 同步器 `mirage sync` | 订阅 → overlay 合并 → 节点 patch → L1+`mihomo -t` → 原子写 → 热重载 → 探测 → 回滚；与面板共享 live 配置但分别运行（D12） |
| Xray 适配 | gRPC 统计（inbound/outbound/user 标签流量）、配置校验/应用/重启/回滚、审计（P4/P4.2/P8.7） |
| 安全下发与审计 | 配置备份/回滚/`history_dir`/`audit.jsonl`、last-good 语义（D15） |
| 内置订阅输出 | `/sub/{token}` 可供 `mirage sync` 或第三方客户端使用（P9） |
| 鉴权与安全 | argon2id + session + CSRF/Origin + TOTP + 登录限流（P6）；默认仅本机监听 |
| 同步器状态与手动同步 | 总览只读 `state.json` 展示最近同步结果/SHA/待重载/错误；配置固定 argv 后可在面板手动触发 `mirage sync`（O1）；`GET /healthz` 探活 |
| 低预算 | 首屏 JS gzip ≈68KB（预算 120KB）、CSS ≈12KB（预算 15KB）、浏览器堆 2.4–5.2MiB@500–5000、后端 RSS ≤80MB@5k（P7） |

## 6. 后续可选（未做，按需排期）

- 更多 UI 主题（配色切换）与语言（ja/ko/ru 等）；
- 订阅「复制/重命名」快捷操作、WebDAV 定时备份；
- DNS 表单化编辑（受 mihomo `/configs` 能力限制，需走配置文件下发）；
- 全局导入/导出（节点集合跨订阅）。

图例：✅ 已实现；⚠️ 部分实现/有意取舍；— 不适用或非目标。

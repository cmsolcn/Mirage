# Mirage v0.3.0 发布说明

> 发布状态：**发布候选（2026-12-15 收尾校验后）**；`v0.3.0` annotated tag 与 GitHub Release 待用户确认后创建，**尚未发布**。最新正式 tag 仍为 `v0.2.2`；`v0.1.0` 未单独发布（内容随 `v0.2.0` 交付）。
> 范围：v0.2.2 之后的 **P9–P14 + O1–O5**；由 `[0.3.0]`（2026-12-14 候选基线）与 `[Unreleased]`（2026-12-15 收尾）组成。明细见 [CHANGELOG.md](../CHANGELOG.md)，逐项状态见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)，运维步骤见 [ops-runbook.md](ops-runbook.md)。
> 构建与生产：生产 `/home/Mirage` 运行 `0.3.4-dev`（commit `ec5e061`）；2026-12-15 的发布验证构建 `make release RELVER=0.3.0` 基于同一代码提交 `ec5e061`，产物版本为 `0.3.0`；收尾后构建产物清理且不入库，**最终发布时将在 tag 提交上重新执行 `make release RELVER=0.3.0` 重建**。生产回滚备份：`/home/Mirage/bin/mirage-0.3.3.bak`（`0.3.3-dev`，`c5fe4bb`）。

## 亮点

- **同步器 ↔ 面板联动（O1）**：总览「同步器状态」卡片（只读 `state.json`：结果/最近成功/节点数/配置 SHA/`last-good` SHA/待重载/错误）；`panel.yaml` 配置 `sync.*` 后可在总览「立即同步」（固定 argv，不经 shell、带超时与并发锁）；新增免鉴权 `GET /healthz`。
- **写操作审计（O4）**：17 类写操作（连接关闭/切节点/规则启停/运行时设置/Provider 更新/缓存清理/订阅与节点变更/备份导入/配置应用/手动同步等）成功与失败都记录到 `history_dir/actions.jsonl`（无请求体、无凭据、`detail` 截断），设置页「操作审计」或 `GET /api/v1/audit/actions` 查看。
- **订阅复制与全局节点导出（O4）**：订阅卡片「复制」生成独立副本（新 ID/新内置订阅链接、名称 ` (副本)`）；「导出全部节点」输出 YAML/JSON（仅节点，不含订阅 URL/token/用量）。
- **订阅档案与节点管理（P9）**：远程/手动订阅、节点 YAML 导入与删除、导出、内置订阅链接 `/sub/{token}`（`mirage sync` 或外部客户端可直接使用）；`profiles.dir` 持久化。
- **订阅用量、备份恢复、设置页、DNS 查询（P11–P14）**：订阅卡片展示已用/总量/剩余天数/上下行；整包备份/恢复（merge 同名跳过 / replace 清空后导入，token 优先保留，不含面板密钥与用户）；设置页整合外观与语言、网络工具、备份恢复、关于；DNS 查询经内核 `/dns/query`（Xray 模式 501 降级）。
- **交互体验（O3）**：hash 路由（`#/connections` 直达/刷新保留/Xray 非法页回退）；连接/规则/代理/日志筛选排序持久化；配置未保存 Badge、离开确认、`Ctrl/Cmd+S` 校验、应用前 diff 预览；`/` 聚焦搜索框；连接/日志 CSV 导出（UTF-8 BOM）。
- **外观与一致性（O2）**：4 种强调色（橙/蓝/绿/紫，亮/暗两套）；图表/Donut/Dialog 文案全部 i18n；清理无引用组件；加载骨架。
- **全页面 UI 统一（P10）**：连接/代理/规则/日志/配置页统一卡片/工具栏/表格栅格与移动端适配。
- **运维与契约（O5 + 2026-12-15 收尾）**：[ops-runbook.md](ops-runbook.md)、发布说明/清单、升级→回滚→再升级演练；`api/openapi.yaml` 补全为 v0.3.0 全量契约（56 ops / 50 paths / 69 schemas）；当前 UI 截图集 19 张 + 索引；文档全量重写。
- 保持安全不变量：配置下发仍走 L1 + 内核原生校验 + diff + 原子写 + 探测 + 失败回滚 `last-good`；`mirage sync` 与预算（JS gzip 75.0KB ≤120KB、CSS 12.6KB ≤15KB）不回归。

## 2026-12-15 收尾修复与改进

- **登录页回归**（`715400b`）：`authAPI.session()` 曾把 401 JSON 当作会话，导致未登录时登录表单不出现；新增纯函数 `parseSessionResponse`（200 会话 / 200 SPA 回退 / 401 抛错），补 5 个 vitest，并经真实 Chromium 验证登录→9 个 tab。
- **图标回归**（`715400b`）：`Icon` 的静态 JSX 节点复用导致头部/设置页图标缺失；改为工厂函数，每次渲染创建独立节点。
- **TLS 证书诊断细分**（`cb4bc6c`）：过期 / 尚未生效 / 不受信任 / 主机名不匹配 / 其它无效均有可操作提示，保持永久失败（69）、不重试、URL 脱敏；兼容 Go 1.24 将「尚未生效」报为 `Expired` 的情况；design §7.2 同步。
- **订阅间隔落库**（`715400b`）：远程订阅创建/刷新时把 `Profile-Update-Interval` 写入 `interval_hours`（响应头缺失保留原值；创建缺省补 12h）；补 `TestProfileIntervalFromUpstream` 与 OpenAPI 描述。
- **xray 标签测试与 CI**（`d1b6afc`）：serve 测试拆为 `serve_noxray_test.go` / `serve_xray_test.go`，xray 构建不再绑定 8081/6060；CI 增加 `go test -tags xray ./... -count=1` 与前端 `npm test`；`Makefile` 默认 `VERSION=0.3.4-dev`、`RELVER=0.3.0`。
- **OpenAPI 全量**（`9521b86`）：覆盖 P0–P14 与 O1–O4，含 profiles/backup/sync/audit/dns/runtime/config apply/progress/auth/healthz/`/sub/{token}`；YAML 解析与路由差集校验通过。
- **依赖整理**（`c022916`）：`go mod tidy` 将 `golang.org/x/crypto` 标为直接依赖并清理 `go.sum` 旧条目（无新增/升级依赖、无代码/二进制变化）；收尾代码 HEAD 至此，最终 tag 提交将包含该整理与 docs 收尾，发布产物在 tag 提交上重建。
- **部署与清理**：生产 `mirage-panel.service` 移除 `--pprof`（6060 不再监听）；`mirage-sync.timer` `OnBootSec=45s` 对齐模板；`/home/Mirage` 清理旧二进制/临时产物（约 260MB → 85MB）；仓库删除 97 张旧分阶段截图，替换为当前 19 张 + `docs/screenshots/README.md`；文档全量重写。
- **生产验证**：`/home/Mirage` 升级到 `0.3.4-dev`（`ec5e061`）并完成真实浏览器验证；保留回滚备份 `mirage-0.3.3.bak`。

## 验证摘要（2026-12-15）

| 项 | 结果 | 说明 |
|---|---|---|
| 后端测试 | ✅ | `make check` 全绿（build/vet/test/gofmt）；`go test -tags xray ./... -count=1` 全绿；`go test -race ./...` 全绿；`go vet -tags xray ./...` 与 xray 构建通过；linux/arm64 交叉构建通过 |
| 前端 | ✅ | vitest 7 文件 **33 passed**；`tsc --noEmit` 与 Vite 构建通过；`make web-check`：JS gzip **75.0KB**（≤120）、CSS gzip **12.6KB**（≤15） |
| 真实内核 E2E | ✅ 沙箱 | `scripts/e2e-real.sh` **PASS=13 FAIL=0**（合成订阅 + 真实 mihomo v1.19.34；TUN 未启用）；覆盖 dry-run/`-t`、首写、热重载、no-op、面板不可达 75、`--no-reload` 失败 0、恢复、无 secret 泄露；**不等于 Debian 12 真机验收** |
| 性能（mock 内核） | ✅ | `scripts/perf.sh --connections 5000 --duration 10`：connections p50 6.58ms / p95 9.77ms / body 1.78MB；overview p50 1.45ms / p95 2.29ms；filtered p50 3.90ms；RSS 基线 25.3MB / 负载 23.6MB（波动）；goroutine 15；CPU 8.2%（10s） |
| 生产部署 | ✅ | `/home/Mirage` 升级至 `0.3.4-dev`（`ec5e061`，built 2026-12-15T02:55:38Z，linux/amd64）：四服务 active（panel/kernel/dashboard/timer）；`/healthz` 200；`/` 经 8443 200；未登录 `/api/v1/meta` 401；真实 Chromium 登录成功、9 个 tab 可切换、无错误横幅；会话 Cookie `HttpOnly`；6060 不再监听 |
| 回滚备份 | ✅ 已保留 | `/home/Mirage/bin/mirage-0.3.3.bak` = `0.3.3-dev`（`c5fe4bb`）；升级前保留，回滚步骤见下 |
| 发布产物验证构建 | ✅ 已验证构建 | 2026-12-15 `make release RELVER=0.3.0` 从 `ec5e061` 成功产出 4 二进制（amd64/arm64 × 常规/xray）+ `SHA256SUMS`，version=`0.3.0`；**收尾后构建产物清理、不入库；tag 确认后需在最终 tag 提交重建** |
| 文档/截图 | ✅ | 当前文档全量重写并统一状态表述；19 张 UI 截图（全部合成数据）+ 索引；链接与代码围栏自检通过；旧截图路径清除 |

- 生产资源观测（2026-12-15）：面板 RSS ≈14.8MB（重启后完成一次浏览器登录；未启用 pprof）；mihomo 内核自身 RSS ≈109MB，不计入面板后端预算（预算口径为面板后端 RSS ≤80MB@5k）；argon2id 登录校验有 64MiB 瞬时内存峰值，不是常驻泄漏。
- 生产同步状态说明：2026-12-15 生产实例因上游 3x-ui 面板证书过期，同步以退出码 69 失败；live 与 `last-good` sha 未变、`reload_pending=false`（失败不炸线符合设计）；待上游续期后自动恢复。此事件为上游证书问题，不是 Mirage 缺陷；处理见 [README 故障排查](../README.md) 与 [ops-runbook.md](ops-runbook.md)。

## 升级方式

- **先区分部署布局**：标准安装使用 `/opt/mirage`、`/etc/mirage`、`/var/lib/mirage`，unit 为 `mirage-sync.service`/`mirage-sync.timer`/`mirage-panel.service`（内核按 `mihomo.service.example`）；生产 `/home/Mirage` 为自定义布局（`www` 用户），实际 unit 为 **`mirage-kernel.service`、`mirage-sync.service`、`mirage-sync.timer`、`mirage-panel.service`、`mirage-dashboard.service`**（nginx TLS 反代）。以下为生产实际步骤，标准布局把路径替换为 `/opt/mirage`、`/etc/mirage` 即可。

```bash
# 1) 备份当前二进制（本次升级保留为 mirage-0.3.3.bak；不要用 cp 覆盖运行中的二进制：会 ETXTBSY）
cp -a /home/Mirage/bin/mirage /home/Mirage/bin/mirage-0.3.3.bak

# 2) 构建并安装（先 web-build 再 build；发布产物用 make release RELVER=0.3.0）
cd /code/tools/Mirage
make web-build && make build VERSION=0.3.4-dev
install -o www -g www -m 0755 ./mirage /home/Mirage/bin/mirage

# 3) 重启面板并验证
systemctl restart mirage-panel
sleep 1.5
curl -s http://127.0.0.1:8081/healthz          # 生产：version=0.3.4-dev commit=ec5e061；发布产物：version=0.3.0
curl -sk -o /dev/null -w '%{http_code}\n' https://<host>:8443/   # 200
systemctl is-active mirage-panel mirage-kernel mirage-dashboard mirage-sync.timer
```

- **构建顺序**：必须先 `make web-build` 再 `make build`，否则内嵌旧前端；`make release` 会自动先构建前端。`dist/` 不入库，收尾时清理；**最终发布在 tag 提交上重建**。
- **unit 变更（2026-12-15 已对齐）**：
  - `mirage-panel.service` 已移除 `--pprof`，生产 6060 不再监听；`--pprof` 仍是可选开发/压测开关（`scripts/perf.sh` 自带）。旧 unit 若仍带 `--pprof`，从 `ExecStart`/参数中删除后 `systemctl daemon-reload && systemctl restart mirage-panel`；Description 更新为「Mirage 自研面板（mihomo/Xray 管理面板）」。
  - `mirage-sync.timer`：`OnBootSec=45s`（仓库模板与生产已对齐，旧 60s 部署可对照 `deploy/mirage-sync.timer` 更新，`OnUnitActiveSec=30min`、`Persistent=true` 不变）；修改后 `systemctl daemon-reload`。
  - `mirage-panel.service` 生产：`ExecStart=/home/Mirage/bin/mirage serve --panel-config /home/Mirage/config/panel.yaml`；标准模板：`/opt/mirage/mirage serve`（读取 `/etc/mirage/panel.yaml`）。
  - `mirage-dashboard.service`（nginx `:8443` → `127.0.0.1:8081`；`/ui`、`/ui/` 302 → `/`）保持不变；nginx 80/443 属其它站点，不属于 Mirage。
- `panel.yaml` 可选新段（按需）：`sync.state_dir`（只读同步状态）、`sync.run_command` + `sync.timeout`（手动触发同步）、`profiles.dir`（订阅档案）、`config.history_dir`（复用为审计目录，写入 `actions.jsonl`）。已有配置无需迁移；未配置 `sync.*` 时总览同步卡片显示不可用，不影响其它功能。
- 从发布产物升级：`install -o www -g www -m 0755 dist/mirage-linux-amd64 /home/Mirage/bin/mirage`（或 arm64 变体；xray 变体仅用于 Xray 能力构建）；标准布局安装到 `/opt/mirage/mirage` 并重启 `mirage-panel`。
- 生产同步配置与排查命令详见 [ops-runbook.md](ops-runbook.md) 与 [runtime-architecture.md](runtime-architecture.md)。

## 回滚

- **二进制回滚**（本次升级已保留 `mirage-0.3.3.bak`；回滚前确认已备份当前二进制）：

```bash
install -o www -g www -m 0755 /home/Mirage/bin/mirage-0.3.3.bak /home/Mirage/bin/mirage
systemctl restart mirage-panel
sleep 1.5
curl -s http://127.0.0.1:8081/healthz      # 应回到 version=0.3.3-dev commit=c5fe4bb
curl -sk -o /dev/null -w '%{http_code}\n' https://<host>:8443/   # 200
systemctl is-active mirage-panel mirage-kernel mirage-dashboard mirage-sync.timer
```

- **配置回滚**：`mirage rollback --dir /etc/mirage`（标准布局）或生产带 `--dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo`；也可在面板「配置 → 恢复」。live 回滚失败时按日志提示人工恢复并重启内核。
- **订阅档案**：设置页「导入备份」；先导出当前备份。
- **兼容性**：状态/档案/审计无 schema 迁移，0.3.4-dev 回滚到 0.3.3-dev 无需额外步骤；面板重启约 1 秒，内核与同步不受影响。
- **演练记录**：2026-12-14 已在生产完成 0.3.2-dev（`e7b5a66`）↔ 0.3.3-dev（`c5fe4bb`）二进制回滚 + 再升级，`healthz`/bundle/登录/四服务全部恢复；2026-12-15 升级到 0.3.4-dev 后保留回滚备份，未再次执行回滚，可按上述步骤执行。
- 详细步骤与故障处理见 [ops-runbook.md](ops-runbook.md)。

## 已知限制

- **OpenAPI**：已补全为 v0.3.0 全量契约（`api/openapi.yaml`，56 ops / 50 paths / 69 schemas；`servers: [/]`；cookieAuth + csrfToken），**不再是发布限制**。路由以 `internal/panel/server/server.go` 为准；后续端点变更需同步契约。
- **待目标环境验证（⏳ 未完成，不得视为已通过）**：24h soak（`scripts/perf.sh --connections 5000 --soak 86400`）、Debian 12 arm64 真机验收（安装/重启/timer/POC-4/POC-5）、浏览器 JS 堆@5000 复测（预算 25MB）。2026-12-15 E2E 为本地沙箱 PASS=13（真实 mihomo，TUN 未启用）；截图采集的 JS 堆 2.4–4.2MiB 来自 24 连接演示数据，不等于 5000 连接复测；此前 5k 记录约 5.2MiB（v0.2.0 阶段）。
- **TLS 与上游证书**：Mirage 始终校验证书，不提供跳过校验；当前不支持自定义 CA/mTLS（可用系统信任库或 `SSL_CERT_FILE`）；上游证书过期/不受信任需在上游续期或修复信任链。2026-12-15 生产曾因上游证书过期触发同步 69，符合「失败不炸线」，续期后自动恢复。
- **Xray**：本机/生产未安装 xray-core（生产 `core.kind=mihomo`），Xray 能力仅在 Xray-core v26.11.9 沙盒验证；`xray` build tag 的构建/单测已进 CI。Xray 模式无连接/代理/规则/日志能力（501），DNS 查询 501；`XrayStore` 未实现分阶段进度（`SetOnStage`），apply 进度可能停在 `validating` 直到 done/failed；新版 Xray 需在核心配置开启 `policy.system.stats*` 才有统计；`mirage-xray` 变体是否单独发布待确认。
- **审计**：单机轻量实现（内存 200 条 + `actions.jsonl`），无自动轮转/远程汇聚；`detail` ≤200 字符、`target` ≤120；配置下发审计在 `audit.jsonl`；需按运维策略人工归档。
- **认证与暴露面**：当前单管理员 + 可选 TOTP；多用户/只读角色待确认；`auth.enabled=true` 但缺 `auth.file` 时启动即失败（65）；未启用鉴权时 `/api/v1/auth/*` 不挂载，仅建议本机；`/sub/{token}` 无鉴权（token 即凭据）、`/healthz` 免鉴权仅版本/时间。
- **已知 API 行为（与旧稿不同处，按实际）**：`POST /api/v1/config/apply` 重载/探测失败且回滚成功 → 500 + `rolled_back=true`；回滚也失败 → 500 + `rolled_back=false`（需人工介入）；`PATCH /api/v1/configs` 非 `log-level` 键/类型错 → 400，非法 `log-level` 由内核拒绝 → 500；`PATCH /api/v1/rules/disable` 非数字/负下标 → 400，越界/空集合 → 500（可读文案）；未知 provider `GET /api/v1/providers/{name}` → 500（未映射 404）；详见 README 故障排查与 OpenAPI。
- **其他**：全局节点导出不提供一键回灌（用单档案导入/备份导入）；订阅默认 UA 为 `mirage/<version>`，按 Clash UA 分发的机场可在新建远程订阅时填 `clash.meta`；审计/备份保留策略待运维确认。
- **发布状态**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` tag 与 GitHub Release 待用户确认后创建（本机无 `gh`/token，Release 通过网页上传 4 二进制 + `SHA256SUMS`）；打 tag 后禁止改写历史。

## 完整变更

见 [CHANGELOG.md](../CHANGELOG.md)（`[Unreleased]` 2026-12-15 收尾、`[0.3.0]`、`[0.2.2]` 小节）。

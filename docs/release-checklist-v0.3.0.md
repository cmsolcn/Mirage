# v0.3.0 发布清单

> 版本：**v0.3.0**（v0.2.2 之后：**P9–P14 + O1–O5 + 2026-12-15 第一轮收尾 + 第二轮**（D17 通用订阅/节点格式、D18 简化部署、Kumo 风格图表/布局、本机真机验收参考）+ **第三轮 UI v3**（Cloudflare 风格壳层、代理/订阅/规则增强、浏览器与面板内存减负）+ **第四轮**（表单失焦/单节点导入修复、代理页重构、内核内存说明、一条命令安装/彻底卸载））｜收口：**2026-12-15**｜状态：**发布候选，tag 与 GitHub Release 待用户确认**
> 发布说明：[release-notes-v0.3.0.md](release-notes-v0.3.0.md)｜运维手册：[ops-runbook.md](ops-runbook.md)｜运行态：[runtime-architecture.md](runtime-architecture.md)｜变更记录：[CHANGELOG.md](../CHANGELOG.md)
> 版本事实：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` 尚未打 tag；`v0.1.0` 未单独发布（内容随 `v0.2.0` 交付）。代码 HEAD **`d5a1d23`**；生产运行 **`mirage 0.3.4-dev`（commit `d5a1d23`，built 2026-12-15T07:56:53Z = 15:56 +08，linux/amd64）**，标准布局两服务；`/opt/mirage` 仅当前二进制 + `mirage-b543ef6.bak`；第二轮代码 HEAD `3c439d8`、第三轮 `b543ef6`（历史）；旧 `/home/Mirage`（`ec5e061` + `mirage-0.3.3.bak`）已停用归档。
> 图例：✅ 已完成/已验证；⏳ 待用户确认或目标环境；❌ 未通过。**未执行项不得写成已完成。**

| # | 项目 | 状态 | 证据 / 说明 |
|---|---|---|---|
| 1 | 单元/集成测试全绿 | ✅ | 第四轮最终树：全量 Go 检查（`make check`、xray、race、vet、xray 构建、arm64 交叉构建）全绿；`gofmt -l` 空；Go 测试函数 **425**（默认 412 / xray 423；第四轮后端仅 `e5f1ca5` 的 `Proxy.all` 映射+测试）。第三轮历史最终树（2026-12-15 13:01）：`make check` 全绿（build/vet/test/gofmt）；`go test -tags xray ./...`、`go test -race ./...` 全绿；`go vet -tags xray ./...`、xray 构建、linux/arm64 交叉构建通过；`gofmt -l` 为空；Go 测试函数 **425**（默认 `-list` 412、`-tags xray` 423）。第二轮新增：subconv 表驱动、config 节点 URI/nodes、app 内联/base64/nodes/失败保 live、profiles 规范化、server 集成、panelcfg TLS/auto_interval、serve TLS、调度器、/ui 重定向等。 |
| 2 | 前端类型/构建/预算 | ✅ | **第四轮**：`make web-check`：JS gzip **93.0KB**（≤120KB）、CSS gzip **14.5KB**（≤15KB，余量约 0.5KB）；vitest **10 文件 49 passed**（新增 `profile-utils` 5、`proxy-utils` 6、`summary` +1）；`tsc --noEmit` 与 Vite 构建通过。第三轮：89.4/14.3KB、8 文件 37 passed；第二轮：80.3/13.9KB、7 文件 33 passed；真实 Chromium 交互验证（图表、命令面板、移动抽屉、第四轮表单/代理页）。 |
| 3 | 通用订阅/节点格式（D17） | ✅ | `internal/subconv`（Clash YAML 原字节透传；base64/明文 URI/单 URI；ss/vless/vmess/trojan/hysteria2/hy2/tuic/socks5；确定性命名/去重；≤5000/8MiB；错误只含行号/协议/字段名、不回显 URI/UUID/密码/公钥）；`source.url` 节点 URI 与 `source.nodes`；配置期非法 → 65、拉取内容无法规范化 → 69、失败保 live；面板写路径规范化；HTML body-first（`text/html` + base64 真实订阅放行）；`openapi` 与 `sources.example.yaml` 同步。真实样本仅本地/生产验证。 |
| 4 | 简化部署（D18） | ✅ | 原生 HTTPS（`tls.*`；证书失败 78；TLS1.2+/HTTP2；TLS+auth 强制 `cookie_secure`）；`/ui` 302；内置 `sync.auto_interval`（30m；与手动互斥跳过；不写 actions 审计/不更新 `last_run`）；`mirage-kernel` + `mirage-panel` 两服务模板（`mihomo.service.example` 已删除；sync-only 保留 timer）；一条命令 `install.sh`；`MIRAGE_ROOT` 隔离场景 A/B/B2/B3/D/E/F/G/G2/H 全绿。 |
| 5 | UI/图表与截图 | ✅ | **第二轮**：Kumo Charts 参考落地（语义/分类色、渐变面积、平滑、淡网格、无重轴边框、tooltip、交互图例、阈值线、柱状、Donut、骨架/空态）；9 页 + 登录对齐/间距；`style.css` 缩减 + `polish.css`。**第三轮 UI v3**：Cloudflare 风格左侧分组导航（概览/网络/策略与系统）+ 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动端抽屉；细边框/无重阴影/留白；19 张截图重拍（2026-12-15 14:34–14:47 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1450、登录 1440×1000、移动 390×844；mock + 合成数据；`SHOT_STRICT=1` console 错误/警告 0、横向溢出 0）；`screenshots/README.md`、`kumo-reference.md` §8 更新。 |
| 6 | OpenAPI 契约 | ✅ | `api/openapi.yaml` v0.3.0 全量契约（**56 ops / 50 paths / 69 schemas**）；本轮补充通用格式/规范化描述（`/sub`、profiles 内容/节点导入/备份/远程拉取）；路由以 `internal/panel/server/server.go` 为准。 |
| 7 | 真实内核 E2E | ✅ | `scripts/e2e-real.sh`（真实订阅 + 真实 mihomo v1.19.34，临时目录，TUN 关闭，不进 CI）：**PASS=13 / FAIL=0**；覆盖 `mihomo -t`、`--no-reload` 首写、controller 就绪、完整同步 reloaded、state ok、幂等 no-op、不可达 69/75 且 live 不变、`--no-reload` 失败保 live、恢复一致、日志无 secret。E2E 适配：geodata 小写规范为 `Country.mmdb`、`mihomo -t -d HOME_DIR`（`52c0fe5`）。 |
| 8 | 生产迁移与部署验证 | ✅ | 2026-12-15 第二轮迁移：`/opt/mirage/mirage`、`/usr/local/bin/{mirage,mihomo}`、`/etc/mirage`（含 `tls/panel.{crt,key}` 复用旧证书）、`/etc/mihomo`（有效 `Country.mmdb`）、`/var/lib/mirage`；仅 `mirage-kernel` + `mirage-panel` active；`*:8443`（原生 HTTPS）、`127.0.0.1:7891`、`127.0.0.1:9091`；无 nginx/timer/8081/6060；旧 `/home/Mirage` 归档；旧 unit 停用移除（备份 tar 可恢复）；旧初始密码文件已删除。迁移修复：kernel unit `CAP_CHOWN`（`3c439d8`）；幂等重跑 install.sh exit 0。**第四轮 15:56 已重部署为 `d5a1d23`（`/healthz` 核对、两服务 active、端口/配置/状态不变；`/opt/mirage` 仅当前二进制 + `mirage-b543ef6.bak` 一个回滚备份）**。 |
| 9 | 生产真实同步/延迟/代理 | ✅ | 真实订阅 HTTP 200；6 节点（1 SS + 5 VLESS Reality）；首次完整同步 `reloaded`，当前 `last_result=no-op`、`proxy_count=6`、`http_status=200`、`controller=v1.19.34`、`validate_ok=true`、`reload_pending=false`、`last_error` 空；live 与 `last-good` sha 均 `22079a39292ca5e627ba0e2e8e88e4ec92f292880c4558da97caebc14e4265f1`（live 3612 字节；第三轮部署后复核仍一致）；`/etc/mihomo/config.yaml` 6 proxies、`mihomo -t` 通过、controller `/proxies` 含 6 节点 + 分组 `PROXY`/`自动`；6/6 节点 delay 通过 **102–192ms**（临时沙箱早期 346–1735ms 仅参考）；经 7891 访问 `generate_204` → **204，约 48ms**。 |
| 10 | 面板 API/鉴权/浏览器验收 | ✅ | 第二轮：`/healthz` 200（`0.3.4-dev`/`3c439d8`）；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；`POST /api/v1/auth/login`（admin）200；`GET /api/v1/auth/session` 200；无 CSRF `POST /api/v1/sync/run` → 403；带 CSRF → 200（`result.exit_code=0`、no-op、`duration_ms≈901`）；Chromium CDP（生产 HTTPS，自签）登录页 → admin 登录 → 9 tab 全部可切换；无 console error/exception（仅登录前预期 401）；无横向溢出；overview 2 个 uPlot canvas；页面内存约 52MB（非后端 RSS）。**第四轮已复核**：`/healthz` 返回 `d5a1d23`；登录 200；生产 CDP：9 tab、console 0/overflow 0；表单/搜索逐字符 0 失焦；单节点导入创建→1 节点→删除恢复；代理页分组 2/真实节点 6/无 GLOBAL 等/PROXY 下拉 `all` 8 项/自动组无下拉；总览「内核内存」新文案（旧“内存占用”不存在）；面板 RSS ≈20.9MB。** |
| 11 | 安全审计 | ✅ | 错误/日志/审计/导出脱敏：节点 URI/`source.nodes` 错误只含行号/协议/字段名；测试断言 secret/UUID/公钥不回显；审计不含请求体/凭据/配置正文；导出不含 URL/token/用量；TLS 诊断 URL 脱敏；`panel-users.yaml` 0600、TLS key 0600；生产未启用 pprof；TUN 关闭；真实订阅/节点/口令/哈希/TLS 私钥/真实主机名/IP 未进入仓库、截图或文档示例（全量 grep 自检）；旧初始密码文件已删除。 |
| 12 | 文档同步 | ✅ | README/AGENTS/CHANGELOG/design（D17/D18、§4.3、§6、§7.2/§7.5/§7.6、§11、§12、§13、§16.20、§17）/plan（§13 第二轮）/ops-runbook/runtime-architecture/panel-ui/panel-parity/perf-report/optimization-roadmap/security-totp/release notes/checklist/历史记录状态标注更新；旧截图路径与旧模板引用清除（仅保留“已删除/替代/历史”语境）；相对链接与代码围栏自检；版本表述统一。 |
| 13 | 发布产物与校验 | ✅ 验证构建 / ⏳ 最终重建 | 已在最终代码 HEAD `3c439d8` 上验证 `make release RELVER=0.3.0`：产出 `dist/mirage-linux-{amd64,arm64}{,-xray}` 4 个二进制 + `SHA256SUMS`，version `0.3.0`、commit `3c439d8`。**该验证早于第三/四轮（`b3ff71f`/`b543ef6`/`e5f1ca5`/`95e5469`/`d5a1d23`）；最终 tag 确认后在最终 tag 提交（docs-only）上重新执行 `make release RELVER=0.3.0` 重建并生成最终 `SHA256SUMS`；本清单不记录最终 tag 提交 hash 与最终产物校验值。** |
| 14 | tag | ⏳ 待用户确认 | **尚未创建** `v0.3.0` annotated tag；最新 tag 仍为 `v0.2.2`。用户确认后按下方步骤在最终收尾提交上打 tag 并推送；**打 tag 后禁止改写历史**。 |
| 15 | GitHub Release | ⏳ 待用户确认 | 尚未创建；本机无 `gh`/token，需网页上传最终重建的 4 个二进制 + `SHA256SUMS` 并粘贴发布说明正文。 |
| 16 | 24h soak | ⏳ 待目标环境 | 未执行；复现：`scripts/perf.sh --connections 5000 --soak 86400`，结果回填 `docs/perf-report.md` 与本清单。当前只有 2026-12-15 第一轮 5000 连接/10s 数据（connections p50 6.58ms/p95 9.77ms；overview p50 1.45ms/p95 2.29ms；RSS 23.6–25.3MB；goroutine 15；CPU 8.2%；第二轮未重跑）与更早的 300s 级 soak。 |
| 17 | Debian 12 arm64 VPS 真机验收 | ⏳ 待用户 VPS | 未执行；待用户执行安装/重启/内置调度/POC-4 TUN/POC-5 并回填 design §12.5/§12.7。2026-12-15 第二轮本机参考验收（Debian 13 amd64 + 真实 mihomo + 真实订阅 + 标准布局生产，**TUN 关闭**）已完成，**不等同 VPS/TUN 验收**；TUN 真机路径 ⏳。 |
| 18 | 浏览器 JS 堆@5000 复测 | ⏳ 待目标环境 | 未复测；需目标机 Chrome CDP `Runtime.getHeapUsage`（预算 25MB@500）。第二轮已实测：500 连接 ≈4.8MiB（总览）/≈4.3MiB（连接页，虚拟列表 19 行）、24 连接演示 3.4–4.4MiB；历史 5.2MiB@5000（2026-12-14）仅参考，不能替代 @5000。 |
| 19 | 归档/遗留处置 | ✅ 部分 / ⏳ 用户决定 | 旧 `/home/Mirage` 停用归档（旧二进制/配置/证书/nginx/非 git MD 保留未删；旧 unit 在备份 tar）；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（0600）；**旧初始密码文件已删除**；旧 `/home/Mirage` 与 `/root` 非 git 文档、备份 tar 的保留/清理由用户决定。新布局自身二进制回滚备份需升级前自留（脚本不自动保留）；回滚演练待用户确认。 |
| 20 | 升级/回滚演练与备份 | ✅ 历史演练 / ⏳ 新布局 | 2026-12-14 旧布局完成 0.3.2-dev（`e7b5a66`）↔ 0.3.3-dev（`c5fe4bb`）二进制回滚+再升级；2026-12-15 第二轮迁移后保留旧布局归档 + 迁移前备份 tar + 旧回滚备份 `/home/Mirage/bin/mirage-0.3.3.bak`；第三/四轮回滚仅需换回旧二进制（生产仅 `mirage-b543ef6.bak` 一个回滚备份）并重启 `mirage-panel`（无配置/数据迁移）；新布局未再次演练回滚（如需由用户确认，步骤见 ops-runbook §4.3）。 |
| 21 | 第三轮 UI v3 壳层与三页增强 | ✅ | Cloudflare 风格左侧分组导航（概览/网络/策略与系统）+ 顶栏面包屑/⌘K 命令面板/内核状态/主题语言用户 + 移动端抽屉；9 tab 全部可达，保留 `#tab-*`/role=tab/键盘/hash；代理 KPI/分组卡/虚拟化节点表（搜索/类型/收藏/排序/多选/并发 4 批量测速/详情）/Provider 详情与操作；订阅 KPI/筛选排序/批量刷新远程/用量到期/节点类型分布/虚拟化节点管理（搜索/类型/全选/批量删除）/导入导出/复制链接；规则 KPI/搜索状态类型筛选排序/虚拟化表/批量启停（一次 PATCH map）/详情复制 payload/命中条形图/Provider 更新；未改 Go 路由/OpenAPI、无新依赖；交互抽样通过。 |
| 22 | 第三轮内存减负（浏览器 + 面板 RSS） | ✅ / ⏳ @5000 | 浏览器（Chromium CDP GC 后，mock 5000 连接）：总览 4137→2154KiB（-48%）、连接 4208→4148（-1%，完整列表仅此页保留、虚拟渲染 19 行）、代理 4084→2199、订阅 4119→2247、规则 4136→2308、日志 4162→2317、流量 4251→2384、离开连接页回总览 4507→2674（-41%）；500 连接 2.15–3.16MiB；24 连接演示 3.5–4.7MiB；DOM 213–469；全部远低于 25MB@500；**@5000 目标机复测 ⏳**。面板 RSS：旧约 20.5MB；修复前登录后 ≈98MB（argon2id 64MiB 临时分配）；`b543ef6` 登录后 `debug.FreeOSMemory` → 登录后 **15–17MB**（当前观测约 18MB 波动）；mihomo ≈62.5MB 为内核进程、不计入面板 80MB 预算。详见 [perf-report.md](perf-report.md)。 |
| 23 | 第三轮生产 CDP 复核（lead） | ✅ | 真实 Chromium CDP 访问生产 HTTPS：登录 200；9 个 tab 全部存在且可切换（overview/traffic/connections/proxies/subscriptions/rules/logs/config/settings）；总览/代理/订阅/规则页面正常渲染；console error/warning 0；横向溢出 0；`⌘K` 命令面板在 mock 浏览器验证筛选/Enter 跳转；面板 RSS 登录后约 17.8MB；两服务 active、端口/同步状态不变。 |

| 24 | 第四轮 Dialog 失焦/单节点导入 | ✅ | Dialog `open` 布尔边沿 + 微任务焦点校验 + 关闭仅恢复仍连接元素；CDP 名称/间隔/URL/内容/节点搜索/代理搜索逐字符 0 失焦；新增来源「手动导入·节点 URI」+ 工具栏「导入节点」+ `profile-utils` 识别 vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5；生产 CDP 合成 vless 单节点创建成功（节点数=1）→节点管理 1 节点→删除恢复；vitest `profile-utils` 5 例。 |
| 25 | 第四轮代理页分组 `all` | ✅ | 后端 `e5f1ca5` 暴露分组 `all`（adapter/core/mock/OpenAPI）；前端 `proxy-utils` 过滤内置伪节点/GLOBAL、selector 下拉只用 `all`、自动组只读解析最终出口、当前分组/节点切换/高亮/批量测速；生产 CDP：分组 2、真实节点 6（原 12 中 GLOBAL/COMPATIBLE 等不出现）、PROXY 下拉恰为 `all` 8 项、自动组无下拉、搜索 0 失焦、console 0/overflow 0；vitest `proxy-utils` 6 例。 |
| 26 | 第四轮一条命令安装/卸载 | ✅ | `95e5469`；安装 `--url` 默认自动构建/发现/下载校验 mihomo v1.19.34（SHA256+gzip+版本）与 geodata（大小/MMDB/sidecar，失败仅警告）/自签 TLS/随机密码/两服务/healthz；卸载默认彻底清理，`--keep-data` 保留配置/状态/mihomo，`--purge-legacy` 删除旧 `/home/Mirage`（默认不碰旧归档、`/root` 备份、nginx 系统配置）；隔离 S1–S16 全过；lead 复核 `bash -n`/`--help`、安装+卸载隔离 smoke（exit 0、清理 root 内资产、保留旧归档与 `/root` 备份、幂等）；生产未执行安装/卸载。 |
| 27 | 第四轮内核内存说明 | ✅ | mihomo RSS 62.5–71MB（当前 71.1MB；RssAnon≈33MB、RssFile≈37.6MB）；最小合成配置≈45.9MB、加 GEOIP≈46.9MB；旧归档 mihomo≈109MB；面板进程 15–21MB（当前 20.9MB）；总览改「内核内存」并注明不含面板，生产 CDP 确认旧“内存占用”不存在；结论：内核正常量级、非面板/UI 泄漏；不建议随意调 GOGC/GOMEMLIMIT。 |

## 发布步骤（用户确认后执行；当前尚未执行）

```bash
# 1) 确认 HEAD、工作树与 CI（最终收尾提交：docs-only，不改代码/二进制）
git status --short && git log --oneline -6

# 2) 在最终 tag 提交上重新构建发布产物（自动先 web-build）
make release RELVER=0.3.0
ls -l dist/ && cat dist/SHA256SUMS

# 3) 打 annotated tag 并推送（仅用户确认后执行）
git tag -a v0.3.0 -m "Mirage v0.3.0：统一项目（同步器 + 面板）P9–P14 + O1–O5 + 2026-12-15 第二/三轮"
git push origin v0.3.0

# 4) GitHub Release（网页）：粘贴 docs/release-notes-v0.3.0.md 正文，
#    上传 dist/ 的 mirage-linux-amd64、mirage-linux-amd64-xray、mirage-linux-arm64、
#    mirage-linux-arm64-xray 与 SHA256SUMS

# 5) 发布后回填：24h soak、Debian 12 arm64 VPS 真机验收、浏览器堆@5000 复测；
#    如需记录最终产物 SHA256SUMS，补充到 GitHub Release 与发布后说明
```

- 发布前确认 `make check`、`go test -tags xray ./...`、`go test -race ./...`、`cd web && npm test`、`make web-check` 均通过（最终树已验证；文档提交后如仅 docs 变更无需重跑，但须确认 HEAD 干净）。
- 最终构建不要在 `3c439d8` 或 `b543ef6` 上直接打 tag：收尾 docs 提交后，最终 tag 提交应包含当前文档与截图；在该提交上重建产物并生成最终 `SHA256SUMS`。**现有发布验证构建（`3c439d8`）早于第三轮 `b3ff71f`/`b543ef6`，不可作为最终产物；最终构建必须包含 UI v3 与登录内存修复并重新验证。**
- 若用户决定不发布 `v0.3.0`：保持最新 tag `v0.2.2` 与候选文档状态，不创建 tag/Release，不回写「已发布」。

## 回滚方案

- **标准布局二进制**：用升级前自留副本原子替换 `/opt/mirage/mirage` 后 `systemctl restart mirage-kernel mirage-panel`，以 `/healthz` 版本/commit、服务、代理与 9 tab 验证；不要用 `cp` 覆盖运行中的二进制（ETXTBSY）。详见 [ops-runbook.md §4.3 A](ops-runbook.md#43-回滚)。
- **配置**：恢复 `panel.yaml.pre-upgrade-*`/备份；`mirage rollback --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo` 或面板「配置 → 恢复」；订阅档案：设置页导入备份。
- **回滚到旧 `/home/Mirage` 布局（历史路径）**：停用新两服务 → 从迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz` 解包旧 units/配置/live/nginx/TLS → `systemctl daemon-reload` → 启用旧 `mirage-kernel`/`mirage-panel`/`mirage-sync.timer`/`mirage-dashboard`；旧 `/home/Mirage/bin`、`state/`、`panel-history/`、`panel-profiles/` 保留在归档中（备份 tar 不含这些目录）。完整命令与注意点见 [ops-runbook.md §4.3 B](ops-runbook.md#43-回滚)。
- **兼容性**：无 schema 迁移，降级无需额外步骤；面板重启约 1 秒，内核与同步不受影响；回滚后旧布局由 nginx 接管 8443。
- **详细步骤**：见 [ops-runbook.md](ops-runbook.md) §升级与回滚、[release-notes-v0.3.0.md](release-notes-v0.3.0.md#回滚)。
- 回滚后如需再升级，按发布说明标准布局步骤执行并校验 `/healthz`；2026-12-14 演练记录为旧布局历史；2026-12-15 第二轮迁移后未再次演练（待用户确认）。

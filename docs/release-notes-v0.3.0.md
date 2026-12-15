# Mirage v0.3.0 发布说明

> **发布状态**：**发布候选（2026-12-15 第二轮收口）**；`v0.3.0` annotated tag 与 GitHub Release 待用户确认后创建，**尚未发布**。最新正式 tag 仍为 `v0.2.2`；`v0.1.0` 未单独发布（内容随 `v0.2.0` 交付）。
> **范围**：v0.2.2 之后的 **P9–P14 + O1–O5**，加上 **2026-12-15 第一轮收尾**与**第二轮**（D17 通用订阅/节点格式、D18 简化部署、Kumo 风格图表与布局优化、本机真机验收参考）。明细见 [CHANGELOG.md](../CHANGELOG.md)，逐项状态见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)，运维步骤见 [ops-runbook.md](ops-runbook.md)。
> **构建与生产**：代码 HEAD 与生产运行 **`0.3.4-dev`（commit `3c439d8`，built 2026-12-15T05:05:28Z，linux/amd64）**，标准布局（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）+ 两服务（`mirage-kernel`、`mirage-panel`）。已在 `3c439d8` 上验证 `make release RELVER=0.3.0` 产出 4 二进制（version `0.3.0`）+ `SHA256SUMS`；`dist/` 收尾清理、不入库，**最终发布须在最终 tag 提交上重建**。旧 `/home/Mirage` 布局已停用归档。

## 亮点

- **通用订阅/节点格式（D17）**：不再局限于 3x-ui/Clash 订阅。`source.url` 支持 http(s) 订阅（正文自动识别 **Clash YAML / base64 URI 列表 / 明文 URI 列表/单个 URI**）或**单个节点 URI**；新增 `source.nodes` 节点 URI 列表（与 url 结果合并追加，仅 nodes 时跳过 HTTP 拉取）；`mirage init --url` 接受节点 URI。支持 `ss`（legacy/SIP002/明文、obfs-local/simple-obfs、v2ray-plugin）、`vless`（tls/reality/none；tcp/ws/grpc/http/h2；flow/sni/fp/pbk/sid/spx/alpn/packetEncoding）、`vmess`、`trojan`、`hysteria2/hy2`、`tuic`、`socks5/socks`。Clash YAML 原字节透传，旧行为零回归。详见 [design §7.5](design.md#75-订阅格式与节点规范化d17)。
- **简化部署（D18）**：`mirage serve` 原生 HTTPS（`panel.yaml tls.*`，TLS 1.2+/HTTP/2；证书加载失败退出 78；TLS+auth 强制 `cookie_secure=true`）；内置定时同步 `sync.auto_interval`（标准安装 30m；与手动触发互斥、不写 actions 审计/不更新 `last_run`）；标准部署只需 **两个常驻服务**（`mirage-kernel` + `mirage-panel`），**不再需要 nginx 反代与 sync timer**；`scripts/install.sh` 一条命令完成安装/配置/证书/管理员/启用/健康检查；`/ui`、`/ui/` 由 server 302 到 `/`。详见 [design D18](design.md#d18简化部署原生-https--内置定时同步--两服务2026-12-15-第二轮)。
- **面板 UI/图表优化（第二轮）**：参考 [Kumo Charts](https://kumo-ui.com/charts/) 重做图表——语义色/分类色、渐变面积、平滑线、淡网格、无重轴边框、hover 十字线 + tooltip、可交互图例（当前值/点击隐藏或恢复）、内存阈值参考线、连接趋势柱状、Donut 重做、加载骨架/空态；9 页 + 登录 + 顶栏图标/文案/对齐与间距统一，清理历史冗余 CSS。未引入 ECharts/新依赖/CDN（继续 uPlot+SVG）；19 张截图重拍。
- **本机真机验收（用户要求：本机环境作参考）**：Debian 13 amd64 + 真实 mihomo v1.19.34 + 真实订阅（通用格式 base64 URI：1 SS + 5 VLESS Reality，6 节点；真实凭据仅进生产 0600 配置）+ 标准布局生产；TUN 关闭。真实内核 E2E **PASS=13 / FAIL=0**；生产同步 `no-op`（首次 `reloaded`）、`proxy_count=6`、live=`last-good`（`22079a39…`）；6/6 节点延迟 **102–192ms**；代理 204（约 48ms）；浏览器登录 → 9 tab 无错误。详见 [design §16.20](design.md#1620-2026-12-15-第二轮通用订阅格式--简化部署--ui-与图表优化--真机验收本机参考)。
- **既有 v0.3.0 范围**：订阅档案与节点管理（P9）、全页面 UI 统一（P10）、订阅用量与到期（P11）、整包备份/恢复（P12）、设置页与面板信息（P13）、DNS 查询测试（P14）；同步器联动（O1）、外观与一致性（O2）、交互体验（O3）、功能补齐与写操作审计（O4）、运维手册与发布文档（O5）。
- **安全不变量保持不变**：配置下发仍走 L1 + 内核原生校验 + diff + 原子写 + 重载/重启 + 探测 + 失败回滚 `last-good`；`mirage sync` 失败不炸线；订阅拉取始终校验证书；错误/日志/审计/导出脱敏；前端预算不回归（JS gzip 80.3KB ≤120KB、CSS 13.9KB ≤15KB）。

## 2026-12-15 第二轮：通用格式、简化部署、UI 与真机验收

### 通用订阅/节点格式（D17）

- 新包 `internal/subconv`（纯 Go + yaml.v3，无新依赖）：输入识别（Clash YAML 原字节透传 / base64 URI 列表 / 明文 URI 列表或单 URI）、协议→mihomo proxies 转换、确定性命名与重名去重、≤5000 节点/8MiB、错误与警告脱敏、`AppendNodes`。
- 错误只含**行号/协议/字段名**（不支持的协议只报 scheme），**不回显 URI、UUID、密码、公钥或节点名**；`source.url` 为节点 URI、`source.nodes[i]` 的错误分别只报协议/字段与索引；配置期非法节点 URI → 退出 **65**，HTTP 拉取内容无法规范化 → **69**，live 不变。
- `allowInsecure` 仅作用于 URI 节点自身 TLS 校验（`security=tls` → `skip-cert-verify: true` + 中间人风险警告；reality/none 下忽略并提示）；订阅拉取始终严格校验，两者分层。
- 内容识别 **HTML 以 body 为准**（trim 后以 `<` 开头才拒绝）：真实订阅返回 `Content-Type: text/html` 但正文为 base64 URI 时不再误拒（真 HTML 仍拒绝）；`fetch` 与 `profiles/fetch.go` 同步修复。
- 协议边界：vless xhttp/kcp、vmess kcp/quic 等传输报错；hysteria2 端口跳跃 `ports`/`mport` 等未知参数警告并忽略；TUIC 需 `uuid:password`；`spx` 写入 `reality-opts.spider-x` 并提示 mihomo 兼容性；不支持 base64(Clash YAML)；`source.url` 仅单个节点 URI（多节点用 `source.nodes` 或 URI 列表）。
- 面板 profiles 的远程/手动/节点导入/备份导入写路径统一规范化并存储为 Clash YAML；`/sub/{token}`、导出、用量、`Profile-Update-Interval` 行为不变；`api/openapi.yaml` 与 `deploy/sources.example.yaml` 同步说明。

### 简化部署（D18）与生产迁移

- `panel.yaml` 新增 `tls: {cert_file, key_file}`（严格：成对、绝对路径）与 `sync.auto_interval`（默认 0；>0 需 `run_command`）；TLS 证书加载失败/配置错误退出 **78**；`/ui` 重定向；启动日志带 scheme。
- 新增 `deploy/mirage-kernel.service`（替代删除的 `deploy/mihomo.service.example`），`deploy/mirage-panel.service` 更新为原生 HTTPS + 内置调度；`mirage-sync.service/.timer` 仅保留给 sync-only 安装；`deploy/panel.example.yaml` 增 `tls`/`auto_interval` 注释。
- `scripts/install.sh` 一条命令（`--panel --enable --init --url ... --mihomo-bin ... --geodata ... --mixed-port 7891 --controller-port 9091 --listen 0.0.0.0:8443 --tls-cert/--tls-key 或 --tls --admin-password ... --auto-interval 30m --no-tun`）：幂等、配置/用户备份、证书复用/自签/复制、密码经 stdin 哈希、健康检查、面板模式停用并移除旧 sync timer 与 nginx `mirage-dashboard`（旧 nginx 配置/证书不删），不触碰 `/home/Mirage`；`--uninstall` 保留配置/状态/内核。
- 生产迁移（2026-12-15 第二轮，已完成）：`/home/Mirage`（www + nginx + timer）→ 标准布局两服务。迁移实测修复：① 内核 unit 缺 `CAP_CHOWN` → `ExecStartPre` sync chown live 属组失败（退出 74）→ `3c439d8` 补齐能力；② 旧 `country.mmdb` 无效（MMDB invalid）→ 换有效 `Country.mmdb`（小写安装规范为大写）；③ E2E 适配 geodata 大小写与 `mihomo -t -d HOME_DIR`（`52c0fe5`）；④ `text/html` + base64 订阅（`7bd6ed4`）。第二次幂等重跑 install.sh（exit 0，保留 users/配置、重启 active 服务）确认运行 `3c439d8`。
- 旧 `/home/Mirage`（0.3.4-dev `ec5e061` + 回滚备份 `mirage-0.3.3.bak`）停用归档（目录/二进制/配置/证书/非 git MD 未删；旧 unit 在备份 tar）；旧初始密码文件 `/root/.mirage-panel-initial-password` 已在确认新口令登录后删除；迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz`（仓库外，0600）。

### UI/图表与布局

- 图表：`web/src/components/charts.tsx`（TimeChart：面积渐变/平滑/阈值/柱状/hover 十字线与 HTML tooltip/图例交互/响应式/空与加载态）、`Donut.tsx`、`Overview/Traffic` 接入、sparkline 对齐；语义色/分类色 token 在 `tokens.css`；参考与差异见 [kumo-reference.md](kumo-reference.md)。
- 布局：9 页 + 登录 + 顶栏对齐与间距、同步卡移动端换行、表格数字对齐、工具栏/卡片头统一；`style.css` 缩减 + `styles/polish.css`；深浅主题/4 强调色/移动端/英文保持。
- 截图：19 张重拍（浅色中文 10 含 login、深色 4、移动 3、英文 2；总览 1440×1420、登录 1440×1000、其余桌面 1440×1100、移动 390×844；mock + 合成数据；console 错误/横向溢出 0）；[screenshots/README.md](screenshots/README.md) 与 [kumo-reference.md](kumo-reference.md) 已更新。

### 真机验收（2026-12-15，本机参考；TUN 关闭）

- **真实内核 E2E**：`scripts/e2e-real.sh --url '<真实订阅>' --mihomo /home/Mirage/bin/mihomo --geodata <有效 Country.mmdb>`（临时目录，真实 mihomo v1.19.34，TUN 未启用）：**PASS=13 / FAIL=0**。覆盖 `mihomo -t`、`--no-reload` 首次写入、controller 就绪、完整同步 reloaded、state ok、幂等 no-op、面板不可达 69/75 且 live 不变、`--no-reload` 失败保留旧 live、恢复后 live 与候选一致、日志无 secret 泄露。
- **生产同步**：真实订阅 HTTP 200；6 节点（1 SS + 5 VLESS Reality）；`state.json` 首次 `reloaded`、当前 `last_result=no-op`、`proxy_count=6`、`http_status=200`、`controller=v1.19.34`、`validate_ok=true`、`reload_pending=false`、`last_error` 空；live 与 `last-good` sha 均 `22079a39…`（live 3612 字节）；live 6 proxies、`mihomo -t` 通过、controller `/proxies` 含 6 节点 + 分组 `PROXY`/`自动`。
- **延迟/代理**：6/6 节点 delay 通过，**102–192ms**（临时沙箱早期 346–1735ms 仅参考）；`curl -x http://127.0.0.1:7891 http://www.gstatic.com/generate_204` → **204，约 48ms**。
- **服务/端口**：`mirage-kernel` + `mirage-panel` active；`*:8443`（面板原生 HTTPS）、`127.0.0.1:7891`、`127.0.0.1:9091`；无 8081/6060、无 nginx、无 sync timer；journald 日志。
- **面板/API/浏览器**：`/healthz` 200（`0.3.4-dev`/`3c439d8`）；`/` 200；`/ui` 302 → `/`；未登录 `/api/v1/meta` 401；`POST /api/v1/auth/login` 200；`GET /api/v1/auth/session` 200；无 CSRF 写 403、带 CSRF `POST /api/v1/sync/run` 200（exit 0、no-op、约 901ms）；真实 Chromium（生产 HTTPS，自签）登录页 → admin 登录 → 9 tab 全部可切换；无 console error/exception（仅登录前预期 401）；无横向溢出；overview 2 个 uPlot canvas；页面内存约 52MB（非后端 RSS）。

### 2026-12-15 第一轮收尾（保留）

- 登录页回归（`parseSessionResponse` + 5 vitest）、Icon 工厂函数回归、TLS 证书诊断五类（过期/尚未生效/不受信任/主机名不匹配/其它无效，均 69 永久失败、URL 脱敏）、`Profile-Update-Interval` 落库、xray 标签测试与 CI、OpenAPI 全量（56 ops / 50 paths / 69 schemas）、`go mod tidy` 依赖整理、旧生产升级与清理、仓库截图 97→19 张、文档全量重写。详见 [design §16.19](design.md#1619-2026-12-15-收尾第一轮文档--清理--修复--验证) 与 [plan §12](plan.md#12-2026-12-15-第一轮收尾验证历史记录)。
- 历史事件：旧 3x-ui 上游证书过期（2026-12-14/15，退出 69、失败不炸线、live/last-good 不变）随旧布局归档；第二轮改用通用格式真实订阅后同步恢复正常。

## 验证摘要（2026-12-15 第二轮，最终树）

| 项 | 结果 | 说明 |
|---|---|---|
| 后端测试 | ✅ | `make check` 全绿；`go test -tags xray ./...`、`go test -race ./...` 全绿；`go vet -tags xray ./...`、xray 构建、linux/arm64 交叉构建通过；`gofmt -l` 为空；Go 测试函数 **425**（默认 412 / xray 423） |
| 前端 | ✅ | vitest **7 文件 33 passed**；`tsc --noEmit` 与 Vite 构建通过；`make web-check`：JS gzip **80.3KB**（≤120）、CSS gzip **13.9KB**（≤15） |
| 真实内核 E2E | ✅ | `scripts/e2e-real.sh`（真实订阅 6 节点 + 真实 mihomo v1.19.34，TUN 关闭）**PASS=13 / FAIL=0**；临时沙箱 6/6 延迟通过（早期 346–1735ms） |
| 生产迁移与验收 | ✅ | 标准布局两服务 active；原生 HTTPS 8443、mihomo 7891/9091；真实同步 `no-op`/6 节点、live=`last-good`（`22079a39…`）；6/6 延迟 **102–192ms**；代理 204≈48ms；9 tab/401/403/CSRF/登录/浏览器无错误；旧初始密码文件已删除 |
| 安装脚本 | ✅ | `bash -n`/`--help`；`MIRAGE_ROOT` 隔离场景 A/B/B2/B3/D/E/F/G/G2/H 全绿；生产首次迁移与幂等重跑（exit 0）通过 |
| 性能/预算 | ✅/⏳ | JS/CSS 在预算内；浏览器 JS 堆：500 连接 ≈4.8/4.3MiB、24 连接 3.4–4.4MiB（≤25MB@500）；perf 5000/10s 本轮未重跑（沿用第一轮数据）；@5000 与 24h soak ⏳ |
| 发布产物验证构建 | ✅ | 在最终代码 HEAD `3c439d8` 上 `make release RELVER=0.3.0` 产出 4 二进制（linux/amd64+arm64 × 普通/xray，version `0.3.0`，commit `3c439d8`）+ `SHA256SUMS`；`dist/` 清理不入库；**最终 tag 提交上重建** |
| 文档/截图 | ✅ | README/AGENTS/CHANGELOG/design/plan/ops/runtime/panel-ui/panel-parity/perf/optimization/security-totp/发布文档更新；19 张截图 + 索引 + kumo-reference；链接/围栏/旧截图/敏感信息自检 |

- 生产资源：面板/页面内存约 52MB（浏览器侧观测；非后端 RSS 口径）；mihomo 内核内存不计入面板后端预算；旧布局面板 RSS 约 14.8MB 为第一轮记录。
- 未执行项保持 ⏳：`v0.3.0` tag/Release、24h soak、Debian 12 arm64 VPS 真机验收、TUN 真机、浏览器 JS 堆@5000、Xray 真机、新布局回滚演练。

## 升级方式

### 标准布局（当前生产；推荐）

- 升级前：保留旧二进制副本（如 `/opt/mirage/mirage-<旧版本>.bak`）与配置备份；**重跑 `install.sh` 会按本次参数重建 `panel.yaml`**，务必带齐当前生产参数（`--listen 0.0.0.0:8443` + `--tls` 或 `--tls-cert/--tls-key`、`--auto-interval 30m`、`--no-tun`、`--mixed-port 7891 --controller-port 9091`）；不带 TLS 参数会回退为 loopback 明文 HTTP。完整步骤与回滚见 [ops-runbook.md §4](ops-runbook.md#4-升级与回滚)。

```bash
cd /code/tools/Mirage
make web-build && make build VERSION=0.3.4-dev     # 或使用 dist/mirage-linux-amd64（arm64 用 -arm64）
sudo scripts/install.sh --panel --enable --listen 0.0.0.0:8443 --tls \
  --auto-interval 30m --no-tun --mixed-port 7891 --controller-port 9091
# 追加 --mihomo-bin /path/to/mihomo [--geodata /path/to/Country.mmdb] 可同时升级内核/geodata
systemctl is-active mirage-kernel mirage-panel
curl -sk https://127.0.0.1:8443/healthz; echo
```

- 仅从发布产物升级：`sudo install -m 0755 /tmp/mirage-linux-amd64 /opt/mirage/.mirage.new && sudo mv -f /opt/mirage/.mirage.new /opt/mirage/mirage && sudo systemctl restart mirage-kernel mirage-panel`（不要用 `cp` 覆盖运行中的二进制，会 ETXTBSY）。
- 首次从旧 `/home/Mirage` 迁移（2026-12-15 已完成）：见 [ops-runbook.md §4.2](ops-runbook.md#42-2026-12-15-第二轮迁移记录home-mirage--标准布局)（迁移前备份、创建 `mihomo` 组、复用旧证书、旧 unit 清理、验证与回滚）；旧布局不再作为当前升级路径。
- 配置兼容：`panel.yaml` 新增 `tls`/`sync.auto_interval` 为可选；`sync.*`/`profiles.*` 等既有字段行为不变；`sources.yaml` 新增 `source.nodes`（可选）、`source.url` 支持节点 URI；旧 Clash 订阅配置无需迁移。
- 标准安装的 `mirage-kernel` 已含 `CAP_CHOWN`（`3c439d8`）；如自定义 unit，请保留 `CAP_CHOWN` 以免 `ExecStartPre` chown live 属组失败（退出 74）。

### sync-only 安装

`sudo scripts/install.sh --init --url '<订阅URL或节点URI>' --mihomo-bin /path/to/mihomo --enable` 安装 `mirage-sync.service/.timer`；内核可另装 `deploy/mirage-kernel.service` 或外部管理；升级时替换 `/opt/mirage/mirage` 并重启 timer/service。

## 回滚

- **新布局二进制/配置回滚**：升级前保留的 `/opt/mirage/mirage-<ver>.bak` 用 `install` + `mv` 原子替换回 `/opt/mirage/mirage` → `systemctl restart mirage-kernel mirage-panel`；验证 `/healthz` 版本/commit、服务、代理、面板。配置回滚：`panel.yaml.pre-upgrade-*` 或备份；live 回滚：`mirage rollback --dir /etc/mirage --config /etc/mihomo/config.yaml --state-dir /var/lib/mirage --mihomo /usr/local/bin/mihomo` 或面板「配置 → 恢复」；订阅档案用设置页导入备份。详见 [ops-runbook.md §4.3](ops-runbook.md#43-回滚)。
- **回滚到旧 `/home/Mirage` 布局（历史路径；谨慎）**：停用新两服务 → 从迁移前备份 `/root/mirage-prod-backup-20261215.tar.gz` 解包旧 units/配置/live/nginx/TLS → `systemctl daemon-reload` → 启用旧 `mirage-kernel`/`mirage-panel`/`mirage-sync.timer`/`mirage-dashboard`；旧 `/home/Mirage/bin/mirage`（`ec5e061`）与 `state/` 保留在归档中；旧备份 tar 不含 `/home/Mirage/bin`、`state/`、`panel-history/`、`panel-profiles/`（这些仍在归档目录）。完整步骤与注意事项见 [ops-runbook.md §4.3 B](ops-runbook.md#43-回滚)。
- **兼容性**：状态/档案/审计无 schema 迁移；同版本回滚只换二进制/配置并重启。2026-12-14 旧布局曾演练 0.3.2-dev ↔ 0.3.3-dev；2026-12-15 第二轮迁移后新布局未再次演练回滚（需用户确认后执行）。
- 详细步骤与故障处理见 [ops-runbook.md](ops-runbook.md)。

## 已知限制

- **待目标环境验证（⏳，未完成，不得视为已通过）**：24h soak（`scripts/perf.sh --connections 5000 --soak 86400`）、Debian 12 arm64 VPS 真机验收（安装/重启/内置调度/POC-4 TUN/POC-5）、TUN 真机路径、浏览器 JS 堆@5000 复测（预算 25MB@500；历史 5.2MiB@5000 仅参考）。本机参考验收（Debian 13 amd64，TUN 关闭）已完成，不等同上述项。
- **真实订阅**：本轮样本为 base64 URI（1 SS + 5 VLESS Reality，6 节点），无 `Subscription-Userinfo` 头（用量条不展示；`interval_hours` 缺省 12h 仅面板档案元数据，sync 仍固定 30m）；真实凭据仅存生产 0600 配置，不入库/文档/截图/测试。
- **格式边界**：`source.url` 仅单个节点 URI（多节点用 `source.nodes`/URI 列表订阅）；不支持 base64(Clash YAML)；vless xhttp/kcp、vmess kcp/quic 等传输报错；hysteria2 端口跳跃（`ports`/`mport`）等未知参数警告并忽略；TUIC 需 uuid:password；节点自身 `allowInsecure` 有中间人风险且不改变订阅拉取校验。
- **Xray**：本机/生产未安装 xray-core（生产 `core.kind=mihomo`），Xray 能力仅在 Xray-core v26.11.9 沙盒验证；`xray` build tag 构建/单测已进 CI。Xray 模式无连接/代理/规则/日志能力（501），DNS 查询 501；`XrayStore` 未实现 `SetOnStage`；`mirage-xray` 变体是否单独发布待确认。
- **部署/认证**：单管理员 + 可选 TOTP（当前生产 off）；多用户/只读角色待确认；`auth.enabled=true` 缺 `auth.file` 启动失败（78）；TLS+auth 强制 `cookie_secure=true`；未启用鉴权时 `/api/v1/auth/*` 不挂载；`/sub/{token}` 无鉴权（token 即凭据）、`/healthz` 免鉴权仅版本/时间；生产未启用 pprof（6060 不监听）；TUN 默认关闭（`--no-tun`）。
- **审计/备份**：单机轻量实现（内存 200 条 + `actions.jsonl`），无自动轮转/远程汇聚；`detail` ≤200、`target` ≤120；需人工归档；迁移前备份 tar 与旧 `/home/Mirage` 归档按密钥保管、处置待用户决定。
- **其它**：全局节点导出不提供一键回灌；`Profile-Update-Interval` 自适应调度未实现；节点自动分组、live 结构化表单未实现；新布局未保留旧二进制回滚备份（升级前自留）；旧 `/home/Mirage` 归档/非 git 文档未修改。
- **发布状态**：最新正式 tag 仍为 `v0.2.2`；`v0.3.0` tag 与 GitHub Release 待用户确认后创建（本机无 `gh`/token，Release 通过网页上传 4 二进制 + `SHA256SUMS`）；打 tag 后禁止改写历史。

## 完整变更

见 [CHANGELOG.md](../CHANGELOG.md)（`[Unreleased]` 第二轮、第一轮收尾、`[0.3.0]`、`[0.2.2]` 等小节）。

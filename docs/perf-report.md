# Mirage 面板性能与内存报告（P7 历史基准 + 2026-12-15 第一/二轮验证）

> 状态：**当前**（2026-12-15 第二轮收口）。预算门禁与实测数据同时覆盖前端体积/浏览器 JS 堆与后端 RSS/延迟；**未执行项保持 ⏳**。
> 相关：[design §16.4/§16.11/§16.20](design.md)、[ops-runbook](ops-runbook.md)、[AGENTS §5](../AGENTS.md)。环境与数据均来自本机（Debian 13 amd64）；生产为 linux/amd64。

## 1. 最新结论与预算对照（2026-12-15）

| 指标 | 预算/上限 | 2026-12-15 第二轮结果 | 状态 |
|---|---|---|---|
| 首屏 JS gzip | ≤120KB | **80.3KB**（第一轮 75.0KB） | ✅（余量约 40KB） |
| 首屏 CSS gzip | ≤15KB | **13.9KB**（第一轮 12.6KB） | ✅（余量约 1.1KB，新增样式须先跑 `make web-check`） |
| 浏览器 JS 堆 @500 连接 | ≤25MB | **≈4.8MiB（总览）/ ≈4.3MiB（连接页）**（mock 500 连接；连接页虚拟列表仅渲染 19 行） | ✅ |
| 浏览器 JS 堆 @24 连接（截图演示数据） | 参考 | **3.4–4.4MiB**（第一轮 2.4–4.2MiB） | ✅ 参考 |
| 浏览器 JS 堆 @5000 连接 | ≤25MB@500（5k 复测沿用同口径） | 未复测；历史 2026-12-14 约 5.2MiB@5000 仅参考 | ⏳ 待目标机 |
| 后端 RSS @5k 连接 | ≤80MB | 第一轮 2026-12-15：基线 25.3MB / 负载 23.6MB（波动）；**第二轮未重跑** | ✅（第一轮数据） |
| 后端连接接口延迟（5k/10s mock） | 参考 | 第一轮：connections p50 6.58ms / p95 9.77ms；overview p50 1.45ms / p95 2.29ms；filtered p50 3.90ms；**第二轮未重跑** | ✅（第一轮数据） |
| 空闲 CPU | ≤1% | 24h soak 未跑（10s 压测 CPU 8.2% 为负载期） | ⏳ |
| 24h 内存漂移 | +5% 内 | 未跑（120–300s 历史采样无泄漏迹象） | ⏳ |
| 生产面板/页面内存 | 观测 | 生产 Chromium 页面内存约 52MB（浏览器侧，非面板后端 RSS；旧布局第一轮面板 RSS ≈14.8MB 为历史） | 参考 |

> 预算口径：面板后端 RSS 不含 mihomo 内核自身内存（生产 mihomo 约 109MB 属内核进程；第二轮未单独重测）。任何一项超预算：先优化，不得直接放宽阈值。**本轮 perf 5000/10s 未重跑，沿用第一轮数据并明确标注；24h soak、@5000 浏览器堆仍 ⏳。**

## 2. 环境与方法

### 2.1 环境

- 开发/验收机：Debian 13 amd64（kernel 6.12，6 vCPU / i7-12700H），Go 1.24.4，Node v24 / npm 11；Chromium（CDP，截图与浏览器堆）。
- 2026-12-15 第二轮：真实 mihomo v1.19.34 + 真实订阅（base64 URI，6 节点）用于真机验收；压测/浏览器堆使用 **mock 内核**（`mirage serve --mock-core --mock-connections N`），不触碰生产。
- 生产：标准布局（`/opt/mirage`）、两服务（`mirage-kernel` + `mirage-panel`）、原生 HTTPS 8443、`--no-tun`。

### 2.2 方法

- 首屏体积：`make web-check`（tsc + Vite build + `web/scripts/check-budgets.mjs`，gzip 计量）。
- 浏览器 JS 堆：Chromium CDP `Runtime.getHeapUsage`（`scripts/ui-shots.mjs` 采集时记录每页堆；500 连接实例单独采集总览/连接页）。
- 后端压测：`scripts/perf.sh`（mock 内核、临时实例、自带 `--pprof`；10 SSE + 约 10rps REST；5000 连接 / 10s）。
- 真实内核 E2E：`scripts/e2e-real.sh`（手动、临时目录、真实 mihomo、TUN 关闭、不进 CI）。
- 真机验收：`scripts/e2e-real.sh` + 生产服务/端口/API/浏览器/延迟/代理实际测量（详见 [plan §13](plan.md#13-2026-12-15-第二轮通用订阅格式--简化部署--ui-与图表--真机验收) 与 [design §16.20](design.md#1620-2026-12-15-第二轮通用订阅格式--简化部署--ui-与图表优化--真机验收本机参考)）。

## 3. P7 历史基准（2026-12-14，保留）

- 服务端微基准（5k 连接、10 迭代）：`BenchmarkListConnections5000` 5.37ms/5.51MB；`BenchmarkListConnections5000Filtered` 3.61ms/4.20MB；`BenchmarkOverview5000` 0.97ms/1.80MB；`BenchmarkEncodeConnections5000` 3.92ms/2.45MB。
- 端到端（10 SSE + 约 10rps REST）：500 连接 connections p50/p95 0.86/1.22ms、overview 0.28/0.50ms、RSS 16.4MB、CPU 2.0%；5000 连接 p50/p95 6.09/8.71ms、overview 1.58/2.77ms、RSS 22.7–38.6MB、CPU 8.4%。
- 历史发现并修复的 `connections` SSE 通道放大：5k 连接快照约 1.78MB 原由每个订阅者各自 `json.Marshal`（10 客户端 RSS 峰值 99–114MB）；改为发布端单次序列化、订阅者共享字节、缓冲降为 1、分块写响应后 RSS 稳定在 23–39MB；协议不变（`{"connections":[...]}`）。
- 短时 soak（120–300s）：RSS 不单调增长、goroutine 回落至 15、inuse heap ≈3.6–4.1MB；24h soak 仍待目标机。

## 4. 2026-12-15 第一轮验证（历史数据，保留）

### 4.1 端到端压测（5k 连接 + 10 SSE，10s；mock）

| 指标 | 结果 |
|---|---|
| connections | p50 **6.58ms** / p95 **9.77ms**（body 1.78MB） |
| overview | p50 **1.45ms** / p95 **2.29ms** |
| filtered | p50 **3.90ms** |
| RSS | 基线 25.3MB / 负载 23.6MB（波动） |
| goroutine | 15 |
| CPU | 8.2%（10s） |

### 4.2 构建体积与测试（第一轮）

- `make web-check`：JS gzip 75.0KB / CSS gzip 12.6KB；vitest 7 文件 33 passed。
- 2026-12-15 第二轮重测：JS 80.3KB / CSS 13.9KB（Kumo 图表与布局后）；vitest 仍 7 文件 33 passed；Go 测试函数 425（默认 412 / xray 423）。

### 4.3 浏览器 JS 堆（第一轮）

- 演示数据 24 连接：约 2.4–4.2MiB（截图采集）。
- 历史 2026-12-14：2.4MiB@500、5.2MiB@5000（开发机实测，仅参考）。

## 5. 2026-12-15 第二轮验证

### 5.1 图表/布局重做后的构建与堆

- `make web-check`：JS gzip **80.3KB**（≤120KB）、CSS gzip **13.9KB**（≤15KB）；`tsc --noEmit`、Vite 构建通过；vitest 7 文件 33 passed。
- 截图集（19 张，mock + 合成数据）：24 连接演示数据下每页 JS 堆 **3.4–4.4MiB**；`SHOT_STRICT=1` 下 console 错误/警告 0、横向溢出 0（采集命令与明细见 [screenshots/README.md](screenshots/README.md)）。
- **500 连接浏览器堆**（另起 `--mock-connections 500` 实例，CDP `Runtime.getHeapUsage`）：总览 **4800 KiB（≈4.7MiB，实测报告写 ≈4.8MiB）**、连接页 **4453 KiB（≈4.3MiB）**；连接页虚拟列表仅渲染 **19 行**（数据 500 条）、无横向溢出；低于 25MB 预算。**@5000 复测仍待目标机。**
- 生产 Chromium 浏览器（真实 HTTPS、9 tab）页面内存约 52MB（页面侧观测，包含浏览器运行开销；非面板后端 RSS 口径）。

### 5.2 真实订阅/内核/代理（本机真机验收，非 mock）

- 真实订阅（base64 URI：1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34（TUN 关闭）：E2E **PASS=13 / FAIL=0**；生产 6/6 节点 delay **102–192ms**（临时沙箱早期 346–1735ms 仅参考）；代理 `generate_204` **204，约 48ms**；真实同步 `last_result=no-op`（首次 `reloaded`）、live=`last-good`（`22079a39…`，3612 字节）。
- 注意：以上为**功能/延迟验收**数据，不替代 5000 连接压测与 24h soak；本轮未重跑 `scripts/perf.sh --connections 5000 --duration 10`，第 4.1 节数据仍为最新 5k 压测基线。

### 5.3 未执行/待回填（⏳）

- 24h soak：`scripts/perf.sh --connections 5000 --soak 86400`（目标机 mock；回填本报告与发布清单）。
- 浏览器 JS 堆@5000：目标机 Chrome CDP `Runtime.getHeapUsage`。
- 第二轮 5000 连接/10s perf 复测（如需要，运行后更新 §1/§4.1 并注明环境）。
- 生产后端 RSS 在第二轮新布局下的独立复测（当前仅有页面内存约 52MB 观测与第一轮旧布局面板 RSS ≈14.8MB 历史）。

## 6. 已知限制与后续

- 预算余量：CSS 13.9KB / 15KB（约 1.1KB 余量）、JS 80.3KB / 120KB；新增样式/图表前先跑 `make web-check`，不得放宽阈值。
- 浏览器 JS 堆预算口径以 @500 连接（≤25MB）为门禁；@5000 复测仍待目标机；历史 5.2MiB@5000 仅参考。
- 24h soak 与空闲 CPU ≤1% 未验证；短时采样无泄漏迹象不能替代 24h 结论。
- 本轮真机验收使用真实订阅/真实内核（非 mock），但连接规模为 6 节点；大规模连接性能仍以 mock 压测 + 目标机复测为准。
- 生产 mihomo 内核自身内存（约 109MB，历史观测）不计入面板后端 RSS 预算。

## 7. 复现

```bash
# 构建与测试（2026-12-15 第二轮最终树）
make check && go test -tags xray ./... -count=1 && go test -race ./... -count=1
cd web && npm test && cd .. && make web-check          # JS 80.3KB / CSS 13.9KB
go test ./internal/panel/server -run '^$' -bench . -benchmem   # P7 微基准（历史数据）

# 5000 连接压测（mock；本轮未重跑，第一轮记录值见 §4.1）
make perf                                              # = scripts/perf.sh --connections 5000 --duration 10
bash scripts/perf.sh --connections 5000 --soak 300     # 短时 soak（历史方法）
bash scripts/perf.sh --connections 5000 --soak 86400   # 24h soak（目标机，待回填 ⏳）

# 真实内核 E2E（手动、不进 CI；真实订阅凭据不入库）
sudo scripts/e2e-real.sh --url '<订阅URL或节点URI>' --mihomo /usr/local/bin/mihomo --geodata /etc/mihomo/Country.mmdb

# 截图与浏览器堆（需 Chromium --remote-debugging-port=9333；mock 500 连接另起实例）
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
# 500 连接：./mirage serve --mock-core --mock-connections 500 --listen 127.0.0.1:18101；CDP Runtime.getHeapUsage
```

- 数据记录：2026-12-15 第一轮压测/构建/堆数据 + 第二轮构建/截图/堆与真机验收；历史 P7 数据保留作对比。未执行项在 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md) 中保持 ⏳。

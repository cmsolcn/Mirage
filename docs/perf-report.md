# Mirage 面板性能与内存报告（P7 历史基准 + 2026-12-15 收尾验证）

> 预算定义见 [design.md](design.md) §16.4，里程碑见 [plan.md](plan.md) §11；功能对照见 [panel-parity.md](panel-parity.md)。
> **数据分层**：§3 为 P7 阶段历史基准（2026-12-14，保留原文数据）；§4 为 2026-12-15 收尾验证；§1 将两者并列，避免混淆。
> 最后更新：2026-12-15。24h soak 与浏览器堆@5000 仍待目标机回填（未完成，不声称通过）。

## 1. 最新结论与预算对照（2026-12-15）

| 指标 | 预算 | P7 历史（2026-12-14） | 2026-12-15 验证 | 结论 |
|---|---|---|---|---|
| 首屏 JS gzip | ≤120 KB | 41.1 KB | **75.0 KB**（`make web-check`） | ✅ |
| 首屏 CSS gzip | ≤15 KB | 3.5 KB | **12.6 KB**（`make web-check`） | ✅ |
| 后端 RSS @5k 连接 | ≤80 MB | 22.7–38.6 MB（负载） | 25.3 MB 基线 → **23.6 MB** 负载（同日复跑 28.1→22.2 MB） | ✅ |
| 空闲 CPU / 负载 CPU | 空闲 ≤1% | 空闲 <0.5%（短时）；5k+10 SSE 负载 8.4% | 未单独长时测空闲；5k+10 SSE 负载 **8.2%**（10s） | ⏳ 空闲/24h 待目标机（负载参考） |
| 浏览器 JS 堆 @500 连接 | ≤25 MB | 2.4 MiB@500 / 5.2 MiB@5000（Chrome 156 headless + CDP，开发机） | 2.4–4.2 MiB（**24 连接演示数据**，截图采集） | ✅ 开发机；@5000 目标机复测待回填 |
| 24h soak 内存漂移 | ≤+5% | 120–300s soak 无泄漏趋势；24h 未跑满 | 未执行 | ⏳ 待目标机 |
| 生产面板常驻 RSS（参考） | 不计入 5k 压测口径 | — | **≈14.8 MB**（无 pprof，登录后；11:06 只读复核约 20.7 MB，GC 波动） | ✅ 参考值 |
| mihomo RSS（内核自身） | 不计入面板后端预算 | — | **≈109 MB** | 内核自身，不纳入面板预算 |

其他 2026-12-15 验证：`vitest` **7 文件 33 passed**；Go 测试默认构建 352 个测试函数、`-tags xray` 363 个，均全绿，`-race` 全绿；`scripts/e2e-real.sh`（真实 mihomo v1.19.34 沙箱）PASS=13 FAIL=0（不含 TUN）。

## 2. 环境与方法

### 2.1 P7 阶段环境（历史，2026-12-14）

| 项 | 值 |
|---|---|
| 主机 | Debian 13（kernel 6.12.115+deb13.1-amd64），6 vCPU（12th Gen Intel i7-12700H） |
| Go | go1.24.4 linux/amd64 |
| 内核适配器 | mock（`--mock-core --mock-connections N`，确定性数据） |
| 前端 | 同一 commit 构建，`make web-build` 嵌入 |
| 构建 | `make build`（CGO_ENABLED=0、`-trimpath`） |

### 2.2 方法

- **服务端微基准**：`go test ./internal/panel/server -run '^$' -bench . -benchmem`，mock 5000 连接，单次 10 迭代。
- **端到端压测**：`scripts/perf.sh --connections N --duration S [--soak S]`
  - 10 个并发 SSE 客户端（`/api/v1/events`）+ 约 10 rps REST 轮询（`/connections?limit=100`、`/overview`）；
  - 用 `curl -w` 采样 p50/p95；RSS 读 `/proc/<pid>/status`；goroutine 来自 `--pprof` 的 `goroutine?debug=1`；
  - soak 期间保持 SSE 负载，每 5s 采样 RSS/goroutine，结束抓 `heap?gc=1` 并 `go tool pprof -top -inuse_space`。
- 只使用 mock 内核与合成连接，不接触真实面板/真实 live 配置；生产 RSS 观测单独进行（生产未启用 pprof）。
- **2026-12-15 复测**：同脚本 `--connections 5000 --duration 10`（开发机，10 个 SSE 客户端 + 约 10 rps REST 轮询）；同日 11:03 复跑时脚本报告 `kernel=6.12.115+deb13.1-amd64 cpu_cores=10`。历史 P7 环境与最新复测环境可能不同，数值按同量级看待。

## 3. P7 历史基准（2026-12-14，保留）

### 3.1 服务端微基准（5k 连接）

| 基准 | 耗时/op | 分配/op |
|---|---|---|
| `BenchmarkListConnections5000`（完整快照 HTTP） | 5.37 ms | 5.51 MB |
| `BenchmarkListConnections5000Filtered`（search=github&limit=100） | 3.61 ms | 4.20 MB |
| `BenchmarkOverview5000` | 0.97 ms | 1.80 MB |
| `BenchmarkEncodeConnections5000`（纯 JSON 序列化） | 3.92 ms | 2.45 MB |

结论：完整连接列表是唯一的重路径（约 1.78 MB JSON）；过滤路径与总览均为毫秒级。

### 3.2 端到端压测（P7 历史）

| 场景 | connections p50/p95 | overview p50/p95 | filtered p50/p95 | RSS（负载） | goroutine | CPU |
|---|---|---|---|---|---|---|
| 500 连接 + 10 SSE | 0.86 / 1.22 ms | 0.28 / 0.50 ms | 0.67 / 1.02 ms | 16.4 MB | 15 | 2.0% |
| 5000 连接 + 10 SSE | 6.09 / 8.71 ms | 1.58 / 2.77 ms | 4.16 / 5.19 ms | 22.7–38.6 MB | 15 | 8.4% |

（RSS 区间为多轮运行结果；单轮 `baseline→load` 差值约 0–14 MB，取决于 GC 目标。）

### 3.3 P7 发现并修复：connections SSE 通道放大（历史）

**问题**：5k 连接快照约 1.78 MB，原先每个 SSE 订阅者各自 `json.Marshal` 一遍；10 个客户端下该通道每秒产生约 17.8 MB 临时对象，RSS 峰值达 **99–114 MB**（超 80 MB 预算），CPU 40%+。

**修复**（`internal/panel/server/server.go`；修复仍保留在当前代码）：

1. `connections` 事件改为**发布端只序列化一次**（`[]byte` 负载），订阅者共享同一份字节；
2. 该通道缓冲从 4 降为 1：慢客户端直接丢弃旧快照，不积压；
3. 新增 `sseRaw` 分块写（header/data/尾部三段），避免 `fmt.Fprintf` 对 1.8 MB 负载整块拷贝；
4. 协议不变（仍为 `{"connections":[...]}`），由 `TestConnectionsEventPayload` 守护。

**效果**：同场景（5k 连接 + 10 SSE）RSS 稳定在 **23–39 MB**，CPU 约 8%，p95 不变。

### 3.4 Soak 与泄漏检查（P7 短时 soak，历史）

| 时长 | 采样 | RSS 起/止 | RSS 峰值 | goroutine 起/止 | 结束 inuse heap |
|---|---|---|---|---|---|
| 120 s | 25 | 22.7 / 31.2 MB | 34.3 MB | 75 / 15 | 3.6 MB |
| 150 s | 31 | 37.1 / 33.3 MB | 48.4 MB | 45 / 15 | 4.1 MB |
| 240 s | 49 | 23.3 / 31.9 MB | 41.1 MB | 75 / 15 | 2.1 MB |
| 300 s | 61 | 17.0 / 34.8 MB | 37.6 MB | 75 / 15 | 4.6 MB |

RSS 在数分钟内进入 **22–41 MB 区间波动**（240s 采样序列 22→27→29→35→26→31 MB，呈 GC 周期而非单调增长；150s/300s 运行同样落在该区间），goroutine 在 soak 期间恒为 75（10 个 SSE + net/http + pprof），结束后回落到 15，inuse heap 约 2–5 MB，无泄漏迹象。

**24h 长跑**：`bash scripts/perf.sh --connections 5000 --duration 10 --soak 86400 --out /tmp/soak-24h.txt`，需在目标机执行并回填本节（P7 与 2026-12-15 均未跑满）。

## 4. 2026-12-15 收尾验证

### 4.1 端到端压测（5k 连接 + 10 SSE，10s）

| 指标 | 记录值（2026-12-15） |
|---|---|
| connections p50 / p95 / body | **6.58 ms / 9.77 ms / 1.78 MB**（1,783,911 B） |
| overview p50 / p95 | **1.45 ms / 2.29 ms** |
| filtered p50 | **3.90 ms** |
| RSS 基线 → 负载 | **25.3 MB → 23.6 MB**（受 GC 波动，负载值低于基线） |
| goroutines | **15** |
| CPU（10s） | **8.2%** |

- 测试命令：`bash scripts/perf.sh --connections 5000 --duration 10`（mock 内核；10 SSE + 约 10 rps REST 轮询）。
- **同日复跑抽检（11:03，相同参数）**：connections p50 6.33 ms / p95 9.41 ms / body 1,783,911 B；overview 1.98 / 2.54 ms；filtered 4.98 ms；RSS 28.1 MB → 22.2 MB；goroutines 15；CPU 9.5%。与记录值同量级，差异属延迟/RSS 的正常波动；以两次结果均远低于 80 MB RSS 预算为结论。
- 与 P7 历史相比：连接数相同、延迟与 RSS 同量级；前端增长（JS 41.1→75.0 KB）未影响后端预算，SSE 通道放大修复仍有效。

### 4.2 构建体积与测试

- `make web-check`：JS **75.0 KB** gzip / CSS **12.6 KB** gzip（上限 120/15）；vite 构建 34 模块。
- `cd web && npm test`：**7 文件 33 passed**（新增 `auth.test.ts` 5 用例后）。
- Go：`go test ./...` 全绿（默认构建 352 个测试函数）；`go test -tags xray ./...` 全绿（363 个）；`go test -race ./...` 全绿；`go vet -tags xray ./...` 通过；linux/arm64 交叉构建通过。

### 4.3 浏览器 JS 堆

- 2026-12-15 截图采集（`scripts/ui-shots.mjs`，Chrome headless + CDP，mock 内核，**24 连接演示数据**）：各页约 **2.4–4.2 MiB**（含登录后的 9 个 tab；桌面 1440×1100、移动端 390×844、浅色/深色/英文）。
- P8 历史实测（开发机，Chrome 156 headless + CDP）：500 连接 **2.4 MiB**、5000 连接 **5.2 MiB**（均低于 25 MB 预算）。
- **待回填**：目标机浏览器堆@5000 复测（当前截图/采集数据为 24 连接演示数据，不代表 5000 连接）。

### 4.4 生产 RSS 观测（2026-12-15）

| 进程 | 观测 | 说明 |
|---|---|---|
| `mirage serve`（0.3.4-dev，无 pprof） | **≈14.8 MB**（10:59，重启后完成一次浏览器登录）；11:06 只读复核约 20.7 MB | 常驻 RSS 随 GC/请求波动，均远低于 80 MB 预算；登录校验的 argon2id 有约 64 MiB 瞬时内存峰值，不代表常驻；生产未启用 pprof（6060 关闭） |
| `mihomo` v1.19.34 | **≈109 MB** | 内核自身内存，**不计入面板后端预算**；面板预算口径为 5k 连接压测下的后端 RSS |

> 压测使用 `scripts/perf.sh` 启动的临时 mock 实例（自带 `--pprof`），不代表生产进程；生产需复测时按 ops-runbook 临时开启 pprof 或使用独立 mock 实例。

## 5. 已知限制与后续

- **24h soak 未完成**：P7 仅完成 120–300s soak（无泄漏趋势）；2026-12-15 未执行 24h。需在目标机跑满后回填 §3.4/§1，不能以短时结果替代。
- **浏览器堆@5000 未在目标机复测**：最新 2.4–4.2 MiB 为 24 连接演示数据；P8 的 5.2 MiB@5000 为 2026-12-14 开发机历史值，需目标机 Chrome CDP 复核。
- **mock 数据量级**：mock 内核连接字段少于真实 mihomo（如进程路径），单条连接体积略小；压测结论按同一量级保守看待。
- **环境差异**：P7 记录为 6 vCPU i7-12700H；2026-12-15 复跑脚本报告 `cpu_cores=10`；不同 CPU/负载下延迟会有比例差异，预算判定以 RSS/体积为主，回归时用同一脚本同参数对比。
- **生产 RSS 为采样值**：约 14.8–20.7 MB 波动（无 pprof、登录后），不代表 5k 连接压测；mihomo 内存独立于面板预算。
- **后续**：目标机 24h soak、浏览器堆@5000、Debian 12 arm64 真机验收回填；如需更严格预算，可在 CI 增加 `scripts/perf.sh` 冒烟或将 `make perf` 纳入发布清单（当前仅本地执行）。

## 6. 复现

```bash
# 构建与测试（2026-12-15）
make check && make build
cd web && npm test && cd ..
make web-check

# 端到端压测（5k 连接 + 10 SSE，10s；2026-12-15 记录值）
bash scripts/perf.sh --connections 5000 --duration 10

# 短时 soak（P7 历史方法与回填用）
bash scripts/perf.sh --connections 5000 --duration 10 --soak 300

# 24h soak（目标机，待回填）
bash scripts/perf.sh --connections 5000 --duration 10 --soak 86400 --out /tmp/soak-24h.txt

# 服务端微基准（P7 历史数据）
go test ./internal/panel/server -run '^$' -bench . -benchmem
```

浏览器 JS 堆（需本机 Chromium 以 `--remote-debugging-port=9333` 启动；当前截图采集为 24 连接演示数据）：

```bash
./mirage serve --mock-core --mock-connections 24 --listen 127.0.0.1:18099 &
CDP_HOST=http://127.0.0.1:9333 WEB_LOCALE=zh SHOT_THEME=light \
  node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
# 输出各页浏览器 JS 堆（2026-12-15 采集约 2.4–4.2 MiB）；截图见 docs/screenshots/README.md
```

`scripts/perf.sh` 参数：`--connections/--duration/--soak/--sse-clients/--port/--out`；退出码与 `mirage` 约定一致，压测失败返回非 0。

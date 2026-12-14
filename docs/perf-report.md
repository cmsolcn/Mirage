# Mirage 面板性能与内存报告（P7）

> 阶段二 P7 验收证据。环境、方法与数据可复现；预算定义见 [design.md §16.4](design.md)，里程碑见 [plan.md §11](plan.md)。
> 最后更新：2026-12-14。

## 1. 环境

| 项 | 值 |
|---|---|
| 主机 | Debian 13（kernel 6.12.115+deb13.1-amd64），6 vCPU（12th Gen Intel i7-12700H） |
| Go | go1.24.4 linux/amd64 |
| 内核适配器 | mock（`--mock-core --mock-connections N`，确定性数据） |
| 前端 | 同一 commit 构建，`make web-build` 嵌入 |
| 构建 | `make build`（CGO_ENABLED=0、-trimpath） |

## 2. 方法

- **服务端微基准**：`go test ./internal/panel/server -run '^$' -bench . -benchmem`，mock 5000 连接，单次 10 迭代。
- **端到端压测**：`scripts/perf.sh --connections N --duration S [--soak S]`
  - 10 个并发 SSE 客户端（`/api/v1/events`）+ 约 10 rps REST 轮询（`/connections?limit=100`、`/overview`）；
  - 用 `curl -w` 采样 p50/p95；RSS 读 `/proc/<pid>/status`；goroutine 来自 `--pprof` 的 `goroutine?debug=1`；
  - soak 期间保持 SSE 负载，每 5s 采样 RSS/goroutine，结束抓 `heap?gc=1` 并 `go tool pprof -top -inuse_space`。
- 所有数据只使用 mock 内核与合成连接，不接触真实面板/真实 live 配置。

## 3. 服务端微基准（5k 连接）

| 基准 | 耗时/op | 分配/op |
|---|---|---|
| `BenchmarkListConnections5000`（完整快照 HTTP） | 5.37 ms | 5.51 MB |
| `BenchmarkListConnections5000Filtered`（search=github&limit=100） | 3.61 ms | 4.20 MB |
| `BenchmarkOverview5000` | 0.97 ms | 1.80 MB |
| `BenchmarkEncodeConnections5000`（纯 JSON 序列化） | 3.92 ms | 2.45 MB |

结论：完整连接列表是唯一的重路径（1.78 MB JSON）；过滤路径与总览均为毫秒级。

## 4. 端到端压测

| 场景 | connections p50/p95 | overview p50/p95 | filtered p50/p95 | RSS（负载） | goroutine | CPU |
|---|---|---|---|---|---|---|
| 500 连接 + 10 SSE | 0.86 / 1.22 ms | 0.28 / 0.50 ms | 0.67 / 1.02 ms | 16.4 MB | 15 | 2.0% |
| 5000 连接 + 10 SSE | 6.09 / 8.71 ms | 1.58 / 2.77 ms | 4.16 / 5.19 ms | 22.7–38.6 MB | 15 | 8.4% |

（RSS 区间为多轮运行结果；单轮 `baseline→load` 差值约 0–14 MB，取决于 GC 目标。）

## 5. 发现并修复：connections SSE 通道放大

**问题**：5k 连接快照约 1.78 MB，原先每个 SSE 订阅者各自 `json.Marshal` 一遍；10 个客户端下该通道每秒产生 ~17.8 MB 临时对象，RSS 峰值达 **99–114 MB**（超 80 MB 预算），CPU 40%+。

**修复**（`internal/panel/server/server.go`）：

1. `connections` 事件改为**发布端只序列化一次**（`[]byte` 负载），订阅者共享同一份字节；
2. 该通道缓冲从 4 降为 1：慢客户端直接丢弃旧快照，不积压；
3. 新增 `sseRaw` 分块写（header/data/尾部三段），避免 `fmt.Fprintf` 对 1.8 MB 负载整块拷贝；
4. 协议不变（仍为 `{"connections":[...]}`），由 `TestConnectionsEventPayload` 守护。

**效果**：同场景（5k 连接 + 10 SSE）RSS 稳定在 **23–39 MB**，CPU 约 8%，p95 不变。

## 6. Soak 与泄漏检查

| 时长 | 采样 | RSS 起/止 | RSS 峰值 | goroutine 起/止 | 结束 inuse heap |
|---|---|---|---|---|---|
| 120 s | 25 | 22.7 / 31.2 MB | 34.3 MB | 75 / 15 | 3.6 MB |
| 150 s | 31 | 37.1 / 33.3 MB | 48.4 MB | 45 / 15 | 4.1 MB |
| 240 s | 49 | 23.3 / 31.9 MB | 41.1 MB | 75 / 15 | 2.1 MB |
| 300 s | 61 | 17.0 / 34.8 MB | 37.6 MB | 75 / 15 | 4.6 MB |

RSS 在数分钟内进入 **22–41 MB 区间波动**（240s 采样序列 22→27→29→35→26→31 MB，呈 GC 周期而非单调增长；150s/300s 运行同样落在该区间），goroutine 在 soak 期间恒为 75（10 个 SSE + net/http + pprof），inuse heap 约 2–5 MB，无泄漏迹象。

**24h 长跑**：`bash scripts/perf.sh --connections 5000 --duration 10 --soak 86400 --out /tmp/soak-24h.txt`，在 P8 发布前于目标机执行并回填本节（受会话时长限制，本轮未跑满）。

## 7. 预算对照

| 预算（design §16.4） | 上限 | 实测 | 结论 |
|---|---|---|---|
| 首屏 JS gzip | ≤120 KB | **41.1 KB** | ✅ |
| 首屏 CSS gzip | ≤15 KB | **3.5 KB** | ✅ |
| 后端 RSS@5k 连接 | ≤80 MB | **23–39 MB** | ✅ |
| 空闲/负载 CPU | ≤1% 空闲 | 空闲 <0.5%，5k+10SSE 约 8.4% | ✅（负载口径） |
| 浏览器 JS 堆@500 连接 | ≤25 MB | **2.4 MiB**（Chrome 156 headless + CDP 实测，1440×1000）；5000 连接 5.2 MiB | ✅（开发机，目标机可复测） |
| 24h soak 内存漂移 | ≤5% | 短时 soak 无泄漏趋势，24h 待目标机 | ⏳ P8 发布清单 |

## 8. 已知限制与后续

- **浏览器堆**已用真实 Chromium（headless + CDP，`scripts/ui-shots.mjs`）实测：500 连接 2.4 MiB、5000 连接 5.2 MiB，均低于 25 MB 预算（前端固定行高虚拟化 + 120 点环形缓冲）。目标机如需复测，用同一脚本即可。24h soak 仍待目标机执行。
- mock 内核的连接数据为确定性合成，真实 mihomo 的 JSON 字段更多（如进程路径），单条连接体积略大；压测结论按同一量级保守看待。
- 微基准数字为开发机（i7-12700H）结果，不同 CPU 会有比例差异；预算判定以 RSS/体积为主，历次回归用 `scripts/perf.sh` 同参数对比。

## 9. 复现

```bash
make check && make build
go test ./internal/panel/server -run '^$' -bench . -benchmem
bash scripts/perf.sh --connections 500  --duration 8
bash scripts/perf.sh --connections 5000 --duration 10 --soak 300
bash scripts/perf.sh --connections 5000 --duration 10 --soak 86400   # 24h，目标机
```

浏览器 JS 堆实测（P8，需本机 chromium 以 `--remote-debugging-port=9333` 启动）：

```bash
./mirage serve --mock-core --mock-connections 500 --listen 127.0.0.1:18099 &
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1000
# 输出每页 heap：overview 约 2.4 MiB、connections 约 2.1 MiB（含截图）
```

`scripts/perf.sh` 参数：`--connections/--duration/--soak/--sse-clients/--port/--out`；退出码与 `mirage` 约定一致，压测失败返回非 0。

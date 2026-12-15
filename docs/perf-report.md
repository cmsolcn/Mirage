# Mirage 面板性能与内存报告（P7 历史基准 + 2026-12-15 第二/三/四/五轮验证）

> 状态：**当前**（2026-12-15 第五轮 v3.2 收口，生产 commit `5159466`）。覆盖前端体积/浏览器 JS 堆/DOM、面板 RSS、**mihomo 内核 RSS**、后端延迟；**未执行项保持 ⏳**。
> 相关：[design §16.4/§16.11/§16.20.8/§16.20.9/§16.20.10](design.md)、[panel-ui](panel-ui.md)、[ops-runbook](ops-runbook.md)、[AGENTS §5](../AGENTS.md)。环境与数据均来自本机（Debian 13 amd64，Chromium headless）；生产为 linux/amd64，自包含 `/home/Mirage`。

## 1. 最新结论与预算对照（2026-12-15 第五轮 v3.2）

| 指标 | 预算/上限 | 2026-12-15 第五轮 v3.2 结果 | 状态 |
|---|---|---|---|
| 首屏 JS gzip | ≤120KB | **94.3KB**（第四轮 93.0KB、第三轮 89.4KB、第二轮 80.3KB、第一轮 75.0KB） | ✅（余量约 26KB） |
| 首屏 CSS gzip | ≤15KB | **14.6KB**（第四轮 14.5KB、第三轮 14.3KB、第二轮 13.9KB、第一轮 12.6KB） | ✅（**余量约 0.4KB**，新增样式须先跑 `make web-check`） |
| 浏览器 JS 堆（mock **5000 连接**，CDP GC 后） | ≤25MB@500 为门禁 | **总览 2055KiB / 442 DOM、连接 4220KiB / 469、代理 2156 / 349、订阅 2171 / 257、规则 2218 / 307、日志 2180 / 218、流量 2310 / 213、离开连接页回总览 2543KiB / 442**（第四轮 2126/4108/2200/2218/2281/2263/2349/2613KiB） | ✅ |
| 浏览器 JS 堆（**24 连接**采集/截图） | 参考 | **3.3–4.8MiB**（第四轮 3.7–4.8MiB） | ✅ 参考 |
| 浏览器 JS 堆@5000（目标机/真实环境） | 25MB@500 口径 | 未在目标机复测（mock 5000 已测）；历史 5.2MiB@5000（2026-12-14）仅参考 | ⏳ |
| **面板进程 RSS（生产）** | ≤80MB@5k | **15–28MB（当前约 17MB）**；第三轮登录修复前曾 ≈98MB、旧面板 ≈20.5MB | ✅ |
| **mihomo 内核 RSS（生产）** | 内核进程，不计入面板预算 | **58.5–73MB（当前约 58.5MB，迁移后新进程）**；RssAnon≈33MB、RssFile≈37.6MB（二进制/geodata 等映射）；同机最小合成配置（1 节点无 GEOIP）≈45.9MB、加 GEOIP+Country.mmdb≈46.9MB；旧布局/旧版本运行期曾≈109MB | ✅ 正常量级 |
| 后端 RSS @5k 连接（压测） | ≤80MB | 第一轮 2026-12-15：基线 25.3MB / 负载 23.6MB；**第二/三/四/五轮未重跑** | ✅（第一轮数据） |
| 后端连接接口延迟（5k/10s mock） | 参考 | 第一轮：connections p50 6.58ms / p95 9.77ms；overview 1.45/2.29ms；filtered 3.90ms；**第二/三/四/五轮未重跑** | ✅（第一轮数据） |
| 空闲 CPU | ≤1% | 24h soak 未跑（10s 压测 CPU 8.2% 为负载期） | ⏳ |
| 24h 内存漂移 | +5% 内 | 未跑（120–300s 历史采样无泄漏迹象） | ⏳ |

> 预算口径：**面板后端 RSS 不含 mihomo 内核自身内存**。生产 mihomo 58.5–73MB 属内核进程（Go 运行时 + 规则/geodata/映射），不是面板/UI 泄漏；面板进程 15–28MB。任何一项超预算：先优化，不得直接放宽阈值；不建议随意调 `GOGC/GOMEMLIMIT`（可限制但增加 GC/CPU，当前未改动）。**perf 5000/10s 第二/三/四/五轮未重跑，沿用第一轮数据并明确标注；24h soak 与目标机 @5000 复测仍 ⏳。**

## 2. 环境与方法

- 开发/验收机：Debian 13 amd64（kernel 6.12，6 vCPU / i7-12700H），Go 1.24.4，Node v24 / npm 11；Chromium 156 headless（CDP）。
- 浏览器堆/截图：**mock 内核**（`mirage serve --mock-core --mock-connections N`），不触碰生产；第五轮截图采集 2026-12-15 16:44–16:48 CST（v3.2）。
- 生产：自包含 `/home/Mirage`（两服务 `mirage-kernel` + `mirage-panel`、原生 HTTPS 8443、`--no-tun`）；2026-12-15 16:28 迁移，**16:52 部署 `5159466`**（`mirage 0.3.4-dev`，built 08:52:19Z = 16:52 +08）；7 真实节点（订阅 6 + 旧手动档案导入 1）、PROXY all=9/自动 all=7；面板 ≈17MB、mihomo ≈58.5MB。
- **浏览器 JS 堆**：同一测量脚本、Chromium 156 headless、视口 1440×1100；每页加载后 CDP `HeapProfiler.collectGarbage` 再取 `Runtime.getHeapUsage`（KiB）；遍历 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview；mock 连接数 5000 / 500 / 24；DOM 为 `document.querySelectorAll('*').length`。mock 数据不等同真实规模。
- **生产面板/内核 RSS**：`ps -o pid,rss,comm -C mirage -C mihomo`（登录后/当前时刻）；内核侧补充 `/proc/<pid>/status` 的 RssAnon/RssFile、同机最小合成配置对比；RSS 为 OS 观测，随负载波动，单次采样不替代 24h soak。
- 后端压测：`scripts/perf.sh`（mock 内核、临时实例、自带 `--pprof`；10 SSE + 约 10rps REST；5000 连接 / 10s）；第二/三/四/五轮未重跑。
- 真实内核 E2E：`scripts/e2e-real.sh`（手动、临时目录、真实 mihomo、TUN 关闭、不进 CI）。

## 3. P7 历史基准（2026-12-14，保留）

- 服务端微基准（5k 连接、10 迭代）：`BenchmarkListConnections5000` 5.37ms/5.51MB；`BenchmarkListConnections5000Filtered` 3.61ms/4.20MB；`BenchmarkOverview5000` 0.97ms/1.80MB；`BenchmarkEncodeConnections5000` 3.92ms/2.45MB。
- 端到端（10 SSE + 约 10rps REST）：500 连接 connections p50/p95 0.86/1.22ms、overview 0.28/0.50ms、RSS 16.4MB、CPU 2.0%；5000 连接 p50/p95 6.09/8.71ms、overview 1.58/2.77ms、RSS 22.7–38.6MB、CPU 8.4%。
- 历史修复的 `connections` SSE 通道放大：5k 快照约 1.78MB 原由每个订阅者各自 `json.Marshal`（10 客户端 RSS 峰值 99–114MB）；改为发布端单次序列化、订阅者共享字节、缓冲降为 1、分块写响应后 RSS 稳定在 23–39MB；协议不变（`{"connections":[...]}`）。
- 短时 soak（120–300s）：RSS 不单调增长、goroutine 回落至 15、inuse heap ≈3.6–4.1MB；24h soak 仍待目标机。

## 4. 2026-12-15 第一/二/三轮验证（历史，保留）

### 4.1 第一轮端到端压测（5k 连接 + 10 SSE，10s；mock）

| 指标 | 结果 |
|---|---|
| connections | p50 **6.58ms** / p95 **9.77ms**（body 1.78MB） |
| overview | p50 **1.45ms** / p95 **2.29ms** |
| filtered | p50 **3.90ms** |
| RSS | 基线 25.3MB / 负载 23.6MB（波动） |
| goroutine | 15；CPU 8.2%（10s） |

### 4.2 第二/三轮构建与堆

- 第二轮：JS 80.3KB / CSS 13.9KB；vitest 7 文件 33 passed；500 连接总览 ≈4.8MiB / 连接页 ≈4.3MiB、24 连接 3.4–4.4MiB。
- 第三轮 UI v3：JS 89.4KB / CSS 14.3KB；vitest 8 文件 37 passed；mock 5000 连接总览 2154KiB、连接 4148、代理 2199、订阅 2247、规则 2308、日志 2317、流量 2384、离开连接页回总览 2674KiB；500 连接 2.15–3.16MiB；24 连接 3.5–4.7MiB；DOM 213–469。
- 第一轮：JS 75.0KB / CSS 12.6KB；24 连接堆 2.4–4.2MiB。

### 4.3 真实订阅/内核/代理（本机真机验收，非 mock）

- 真实订阅（base64 URI：1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34（TUN 关闭）：E2E **PASS=13 / FAIL=0**；生产 6/6 订阅节点延迟 **102–192ms**（临时沙箱早期 346–1735ms 仅参考）；代理 `generate_204` **204，约 48ms**。以上为功能/延迟验收，不替代 5000 连接压测与 24h soak。

## 5. 2026-12-15 第四轮 v3.1 与第五轮 v3.2：堆、内核内存与面板 RSS

### 5.1 浏览器 JS 堆（Chromium CDP GC 后，mock 5000 连接）

| 页面 | v3（第三轮）KiB | v3.1（第四轮）KiB | **v3.2（第五轮）KiB / DOM** | 说明 |
|---|---:|---:|---:|---|
| 总览（overview） | 2154 | 2126 | **2055 / 442** | 流量图缩小、去内存趋势/内存 SSE；略降 |
| 连接（connections，完整列表仅此页保留、虚拟渲染 19 行） | 4148 | 4108 | **4220 / 469** | 各页最高；完整列表为功能所需 |
| 代理（proxies） | 2199 | 2200 | **2156 / 349** | 略降 |
| 订阅（subscriptions） | 2247 | 2218 | **2171 / 257** | 略降 |
| 规则（rules） | 2308 | 2281 | **2218 / 307** | 略降 |
| 日志（logs，仅活跃时保留） | 2317 | 2263 | **2180 / 218** | 略降 |
| 流量（traffic） | 2384 | 2349 | **2310 / 213** | 略降 |
| 离开连接页回总览（overview-after） | 2674 | 2613 | **2543 / 442** | 释放完整连接数组后 |

- 24 连接采集：3.3–4.8MiB；全部远低于 25MB@500 预算；**mock 5000 数据不等同目标机真实复测（仍 ⏳）**。
- v3.2 变化：总览移除 `memoryPoints`/内存 SSE/内存趋势图，流量卡缩小，新增快捷切换卡；订阅变更自动同步；连接/日志数据生命周期与 `summary.ts` 聚合、`virtualRange` 虚拟化保持不变；未引入新依赖/图表库。

### 5.2 mihomo 内核 RSS 实测

| 场景 | RSS | 说明 |
|---|---|---|
| 生产 mihomo（7 真实节点、规则/geodata；迁移后新进程） | **58.5–73MB（当前约 58.5MB）** | RssAnon≈33MB、RssFile≈37.6MB（二进制/geodata 等映射）；Go 运行时 + 规则/映射正常量级 |
| 生产 mihomo（迁移前，6 订阅节点） | 62–73MB | 历史观测；同一量级 |
| 同机最小合成配置（1 节点、无 GEOIP） | ≈45.9MB | 基线：内核本身 + 最小规则 |
| 最小配置 + GEOIP + Country.mmdb | ≈46.9MB | geodata 增加约 1MB RSS |
| 旧布局/旧版本运行期 mihomo（历史观测） | 曾≈109MB | 历史数据，不具备直接可比性；旧归档已清理 |
| 面板进程（生产） | 15–28MB（当前约 17MB） | 不含 mihomo；登录后 `debug.FreeOSMemory` 归还 argon2id 临时内存 |

- **结论**：58.5–73MB 是 mihomo 内核 Go 运行时 + 规则/geodata/映射的正常量级，不是面板泄漏或 UI 造成；mihomo 内核不计入面板 80MB 预算。**不建议随意调 `GOGC/GOMEMLIMIT`**（`GOMEMLIMIT` 可限制但会增加 GC/CPU，当前未改动）。
- 总览「内核内存」为 mihomo 内核进程 RSS，并注明不含面板；v3.2 保留该 KPI、移除趋势图/内存 SSE。

### 5.3 面板 RSS 修复（`b543ef6`，第三轮起保留）

| 状态 | 面板 RSS（登录后） | 说明 |
|---|---|---|
| 旧面板（旧 www/nginx 布局） | 约 **20.5MB** | 历史基线 |
| 第三轮修复前（新面板 + 原生 HTTPS/内嵌前端） | 曾达 **≈98MB** | argon2id 校验按 `m=64MiB` 临时分配，Go 堆页未及时归还 OS |
| 第三/四轮（`b543ef6` 起） | 15–28MB（当前约 17MB） | 登录后 `debug.FreeOSMemory()` 归还 OS |
| 第五轮（`5159466`，迁移后） | **当前约 17MB** | 与迁移前同量级；低于旧面板基线 |
| mihomo 内核 | 58.5–73MB（当前约 58.5MB） | 内核进程；不计入面板预算 |

### 5.4 第五轮 v3.2 验证（构建/测试/截图/生产）

- 全量 Go 检查（`make check`、`go test -tags xray`、`go test -race`、`go vet -tags xray`）全绿；`gofmt -l` 空；Go 测试函数 **433**（第四轮 425 + 本轮 8：app 4、config 1、server 3）。
- 前端：`cd web && npm test` **10 文件 52 passed**；`make web-check` **JS 94.3KB / CSS 14.6KB**（≤120/15；余量约 0.4KB）；`tsc --noEmit` 与 Vite 构建通过。
- 截图：19 张 v3.2 重拍（2026-12-15 16:44–16:48 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100；总览浅 **1440×1231**、深 **1440×1267**、英 **1440×1289**；登录 1440×1000；移动 390×844）；`SHOT_STRICT=1` console 0/溢出 0；mock：代理 2 真实节点、订阅 4 档案 8 节点。
- 生产：`/healthz` commit `5159466`；7 真实节点（订阅 6 + 旧手动档案 B 导入 1）、PROXY all=9/自动 all=7、live=`last-good` 4116 字节、`last_result=ok`；合成 vless 临时手动档案创建 → sync exit 0/`proxy_count=8`，删除 → 7；模式/节点快捷切换实测并恢复；CDP 登录 200、9 tab、无内存趋势/KPI 在、console 0/溢出 0、总览高 1273；面板 RSS ≈17MB、mihomo ≈58.5MB。

### 5.5 未执行/待回填（⏳）

- 24h soak：`scripts/perf.sh --connections 5000 --soak 86400`（目标机；回填本报告与发布清单）。
- 浏览器 JS 堆@5000 目标机/真实规模复测（mock 5000 已测；mock 不等于真实环境）。
- 5000 连接/10s 后端 perf 复测（未重跑；沿用第一轮数据）。
- 生产面板/内核 RSS 长时观测（当前为瞬时实测约 17MB / 58.5MB；范围 15–28 / 58.5–73MB）。
- 空闲 CPU ≤1% 验证（24h soak 一部分）。

## 6. 已知限制与后续

- CSS 预算余量仅约 0.4KB（14.6/15KB）；新增样式/图表前先跑 `make web-check`，不得放宽阈值。
- Connections 页保留完整连接列表，5000 连接约 4.22MiB（各页最高）；通过「仅此页持有 + 离开释放 + 虚拟渲染」控制，不应在其他页面复制完整列表。
- 面板/内核 RSS 为 OS 观测值，随负载/连接/规则波动；mihomo 58.5–73MB 为内核进程、不含面板；不以单次采样替代 24h soak。
- 浏览器堆为 mock 数据；真实生产 5000 连接、24h soak 与目标机复测仍未完成（⏳）。
- 后端 perf 与真实 E2E 沿用第一/二轮数据；第三/四/五轮未重跑后端压测与完整真实 E2E（第五轮生产 E2E 覆盖同步/自动应用/快捷切换/模式切换/CDP）。

## 7. 复现

```bash
# 构建与测试（2026-12-15 第五轮最终树，HEAD 5159466）
cd web && npm test && cd .. && make web-check          # 10 文件 52 passed；JS 94.3KB / CSS 14.6KB
make web-build && make build                            # 内嵌前端 + 静态二进制
make check && go test -tags xray ./... -count=1 && go test -race ./... -count=1

# 浏览器堆（mock；Chromium 156 headless、1440×1100）
# 启动：./mirage serve --mock-core --mock-connections 5000 --listen 127.0.0.1:18099（或 500/24）
# 逐页加载 → CDP HeapProfiler.collectGarbage → Runtime.getHeapUsage；并统计 document.querySelectorAll('*').length
# 离开连接页后回总览再测（overview-after）

# 生产面板/内核 RSS（只读）
ps -o pid,rss,comm -C mirage -C mihomo
grep -E 'RssAnon|RssFile' /proc/$(pgrep -f '/home/Mirage/bin/mihomo -d /home/Mirage/mihomo')/status
curl -sk https://127.0.0.1:8443/healthz; echo          # commit=5159466
sudo cat /home/Mirage/state/state.json                 # proxy_count=7；last_result=ok

# 后端压测（未重跑；历史数据见 §4.1）
make perf                                              # scripts/perf.sh --connections 5000 --duration 10
bash scripts/perf.sh --connections 5000 --soak 300
bash scripts/perf.sh --connections 5000 --soak 86400   # 24h soak（目标机，⏳）

# 真实内核 E2E（手动、不进 CI；真实订阅凭据不入库）
sudo scripts/e2e-real.sh --url '<订阅URL或节点URI>' --mihomo /home/Mirage/bin/mihomo --geodata /home/Mirage/mihomo/Country.mmdb

# 截图（需 Chromium --remote-debugging-port=9333；mock + 合成数据）
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
```

- 数据记录：2026-12-15 第一轮压测/构建、第二轮 UI v3 前基线、第三轮 UI v3 前后堆对比/RSS、第四轮 v3.1 堆/内核内存/安装卸载隔离验证、**第五轮 v3.2 堆/JS/CSS/52 tests/19 截图/生产 E2E 与 RSS**。历史 P7 数据保留作对比；未执行项在 [AGENTS.md](../AGENTS.md) §11 与 [CHANGELOG.md](../CHANGELOG.md) 中保持 ⏳。

# Mirage 面板性能与内存报告（P7 历史基准 + 2026-12-15 第二/三轮验证）

> 状态：**当前**（2026-12-15 第三轮 UI v3 收口）。覆盖前端体积/浏览器 JS 堆/DOM、后端 RSS 与延迟；**未执行项保持 ⏳**。
> 相关：[design §16.4/§16.11/§16.20.8](design.md)、[panel-ui](panel-ui.md)、[kumo-reference §8](kumo-reference.md)、[ops-runbook](ops-runbook.md)、[AGENTS §5](../AGENTS.md)。环境与数据均来自本机（Debian 13 amd64，Chromium headless）；生产为 linux/amd64。

## 1. 最新结论与预算对照（2026-12-15 第三轮 UI v3）

| 指标 | 预算/上限 | 2026-12-15 第三轮结果 | 状态 |
|---|---|---|---|
| 首屏 JS gzip | ≤120KB | **89.4KB**（第二轮 80.3KB；第一轮 75.0KB） | ✅（余量约 30KB） |
| 首屏 CSS gzip | ≤15KB | **14.3KB**（第二轮 13.9KB；第一轮 12.6KB） | ✅（**余量约 0.7KB**，新增样式须先跑 `make web-check`） |
| 浏览器 JS 堆（mock **5000 连接**，CDP GC 后） | ≤25MB@500 为门禁 | **总览 2154KiB、连接 4148KiB、代理 2199KiB、订阅 2247KiB、规则 2308KiB、日志 2317KiB、流量 2384KiB、离开连接页回总览 2674KiB**（v2 基线 4084–4507KiB；总览/非连接页 -41%~-48%，连接页 -1% 保留完整列表，虚拟渲染 19 行） | ✅ |
| 浏览器 JS 堆（mock **500 连接**） | ≤25MB | **总览 2153KiB、连接 2390KiB、其余 2.2–2.7MiB**（v2 2297/2752KiB） | ✅ |
| 浏览器 JS 堆（**24 连接**演示/截图） | 参考 | **3.5–4.7MiB**（第二轮 3.4–4.4MiB） | ✅ 参考 |
| DOM 节点（mock 5000 连接） | 参考 | **213–469**（v2 147–426；功能/KPI/工具栏增多，长列表虚拟化） | 参考 |
| 浏览器 JS 堆@5000（目标机/真实环境） | 25MB@500 口径 | 未在目标机复测（本轮 mock 5000 已测）；历史 5.2MiB@5000（2026-12-14）仅参考 | ⏳ |
| 面板后端 RSS（生产登录后） | ≤80MB@5k | **15–17MB**（部署后实测；当前观测约 18MB 随运行波动；旧面板 ≈20.5MB；修复前登录后曾 ≈98MB） | ✅ |
| 后端 RSS @5k 连接（压测） | ≤80MB | 第一轮 2026-12-15：基线 25.3MB / 负载 23.6MB；**第二/三轮未重跑** | ✅（第一轮数据） |
| 后端连接接口延迟（5k/10s mock） | 参考 | 第一轮：connections p50 6.58ms / p95 9.77ms；overview 1.45/2.29ms；filtered 3.90ms；**第二/三轮未重跑** | ✅（第一轮数据） |
| 空闲 CPU | ≤1% | 24h soak 未跑（10s 压测 CPU 8.2% 为负载期） | ⏳ |
| 24h 内存漂移 | +5% 内 | 未跑（120–300s 历史采样无泄漏迹象） | ⏳ |

> 预算口径：面板后端 RSS 不含 mihomo 内核自身内存（生产 mihomo 约 62.5MB，当前观测 65.6MB 波动）；生产面板登录后 15–17MB（当前约 18MB 波动）。任何一项超预算：先优化，不得直接放宽阈值。**perf 5000/10s 第二/三轮未重跑，沿用第一轮数据并明确标注；24h soak 与目标机 @5000 复测仍 ⏳。**

## 2. 环境与方法

### 2.1 环境

- 开发/验收机：Debian 13 amd64（kernel 6.12，6 vCPU / i7-12700H），Go 1.24.4，Node v24 / npm 11；Chromium 156 headless（CDP）。
- 浏览器堆/截图：**mock 内核**（`mirage serve --mock-core --mock-connections N`），不触碰生产；第三轮截图采集 2026-12-15 14:34–14:47 CST。
- 生产：标准布局（`/opt/mirage`）、两服务（`mirage-kernel` + `mirage-panel`）、原生 HTTPS 8443、`--no-tun`；第三轮重部署 `b543ef6`（14:51 +08）。

### 2.2 方法

- 首屏体积：`make web-check`（tsc + Vite build + `web/scripts/check-budgets.mjs`，gzip 计量）。
- **浏览器 JS 堆（第三轮前后对比）**：同一测量脚本、Chromium 156 headless、视口 1440×1100；每个页面加载完成后执行 CDP `HeapProfiler.collectGarbage` 再取 `Runtime.getHeapUsage`（单位 KiB）；遍历顺序 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview（最后一项为“离开连接页回总览”）；mock 连接数分别 5000 / 500 / 24。**v2 基线（`9ad2b0c`）** 通过 git worktree 检出同提交、构建同源脚本测得，v3 为 `b3ff71f`；除 UI 代码外环境/数据/脚本一致。测量为 mock 合成数据，不等同真实生产规模。
- DOM 节点：同页面 `document.querySelectorAll('*').length`。
- 后端压测：`scripts/perf.sh`（mock 内核、临时实例、自带 `--pprof`；10 SSE + 约 10rps REST；5000 连接 / 10s）；第三轮未重跑。
- 面板 RSS：生产 `ps -o pid,rss,comm -C mirage -C mihomo`（登录后；登录动作触发 argon2id 校验与内存归还）；与旧面板（旧布局）约 20.5MB 及修复前 ≈98MB 对比。RSS 为 OS 观测值，随负载波动；不以单次采样替代 24h soak。
- 真实内核 E2E：`scripts/e2e-real.sh`（手动、临时目录、真实 mihomo、TUN 关闭、不进 CI）。

## 3. P7 历史基准（2026-12-14，保留）

- 服务端微基准（5k 连接、10 迭代）：`BenchmarkListConnections5000` 5.37ms/5.51MB；`BenchmarkListConnections5000Filtered` 3.61ms/4.20MB；`BenchmarkOverview5000` 0.97ms/1.80MB；`BenchmarkEncodeConnections5000` 3.92ms/2.45MB。
- 端到端（10 SSE + 约 10rps REST）：500 连接 connections p50/p95 0.86/1.22ms、overview 0.28/0.50ms、RSS 16.4MB、CPU 2.0%；5000 连接 p50/p95 6.09/8.71ms、overview 1.58/2.77ms、RSS 22.7–38.6MB、CPU 8.4%。
- 历史修复的 `connections` SSE 通道放大：5k 连接快照约 1.78MB 原由每个订阅者各自 `json.Marshal`（10 客户端 RSS 峰值 99–114MB）；改为发布端单次序列化、订阅者共享字节、缓冲降为 1、分块写响应后 RSS 稳定在 23–39MB；协议不变（`{"connections":[...]}`）。
- 短时 soak（120–300s）：RSS 不单调增长、goroutine 回落至 15、inuse heap ≈3.6–4.1MB；24h soak 仍待目标机。

## 4. 2026-12-15 第一/二轮验证（历史，保留）

### 4.1 第一轮端到端压测（5k 连接 + 10 SSE，10s；mock）

| 指标 | 结果 |
|---|---|
| connections | p50 **6.58ms** / p95 **9.77ms**（body 1.78MB） |
| overview | p50 **1.45ms** / p95 **2.29ms** |
| filtered | p50 **3.90ms** |
| RSS | 基线 25.3MB / 负载 23.6MB（波动） |
| goroutine | 15；CPU 8.2%（10s） |

### 4.2 第二/三轮构建、测试与堆

- 第二轮：JS 80.3KB / CSS 13.9KB；vitest 7 文件 33 passed；500 连接总览 ≈4.8MiB / 连接页 ≈4.3MiB、24 连接 3.4–4.4MiB。
- 第三轮：JS 89.4KB / CSS 14.3KB；vitest **8 文件 37 passed**；浏览器堆见 §5.1；19 张截图重拍（总览 1440×1450）。
- 第一轮历史：JS 75.0KB / CSS 12.6KB；24 连接堆 2.4–4.2MiB。

### 4.3 真实订阅/内核/代理（本机真机验收，非 mock）

- 真实订阅（base64 URI：1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34（TUN 关闭）：E2E **PASS=13 / FAIL=0**；生产 6/6 节点 delay **102–192ms**（临时沙箱早期 346–1735ms 仅参考）；代理 `generate_204` **204，约 48ms**；真实同步 `last_result=no-op`（首次 `reloaded`）、live=`last-good`（`22079a39…`，3612 字节）。
- 以上为功能/延迟验收，不替代 5000 连接压测与 24h soak。

## 5. 2026-12-15 第三轮 UI v3：内存减负与面板 RSS 修复

### 5.1 浏览器 JS 堆 before/after（Chromium CDP GC 后，mock 5000 连接）

| 页面 | v2 基线（`9ad2b0c`）KiB | v3（`b3ff71f`）KiB | 变化 |
|---|---:|---:|---:|
| 总览（overview） | 4137 | **2154** | **-48%** |
| 连接（connections，完整列表仅此页保留、虚拟渲染 19 行） | 4208 | 4148 | -1%（完整列表仍在） |
| 代理（proxies） | 4084 | **2199** | -46% |
| 订阅（subscriptions） | 4119 | **2247** | -45% |
| 规则（rules） | 4136 | **2308** | -44% |
| 日志（logs，仅活跃时保留） | 4162 | 2317 | -44% |
| 流量（traffic） | 4251 | 2384 | -44% |
| 离开连接页回总览（overview-after） | 4507 | **2674** | **-41%** |

- 500 连接同口径：总览 2297→2153KiB、连接 2752→2390KiB；24 连接演示（截图）3.5–4.7MiB。
- DOM：v2 147–426 → v3 213–469（新增 KPI/工具栏/壳层；长列表虚拟化；5000 连接 Connections 仍只渲染 19 行）。
- 结论：总览与非连接页降 41–48%；Connections 因需保留完整列表（搜索/筛选/关闭/导出）仅 -1%，但通过虚拟化把 DOM 控制在 19 行；离开后释放完整数组，回总览 -41%。全部远低于 25MB@500 预算；**mock 5000 数据不等同目标机真实复测（仍 ⏳）**。
- 实现：`web/src/summary.ts` 纯函数（`summarizeConnections`/`summarizeEgress`/`topRulesByHits`，输出不引用输入对象）；Overview 不再持有完整连接/规则列表；`App.prepareTab` 在进入 Connections/Logs 时按需加载、离开时清空完整数组；SSE connections 仅在 Connections tab 活跃时写入完整列表；logs 仅在 Logs tab 活跃时追加（上限 200）；Proxies/Rules/Subscriptions 节点表统一 `virtualRange` 固定行高虚拟化；CSS 收敛（`ui.css` 缩减 + 新增 `shell.css`；总 CSS 仍 ≤15KB）。
- 测试：新增 `web/src/summary.test.ts` 4 例（连接聚合不保留输入对象、空列表零值、出口摘要、Top N 规则）；vitest 8 文件 37 passed。

### 5.2 面板后端 RSS 修复（`b543ef6`）

| 状态 | 面板 RSS（登录后） | 说明 |
|---|---|---|
| 旧面板（旧 `/home/Mirage` 布局，第一轮观测） | 约 **20.5MB** | 历史基线 |
| 第三轮修复前（新面板 + 原生 HTTPS/内嵌前端） | 曾达 **≈98MB** | argon2id 校验按 `m=64MiB` 临时分配，Go 堆页未及时归还 OS；并非常驻泄漏，但登录后长期偏高 |
| 第三轮修复后（`b543ef6`，生产实测） | **15–17MB**（当前观测约 18MB 波动） | 登录处理完成后 `debug.FreeOSMemory()` 归还 OS；低于旧面板基线 |
| mihomo 内核 | ≈62.5MB（当前 65.6MB 波动） | 内核进程；不计入面板 80MB 预算 |

- 修复：`internal/panel/auth/middleware.go` 在 `VerifyPassword` 后调用 `debug.FreeOSMemory()`（登录低频，代价可接受）；仅内存归还，不改变密码哈希参数、会话、CSRF、限流、审计语义。
- 生产验证（已复核）：2026-12-15 14:51 重部署 `b543ef6`；`/healthz` commit=`b543ef6`；登录 200（`login ok`）；真实 Chromium CDP：9 tab 全部可切换、总览/代理/订阅/规则正常渲染、console error/warning 0、横向溢出 0；面板 RSS 登录后约 17.8MB；两服务 active；同步 `no-op`、live=`last-good` 不变。
- 注意：RSS 为 OS 观测，Go 归还后仍可能随负载波动；单次采样不替代 24h soak（⏳）。

### 5.3 第三轮预算/测试/截图

- `make web-check`：JS gzip **89.4KB**（≤120）、CSS gzip **14.3KB**（≤15）；`tsc --noEmit` 与 Vite 构建通过；vitest **8 文件 37 passed**（`summary.test.ts` 4 例）。
- 截图：19 张重拍（2026-12-15 14:34–14:47 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1450、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` console 错误/警告 0、横向溢出 0；24 连接演示 JS 堆 3.5–4.7MiB。
- 交互抽样：`Ctrl/Cmd+K` 命令面板打开/过滤/↑↓/Enter 跳转；移动端抽屉打开/导航后关闭/Esc/遮罩；图表 hover/tooltip/图例沿用。
- 后端：仅 `b543ef6` 4 行（`runtime/debug`）；无新 API/路由/OpenAPI/部署脚本/配置变更；Go 测试函数基线仍 425（默认 412 / xray 423；第三轮未新增 Go 测试，最终树已由 lead 复核通过）。

### 5.4 未执行/待回填（⏳）

- 24h soak：`scripts/perf.sh --connections 5000 --soak 86400`（目标机 mock；回填本报告与发布清单）。
- 浏览器 JS 堆@5000 目标机/真实规模复测（本轮 mock 5000 已测；mock 不等于真实环境）。
- 第三轮 5000 连接/10s 后端 perf 复测（未重跑；沿用第一轮数据）。
- 目标机上的生产面板 RSS 长时观测（当前为登录后短时实测 15–18MB）。
- 空闲 CPU ≤1% 验证（24h soak 一部分）。

## 6. 已知限制与后续

- CSS 预算余量仅约 0.7KB（14.3/15KB）；新增样式/图表前先跑 `make web-check`，不得放宽阈值。
- Connections 页因保留完整连接列表，5000 连接堆约 4.15MiB（v2 4.21MiB，-1%），是各页最高；通过「仅此页持有 + 离开释放 + 虚拟渲染」控制，不应在其他页面复制完整列表。
- DOM 节点较 v2 增加（213–469 vs 147–426）属功能增多；长列表仍虚拟化，不能以 DOM 总量替代堆/交互评估。
- 浏览器/面板内存为 mock/登录后短时观测；真实生产 5000 连接、24h soak 与目标机复测仍未完成（⏳）。
- 面板 RSS 不含 mihomo 内核（62.5MB 属内核进程）；生产旧面板 20.5MB 为旧布局基线；不同观测时刻 RSS 有波动。
- 本轮未重跑后端 perf 与真实 E2E（E2E 证据沿用第二轮 PASS=13；真实同步状态在第三轮重部署后复核为 no-op）。

## 7. 复现

```bash
# 构建与测试（2026-12-15 第三轮最终树）
cd web && npm test && cd .. && make web-check          # 8 文件 37 passed；JS 89.4KB / CSS 14.3KB
# Go 基线（第三轮仅 4 行认证内存归还；最终树已由 lead 复核通过）
make check && go test -tags xray ./... -count=1 && go test -race ./... -count=1

# 浏览器堆 before/after（mock；同一脚本、Chromium 156 headless、1440×1100）
# v2 基线：git worktree add /tmp/mirage-v2 9ad2b0c && 在 worktree 构建二进制；v3：当前树构建
# 启动：./mirage serve --mock-core --mock-connections 5000 --listen 127.0.0.1:18099（或 500/24）
# 逐页加载 → CDP HeapProfiler.collectGarbage → Runtime.getHeapUsage；并统计 document.querySelectorAll('*').length
# 退出连接页后回总览再测（overview-after）

# 面板 RSS（生产，只读）
ps -o pid,rss,comm -C mirage -C mihomo
curl -sk https://127.0.0.1:8443/healthz; echo          # commit=b543ef6

# 后端压测（本轮未重跑；历史数据见 §4.1）
make perf                                              # scripts/perf.sh --connections 5000 --duration 10
bash scripts/perf.sh --connections 5000 --soak 300
bash scripts/perf.sh --connections 5000 --soak 86400   # 24h soak（目标机，⏳）

# 真实内核 E2E（手动、不进 CI；真实订阅凭据不入库）
sudo scripts/e2e-real.sh --url '<订阅URL或节点URI>' --mihomo /usr/local/bin/mihomo --geodata /etc/mihomo/Country.mmdb

# 截图与浏览器堆（需 Chromium --remote-debugging-port=9333；mock + 合成数据）
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
```

- 数据记录：2026-12-15 第一轮压测/构建、第二轮 UI v3 前基线、第三轮 UI v3 前后堆对比/RSS/构建/截图；历史 P7 数据保留作对比。未执行项在 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md) 中保持 ⏳。

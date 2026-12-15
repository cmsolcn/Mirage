# Mirage 面板性能与内存报告（P7 历史基准 + 2026-12-15 第二/三/四轮验证）

> 状态：**当前**（2026-12-15 第四轮收口）。覆盖前端体积/浏览器 JS 堆/DOM、面板 RSS、**mihomo 内核 RSS**、后端延迟；**未执行项保持 ⏳**。
> 相关：[design §16.4/§16.11/§16.20.8/§16.20.9](design.md)、[panel-ui](panel-ui.md)、[kumo-reference §8](kumo-reference.md)、[ops-runbook](ops-runbook.md)、[AGENTS §5](../AGENTS.md)。环境与数据均来自本机（Debian 13 amd64，Chromium headless）；生产为 linux/amd64。

## 1. 最新结论与预算对照（2026-12-15 第四轮 v3.1）

| 指标 | 预算/上限 | 2026-12-15 第四轮结果 | 状态 |
|---|---|---|---|
| 首屏 JS gzip | ≤120KB | **93.0KB**（第三轮 89.4KB、第二轮 80.3KB、第一轮 75.0KB） | ✅（余量约 27KB） |
| 首屏 CSS gzip | ≤15KB | **14.5KB**（第三轮 14.3KB、第二轮 13.9KB、第一轮 12.6KB） | ✅（**余量约 0.5KB**，新增样式须先跑 `make web-check`） |
| 浏览器 JS 堆（mock **5000 连接**，CDP GC 后） | ≤25MB@500 为门禁 | **总览 2126KiB、连接 4108KiB、代理 2200KiB、订阅 2218KiB、规则 2281KiB、日志 2263KiB、流量 2349KiB、离开连接页回总览 2613KiB**（第三轮 2154/4148/2199/2247/2308/2317/2384/2674KiB） | ✅ |
| 浏览器 JS 堆（mock **500 连接**） | ≤25MB | **2.09–2.61MiB**（第三轮 2.15–3.16MiB） | ✅ |
| 浏览器 JS 堆（**24 连接**演示/截图） | 参考 | **3.7–4.8MiB**（第三轮 3.5–4.7MiB） | ✅ 参考 |
| 浏览器 JS 堆@5000（目标机/真实环境） | 25MB@500 口径 | 未在目标机复测（本轮 mock 5000 已测）；历史 5.2MiB@5000（2026-12-14）仅参考 | ⏳ |
| **面板进程 RSS（生产）** | ≤80MB@5k | **15–21MB（当前约 20.9MB）**；第三轮登录修复前曾 ≈98MB、旧面板 ≈20.5MB | ✅ |
| **mihomo 内核 RSS（生产）** | 内核进程，不计入面板预算 | **62–71MB（当前 71.1MB）**；RssAnon≈33MB、RssFile≈37.6MB（二进制/geodata 等映射）；同机最小合成配置（1 节点无 GEOIP）≈45.9MB、加 GEOIP+Country.mmdb≈46.9MB；旧归档 mihomo 曾≈109MB | ✅ 正常量级 |
| 后端 RSS @5k 连接（压测） | ≤80MB | 第一轮 2026-12-15：基线 25.3MB / 负载 23.6MB；**第二/三/四轮未重跑** | ✅（第一轮数据） |
| 后端连接接口延迟（5k/10s mock） | 参考 | 第一轮：connections p50 6.58ms / p95 9.77ms；overview 1.45/2.29ms；filtered 3.90ms；**第二/三/四轮未重跑** | ✅（第一轮数据） |
| 空闲 CPU | ≤1% | 24h soak 未跑（10s 压测 CPU 8.2% 为负载期） | ⏳ |
| 24h 内存漂移 | +5% 内 | 未跑（120–300s 历史采样无泄漏迹象） | ⏳ |

> 预算口径：**面板后端 RSS 不含 mihomo 内核自身内存**。生产 mihomo 62–71MB 属内核进程（Go 运行时 + 规则/geodata/映射），不是面板/UI 泄漏；面板进程 15–21MB。任何一项超预算：先优化，不得直接放宽阈值；不建议随意调 `GOGC/GOMEMLIMIT`（`GOMEMLIMIT` 可限制但增加 GC/CPU，当前未改动）。**perf 5000/10s 第二/三/四轮未重跑，沿用第一轮数据并明确标注；24h soak 与目标机 @5000 复测仍 ⏳。**

## 2. 环境与方法

### 2.1 环境

- 开发/验收机：Debian 13 amd64（kernel 6.12，6 vCPU / i7-12700H），Go 1.24.4，Node v24 / npm 11；Chromium 156 headless（CDP）。
- 浏览器堆/截图：**mock 内核**（`mirage serve --mock-core --mock-connections N`），不触碰生产；第四轮截图采集 2026-12-15 15:47–15:55 CST。
- 生产：标准布局（`/opt/mirage`）、两服务（`mirage-kernel` + `mirage-panel`）、原生 HTTPS 8443、`--no-tun`；第四轮重部署 `d5a1d23`（15:56 +08）。

### 2.2 方法

- 首屏体积：`make web-check`（tsc + Vite build + `web/scripts/check-budgets.mjs`，gzip 计量）。
- **浏览器 JS 堆**：同一测量脚本、Chromium 156 headless、视口 1440×1100；每页加载后 CDP `HeapProfiler.collectGarbage` 再取 `Runtime.getHeapUsage`（KiB）；遍历 Overview → Connections → Proxies → Subscriptions → Rules → Logs → Traffic → Overview；mock 连接数 5000 / 500 / 24；第三/四轮仍用 v2 基线（`9ad2b0c` worktree）同脚本对比。mock 数据不等同真实规模。
- DOM 节点：同页 `document.querySelectorAll('*').length`。
- **生产面板/内核 RSS**：`ps -o pid,rss,comm -C mirage -C mihomo`（登录后/当前时刻）；内核侧补充 `/proc/<pid>/status` 的 RssAnon/RssFile、同机最小合成配置对比；RSS 为 OS 观测，随负载波动，单次采样不替代 24h soak。
- 后端压测：`scripts/perf.sh`（mock 内核、临时实例、自带 `--pprof`；10 SSE + 约 10rps REST；5000 连接 / 10s）；第二/三/四轮未重跑。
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

- 真实订阅（base64 URI：1 SS + 5 VLESS Reality，6 节点）+ 真实 mihomo v1.19.34（TUN 关闭）：E2E **PASS=13 / FAIL=0**；生产 6/6 节点延迟 **102–192ms**（临时沙箱早期 346–1735ms 仅参考）；代理 `generate_204` **204，约 48ms**；真实同步 `last_result=no-op`（首次 `reloaded`）、live=`last-good`（`22079a39…`，3612 字节）。
- 以上为功能/延迟验收，不替代 5000 连接压测与 24h soak。

## 5. 2026-12-15 第四轮 v3.1：UI 修复后的堆、内核内存与面板 RSS

### 5.1 浏览器 JS 堆（Chromium CDP GC 后，mock 5000 连接）

| 页面 | v3（第三轮）KiB | v3.1（第四轮）KiB | 说明 |
|---|---:|---:|---|
| 总览（overview） | 2154 | **2126** | 略降；Overview 仅聚合摘要 |
| 连接（connections，完整列表仅此页保留、虚拟渲染 19 行） | 4148 | 4108 | 各页最高；完整列表为功能所需 |
| 代理（proxies） | 2199 | 2200 | 持平 |
| 订阅（subscriptions） | 2247 | 2218 | 略降 |
| 规则（rules） | 2308 | 2281 | 略降 |
| 日志（logs，仅活跃时保留） | 2317 | 2263 | 略降 |
| 流量（traffic） | 2384 | 2349 | 略降 |
| 离开连接页回总览（overview-after） | 2674 | **2613** | 释放完整连接数组后 |

- 500 连接：2.09–2.61MiB；24 连接演示/截图：3.7–4.8MiB；全部远低于 25MB@500 预算；**mock 5000 数据不等同目标机真实复测（仍 ⏳）**。
- 第四轮 UI 变化（Dialog 失焦修复、单节点导入、代理页重构）未引入新依赖/新图表库；堆与第三轮同量级。实现仍为 `summary.ts` 聚合 + 连接/日志按 tab 活跃持有 + `virtualRange` 长列表虚拟化。

### 5.2 mihomo 内核 RSS 实测（第四轮用户疑问）

| 场景 | RSS | 说明 |
|---|---|---|
| 生产 mihomo（真实 6 节点、规则/geodata） | **62.5–71MB（当前 71.1MB）** | RssAnon≈33MB、RssFile≈37.6MB（二进制/geodata 等映射）；Go 运行时 + 规则/映射的正常量级 |
| 同机最小合成配置（1 节点、无 GEOIP） | ≈45.9MB | 基线：内核本身 + 最小规则 |
| 最小配置 + GEOIP + Country.mmdb | ≈46.9MB | geodata 增加约 1MB RSS |
| 旧归档 mihomo（旧布局/旧版本运行期） | 曾≈109MB | 历史观测，不具备直接可比性 |
| 面板进程（生产） | 15–21MB（当前 20.9MB） | 不含 mihomo；登录后 `debug.FreeOSMemory` 归还 argon2id 临时内存 |

- **结论**：60–70MB 是 mihomo 内核 Go 运行时 + 规则/geodata/映射的正常量级，不是面板泄漏或 UI 造成；mihomo 内核不计入面板 80MB 预算。**不建议随意调 `GOGC/GOMEMLIMIT`**（`GOMEMLIMIT` 可限制但会增加 GC/CPU，当前未改动）。
- UI 已将总览「内存占用」改为「内核内存」并注明「内核进程，不含面板；面板进程约 15–20MB」（中英文）；生产 CDP 确认新文案存在、旧“内存占用”不存在。

### 5.3 面板 RSS 修复（`b543ef6`，第三轮起保留）

| 状态 | 面板 RSS（登录后） | 说明 |
|---|---|---|
| 旧面板（旧 `/home/Mirage` 布局） | 约 **20.5MB** | 历史基线 |
| 第三轮修复前（新面板 + 原生 HTTPS/内嵌前端） | 曾达 **≈98MB** | argon2id 校验按 `m=64MiB` 临时分配，Go 堆页未及时归还 OS |
| 第三/四轮（`b543ef6` 起） | **15–21MB（当前 20.9MB）** | 登录后 `debug.FreeOSMemory()` 归还 OS；低于旧面板基线 |
| mihomo 内核 | 62–71MB（当前 71.1MB） | 内核进程；不计入面板预算 |

### 5.4 第四轮预算/测试/截图

- `make web-check`：JS gzip **93.0KB**（≤120）、CSS gzip **14.5KB**（≤15，余量约 0.5KB）；`tsc --noEmit` 与 Vite 构建通过；vitest **10 文件 49 passed**（新增 `profile-utils.test.ts` 5、`proxy-utils.test.ts` 6、`summary.test.ts` +1）。
- 截图：19 张 v3.1 重拍（2026-12-15 15:47–15:55 CST；浅色中文 10 含 login、深色 4、移动 3、英文 2；桌面 1440×1100、总览 1440×1470、登录 1440×1000、移动 390×844）；`SHOT_STRICT=1` console 错误/警告 0、横向溢出 0；mock 数据：代理 2 真实节点、订阅 4 档案 8 节点。
- 后端/脚本：全量 Go 检查（`make check`、xray、race、vet、xray 构建、arm64 交叉构建）全绿；`gofmt -l` 空；Go 测试函数 425（默认 412 / xray 423；本轮后端仅 `Proxy.all` 映射+测试）；`bash -n`/`--help`、一条命令安装/卸载隔离 smoke（含清理/保留/幂等）全绿。
- 生产 CDP：登录 200；9 tab；表单/搜索逐字符 0 失焦；单节点创建→1 节点→删除恢复；代理页分组 2/真实节点 6/无 GLOBAL 等/PROXY 下拉 all 8 项/自动组无下拉/console 0/overflow 0；总览「内核内存」新文案。

### 5.5 未执行/待回填（⏳）

- 24h soak：`scripts/perf.sh --connections 5000 --soak 86400`（目标机 mock；回填本报告与发布清单）。
- 浏览器 JS 堆@5000 目标机/真实规模复测（本轮 mock 5000 已测；mock 不等于真实环境）。
- 第四轮 5000 连接/10s 后端 perf 复测（未重跑；沿用第一轮数据）。
- 生产面板/内核 RSS 长时观测（当前为登录后/瞬时实测 15–21MB 与 62–71MB）。
- 空闲 CPU ≤1% 验证（24h soak 一部分）。

## 6. 已知限制与后续

- CSS 预算余量仅约 0.5KB（14.5/15KB）；新增样式/图表前先跑 `make web-check`，不得放宽阈值。
- Connections 页保留完整连接列表，5000 连接约 4.11MiB（各页最高）；通过「仅此页持有 + 离开释放 + 虚拟渲染」控制，不应在其他页面复制完整列表。
- 面板/内核 RSS 为 OS 观测值，随负载/连接/规则波动；mihomo 62–71MB 为内核进程、不含面板；不以单次采样替代 24h soak。
- 浏览器堆为 mock 数据；真实生产 5000 连接、24h soak 与目标机复测仍未完成（⏳）。
- 后端 perf 与真实 E2E 沿用第一/二轮数据；第四轮仅前端/脚本/代理 `all` 映射变化，未重跑后端压测与真实 E2E。

## 7. 复现

```bash
# 构建与测试（2026-12-15 第四轮最终树）
cd web && npm test && cd .. && make web-check          # 10 文件 49 passed；JS 93.0KB / CSS 14.5KB
make check && go test -tags xray ./... -count=1 && go test -race ./... -count=1

# 浏览器堆（mock；Chromium 156 headless、1440×1100）
# 启动：./mirage serve --mock-core --mock-connections 5000 --listen 127.0.0.1:18099（或 500/24）
# 逐页加载 → CDP HeapProfiler.collectGarbage → Runtime.getHeapUsage；并统计 document.querySelectorAll('*').length
# 离开连接页后回总览再测（overview-after）

# 生产面板/内核 RSS（只读）
ps -o pid,rss,comm -C mirage -C mihomo
grep -E 'RssAnon|RssFile' /proc/$(pgrep -f '/usr/local/bin/mihomo -d /etc/mihomo')/status
curl -sk https://127.0.0.1:8443/healthz; echo          # commit=d5a1d23

# 后端压测（本轮未重跑；历史数据见 §4.1）
make perf                                              # scripts/perf.sh --connections 5000 --duration 10
bash scripts/perf.sh --connections 5000 --soak 300
bash scripts/perf.sh --connections 5000 --soak 86400   # 24h soak（目标机，⏳）

# 真实内核 E2E（手动、不进 CI；真实订阅凭据不入库）
sudo scripts/e2e-real.sh --url '<订阅URL或节点URI>' --mihomo /usr/local/bin/mihomo --geodata /etc/mihomo/Country.mmdb

# 截图与浏览器堆（需 Chromium --remote-debugging-port=9333；mock + 合成数据）
node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
```

- 数据记录：2026-12-15 第一轮压测/构建、第二轮 UI v3 前基线、第三轮 UI v3 前后堆对比/RSS、第四轮 v3.1 堆/内核内存/安装卸载隔离验证；历史 P7 数据保留作对比。未执行项在 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md) 中保持 ⏳。

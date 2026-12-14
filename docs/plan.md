# Mirage 开发计划（v0.1 + 阶段二统一面板 v0.2）

> 状态：v0.1 发布准备完成（未单独发布，内容并入 v0.2.0）；**2026-12-14 进入阶段二并完成 P0–P14 与 O1–O5**：统一项目重构（面板 + 同步器），**v0.2.0/v0.2.1/v0.2.2 已发布（tag 已推送）**，**v0.3.0 发布候选（O5 完成，tag 待用户确认）**；真机验收/24h soak 作为发布后验证回填 · 最后更新 2026-12-14
>
> 配套文档：[设计方案（事实来源）](design.md) · [阶段二调研记录](panel-v2-proposal.md) · [AGENTS.md](../AGENTS.md) · [README](../README.md)
>
> 原则：**文档驱动、小步提交、每个里程碑可独立验证、不引入未验证依赖**。
> 每个里程碑结束时必须能运行一条可复现的验收命令；验收证据（命令 + 输出摘要）记录在本文对应小节。
> 涉及行为变更时，先改 `docs/design.md`，再改代码。

---

## 1. 里程碑总览

| 里程碑 | 交付物 | 验收方式 | 依赖 | 状态 |
|---|---|---|---|---|
| **M0** | 方案、开发计划、AGENTS.md、本地 git 骨架 | 文档链接有效；`git log` 可见提交 | — | ✅ 完成 |
| **M1** | Go 工具链、CLI 骨架、配置加载与校验 | `go build`、`mirage version`、坏配置退出 65 | M0 | ✅ 完成（0ae3b40） |
| **M2** | 订阅拉取（HTTP）与本地解析 | 假面板单测覆盖 200/401/404/5xx/超时；`sync --dry-run` 打印 base（M3 起为渲染后的候选） | M1 | ✅ 完成（f2c222c） |
| **M3** | 合并引擎（overlay + 指令 + 默认分组） | golden 测试全绿；两次渲染字节一致 | M2 | ✅ 完成（4dee1f8） |
| **M4** | 补丁引擎（Reality 适配） | 表驱动单测；非法正则 65；顺序覆盖语义 | M3 | ✅ 完成（405c898） |
| **M5** | 本地校验 + `mihomo -t` + 原子写 + 全链路 dry-run | 假二进制注入 0/1 退出码测试；失败时 live 不变 | M4 | ✅ 完成（cc0b4de） |
| **M6** | 热重载、探测、回滚、状态与幂等 | 失败矩阵每行有测试；假 controller 注入失败可回滚 | M5 | ✅ 完成（19e42a8） |
| **M7** | init/status/rollback、systemd units、install.sh | `init` 产物合法；`systemd-analyze verify`；install 幂等 | M6 | ✅ 完成（0498120） |
| **M8** | 真机验收、POC 回填、README/CHANGELOG、v0.1.0 tag | 发布验收清单全过（§7） | M7 + POC | ⏳ 待用户 VPS 真机验收（发布准备已就绪） |

> 时间线不是重点：M1–M6 每步都可独立运行/回滚；任何一步卡住不阻塞前面成果的可用性。

**阶段二总览（2026-12-14 起，统一项目重构：面板 + 同步器）**

| 里程碑 | 交付物 | 验收方式 | 状态 |
|---|---|---|---|
| **P0** | OpenAPI 契约、mihomo mock、`internal/panel` 骨架、`serve` 空壳、`web/` 脚手架、预算脚本 | `make check`、`make web-check`、`serve --mock-core` 可启动 | ✅ 完成（a91f9aa） |
| **P1** | hub + mihomo 只读（总览/流量/连接/代理/规则/日志）+ SSE + 前端总览/连接/流量 | 单上游流；500 连接渲染预算；mock 集成测试 | ✅ 完成（340143d） |
| **P2** | 交互操作（关连接/切换/测速/provider/规则禁用/日志级别） | 操作幂等、错误可读、UI 状态一致 | ✅ 完成（d97e3e2，见 §11.5） |
| **P3** | mihomo 配置安全下发（双模式编辑、`-t`、diff、apply、回滚） | 坏配置不落 live；回滚三场景 | ✅ 完成（cc475b8，见 §11.5） |
| **P4** | Xray v1（gRPC 统计、配置校验/应用/重启、降级） | 沙盒 xray-core 集成 | ✅ 完成（`b7d9275`；统计 + 配置下发/重启/回滚 + tag 聚合） |
| **P5** | 体验（主题/i18n/移动端/可访问性） | 移动端可用、对比度检查 | ✅ 完成（`f2bf6a7`；主题/i18n/移动端/可访问性 + 5 个 vitest） |
| **P6** | 安全运维（auth/TOTP/限流/审计、systemd、install.sh） | 安全清单、systemd 沙箱 | ✅ 完成（`4944968`；auth/CSRF/TOTP/限流/systemd 面板 + install.sh --panel） |
| **P7** | 性能专项（5k 压测、soak、预算门禁） | 全部预算达标；24h 长跑列入 P8 发布清单 | ✅（`04a80a7`，见 §11.5） |
| **P8** | v0.2.0 发布 | 发布 checklist | ✅（tag `v0.2.0` 已推送，见 §11.5 P8；真机/24h 发布后回填） |

> 阶段二详情与 P0 任务清单见 **§11**；设计决策见 design §16（D12–D16）。

---

## 2. 里程碑详情

### M0 文档与仓库骨架（已完成）

任务：

- [x] 方案文档 `docs/design.md`（架构、D1–D11 决策、配置模型、流水线、安全、POC 清单）
- [x] 开发计划 `docs/plan.md`（本文件）
- [x] 协作者公约 `AGENTS.md`
- [x] 用户向 `README.md` 骨架
- [x] 本地 git 初始化（`main` 分支，无 remote）

验收证据：

```
$ git log --oneline
初提交  docs: 初始化方案、开发计划与 AGENTS.md
$ ls docs AGENTS.md README.md .gitignore
```

### M1 Go 工具链、CLI 骨架与配置加载

交付：

- 安装 Go 1.24+（开发机 Debian 13：`apt-get install golang-go`，已验证候选 1.24；备选官方 tarball）。
- `go mod init github.com/cmsolcn/mirage`（owner=cmsolcn，2026-12-04 确认）；`go 1.24`；依赖仅 `gopkg.in/yaml.v3`；`CGO_ENABLED=0`。
- 目录骨架：`cmd/mirage`、`internal/{app,cli,config,log,model,version}`（后续功能包在 M2–M6 按 design §4.3 补充）。
- CLI 骨架：子命令 `init / sync / status / rollback / version` 的解析、`--help`、退出码映射（64/65/71 等）。
- `internal/config`：`sources.yaml` / `overlay.yaml` / `patches.yaml` 的严格解析（`KnownFields`）、默认值、绝对路径校验、时长解析、错误信息带文件名与行号。
- `internal/log`：`slog` 初始化、级别、脱敏帮助函数（先实现 `RedactURL` / `RedactSecret` 的单测）。
- `Makefile`：`build / test / vet / fmt / lint / clean`。
- 单测：配置解析成功/失败矩阵；CLI 参数错误退出 64；`mirage version` 输出含版本与 commit。

验收：

```bash
go build ./... && go vet ./... && go test ./...
./mirage version
./mirage sync --dir /nonexistent; echo $?    # 65 或 71，信息清晰
gofmt -l .                                   # 空
```

风险：无重大风险；Go 安装失败可用官方 tarball。

验收证据（2026-12-04，commit `0ae3b40`）：

```
$ make check
ok  github.com/cmsolcn/mirage/internal/app      0.003s
ok  github.com/cmsolcn/mirage/internal/cli      0.003s
ok  github.com/cmsolcn/mirage/internal/config   0.006s
ok  github.com/cmsolcn/mirage/internal/log      0.001s
$ ./mirage version
mirage 0.1.0-dev (commit d60cda3, built 2026-12-04T09:19:45Z)
$ ./mirage sync --dir /nonexistent; echo $?
71
```

### M2 订阅拉取

交付：

- `internal/fetch`：HTTP GET、总超时、有限重试（网络/5xx）、响应体上限 3 MiB、`Content-Type` 容错、响应头提取（`Profile-Update-Interval`、`Subscription-Userinfo`）。
- 错误分类（design §7.2）：401/403/404 → 69；超时/5xx → 75；HTML/非 YAML/空 `proxies` → 69；URL 脱敏。
- `internal/app`：`sync` 实现到"拉取 + 解析 + L1 基础检查"为止；`--dry-run` 把 base YAML 打到 stdout（日志走 stderr；M3 起改为输出合并后的候选配置）。
- 测试：`httptest` 假面板；合成订阅 fixture（含 vless/reality 节点，假 UUID、example.com）。
- 记录 POC-1 输出作为 fixture 参考（脱敏后入库 `internal/testdata/subscription.sample.yaml`）。
- 按 POC-1 实测（design §12.2）构造 fixture：base 仅含 `proxies`/`proxy-groups`/`rules`，节点名带流量后缀；响应头含 `Profile-Update-Interval` 与 `Subscription-Userinfo`。

验收：

```bash
go test ./internal/fetch/... ./internal/app/...
./mirage sync --dry-run --dir /tmp/mirage-test   # 需要伪造 sources.yaml
```

风险：真实 3x-ui 输出与合成 fixture 差异 → 尽早执行 POC-1 并回填 fixture（每次差异都会暴露合并逻辑假设错误）。

验收证据（2026-12-04，commit `f2c222c`）：

```
$ make check
ok  github.com/cmsolcn/mirage/internal/app      0.005s
ok  github.com/cmsolcn/mirage/internal/cli      0.013s
ok  github.com/cmsolcn/mirage/internal/fetch    0.253s
$ ./mirage sync --dir /tmp/m2dir --dry-run | wc -c
502
$ # 真实订阅（脱敏记录）：200、502 B、1 proxy、interval=12h，退出码 0
$ # 真实面板错误路径 404 → 69；本地连接拒绝（重试后）→ 75
```

注：M2 阶段 `sync` 尚未接下发流水线，非 `--dry-run` 成功拉取后返回 70 并提示 M3–M6 边界；`--dry-run --output` 以 0600 写候选文件。

### M3 合并引擎

交付：

- `internal/merge`：
  - 深合并（map 递归 / 数组替换 / overlay 覆盖标量）；
  - 指令：`prepend/append-rules`、`prepend/append-proxies`、`prepend/append-proxy-groups`；
  - 禁止键检查（overlay 中 `proxies`、`proxy-providers` → 65）；
  - 占位填充（`[]` 与 `*`/`$ALL` → 节点名单，design §6.7）；
  - 默认分组生成（D9）、默认规则生成；
  - 悬空引用检查（rules 引用不存在的分组/节点 → 78）。
- 渲染器：确定性 YAML 输出（D11）；同一输入渲染两次字节一致。
- golden 测试：`internal/merge/testdata/*.golden.yaml` 覆盖指令组合、类型冲突、缺失键、空 proxies。

验收：

```bash
go test ./internal/merge/... -run . -count=1
# 同一 fixture 连续渲染两次 diff 为空
```

风险：数组语义边界（用户期望"追加"却写了覆盖）→ 报错信息必须给出"改用 prepend/append 指令"的修复建议（merge.go 中重名节点提示已显式给出该建议）。

验收证据（2026-12-04，commit `4dee1f8`）：

```
$ make check
ok  github.com/cmsolcn/mirage/internal/app      0.006s
ok  github.com/cmsolcn/mirage/internal/cli      0.010s
ok  github.com/cmsolcn/mirage/internal/merge    0.004s
$ go test ./internal/merge/... -run TestMergeDeterministic -count=5
ok  github.com/cmsolcn/mirage/internal/merge
$ # golden 5 份：minimal / defaults / full / placeholders / anchor
$ # 真实订阅 dry-run：200、502 B、1 proxy → 候选 564 B；mihomo -t 通过，退出码 0
$ # 断言：同输入两次 Render 字节一致；锚点 fixture 渲染无 &/* 残留
```

### M4 补丁引擎

交付：

- `internal/patch`：规则编译（非法正则 → 65）、`match` AND 语义、`set` 点路径、`delete` 点路径、按顺序覆盖、空 match 警告。
- 按 POC-2 结果落定 `deploy/patches.example.yaml` 模板：默认留空（该面板 Reality 字段齐全），注释中保留 Reality 缺失时启用补齐的示例。
- 与 merge 的集成测试：base + overlay + patches → 预期 candidate（golden）。

验收：

```bash
go test ./internal/patch/... ./internal/merge/...
# golden 中 reality 节点含 support-x25519mlkem768 / udp 等目标字段
```

风险：POC-2 已回填（design §12.3）：测试面板无需 patch，模板留空但引擎能力保留；golden 仍须覆盖 set/delete/顺序覆盖，以便其他面板缺失字段时直接启用模板。

状态：✅ 完成（commit `405c898`）。

验收证据（2026-12-04）：

```
$ go test ./internal/patch/... ./internal/merge/... -count=1
ok  github.com/cmsolcn/mirage/internal/patch
ok  github.com/cmsolcn/mirage/internal/merge
$ make check
ok  github.com/cmsolcn/mirage/internal/{app,cli,config,fetch,log,merge,patch}  # gofmt 干净
$ ./mirage sync --dir <临时目录> --dry-run --output candidate.yaml   # 真实订阅，临时目录已清理
拉取订阅成功 http_status=200 bytes=502 profile_update_interval_hours=12 proxy_count=1
候选配置已写出 bytes=564；exit=0
$ mihomo -t -f candidate.yaml
configuration file ... test is successful
```

集成 golden：`internal/app/testdata/m4/{overlay,patches,candidate.golden}.yaml`（merge+patch+render 全链路，含 Reality 字段补齐与 delete）。

### M5 校验、原子写与全链路 dry-run

交付：

- `internal/validate`：L1 检查清单（design §9.1）；`mihomo -t -f <tmp>` 调用（超时、stderr 截断、退出码映射 78）；二进制解析顺序；环境错误 71。
- `internal/fsutil`：同目录临时文件、写入、`chmod 0640`、`chown root:mihomo`（组不存在则警告）、`fsync` 文件与目录、`rename` 原子替换。
- `sync` 全链路（写临时 + 内核校验 + 原子替换），`--dry-run` 不写 live；失败时 live 字节不变（测试断言）。
- 测试用 stub `mihomo` 脚本（返回 0/1/超时）；可选：真实 mihomo 二进制本地跑 POC-3。

验收：

```bash
go test ./internal/validate/... ./internal/fsutil/... ./internal/app/...
# 注入 -t 失败：退出 78；live config 文件 hash 前后一致
```

风险：POC-3 已回填（design §12.4/§12.7）：`-t -f` 可用、`-d` 可选；live config 必须位于 mihomo `-d` 目录内（SAFE_PATHS 限制）。不同版本差异仍需在 M8 兼容表中记录。

验收证据（2026-12-04，commit `cc0b4de`）：

```
$ make check
CGO_ENABLED=0 go build ./...
go vet ./...
go test ./... -count=1
ok  github.com/cmsolcn/mirage/internal/app      0.010s
ok  github.com/cmsolcn/mirage/internal/cli      0.215s
ok  github.com/cmsolcn/mirage/internal/fsutil   0.002s
ok  github.com/cmsolcn/mirage/internal/validate 0.034s
$ ./mirage sync --dir /tmp/m5-smoke       # 真实订阅 + mihomo v1.19.34（临时目录，用后删除）
exit=0
live /tmp/m5-smoke/config.yaml  权限 0640
/tmp/mirage-poc/mihomo -d /tmp/m5-smoke -t -f /tmp/m5-smoke/config.yaml
  -> configuration file ... test is successful
内核校验失败注入（stub mihomo 退出 1）：退出码 78，live 字节不变，临时文件已删除
```

注：本机无 `mihomo` 属组时按 design §8 约定告警并跳过 `chown`（冒烟输出含该 WARN）。

### M6 热重载、探测、回滚、状态与幂等

交付：

- `internal/deploy`：controller 客户端（`PUT /configs?force=true`、`GET /version`、Bearer secret）、可选连通性探测（经 mixed-port）、自动回滚（§8.2）、`reload_pending` 处理。
- `internal/state`：`state.json` 原子读写、`flock` 排它锁、`no-op` 判定（D10）、`last-good` 更新规则（§8.1）。
- `--no-reload` 语义（§7.3）与开机路径。
- POC-3 已回填：`PUT /configs` 的 `path` 必须位于 mihomo `-d` home 内；重载返回 4xx/5xx 一律按失败回滚。
- 假 controller（`httptest`）覆盖失败矩阵：重载 400/超时/回滚失败/controller 不可达/probe 失败/锁竞争。

验收：

```bash
go test ./internal/deploy/... ./internal/state/... ./internal/app/... -count=1
# 对照 design §7.1 失败矩阵，每行有对应测试
```

风险：回滚路径本身出错 → 必须有"回滚失败 = 70 + 明确日志"测试；不能只测 happy path。

实现备注：

- 退出码：no-op = 0、`--no-reload` 成功 = 0（`reload_pending=true`）、重载/探测失败且回滚成功 = 75、回滚失败 = 70、锁竞争 = 75（跳过本次）、缺少 `external-controller`/`secret` = 65。
- `--dry-run` 不触 controller、不写 live、不动 state；mihomo 不可用时降级为仅 L1 并警告（design §7.4）。
- `--force` 跳过 no-op；`reload.mode=none` 与 `--no-reload` 同义。
- 连通性探测默认关闭（design §9.3）；开启时经 `127.0.0.1:<mixed-port>` 访问 probe.url。

验收证据（2026-12-04，commit `19e42a8`）：

```bash
$ make check
ok  github.com/cmsolcn/mirage/internal/app      0.026s
ok  github.com/cmsolcn/mirage/internal/cli      0.388s
ok  github.com/cmsolcn/mirage/internal/deploy   0.006s
ok  github.com/cmsolcn/mirage/internal/state    0.004s
# 其余包略，全部通过；gofmt -l . 为空

# 真实环境（mihomo v1.19.34 + 真实订阅；临时目录已清理）：
$ ./mirage sync --dir /tmp/m6-smoke/input ; echo $?
0    # 首次：1 node / 502B → L1 + mihomo -t 通过 → live 773B 0640 → PUT /configs 204 → 探测 v1.19.34
$ ./mirage sync --dir /tmp/m6-smoke/input ; echo $?
0    # 二次：sha 未变 + controller 健康 → no-op，未重载
$ kill <mihomo>; ./mirage sync --dir /tmp/m6-smoke/input ; echo $?
70   # 热重载与回滚重载均连接失败：退出 70，live 字节未变，state last_result=error
```

### M7 init、status、rollback 与 systemd 交付

交付：

- `mirage init`：交互式 + `--non-interactive`（flags: `--panel-url/--sub-id/--url/--mihomo/--dir/--force`）；生成 `sources.yaml`（0600，含随机 controller secret 的 overlay 模板）、`overlay.yaml`、`patches.yaml`；已存在时拒绝覆盖除非 `--force`。
- `mirage status`：人类可读 + `--json`（schema 稳定，与 state.json 对齐）；controller 在线探测（超时短，不阻塞）。
- `mirage rollback`：恢复 last-good 并重载，打印结果。
- `deploy/`：`mirage-sync.service`、`mirage-sync.timer`、`mihomo.service.example`、`sources.example.yaml`、`overlay.example.yaml`、`patches.example.yaml`。
- `scripts/install.sh`：`set -euo pipefail`；安装二进制到 `/opt/mirage`；创建目录与权限；安装 units；可选 `--init`；幂等；提供 `--uninstall` 说明。
- `systemd-analyze verify` 校验 unit；shellcheck（若可用）。

验收：

```bash
./mirage init --non-interactive --url https://example.com/mihomo/FAKE --dir /tmp/mirage-init
./mirage status --json --dir /tmp/mirage-init | jq .schema
systemd-analyze verify deploy/mirage-sync.service deploy/mirage-sync.timer
bash -n scripts/install.sh
```

风险：init 覆盖用户已有配置 → 默认拒绝 + `--force` 二次确认；install.sh 改系统文件需要 root，文档写明。

验收证据（2026-12-04，commit `0498120`）：

```text
$ ./mirage init --non-interactive --url https://panel.example.com:2096/mihomo/FAKE --dir /tmp/mirage-m7
初始化完成：/tmp/mirage-m7
  created  /tmp/mirage-m7/sources.yaml
  created  /tmp/mirage-m7/overlay.yaml
  created  /tmp/mirage-m7/patches.yaml
# 三者权限均为 0600；overlay 含 32 位随机 hex secret

$ ./mirage status --dir /tmp/mirage-m7 --json
{
  "schema": 1,
  "reload_pending": false,
  "source": {},
  "controller": {},
  "mihomo": {"validate_ok": false}
}
$ echo $?
0

$ ./mirage rollback --dir /tmp/mirage-m7; echo $?
71   # 尚无 last-good（首装）

$ make check
ok  github.com/cmsolcn/mirage/internal/app     0.032s
ok  github.com/cmsolcn/mirage/internal/cli     0.441s
ok  github.com/cmsolcn/mirage/internal/deploy  0.007s
ok  github.com/cmsolcn/mirage/internal/state   0.003s
ok  github.com/cmsolcn/mirage/internal/validate 0.043s
# 其余包同样 ok；gofmt 无输出

$ bash -n scripts/install.sh && echo syntax-ok
syntax-ok

# systemd-analyze verify 要求 ExecStart 路径存在；以临时副本替换路径后验证通过：
$ systemd-analyze verify /tmp/mirage-verify/mirage-sync.service \
    /tmp/mirage-verify/mirage-sync.timer /tmp/mirage-verify/mihomo.service; echo $?
0
```

说明：`init` 的交互模式另有测试覆盖（stdin 两行 → 合成 `https://<panel>/mihomo/<sub-id>`）；`status --json` 直接序列化 `state.json` 结构（schema 1），字段与 state.json 对齐。

### M8 真机验收与 v0.1 发布

交付：

- 执行 POC-1 ~ POC-5 并回填 `design.md §12.7`。
- 真机安装演练：全新环境从 `install.sh` 到 timer 首次成功；重启机器验证 `ExecStartPre` 路径。
- 故障演练（design §12.6）全部通过。
- 文档：README（安装/快速开始/配置说明/故障排查）、CHANGELOG.md、LICENSE（待用户确认，建议 MIT）。
- 打本地 annotated tag `v0.1.0`（不 push）。

当前进度（2026-12-04）：

- ✅ 已完成：`scripts/e2e-real.sh`（默认关闭 TUN、沙箱目录、含故障演练；`--geodata` 支持 geodata 预置/自动探测，缺失时沙箱降级替换 GEOIP 规则）；README 用户文档重写（含 geodata 故障排查）；CHANGELOG.md；`docs/release-checklist.md`（gate 逐项状态、发布步骤、沙箱环境与限制）；`make check` 全绿；错误码矩阵 18/18 PASS（sync/status/rollback，真实二进制 + 真实 mihomo，假面板/假 controller）。 另：跨架构 linux/amd64、linux/arm64 静态交叉构建通过，`go test -race ./...` 全绿。 `install.sh` 全流程 sandbox（mount namespace + stub systemctl）验证通过：首装 `--init` 生成 3 个 0600 输入、重复安装幂等、`--enable`、`--uninstall` 保留配置。 另在假环境（stub systemctl + 真实 mihomo + 假面板）用安装产物跑通 `install.sh --init`→`sync --no-reload`→启动 mihomo→完整 sync（reloaded）→no-op→`status`→`rollback` 全链路（沙箱关闭 TUN）。
- 🔍 本地验收实例（2026-12-04）：应要求启动真实订阅 + mihomo v1.19.34 实例，Web 面板（metacubexd）/controller 在线、sync/热重载/no-op 证据已记录（[release-checklist](release-checklist.md)），等待用户反馈验收结果。
- ✅ 2026-12-04 用户确认：VPS 为 **Debian 12 arm64**（用户自行跑脚本）、面板验收通过、LICENSE=**MIT**、GitHub owner=`cmsolcn`；module path 已全仓库替换为 `github.com/cmsolcn/mirage`，新增 MIT `LICENSE` 与 GitHub Actions CI，README 更新仓库地址/平台/许可证。
- ⏳ 阻塞（需用户执行）：POC-4 TUN 真机冒烟、真机安装→重启→timer 连续 2 次、真机故障演练（用户执行 `scripts/e2e-real.sh` 后回填）；GitHub 仓库创建与 `git push`/tag 需用户在 GitHub 侧执行（本环境无凭据）。因此**未打 tag**、未编造真机结论。

验收证据：

```bash
$ make check
ok  github.com/cmsolcn/mirage/internal/app    ...   # 12 个包全绿，gofmt 无输出

$ bash -n scripts/install.sh scripts/e2e-real.sh; echo $?
0

$ scripts/e2e-real.sh --url <假面板> --mihomo /tmp/mirage-poc/mihomo
... e2e-real: PASS=13 FAIL=0
# 覆盖：dry-run + 真实 mihomo -t、--no-reload 首写 live、controller 就绪、
# 完整重载 sync、第二次 no-op、面板不可达 75 且 live 不变、--no-reload 失败 0、恢复一致、无 secret 泄露

$ systemd-analyze verify <临时副本，ExecStart 指向现有二进制>; echo $?
0

# 沙箱错误码矩阵（/tmp/matrix.sh，18 项）：--no-reload 0/69、坏 YAML 69 且 live 不变、
# 404→69、500→75、dry-run 降级 0、--output 用法 64、status 坏 state→71、
# rollback 无 last-good→71、controller 不可达→70（回滚失败需人工介入）、锁占用→75
== matrix PASS=18 FAIL=0 ==
# 注：沙箱无 geodata，矩阵把 GEOIP 规则换为 IP-CIDR，避免 mihomo -t 联网下载 MMDB 超时；
# 真实环境请预置 geodata 或使用 e2e-real.sh --geodata。

$ CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /tmp/mirage-arm64 ./cmd/mirage
$ file /tmp/mirage-arm64   # ELF aarch64, statically linked
$ CGO_ENABLED=1 go test -race ./... -count=1   # 全绿

$ unshare -m bash -c '<stub systemctl>; bash scripts/install.sh --init ...; bash scripts/install.sh; bash scripts/install.sh --uninstall'
# 首装生成 3 个 0600 输入；幂等安装保留用户修改；--enable 调 systemctl；卸载删除 units 保留配置
```

验收：见 §7 发布 gate；真机记录模板见 [`docs/release-checklist.md`](release-checklist.md)。

---

## 3. 规划仓库结构

```
Mirage/
├── AGENTS.md
├── README.md
├── LICENSE                  # M8 确定
├── CHANGELOG.md             # M8
├── Makefile                 # M1
├── go.mod / go.sum          # M1
├── cmd/
│   └── mirage/main.go       # M1
├── internal/
│   ├── cli/                 # 子命令与参数（M1/M7）
│   ├── app/                 # 流水线编排（M2–M6）
│   ├── config/              # 输入加载与校验（M1）
│   ├── fetch/               # 订阅 HTTP 拉取（M2）
│   ├── merge/               # 深合并/指令/默认分组（M3）
│   ├── patch/               # 节点补丁（M4）
│   ├── validate/            # L1 + mihomo -t（M5）
│   ├── deploy/              # 原子写/重载/探测/回滚（M5–M6）
│   ├── state/               # state.json/锁/幂等（M6）
│   ├── fsutil/              # 原子文件工具（M5）
│   ├── log/                 # slog 与脱敏（M1）
│   ├── version/             # 版本注入（M1）
│   ├── model/               # 共享类型（M1）
│   └── testdata/            # 合成 fixture（M2+）
├── deploy/
│   ├── mirage-sync.service
│   ├── mirage-sync.timer
│   ├── mihomo.service.example
│   ├── sources.example.yaml
│   ├── overlay.example.yaml
│   └── patches.example.yaml
├── scripts/
│   ├── install.sh           # M7
│   └── e2e-real.sh          # M8（手动，真实环境）
└── docs/
    ├── design.md
    └── plan.md
```

## 4. 测试策略

| 层级 | 范围 | 工具 | 运行时机 |
|---|---|---|---|
| 单元测试 | merge/patch/config/state/fsutil/log 等纯逻辑 | `go test`，表驱动 + golden | 每次提交 |
| 集成测试 | fetch/app/validate/deploy：假面板 + 假 controller + stub mihomo + `t.TempDir()` | `httptest`、`exec` 指向临时脚本 | 每次提交 |
| 端到端（本地） | `mirage init` → `mirage sync --dry-run` → 完整 sync（假 controller、stub 内核） | `go test ./internal/app`；`scripts/e2e-real.sh` 沙箱模式 | 里程碑结束 |
| 真机 E2E | 真实 3x-ui + mihomo + TUN | `scripts/e2e-real.sh`（手动，需 POC 环境） | M8 / 发布前 |

规则：

- 单元/集成测试**不得**访问真实网络、真实面板、真实 `/etc` 或真实 mihomo 进程。
- 外部副作用（HTTP、exec、文件、时钟）通过接口注入；生产实现与测试实现同名不同包。
- golden 文件更新必须人工 review diff（脚本提供 `-update` flag）。
- 一次只测一个行为；失败信息必须能定位到步骤。

## 5. Git 与提交节奏

- 本地仓库，`main` 分支直进（单人项目）；大改动用 `feature/<name>` 分支。
- 每个任务一个提交；提交信息 Conventional Commits（`feat/fix/docs/test/refactor/chore`），中文描述可用。
- 提交前必须通过：`go build ./... && go vet ./... && go test ./... && gofmt -l .`（空输出）。
- remote 已配置为 `git@github-mirage:cmsolcn/Mirage.git`；用户已授权 push（2026-12-04），改历史仅限用户明确要求且必须 `--force-with-lease`；**打 tag 后禁止改写历史**。
- `v0.1.0` tag 待 VPS 真机验收后打；阶段二发布 `v0.2.0`。
- 版本号来源通过 `-ldflags -X` 注入；`mirage version` 输出 `version / commit / build date`。

## 6. 风险登记

| # | 风险 | 概率 | 影响 | 缓解 |
|---|---|---|---|---|
| R1 | 3x-ui 订阅输出字段/结构漂移，merge 假设失效 | 中 | 高 | POC-1 尽早；订阅解析保持 `map[string]any` 前向兼容；golden 定期用真实输出复核 |
| R2 | Reality/MLKEM 字段缺失或版本不兼容 | 中 | 高 | POC-2/3；patch 引擎兜底；文档记录已验证版本 |
| R3 | 误回滚（探测误判把好配置换回旧配置） | 中 | 中 | 连通性探测默认关闭；回滚仅由重载失败触发；`status` 可见 |
| R4 | 文件权限/属组错误导致 mihomo 无法读配置 | 低 | 高 | 显式 chmod/chown + 集成测试断言；POC-4 真机验证 |
| R5 | 回滚路径自身失败导致断网 | 低 | 高 | 回滚失败退出 70 + 明确恢复命令；last-good 仅在成功后被覆盖；M8 演练 |
| R6 | 合成 fixture 与真实输出差异导致后期返工 | 中 | 中 | POC-1 后立即用脱敏真实样本替换 fixture |
| R7 | GitHub 下载 mihomo/依赖网络不稳定 | 中 | 低 | 测试用 stub；真机安装时手动/镜像下载；源码构建不依赖网络（vendor 可后续加） |
| R8 | systemd 沙箱 `ProtectSystem=strict` 与写路径冲突 | 低 | 中 | `ReadWritePaths` 显式列 `/etc/mihomo /var/lib/mirage`；M7 `systemd-analyze verify` + M8 真机 |
| R9 | 订阅 URL/sub-id 泄露（日志/状态/命令行） | 低 | 高 | 统一脱敏函数 + 单测；代码评审红线；发布前 `journalctl`/`ps` 检查 |
| R10 | 阶段二范围蔓延（多租户/计费/订阅转换器/多面板编排） | 中 | 中 | design N9/N10 + §16 范围 + AGENTS 红线 5；新需求先进入 P8 后评估 |
| R11 | 面板成为常驻攻击面（弱口令/未授权访问/CSRF） | 中 | 高 | 默认仅 `127.0.0.1`；argon2id + session + CSRF + 限流 + 可选 TOTP；TLS 反代；P6 安全审计 |
| R12 | 前端依赖膨胀导致包体/内存超预算 | 中 | 中 | D13 技术栈约束；`package-lock`；`make web-check` gzip 门禁；P7 收紧 |
| R13 | 单例上游流/SSE fan-out 被慢客户端拖垮 | 中 | 中 | 环形缓冲 + 慢客户端丢帧 + 事件限频；P7 压测/soak |
| R14 | 面板配置下发绕过 sync 安全语义 | 低 | 高 | D15 强制同流水线；复用 validate/deploy/fsutil；P3/P4 故障注入 |

## 7. POC 与发布 Gate

### 7.1 人工依赖（用户执行或提供输出）

- **POC-1** 订阅输出形态（design §12.2）→ 阻塞 M2 fixture 定稿。
- **POC-2** Reality 字段（§12.3）→ 阻塞 M4 补丁模板定稿。
- **POC-3** `mihomo -t` 与 `PUT /configs`（§12.4）→ 阻塞 M5/M6 参数定稿。
- **POC-4** TUN 冒烟（§12.5）→ 阻塞 M8 真机验收。目标 VPS 已确认为 **Debian 12 arm64**（2026-12-04），由用户执行 `scripts/e2e-real.sh` 并回传结果。

> 在 POC 完成前，代码按文档假设推进，但所有"实测结论"不得编造；相关结论在 design §12.7 留空，POC 后回填。

### 7.2 v0.1.0 发布 Gate（全部满足才打 tag）

- [x] `go build ./... && go vet ./... && go test ./... -count=1 && gofmt -l .` 全绿
- [x] `mirage init --non-interactive` → `mirage sync` 在假环境全链路通过（app/cli 单测 + 沙箱 e2e-real 13/13）
- [ ] 真机：安装 → 首次同步 → 重启机器 → timer 正常工作（连续 ≥ 2 次成功）
- [ ] 故障演练（design §12.6）真机全部按预期（沙箱/单测已覆盖）
- [x] `systemd-analyze verify` 两个 unit 通过（临时替换 ExecStart 路径后 exit 0）
- [ ] 日志/state/ps 无 sub-id、secret、节点凭据泄露（代码与沙箱已查，真机待查）
- [x] README 能让陌生用户按步骤装好；故障排查覆盖常见错误码
- [x] CHANGELOG、LICENSE（MIT，2026-12-04 确认）就绪；版本号/tag 命令已备，tag 待真机验收后打
- [x] 用户确认发布到 GitHub（owner=cmsolcn、module path 已替换、LICENSE=MIT，2026-12-04）；仓库创建与 push 需用户凭据执行

## 8. v0.2 / v0.3 Backlog（本版不做）

> **2026-12-14 更新**：本节的 v0.2 条目已被阶段二 P 系列（§11）部分取代/吸收（面板与交互）。保留作历史参考；未吸收项（多订阅聚合、3x-ui API 模式、rootless、自适应调度等）仍属 v0.2 之后的候选。

**v0.2（可用性增强）**

- 3x-ui 面板 API 模式（`/panel/api/inbounds/list` + Bearer token）：按 inbound/client 精细编排。
- 多订阅聚合（多个 3x-ui / 多个 sub-id）。
- 分组 `include` 正则自动生成（按地区/机场命名）。
- `Profile-Update-Interval` 自适应调度（timer 动态调整或 sync 内部跳过）。
- 连通性探测增强（分组级 url-test 结果读取、失败节点剔除）。
- rootless 运行模式（mirage 用户 + 组权限）。
- metacubexd UI 安装步骤自动化（校验和可选）。
- 健康检查失败自动降级（切换应急配置）。

**v0.3（控制面）**

- `mirage use <group> <node>`：通过 controller API 切节点。
- `mirage status` 渲染流量/到期、节点延迟。
- 多面板/多 client 策略编排。
- `SUBSCRIBE` 风格事件（3x-ui webhook 出现后）。

## 9. 工作量估算（参考）

| 里程碑 | 估计（人日） | 说明 |
|---|---|---|
| M1 | 0.5 | 工具链 + 骨架 + 配置解析 |
| M2 | 0.5 | HTTP + 解析 + fixture |
| M3 | 1.0 | 合并语义与 golden 是质量重点 |
| M4 | 0.5 | 补丁引擎小，模板依赖 POC |
| M5 | 1.0 | 校验/原子写/全链路 |
| M6 | 1.0 | 重载/回滚/状态是风险重点 |
| M7 | 1.0 | init/status/units/install.sh |
| M8 | 0.5–1.0 | 真机验收 + 文档 |
| **合计** | **6–7** | 不含 POC 环境等待时间 |

> 估时用于排期参考；实际以里程碑验收为准，不为了赶工跳过失败路径测试。

## 10. 下一步（P8 启动，2026-12-14）

1. 阶段二已确认：面板并入 Mirage 仓库、Mirage 重构为「面板 + 同步器」统一项目、Xray 直连（design D12–D16）。
2. P0 已完成（`a91f9aa`，证据见 §11.2）→ P1 已完成（`340143d`）→ P2 已完成（`d97e3e2`）→ P3 已完成（`cc475b8`）→ P4 已完成（`b7d9275`）→ P5 已完成（`f2bf6a7`）→ P6 已完成（`4944968`）→ P7 已完成（见 §11.5 P7 证据）→ 现在进入 P8（v0.2.0 发布：发布清单/截图/CHANGELOG/Release amd64+arm64）。
3. 与 v0.1 发布并行：v0.1.0 tag 仍等用户 VPS 真机验收（§7.2），不阻塞 P 系列。
4. P8 当前状态（2026-12-14）：`make release` 已产出 linux/amd64+arm64（普通与 xray）二进制与 `dist/SHA256SUMS`；[v0.2.0 发布说明](release-notes-v0.2.0.md)/[发布清单](release-checklist-v0.2.0.md)/CHANGELOG/本证据块已就绪；登录页真实截图已入库。
5. P8 已完成（2026-12-14）：`make release` 产物、发布说明/清单、CHANGELOG、截图与浏览器堆证据就绪；用户指令「继续并完成目标」后已打 annotated tag `v0.2.0` 并推送（产物对应源码 `573df24`；tag 提交仅含文档收尾）；GitHub Release 正文/附件待网页上传（本机无 gh/token）。
6. 发布后验证（待回填，不阻塞发布）：①目标机 **24h soak 与浏览器 JS 堆 ≤25MB@500**；②VPS 真机验收（POC-4/POC-5、安装/重启/timer，同 v0.1 §7.2）；③`v0.1.0` 不单独发布，其同步器内容随 v0.2.0 交付。

---

## 11. 第二阶段：统一面板重构（P0–P8）

> 依据：design §16（D12–D16）、[调研记录](panel-v2-proposal.md)（已采纳 2026-12-14）。
> 原则：**同步器不回归**——`mirage sync` 的 CLI/退出码/状态文件保持不变，每个 P 结束都要跑 sync 全量测试；面板按 P 小步提交，每步带可复现验收与预算门禁。

### 11.1 P0–P8 交付与验收

| P | 交付 | 验收命令 / 证据 | 估时 |
|---|---|---|---|
| P0 | `api/openapi.yaml`、mihomo mock、`internal/panel` 骨架、`serve` 空壳、`web/` 脚手架、预算脚本 | `make check`；`serve --mock-core` 启动且 `/api/v1/meta` 200；`make web-check` 可用 | 2–3d |
| P1 | hub + mihomo adapter 只读；SSE；页面：总览/连接/流量 | 单上游流（mock 断言）；`GET /api/v1/events`；500 连接预算报告 | 4–5d |
| P2 ✅ | 交互：关连接、代理切换、测速、provider 更新、规则禁用、日志 | 每操作幂等/错误可读；e2e（mock+mihomo沙盒）；操作后状态一致（d97e3e2，见 §11.5） | 3–4d |
| P3 | mihomo 配置：表单+原文、L1+`-t`、diff、apply/reload、回滚 | 故障注入三场景；坏配置 live 不变；审计落盘 | 4–5d |
| P4 | Xray v1：gRPC 统计（inbound/outbound/user）、配置校验/应用/重启、降级 | 沙盒 xray-core（v25.x）统计与配置应用；无连接 API 降级提示 | 4–5d |
| P5 | 主题/i18n（zh/en）/移动端/可访问性 | 移动端可用；对比度检查；主题/语言持久化 | ✅ 2–3d（`f2bf6a7`） |
| P6 | 认证（argon2id/session/TOTP）、CSRF/限流/审计、`mirage-panel.service`、install.sh 扩展 | 安全清单；安装幂等；systemd 沙箱验证 | ✅ 2–3d（`4944968`） |
| P7 | 5k 压测、soak、GC/分配剖析、预算收紧 | 全部预算达标；`docs/perf-report.md`（24h 长跑列入 P8） | ✅ `04a80a7` |
| P8 | v0.2.0：文档/截图/CHANGELOG/Release（amd64+arm64） | 发布 checklist | 1d |

### 11.2 P0 详细任务（已完成 2026-12-14，commit `a91f9aa`）

- [x] `docs/design.md` D12–D16/§16、`docs/plan.md` 本节、`AGENTS.md`、`README.md`、提案状态更新（`a409cb1`）。
- [x] `api/openapi.yaml`：`/api/v1/meta|overview|connections|proxies|rules|config|events` 契约（traffic/memory/logs 走统一 SSE `events`；Xray 能力位 P4 扩展；`auth` P6）。
- [x] `internal/panel/core`：统一模型（Meta/Overview/Traffic/Memory/Connection/Proxy/Rule/LogEntry）+ `Core` 接口。
- [x] `internal/panel/mock`（确定性假内核）+ `internal/panel/adapters/mihomo`（真实 REST/流；`--mock-core` 与 httptest 可复用）。
- [x] `internal/panel/hub`：通用流广播（环形丢弃最旧、慢订阅者不阻塞）+ 上游流 pump。
- [x] `internal/panel/server`：只读路由、SSE `/api/v1/events`（traffic/memory/connections/log + 15s ping）、config 脱敏、静态资源 embed；`--listen` 默认 `127.0.0.1:8081`。
- [x] `internal/cli`：新增 `serve` 子命令（`--listen`/`--panel-config`/`--mock-core`；`--auth-file` 留待 P6）；sync 回归测试全绿。
- [x] `web/`：Vite + SolidJS + TypeScript 总览页（卡片/连接表/日志、SSE 实时、中文规则映射、杭州绝对时间、MB/GB/TB）；`make web-build` 输出到 embed 目录；`make web-check` gzip 门禁。
- [x] Makefile：`web-deps`、`web-build`、`web-check`（不改变现有 `check` 语义）；CI 新增 `web build / budgets` job。
- 验收证据（2026-12-14）：

```bash
$ make check
ok  internal/app 0.035s · internal/cli 0.239s · internal/panel/adapters/mihomo 0.007s
ok  internal/panel/hub 0.007s · internal/panel/panelcfg 0.002s · internal/panel/server 1.006s …
$ make web-check
JS 合计 6.5 KB / 上限 120 KB  OK
CSS 合计 1.1 KB / 上限 15 KB  OK
$ ./mirage serve --mock-core --listen 127.0.0.1:18099 &
$ curl -fsS http://127.0.0.1:18099/api/v1/meta
{"kind":"mock","version":"mock-1.0.0","started_at":"2026-12-14T07:36:06+08:00"}
$ curl -fsSN http://127.0.0.1:18099/api/v1/events   # retry: 3000 → event: connections/memory/traffic/log
```

已知边界：`--auth-file`/session 在 P6；配置写操作在 P3（D15 安全下发，面板不得绕过）；Xray adapter 在 P4（`xray` build tag）。

### 11.3 预算门禁（跨阶段）

- 首屏 JS gzip ≤120KB、CSS gzip ≤15KB（P0 起 `make web-check` 阻断）。
- 浏览器 JS 堆 ≤25MB@500 连接、后端 RSS ≤80MB@5k 连接（P1 起压测报告，P7 收紧）。
- 24h soak 内存漂移 ≤5%（P7）。
- 任何一项超预算：先优化，不得直接放宽阈值；阈值调整需在本节记录理由与数据。

### 11.4 与 v0.1 的关系

- v0.1.0 tag 仍等 VPS 真机验收，与阶段二并行；`main` 始终可发布。
- 阶段二新增 `web/` 构建产物不进仓库；`make check` 保持纯 Go 路径，前端由独立 CI job 校验。
- CHANGELOG 分区：`同步器` / `面板（阶段二）`；版本号 `v0.2.0`。

### 11.5 阶段二进展记录

> 每完成一个 P 在此追加：提交、验收命令、原始输出摘要、已知边界。P0 证据见 §11.2。

**P1 只读面板（2026-12-14，commit `340143d`）**

- 交付：mihomo adapter 只读补全（`startedAt` → meta；日志流）；server 新增 `GET /api/v1/logs`（级别/limit，最近 500 条环形缓冲）与 `connections?search=&limit=`；mock 支持 `NewWithOptions`/`--mock-connections`；前端 uPlot 实时流量图、虚拟滚动连接表（`virtualRange` 纯函数）、代理/规则/日志页；单上游流单测。
- 验收证据：

```bash
$ make check                       # 22 包全绿（含 panel 6 包）
$ (cd web && npm test)             # vitest 2 files / 11 tests passed（format/virtual）
$ make web-check
JS 合计 32.2 KB / 上限 120 KB  OK
CSS 合计 2.2 KB / 上限 15 KB  OK
$ ./mirage serve --mock-core --mock-connections 500 --listen 127.0.0.1:18095 &
$ curl -s -o /dev/null -w '%{http_code} %{size_download}B %{time_total}s' \
    http://127.0.0.1:18095/api/v1/connections
200 177910B 0.001529s          # 500 连接 payload 178KB / 1.5ms（虚拟化只渲染 ~19 行）
$ curl -s http://127.0.0.1:18095/api/v1/logs?limit=100   # {"logs":[...]}
$ curl -sN http://127.0.0.1:18095/api/v1/events          # retry:3000 + memory/log/traffic/connections
# 真实 mihomo 只读：meta v1.19.34 / proxies 10 / rules 3 / overview mode=rule / SSE traffic+memory
```

- 已知边界：无认证（P6）；无写操作（P2/P3）；Xray adapter 未接入（P4）；5k/24h 压测在 P7，P1 只验证 500 连接渲染路径。

**P2 面板交互（2026-12-14，commit `d97e3e2`）**

- 交付：`core.Controller`/`ProviderReader`（关连接、关全部、切换分组、测速、provider 更新/健康检查、规则临时启停、log-level 热更）与 `core.Rule.Index/Disabled`；mihomo adapter `control.go`（`doControl` 统一 PUT/PATCH/DELETE、delay 1–10s 钳制、日志级别白名单、provider 解析排序）；mock 重写为状态机（关闭/切换/禁用/provider/日志级别全部真实可观察，确定性延迟 `42+len(name)*7`）；server 写路由 `DELETE /api/v1/connections[/{id}]`、`PUT /api/v1/proxies/{name}`、`GET /api/v1/proxies/{name}/delay`、`GET|PUT /api/v1/providers…`、`PATCH /api/v1/rules/disable`、`PATCH /api/v1/configs`（仅 log-level）；前端连接页关闭/批量关闭、代理页分组切换+节点测速+provider 更新/健康检查、规则页临时启停、日志页内核级别；`api/openapi.yaml` 补 P2 端点并修复 `/connections` schema 重复 `properties:`。
- 验收证据：

```bash
$ make check && (cd web && npm test)      # 22 包全绿；vitest 11 passed
$ node web/scripts/check-budgets.mjs
JS 合计 34.0 KB / 上限 120 KB  OK
CSS 合计 2.4 KB / 上限 15 KB  OK
$ ./mirage serve --mock-core --mock-connections 3 --listen 127.0.0.1:18097 &
$ curl -X DELETE .../api/v1/connections/mock-1          # 204
$ curl -X DELETE .../api/v1/connections                 # 204
$ curl -X PUT .../api/v1/proxies/PROXY -d '{"name":"node-b"}'   # 204 → 分组 now=node-b
$ curl .../api/v1/proxies/node-b/delay?timeout=2000     # {"delay":84}
$ curl .../api/v1/providers                             # mock-sub / Proxy / HTTP / 2 节点
$ curl -X PUT .../providers/mock-sub                    # 204；健康检查 204
$ curl -X PATCH .../rules/disable -d '{"0":false,"1":true}'     # 204 → rules[1].disabled=true
$ curl -X PATCH .../configs -d '{"log-level":"debug"}'   # 204
$ curl -X PATCH .../configs -d '{"mode":"global"}'       # 400 可读 error
```

- 已知边界：内核侧未知分组/节点错误当前映射 500（可读 error；P5 未细分状态码，如需 4xx/UI 细分可在 P6/P8 处理）；所有操作仅改变 mihomo 运行态、重启复位、不写 live（D15）；无审计与鉴权（P6）；Xray 控制能力位待 P4；P2 不含配置编辑/下发（P3）。

**P3 mihomo 配置安全下发（2026-12-14，commit `cc475b8`）**

- 交付：`internal/panel/configstore`（`Store` 接口 + `FileStore` + `MockStore`；`GET edit` / `POST validate` / `POST diff` / `POST apply` / `GET history`；L1 + 单次 `mihomo -t`→备份→0640 原子写→`PUT /configs` 重载→`GET /version` 探测→失败自动回滚；审计 `audit.jsonl` 脱敏 JSONL；行级近似 diff）、server 配置路由、`serve` 按 `panel.yaml config.*` 装配（未配置 `live_path` → 501）、`api/openapi.yaml` 契约、前端「配置」页（原文编辑/校验/diff/应用二次确认/审计）。
- 安全不变量：坏配置不落 live（L1/内核失败 400，live 字节不变）；重载或探测失败自动回滚并返回 500 `rolled_back=true`；回滚失败返回 500 提示人工；内容相同 no-op 不重载；审计与日志不含配置内容/凭据。
- 验收证据：

```bash
$ make check && (cd web && npm test)      # 22 包全绿；vitest 11 passed
$ make web-check
JS 合计 35.5 KB / 上限 120 KB  OK
CSS 合计 2.6 KB / 上限 15 KB  OK
$ ./mirage serve --mock-core --listen 127.0.0.1:18099 &
# edit 200（sha 前后）/ validate 200 / 坏配置 400 invalid=true / diff added=1 removed=1
# apply → applied=true；再次 apply → applied=false（内容未变化）；history [applied, no-op]
$ ./mirage serve --panel-config /tmp/p3/panel.yaml   # 真实 mihomo v1.19.34，live=/tmp 副本
# edit 200 / validate 200（真实 mihomo -t 通过；workdir 指生产 /home/Mirage/mihomo 以复用 geo 文件）/ diff 正常
$ go test ./internal/panel/configstore/... -count=1   # 坏 L1、内核失败、重载失败回滚、探测失败回滚、回滚失败、no-op、无 controller 场景
```

- 已知边界：P3 无鉴权（默认仅 127.0.0.1，P6 加 session/TOTP）；面板编辑的是 live 配置，下次 `mirage sync` 会按输入层重新渲染覆盖；审计 actor 固定 `local`；diff 为行级近似；`--mock-core` 的 apply 只改内存 Store、不调用真实内核。

**P4 Xray 适配（2026-12-14，commit `b7d9275`）**

- 交付：`api/xray/stats/v1/stats.proto`（最小 wire-compatible 定义）+ 生成绑定（`//go:build xray`）；`internal/panel/adapters/xray`（`core.Core` 只读：Meta/Overview/TrafficStream/MemoryStream/RawConfig；连接/代理/规则/日志返回带说明的 `ErrUnsupported`；无 tag 时 `ErrNotCompiled` 占位）；`panel.yaml core.kind=xray`（`core.api`，默认 127.0.0.1:10085；`config.binary` 用于版本）；`make build-xray`；server 错误映射改用 `errors.Is(core.ErrUnsupported)→501`；前端 xray 模式只保留总览/流量并显示降级提示；CI 增加 `go build/vet -tags xray`。
- 验收证据：

```bash
$ make check && (cd web && npm test)        # 22 包全绿；vitest 11 passed
$ go build -tags xray ./... && go vet -tags xray ./...   # 通过
$ go test -tags xray ./internal/panel/adapters/xray/... -count=1   # ok（fake gRPC StatsService）
$ make web-check
JS 合计 35.7 KB / 上限 120 KB  OK
CSS 合计 2.7 KB / 上限 15 KB  OK

# 沙盒 Xray-core v26.11.9（/tmp/xray-sandbox：api 入站 10085 + socks 11080 + freedom）
$ ./bin/xray api statsquery --server=127.0.0.1:10085 -pattern 'inbound>>>'
  inbound>>>socks-in>>>traffic>>>uplink ... → 经面板 /overview 可见累计增长
$ ./mirage-xray serve --panel-config panel.yaml
# meta: {"kind":"xray","version":"Xray 26.11.9 ..."}；overview up_total/down_total/内存正常；
# /connections /proxies /rules → 501 可读原因；SSE 收到 traffic/memory
```

**P4.2 Xray 配置安全下发与标签聚合（2026-12-14，commit `b7d9275`）**

- 交付：`configstore.XrayStore`（`Store` 实现：JSON L1 → `xray run -test -c <tmp>.json` → 备份 → 0640 原子写 → `config.restart_argv` 重启 → `xray.Probe`（gRPC GetSysStats）探测 → 失败自动恢复备份并重启/探测；no-op 由 sha 判定；审计复用 `audit.jsonl`）；`panel.yaml config.restart_argv/restart_timeout`（默认 `systemctl restart xray` / 30s，参数数组不拼 shell）；`GET /api/v1/xray/tags`（inbound/outbound/user 聚合，排除面板自身 `api` 流量；mihomo 501）；前端总览页「标签流量」表（xray 模式，5s 刷新）；OpenAPI `/xray/tags`。
- 安全不变量与失败语义：校验失败 400 且 live 不变；重启/探测失败 → 500 `rolled_back=true`（live 恢复为应用前内容并重新重启+探测）；回滚也失败 → 500 提示人工介入；所有结果写审计。
- 测试：`internal/panel/configstore/xray_test.go` 注入 Runner/Restart/Probe 覆盖 no-op/成功/校验失败/重启失败回滚/探测失败回滚/回滚失败/live 缺失；`TestTagStats`/`TestProbe`；server tags 路由（200/501）；panelcfg xray 默认值（binary=xray、restart_argv、restart_timeout、api）。
- 验收证据：

```bash
$ make check && go vet -tags xray ./... && go test -tags xray ./internal/panel/... -count=1   # 全绿
$ (cd web && npm test) && make web-check
JS 合计 36.0 KB / 上限 120 KB  OK
CSS 合计 2.7 KB / 上限 15 KB  OK

# 沙盒 Xray-core v26.11.9（/tmp/xray-sandbox，panel.yaml config.live_path=config.json）
$ ./mirage-xray serve --panel-config panel.yaml
POST /api/v1/config/validate  {"content":"<原始配置>"}
  → 200 {"valid":true}
POST /api/v1/config/validate  {"content":"{"bad":"}
  → 400 invalid=true（JSON 解析失败）
POST /api/v1/config/apply     {"content":"<loglevel 改 info>","actor":"sandbox"}
  → 200 applied=true；live loglevel=info；xray PID 变化（重启成功）；gRPC 探测通过
POST /api/v1/config/apply     （相同内容）→ 200 applied=false（no-op，未重启）
POST /api/v1/config/apply     （注入 restart_argv=flaky：首次失败）
  → 500 rolled_back=true；live 保持 info（字节不变）；xray 存活；审计 rolled-back
GET  /api/v1/xray/tags        → 200 {"tags":[{"kind":"inbound","tag":"socks-in",...}]}
GET  /api/v1/config/history   → [applied, no-op, rolled-back, invalid...]
```

- 已知边界：Xray 无连接列表 API（连接视图降级为 tag 聚合，符合 design §16.6）；Xray 日志仍为占位；P4 无鉴权（P6）；重启依赖 systemd 或自定义命令，需运维显式配置；`xray run -test` 的临时文件必须 `.json` 扩展名（已在实现中保证）。

**P5 体验与可访问性（2026-12-14，commit `f2bf6a7`）**

- 交付：`web/src/theme.ts`（auto/light/dark 主题，localStorage 持久化，跟随 `prefers-color-scheme`；纯函数 `resolveTheme`）；`web/src/i18n.ts`（zh/en 全量字典、key 对齐、`{name}` 插值、locale 持久化、`<html lang>` 同步；`ruleZh`/`fmtTime` 随 locale）；App 头部主题/语言切换、tablist 键盘导航与 aria、skip-link、语义化表格/日志/错误提示；全部页面静态文案迁移到 `t()`；CSS 修正 `.app-header/.app-main/.app-footer` 类名错配并补齐 `page-head`/`kv`/`data-table` 等缺失样式，新增浅色主题变量、`:focus-visible`、`prefers-reduced-motion`、≤720px 移动端断点。
- 安全/预算：无新增 npm 依赖；JS gzip 39.8KB（≤120KB）、CSS 3.3KB（≤15KB）；`make check` 全绿；vitest 16 passed（新增 i18n 3 + theme 2）。
- 验收证据：

```bash
$ (cd web && npm test)          # 4 files / 16 tests passed
$ make web-check
JS 合计 39.8 KB / 上限 120 KB  OK
CSS 合计 3.3 KB / 上限 15 KB  OK
budget: OK
$ make check                   # Go 全量绿（前端改动不影响 Go 测试）
$ ./mirage serve --mock-core --mock-connections 500 --listen 127.0.0.1:18111 &
$ curl -s http://127.0.0.1:18111/ | head -c 200            # 200，内嵌 index.html
$ curl -s .../assets/index-*.js | grep -c 'theme.auto'      # 2（i18n/主题字符串已打包）
$ curl -s -o /dev/null -w '%{http_code} %{size_download}B' .../api/v1/connections
200 177910B
```

- 已知边界：服务端错误文案仍为中文；未引入 axe 自动审计；uPlot 内部 DOM 可访问性有限（以数据表/文本摘要替代）；移动端仅做响应式断点，未做独立触屏手势。

**P6 安全运维（2026-12-14，commit `4944968`）**

- 交付：`internal/panel/auth`（argon2id PHC 密码 + `serve --hash-password`；用户文件 0600 严格校验；内存会话、CSRF token+Origin 双校验、RFC6238 TOTP ±1 窗口（标准库）、登录限流 10/min + 5 次失败锁 5min、结构化审计）；`panel.yaml` 新增 `auth` 段（file/session_ttl/cookie_secure/totp）；`serve` 启动时校验用户文件（失败 65，不静默降级）并装配中间件保护 API/SSE；前端登录页 + App 鉴权门禁（401→登录、Cookie 会话恢复、CSRF 头、退出）；`deploy/mirage-panel.service`（ExecStartPre 强制 panel.yaml + systemd 加固）、`deploy/panel.example.yaml`、`install.sh --panel`（播种 panel.yaml 0600/安装启用/卸载清理）；design §16.10 先行落地。
- 验收证据：

```bash
$ make check                                  # Go 全量绿（auth 0.13s 等，gofmt 空）
$ (cd web && npm test)                        # 16 passed（i18n key 对齐含登录文案）
$ make web-check                              # JS 41.1/120KB、CSS 3.5/15KB OK
$ systemd-analyze verify <panel unit 临时副本>  # exit 0
$ bash -n scripts/install.sh                  # OK

# mock 鉴权 e2e（临时 panel.yaml + 0600 用户文件 + --hash-password 生成哈希）
$ curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18121/api/v1/meta            # 401
$ curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18121/                      # 200（登录页需要静态资源）
$ curl -s -c cookies.txt -X POST .../auth/login -d '{"username":"admin","password":"s3cret-pass"}'
# 200 {"authenticated":true,"csrf_token":"…","user":"admin"}
$ curl -s -b cookies.txt -o /dev/null -w '%{http_code}' .../api/v1/meta                # 200
$ curl -s -b cookies.txt -X POST .../auth/logout -o /dev/null -w '%{http_code}'        # 403（缺 CSRF）
$ curl -s -b cookies.txt -X POST -H "x-csrf-token: <token>" .../auth/logout            # 204
$ curl -s -b cookies.txt -o /dev/null -w '%{http_code}' .../api/v1/meta                # 401（登出后）
```

- 安全清单：默认仅 127.0.0.1；开启 auth 后未登录 API 全部 401；CSRF 缺失 403；Origin 不匹配 403；连续失败触发 429/锁定；日志不含密码/token/secret（slog 只记 user/remote/result）；面板配置下发仍走 D15；`mirage-panel.service` 通过 `systemd-analyze verify`。
- 已知边界：会话表在内存（重启失效，符合单实例模型）；未做只读账号与多用户角色（design §14 item9）；审计日志同时进 slog 与 panel-history/audit.jsonl，未做集中采集；TOTP 无二维码/备份码流程。

**P7 性能专项（2026-12-14，commit `04a80a7`）**

- 交付：`docs/perf-report.md`（环境/方法/微基准/端到端/soak/预算对照/复现）；`scripts/perf.sh`（mock 压测 + soak 采样 + pprof heap，`make perf` 入口）；`internal/panel/server/bench_test.go` 四个基准；`serve --pprof`（默认关闭、仅本机）；design §16.11。
- 关键修复：`connections` SSE 快照（5k ≈1.78MB）原先每个订阅者各自 marshal → 发布端一次序列化 + 共享字节 + 通道缓冲 1 + 分块写；修复前 5k+10SSE 峰值 RSS 99–114MB、CPU 40%+，修复后 23–41MB、~8%，协议由 `TestConnectionsEventPayload` 守护。
- 验收证据：

```bash
$ go test ./internal/panel/server -run '^$' -bench . -benchmem   # 4 基准（5.37ms/5.51MB 等）
$ make check                                                     # 全量绿
$ make web-check                                                 # JS 41.1/120KB、CSS 3.5/15KB OK
$ make perf                                                      # 5000 连接 + 10 SSE + ~10rps REST
# latency: connections 6.09ms p95=8.71ms body=1783911B | overview 1.58ms | filtered 4.16ms
# rss: load 22.7–38.6MB | goroutines 15 | cpu 8.4%
$ bash scripts/perf.sh --connections 5000 --duration 10 --soak 300
# soak: 49–61 采样，RSS 22–41MB 区间波动（GC 周期，无单调增长）、inuse heap 2–5MB
```

- 预算判定：后端 RSS@5k ≤80MB ✅；首屏 JS/CSS gzip ✅；24h soak 与浏览器 JS 堆 ≤25MB@500 需真实浏览器/目标机，列入 P8 发布清单（`docs/release-checklist.md`）。
- 已知边界：mock 内核合成数据（真实连接字段更多，按同量级保守看待）；微基准为开发机数字，回归以 RSS/体积门禁为准。



**P8 v0.2.0 发布（2026-12-14，已完成）**

- 交付：`Makefile` 新增 `release` target（`RELVER=0.2.0`，linux/amd64+arm64 × 普通/xray 共 4 个静态二进制 + `SHA256SUMS`，`dist/` 不入库）；`docs/release-notes-v0.2.0.md`；`docs/release-checklist-v0.2.0.md`（12 项 gate，含版本关系与回滚计划）；CHANGELOG `[0.2.0]`；README 面板/发布章节；`docs/screenshots/panel-login.png`（真实截图）。
- 验收证据：

```bash
$ make check && make web-check
# 全绿；JS gzip ≈42.2KB / CSS ≈3.6KB（预算 120/15KB）

$ make release
# ==> linux/amd64 (plain) / (xray)；==> linux/arm64 (plain) / (xray)
# dist/SHA256SUMS：amd64 38cf2522… / amd64-xray 2bba1455… / arm64 3de1a860… / arm64-xray 8664a1bc…

$ ./dist/mirage-linux-amd64 version && qemu-aarch64 ./dist/mirage-linux-arm64 version
# mirage 0.2.0 (commit 3f5fb56, built 2026-12-14T04:54:46Z)（arm64 同样输出）
```

- 预算/交付判定：后端 RSS@5k ✅（23–41MB）；首屏体积 ✅（JS gzip 42.2KB）；浏览器 JS 堆 ✅ 开发机实测（2.4 MiB@500、5.2 MiB@5000，预算 25MB；`scripts/ui-shots.mjs` 可复现）；24h soak ⏳ 目标机；截图 ✅（10 张真实截图，含 Xray 沙盒 2 张，见 `docs/screenshots/`）；tag ⏳ 待用户确认。
- 发布收尾（2026-12-14）：Xray 标签流量为空时前端展示统计前置条件提示（policy.system.stats*，design §16.6）；`scripts/install.sh` 新增 `--xray`（安装 Xray 能力变体并提示能力）；重新产出产物（commit `573df24`）并同步哈希；`make check`/`make web-check`/vitest 全绿。
- 截图/浏览器堆补测（2026-12-14）：新增 `scripts/ui-shots.mjs`（通过 Chrome DevTools Protocol 设视口、切页、截图并读 `Runtime.getHeapUsage`），修复截图过程中发现的头部对比度、虚拟表格行定位（`.vt-row` 绝对定位导致行重叠）、图表固定 2 分钟窗口等 UI 问题；`make release` 重新产出产物（commit `573df24`，SHA256：amd64 `115d3529…`、amd64-xray `78fa09bd…`、arm64 `0bc15164…`、arm64-xray `cf814969…`）。
- 发布收尾（用户 2026-12-14 指令「继续并完成目标」）：发布文档状态更新后打 annotated tag `v0.2.0` 并 `git push origin v0.2.0`；GitHub Release 正文使用本发布说明、附件为 `dist/` 4 个二进制 + `SHA256SUMS`（本机无 gh/token，需网页或带 token 的 `gh release create`）。
- 已知边界：`v0.1.0` 不单独发布，其同步器内容随 v0.2.0 交付；24h soak 与真机验收为发布后回填项。

**P8.5 面板 UI 重构（Kumo 参考，2026-12-14，Sprint A/B 完成）**

- 背景：用户确认继续自研 UI，参考 Cloudflare Kumo（`@cloudflare/kumo@2.20.0`，MIT）的样式与交互；按 `website-rebuild-skill` 取证方法执行，取证/差异见 `docs/kumo-reference.md`，页面架构与组件清单见 `docs/panel-ui.md`。
- Sprint A（`f812080`）：语义 token 重写（canvas/base/elevated/recessed/tint、line/hairline、focus、阴影、圆角 4/6/8/10/12）；新增 Input/Select/Switch/Tooltip/Dialog/Toast/Skeleton 与 43 个内联 SVG 图标；总览页按 Kumo 信息密度重构（状态条 + 6 指标卡 + 8 个 widget）；连接页「关闭全部」改 Dialog + Toast；修复图表 x 轴 1 秒重复刻度（固定 120s/300s 窗口）。
- Sprint B：连接/代理/规则/日志/配置五页迁移到统一组件——连接页 Input 搜索 + 空态；代理页 Select 分组（内置策略回填）、节点延迟 Badge、provider 时间本地化、Toast 反馈；规则页 Switch 启停 + Badge 策略；日志页 Select 级别过滤 + 空态；配置页 Dialog 确认下发 + Toast 结果 + 审计 Badge/空态。
- 验收证据：

```bash
$ make check                       # 全绿
$ (cd web && npm test)             # 4 files / 16 tests passed
$ make web-check
JS 合计 51.0 KB / 上限 120 KB  OK
CSS 合计 8.2 KB / 上限 15 KB  OK
$ WEB_LOCALE=zh SHOT_THEME=dark  node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots/sprint-b 1440 1000
# 7 页 × 亮/暗两套 = 14 张截图（mock 内核，JS 堆 ≈2.7–3.4 MiB）
```

- Sprint C（2026-12-14）：移动端断点（≤720px 头部单行 + tab 横滚、指标卡 2 列、widget/代理单列、连接表降为 4 列并保留操作列、配置编辑器自适应、data-table 横滚、日志三列）；Dialog 焦点管理（打开聚焦确认、Tab 循环、Esc 关闭、关闭后焦点回触发元素）；对比度抽检（`.muted` 5.10 / tab 4.68 / 副文本 5.95 / 页脚 5.44 / 按钮 7.39，均 ≥4.5）；移动端 390×844 截图 7 张（`docs/screenshots/sprint-c/mobile-*.png`）；`make check`/vitest 16/`make web-check`（JS 51.3KB、CSS 8.5KB gzip）全绿。
- 已知边界：桌面亮/暗截图以 Sprint B 为准（Sprint C 未改桌面视觉）；本次未改动生产实例，部署需替换 `/home/Mirage/bin/mirage` 并重启 `mirage-panel.service`。


#### P8.6 页面能力增强（2026-12-14）

- 交付：运行时设置（PATCH /configs 白名单，不落盘）、缓存清理、规则命中统计与 Provider 更新、分组测速、连接排序/合计/批量关闭筛选结果、日志暂停/搜索/清空、总览规则命中 Top5；新增后端 7 条路由与 `internal/panel/server/runtime.go`、adapter `control2`、mock 状态机与 12 个测试。
- 验证：`make check` 全绿；`make web-check` JS 56.7KB gzip（≤120KB）、CSS 8.98KB gzip（≤15KB）；vitest 16 passed；生产实例（`/home/Mirage`，mirage 0.2.1-dev，commit 5fbd314）实测：`/api/v1/configs/runtime` 200、`PATCH log-level` 204、`/cache/dns/flush` 204、`/rule-providers` 200、`/rules` 含 hit 字段；页面截图见 `docs/screenshots/p8-6/`。
- 边界：运行时设置/规则临时禁用只影响运行态，重启内核恢复文件配置；配置下发仍走 P3 安全流水线。

#### P8.7 交互增强与 Xray 配置页（2026-12-14）

- 交付：provider 详情 `GET /api/v1/providers/{name}`（adapter/mock/server + 单测）与代理页详情 Dialog；连接详情 Dialog（只读字段全集）；Xray 模式开放「配置」tab，复用 `XrayStore` 安全下发（`xray run -test` → 备份 → 原子写 → 重启 → 探测 → 回滚 → 审计），配置页按内核类型切换文案并隐藏 mihomo 专属运行时设置/缓存操作。
- 验证：`make check` 全绿；`make web-check` JS 56.7KB/CSS 8.8KB gzip；vitest 16 passed；Xray 沙盒（Xray-core v26.11.9）实测：`/api/v1/meta` 返回 Xray 版本、`/config/edit` 200、validate 200/400、apply 触发真实重启并通过 gRPC 探测、坏 JSON 400 且 live 不变、注入重启失败 500 且 live 字节不变、`/config/history` 审计含 applied/invalid/rollback-failed；Xray 模式截图 `docs/screenshots/p8-7/xray-config.png`。
- 边界：Xray 连接/代理/规则仍 501 降级；mihomo 运行时设置不适用于 Xray。

### 11.7 P9 订阅档案与节点管理（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | `internal/panel/profiles`（FileStore/MockStore + 远程拉取 + 校验/导入/导出）、server profile 路由与公开订阅端点、`mirage serve` 装配、前端「订阅」页（CRUD/刷新/节点管理/复制订阅链接/导出）、panelcfg `profiles.dir` |
| 验收 | `go test ./internal/panel/profiles/... ./internal/panel/server/... -count=1`；`make check`；`make web-check`（JS 62.5KB/CSS 10.9KB gzip，预算内）；内置订阅链接可被 `curl` 拉取；生产部署冒烟（见 §11.5） |
| 风险 | 订阅 URL 属敏感数据（不写日志）；公开订阅端点只在 127.0.0.1 监听下暴露；SSRF 由管理员权限约束 |
| 边界 | 节点快照不直接写 live；「面板内触发 sync」「订阅用量卡」列入后续迭代 |

### 11.8 P10 全页面 UI 统一整改（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | 页面层统一（page-head/card/工具栏/表格栅格）、连接/流量/代理/订阅/规则/日志/配置 7 页整改、移动端断点、图标化次操作、i18n 补键 |
| 验收 | `make check`；`make web-check`（JS 64.5KB/CSS 11.2KB gzip）；截图 `docs/screenshots/p10/` 8 张；生产部署冒烟 |
| 风险 | 旧 `.panel/.rule-*/.vt-*` 样式与 v2 层叠加，靠追加覆盖收敛；后续新增页必须复用 card/page-head 体系 |
| 边界 | 不改交互语义/接口；样式回归以截图核对为准 |

### 11.9 P11 订阅用量与到期展示（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | 解析 `Subscription-Userinfo`，档案持久化 userinfo，`Summary.usage`；订阅卡片用量条（百分比/已用/剩余天数/上下行，80%/95% 警示）；刷新时同步更新 |
| 验收 | `go test ./internal/panel/profiles/ ./internal/panel/server/`（解析表驱动、响应头元数据、持久化/刷新/清空、mock 与手动档案）；`tsc`/`npm run build`；`make check`；`make web-check`；mock 截图 |
| 边界 | 仅展示；manual 无 usage；缺失头不报错；不参与 sync/下发 |
| 后续 | P12 全局导入/导出（设置/订阅/规则 Provider 整包备份恢复） |

### 11.10 P12 全局备份/恢复（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | 订阅档案整包导出/导入（merge 同名跳过 / replace 清空后导入）、token 与用量保留、非法输入零变更；配置页「备份与恢复」卡片与导入 Dialog |
| 验收 | `profiles/bundle_test.go`、`server/backup_test.go` 全绿；`make check`、`make web-check`（JS 65.3KB/CSS 11.7KB gzip）；mock 冒烟（导出→merge 跳过→导入→/sub token 200→replace→旧 token 404→非法 400）；截图 `docs/screenshots/p12/` |
| 风险 | 备份含节点凭据（提示+不入库）；replace 为不可撤销操作（红色确认 + 二次确认 Dialog）；大档案受 64MiB 与单档案 5MiB 限制 |
| 边界 | 不备份面板密钥/用户/审计；不影响 sync/live 配置；不替代配置页 apply 的安全下发流程 |

### 11.11 P13 设置页与面板信息（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | 新增「设置」tab：外观与语言（主题三选一/中文·English，radio-card、即时生效）、备份与恢复（从配置页迁移）、关于（面板版本/commit、内核版本、运行时长、认证/TOTP、当前用户、预算）、高级提示；新增 `GET /api/v1/panel` |
| 后端 | `server.PanelInfo` + `panel.Options.Panel` 透传 + serve 注入（version.Version/Commit/time.Now()/auth） |
| 验收 | `go test ./internal/panel/server -run TestPanelInfo`、`make check`、vitest 16 passed、`make web-check` JS 67.1KB/CSS 12.0KB（上限 120/15）；mock 截图 `docs/screenshots/p13/`；生产 0.2.12-dev 部署验证 |
| 风险 | 设置页仅做展示/偏好；配置写操作仍在配置页且走 D15 安全下发；`/api/v1/panel` 不泄露密钥（仅版本/commit/时间/布尔） |
| 边界 | 不做多用户偏好/服务端持久化 UI 偏好（localStorage）；运行时 PATCH 仍属配置页 |

### 11.12 P14 DNS 查询测试（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | 设置页「网络工具」：DNS 查询测试（域名 + 类型 → 经内核 DNS 解析，展示 RCode 与答案表）；`GET /api/v1/dns/query`；`core.DNSTester` 可选能力（mihomo 实现，Xray 501 降级） |
| 验收 | `go test ./internal/panel/...` 全绿（adapter/mock/server 新增用例）；`tsc`/`npm run build`；`make check`；`make web-check` 预算不超；mock 截图 `docs/screenshots/p14/`；生产实测 `example.com` A 记录返回 |
| 风险 | 仅读操作；查询经内核 DNS（受当前 fake-ip/nameserver/fallback 配置影响，属预期）；Xray 无该 API → 501 + 前端提示；不记录查询内容 |
| 边界 | 不提供自定义 DNS 服务器参数、不做 DoH/DoT 直连测试、不改变内核状态；仅 A/AAAA/常见记录类型白名单 |

### 11.13 MetaCubeXD 功能对照

详见 [`docs/panel-parity.md`](panel-parity.md)：托管面板能力逐项对照（流量/代理/连接/规则/日志/主题/语言/移动端）、Profile/配置编辑器、DNS、内核管理、备份与 Xray 独有能力的实现状态与取舍说明。

### 11.14 O1 同步器状态与手动触发（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | `panel.yaml` `sync.*`；`internal/panel/syncview`；`GET /healthz`、`GET /api/v1/sync`、`POST /api/v1/sync/run`；总览「同步器状态」卡片（结果/时间/节点/SHA/待重载/错误/最近触发 + 刷新/立即同步） |
| 验收 | `go test ./internal/panel/...` 全绿（panelcfg/syncview/server 新增用例）；`make check`；`make web-check` 预算内（JS 72.3KB/CSS 12.8KB gzip）；mock 截图 `docs/screenshots/o1/overview-sync.png`；生产 `/healthz` 200、`/api/v1/sync` 返回真实 state、`POST /api/v1/sync/run` 触发成功 |
| 风险 | 手动同步是独立 `mirage sync` 进程（非内嵌），可能与本机 timer 并发 → 依赖 sync 自身 state 文件锁（`ErrLocked` → 退出 75，面板按临时失败提示）；面板用户需具备同步写权限；超时 120s 后可重试 |
| 边界 | 只读状态 + 固定 argv 触发，不接受请求参数、不经 shell、不暴露 `subscription_userinfo_raw`；`/healthz` 免鉴权但仅版本/时间 |

O1 属于 [`docs/optimization-roadmap.md`](optimization-roadmap.md) 的排期项，后续 O2–O5 见该文档。


### 11.15 O2 UI 一致性、强调色主题与加载态（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | 4 强调色主题（橙/蓝/绿/紫，亮/暗两套，设置页单选卡 + localStorage）；i18n 残留清理（图表系列/Donut aria/Dialog 默认文案）；删除无引用 Card/UPlotChart；SkeletonRows 加载态（Proxies/Rules/Config/Subscriptions） |
| 验收 | `tsc --noEmit` 通过；`npm test` 17 passed；`make web-check` JS 71.7KB/CSS 12.5KB（≤120/15）；`make check` 全绿；截图 `docs/screenshots/o2/`（默认橙、蓝强调、暗色英文绿强调） |
| 风险 | 强调色仅覆盖 `--brand` 语义变量（按钮/选中态/链接/徽标/焦点），不改动 up/down/memory 图表色；已有用户 localStore 的旧值经 `normalizeAccent` 回退 orange；无新增依赖 |
| 边界 | 不做每个主题独立图表配色、不做主题市场；语言仍为 zh/en |


### 11.16 O3 交互体验（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | `web/src/persist.ts`（`readHashTab`/`persistedChoice`）、`guard.ts`、`export.ts`；`App` hash 路由 + 未保存离开确认 + `/` 快捷键；配置页未保存 Badge/`beforeunload`/`Ctrl+S` 校验/应用前 diff 预览；连接/日志 CSV 导出（UTF-8 BOM）；连接/规则/代理/日志筛选持久化 |
| 验收 | `persist.test.ts`/`export.test.ts` 11 用例 + vitest 总 28 passed；`tsc --noEmit` 通过；`make web-check` JS 73.6KB/CSS 12.6KB（≤120/15）；`make check` 全绿；CDP e2e：直达 `#/connections`、切换/刷新保留 `#/config`、未保存弹窗（留：tab 不变/hash 不变；离：切到目标 tab 且 hash 同步）、`/` 聚焦 `#page-search`、排序写 localStorage、导出 `connections-*.csv` 含 BOM+中文表头、应用前 `.apply-diff` 命中新增行；截图 `docs/screenshots/o3/`；部署生产 `0.3.2-dev` 验证 healthz/UI/401 |
| 风险 | hashchange 与 skip-link（`#main`）冲突 → 仅处理 `#/` 前缀；未保存拦截下浏览器后退会还原 hash 后弹确认；`/` 快捷键在输入控件内不触发；导出为当前筛选结果、不改变后端状态 |
| 边界 | 不做多用户偏好同步、不做导出格式选择（固定 CSV）；不引入路由库；不做离开前自动保存 |

### 11.17 O4 功能补齐（2026-12-14）

| 项 | 内容 |
|---|---|
| 交付 | F4 订阅复制（`POST /api/v1/profiles/{id}/duplicate`，新 ID/token、名称 ` (副本)`、副本独立）与全局节点导出（`GET /api/v1/profiles/export?format=yaml|json`，仅节点，不含 URL/token/用量）；F5 写操作审计（新包 `internal/panel/audit`：环形 200 + `history_dir/actions.jsonl`，记录 17 类写操作的成功/失败，`GET /api/v1/audit/actions`）；F6 规则越界等错误文案补漏；前端订阅页「复制」「导出全部节点」、设置页「操作审计」卡片 |
| 验收 | `go test ./internal/panel/audit/ ./internal/panel/profiles/ ./internal/panel/server/` 全绿（audit 5 组、profiles 新增 3 组、server 新增 3 组，含凭据不落审计/导出不泄露 token/URL 断言）；`make check` 全绿；`npx tsc --noEmit`、`npm test`（28）、`make web-check`（JS 74.8KB / CSS 12.9KB gzip ≤120/15）；mock 冒烟：duplicate 201、export YAML/JSON 结构正确且 `token_leak=False`、5 条写操作审计（ok/error/detail）；截图 `docs/screenshots/o4/`；CI success；生产部署 `0.3.3-dev` 并验证 |
| 风险 | 审计 detail 可能含节点名/延迟等运行信息但无凭据；`actions.jsonl` 只追加需人工轮转；全局导出不提供导入（由单档案导入/备份导入覆盖）；复制不校验名称唯一 |
| 边界 | 不做审计远程汇聚/轮转；不做全局导出导入；不改 D15 安全下发；`make check` 只编译不产出根二进制，mock 验证前须 `make build` |


### 11.18 O5 发布与文档（2026-12-14，tag 待用户确认）

| 项 | 内容 |
|---|---|
| 交付 | `docs/ops-runbook.md`（部署布局/健康检查/日常运维/升级与回滚/故障处理/安全凭据轮换/发布后回填/命令速查）；`docs/release-notes-v0.3.0.md`、`docs/release-checklist-v0.3.0.md`；README 重写（状态、面板能力 P9–P14/O1–O4、运维/发布/截图链接）；CHANGELOG 拆 `[0.3.0]` 与 `[0.2.2]`；roadmap O5 完成；升级→回滚→再升级演练 |
| 验收 | 文档相对链接/围栏校验 OK；`make check` 全绿；`make release RELVER=0.3.0` 产出 4 二进制 + SHA256SUMS；演练：生产回滚到 `0.3.2-dev`（healthz commit e7b5a66、bundle `index-DJzH3QkM.js`、登录 200、四服务 active）再 `install` 回到 `0.3.3-dev`（healthz c5fe4bb、审计 200、UI 200）；`/tmp/drill-cookie` 清理；tag `v0.3.0` 与 GitHub Release 上传**待用户确认** |
| 风险 | 生产升级须用 `install`/`mv` 原子替换运行中二进制（`cp` 覆盖会 ETXTBSY）；tag 后禁改写历史；24h soak/真机验收/浏览器堆@5000 仍待用户环境回填 |
| 边界 | 不在未确认前打 tag/发布 Release；不改动 v0.3.0 候选代码（O5 仅文档与发布准备） |

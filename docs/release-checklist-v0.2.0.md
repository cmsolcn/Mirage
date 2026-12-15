# v0.2.0 发布清单（阶段二 P8，历史记录）

> 历史版本状态：**已发布**（2026-12-14，annotated tag `v0.2.0`；首个正式发布版本，`v0.1.0` 未单独发布、内容并入本版本）。本清单保留发布时 gate 记录；发布后回填项截至 2026-12-15 仍待用户环境（未标记完成）。当前状态见 [release-checklist-v0.2.2.md](release-checklist-v0.2.2.md) 与 [release-notes-v0.2.2.md](release-notes-v0.2.2.md)。
> 对照 [plan.md](plan.md) §11.5 与 [design.md](design.md) §16 的发布要求。
> 状态：✅ 已满足 / ⏳ 发布后回填（用户环境）/ ❌ 未开始。目标机：**Debian 12 arm64**（用户环境）。

## Gate 对照

| # | Gate 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| 1 | `make check` 全绿（build/vet/test/gofmt，含 `-tags xray`） | ✅ | 2026-12-14：全部包通过；`go vet -tags xray ./...` 通过；`gofmt -l` 空；`make check` 无警告；`scripts/e2e-real.sh` 沙箱复跑 PASS=13 |
| 2 | 前端构建与体积门禁 | ✅ | `make web-check`：JS gzip ≈42.2KB（预算 120KB）、CSS gzip ≈3.6KB（预算 15KB）；vitest 16 passed |
| 3 | 性能预算（5k 连接 / SSE 放大 / soak / 浏览器堆） | ✅ 开发机 / ⏳ 24h 目标机 | 修复订阅者逐 marshal 后峰值 RSS 99–114MB → 23–41MB、CPU ~8%；120–300s soak 无泄漏趋势；**浏览器 JS 堆实测 2.4 MiB@500 / 5.2 MiB@5000**（Chrome 156 + CDP，≤25MB）；**24h soak 待目标机**（步骤见 [perf-report.md](perf-report.md)） |
| 4 | 鉴权与安全默认值 | ✅ | 未启用鉴权时日志 WARN 仅本机；argon2id/会话/CSRF/Origin/TOTP/限流/锁定/审计单测与 e2e（401/403/204/429）通过；安全响应头 nosniff/frame/deny/referrer/CSP |
| 5 | 配置安全下发（mihomo + Xray） | ✅ 沙箱 | 坏配置 400 且 live 不变；重启/探测失败且回滚成功 500 `rolled_back=true`（恢复备份并重启）；回滚也失败 500 `rolled_back=false` 并提示人工（2026-12-15 按实际行为核对；若旧稿写回滚失败仍 `rolled_back=true`，以当前代码/OpenAPI 为准）；审计 recorded |
| 6 | `systemd-analyze verify`（sync/panel/mihomo 示例） | ✅ | 临时副本替换 ExecStart 路径后 verify exit 0 |
| 7 | 日志/state/ps/仓库无凭据 | ✅ | 冒烟 `grep -i secret` 通过；`git log -p --all` 扫描真实 IP/UUID/pbk/sub-id 无命中；state.json 无 secret；`.gitignore` 排除输入与 `dist/` |
| 8 | 文档 | ✅ | README（安装/面板/鉴权/故障排查）、design §16/§16.1–§16.11、plan §11.5、CHANGELOG、[v0.2.0 发布说明](release-notes-v0.2.0.md)、[性能报告](perf-report.md)、本清单 |
| 9 | 发布产物（amd64+arm64） | ✅ 本地 / ⏳ 上传 | `make release`（commit `573df24`）产出 4 个静态二进制 + `dist/SHA256SUMS`（版本 `0.2.0`）：amd64 `115d3529…`、amd64-xray `78fa09bd…`、arm64 `0bc15164…`、arm64-xray `cf814969…`；`scripts/install.sh --xray` 可安装 Xray 变体；arm64 已用 `qemu-aarch64 version` 冒烟；**GitHub Release 附件待上传** |
| 10 | 截图 | ✅ 历史 | 发布时用真实 Chromium（headless + CDP，`scripts/ui-shots.mjs`，1440×1000）采集 mock 500 连接 7 页 + 登录页 + Xray 沙盒 2 张。**这些分阶段验收截图已随 2026-12-15 往期截图清理移除**（不恢复旧文件）；当前 UI 截图 19 张与复现方法见 [screenshots/README.md](screenshots/README.md) |
| 11 | 真机验收（POC-4/POC-5） | ⏳ 发布后回填；**截至 2026-12-15 仍未回填** | 用户 2026-12-14 明确要求「继续并完成目标」→ 先发布、真机项发布后回填：Debian 12 arm64 上 `scripts/e2e-real.sh`（含 TUN 冒烟、安装/重启/timer、故障演练），结果回填 [design.md](design.md) §12.5/§12.7 与本清单 |
| 12 | tag 与 GitHub Release | ✅ tag 已推送（历史） | `v0.2.0` annotated tag 已创建并推送（2026-12-14，指向发布 docs 提交；产物对应源码 `573df24`）；发布时 GitHub Release 正文/附件待网页上传（本机无 `gh`/token，见「发布步骤」第 4 步）；后续 v0.2.1、v0.2.2 已发布 |

## 版本关系（v0.1.0 / v0.2.0）

> 最终结果（2026-12-15 核对）：`v0.1.0` 未单独发布、未打 tag；`v0.2.0` 为首个正式发布版本（2026-12-14）；以下为发布时的历史决定记录。

- `v0.1.0` 原计划在 VPS 真机验收后打 tag，但随后进入阶段二统一重构；**未单独发布**。
- 首个发布版本定为 **`v0.2.0`**，包含全部同步器能力（原 v0.1 范围）+ 面板。`CHANGELOG` 保留两节，`v0.1.0` 不再单独打 tag。
- 若用户坚持保留 v0.1 语义，可在同一提交打 `v0.1.0` 与 `v0.2.0` 两个 annotated tag；默认建议只打 `v0.2.0`。

## 发布步骤（2026-12-14 用户授权并已执行；tag 已推送；历史记录）

```bash
# 1) 完整检查
make check && make web-check
bash -n scripts/install.sh scripts/e2e-real.sh

# 2) 构建产物并校验
make release
sha256sum -c dist/SHA256SUMS
./dist/mirage-linux-amd64 version   # mirage 0.2.0 (...)

# 3) 打 tag（annotated）并推送
git tag -a v0.2.0 -m 'Mirage v0.2.0 — 统一项目（面板 + 同步器）'
git push origin v0.2.0

# 4) GitHub Release（待网页操作；本机无 gh/token）
#   正文：docs/release-notes-v0.2.0.md；附件：dist/ 下 4 个二进制 + SHA256SUMS
#   真机验收与 24h soak 结果回填本清单（发布后验证）
```

## 发布后验证（待回填，不阻塞本次发布；**截至 2026-12-15 仍未完成**）

1. 目标机 24h soak：`bash scripts/perf.sh --connections 5000 --duration 10 --soak 86400`，回填 [perf-report.md](perf-report.md) 与验证记录。
2. 目标机浏览器 JS 堆：`node scripts/ui-shots.mjs http://127.0.0.1:8081 docs/screenshots 1440 1000`，确认 ≤25MB@500（v0.2.0 发布时开发机实测 2.4MiB@500 / 5.2MiB@5000；2026-12-15 截图采集为 24 连接演示数据 2.4–4.2MiB；5000 连接目标机复测仍待）。
3. Debian 12 arm64 真机：`scripts/e2e-real.sh --with-tun`（安装/重启/timer/TUN/POC-5），结果回填 `docs/design.md` §12.5/§12.7 与本清单。

## 回滚计划

- 发布后发现问题：`git revert` 相关提交并递增 `0.2.1`；已打 tag 的历史不改写（AGENTS §6）。
- 面板故障不影响同步器：`systemctl stop mirage-panel` 即可回到纯 sync 模式；配置下发失败时 live 由 last-good 回滚保护。

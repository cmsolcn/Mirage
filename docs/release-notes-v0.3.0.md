# Mirage v0.3.0 发布说明

> 发布状态：**发布候选（2026-12-14）**；`v0.3.0` annotated tag 待用户确认后创建。覆盖 v0.2.2 之后的 P9–P14 与 O1–O4。
> 变更明细见 [CHANGELOG.md](../CHANGELOG.md)，发布清单见 [release-checklist-v0.3.0.md](release-checklist-v0.3.0.md)，运维手册见 [ops-runbook.md](ops-runbook.md)。

## 亮点

- **同步器 ↔ 面板联动（O1）**：总览新增「同步器状态」卡片（只读 `state.json`：结果/最近成功/节点数/配置 SHA/`last-good` SHA/待重载/错误）；配置 `panel.yaml` 的 `sync.*` 后可在总览「立即同步」（固定 argv，不经 shell、带超时与并发锁）；新增免鉴权 `GET /healthz`。
- **写操作审计（O4/F5）**：17 类写操作（连接关闭/切节点/规则启停/运行时设置/Provider 更新/缓存清理/订阅与节点变更/备份导入/配置应用/手动同步）成功与失败都记录到 `history_dir/actions.jsonl`（无请求体、无凭据、`detail` 截断），设置页「操作审计」或 `GET /api/v1/audit/actions` 查看。
- **订阅复制与全局节点导出（O4/F4）**：订阅卡片「复制」生成独立副本（新 ID/新内置订阅链接、名称 ` (副本)`）；「导出全部节点」输出 YAML/JSON（仅节点，不含订阅 URL/token/用量）。
- **订阅档案与节点管理（P9）**：远程/手动订阅、节点 YAML 导入与删除、导出、内置订阅链接 `/sub/{token}`（`mirage sync` 或外部客户端可直接使用）；`profiles.dir` 持久化。
- **订阅用量、备份恢复、设置页、DNS 查询（P11–P14）**：订阅卡片展示已用/总量/剩余天数/上下行；整包备份/恢复（merge 同名跳过 / replace 清空后导入，token 优先保留，不含面板密钥与用户）；设置页整合外观与语言、网络工具、备份恢复、关于；DNS 查询经内核 `/dns/query`（Xray 模式 501 降级）。
- **交互体验（O3）**：hash 路由（`#/connections` 直达/刷新保留/Xray 非法页回退）；连接/规则/代理/日志筛选排序持久化；配置未保存 Badge、离开确认、`Ctrl/Cmd+S` 校验、应用前 diff 预览；`/` 聚焦搜索框；连接/日志 CSV 导出（UTF-8 BOM）。
- **外观与一致性（O2）**：4 种强调色（橙/蓝/绿/紫，亮/暗两套）；图表/Donut/Dialog 文案全部 i18n；清理无引用组件；加载骨架。
- **全页面 UI 统一（P10）**：连接/代理/规则/日志/配置页统一卡片/工具栏/表格栅格与移动端适配。
- 保持安全不变量：配置下发仍走 L1 + 内核原生校验 + diff + 原子写 + 探测 + 失败回滚 `last-good`；`mirage sync` 与预算（JS gzip 75.0KB ≤120KB、CSS 12.6KB ≤15KB）不回归。

## 升级方式

```bash
# 1) 备份当前二进制（不要用 cp 覆盖运行中的二进制：会 ETXTBSY；用 install 或 mv）
cp -a /home/Mirage/bin/mirage /home/Mirage/bin/mirage-<旧版本>.bak
# 2) 构建并安装（先 web-build 再 build；发布产物用 make release RELVER=0.3.0）
make web-build && make build VERSION=0.3.0
install -o www -g www -m 0755 ./mirage /home/Mirage/bin/mirage
# 3) 重启面板并验证
systemctl restart mirage-panel
sleep 1.5
curl -s http://127.0.0.1:8081/healthz          # version=0.3.0
curl -sk -o /dev/null -w '%{http_code}\n' https://<host>:<port>/   # 200
systemctl is-active mirage-panel mihomo mirage-sync.timer
```

- `panel.yaml` 新增可选段（按需）：`sync.state_dir`（只读同步状态）、`sync.run_command` + `sync.timeout`（手动触发同步）、`profiles.dir`（订阅档案）、`config.history_dir` 复用为审计目录（`actions.jsonl`）。
- 已有配置无需迁移；未配置 `sync.*` 时总览卡片显示不可用，不影响其它功能。

## 回滚

- 二进制：`install -o www -g www -m 0755 <备份二进制> /home/Mirage/bin/mirage && systemctl restart mirage-panel`（2026-12-14 已演练：0.3.3-dev → 0.3.2-dev → 0.3.3-dev，healthz/bundle/登录/四服务全部恢复，面板重启约 1 秒，内核与同步不受影响）。
- 配置：`mirage rollback --dir /etc/mirage` 或面板「配置 → 恢复」；订阅档案：设置页「导入备份」。
- 详细步骤与故障处理见 [ops-runbook.md](ops-runbook.md)。

## 验证摘要（2026-12-14）

- `make check` 全绿；`make web-check` JS gzip 75.0KB / CSS 12.6KB（预算 120/15）；vitest 28 passed。
- 新增测试：`audit` 5 组、`profiles` 导出/复制 3 组、`server` 审计/复制/导出 3 组（含凭据不落审计、导出不泄露 token/URL、空审计返回 `[]`）。
- mock 冒烟：复制 201、`/profiles/export` YAML/JSON（`token_leak=False`）、写操作 204、`/audit/actions` 5 条含成功/失败与 detail。
- 生产（0.3.3-dev，`c5fe4bb`）：`/healthz` 200、登录 200、`PATCH /configs` 204 后审计记录 actor=admin `configs.patch`、导出 JSON 200、未鉴权审计 401；升级/回滚演练通过。
- CI：O4 提交 `2c99d22`、修复 `c5fe4bb` 均 success。

## 已知限制

- `api/openapi.yaml` 契约仍停留在 P0–P3 范围，P9–P14/O1–O4 的新端点尚未补入（列为后续文档项；接口以 design §16 与代码为准）。
- 写操作审计为单机轻量实现：内存 200 条 + 追加 JSONL，无自动轮转/远程汇聚；`detail` 截断 200 字符；失败原因以文本附后。
- 全局节点导出不提供一键导入（回灌走单档案导入/备份导入）。
- 订阅默认 UA 为 `mirage/<version>`，个别按 Clash UA 分发的机场请在新建远程订阅时填 `clash.meta`。
- Xray 模式仍无连接列表/代理/规则能力（降级 501）；DNS 查询在 Xray 模式不可用。
- 24h soak、Debian 12 arm64 真机验收、浏览器堆@5000 复测仍待目标环境回填。
- 最新历史 tag 仍为 `v0.2.2`；`v0.3.0` 待用户确认后创建并上传 GitHub Release 附件（`dist/` 4 个二进制 + `SHA256SUMS`）。

## 完整变更

见 [CHANGELOG.md](../CHANGELOG.md)（`[0.3.0]`、`[0.2.2]` 小节）。

# Mirage 运行态架构（`/home/Mirage` 自包含布局）

> 适用版本：**v0.3.0 发布候选（2026-12-15 第五轮）**；生产运行 `mirage 0.3.4-dev`（commit `5159466`，built 2026-12-15T08:52:19Z = 16:52 +08，linux/amd64；2026-12-15 16:52 部署）；mihomo v1.19.34。`/code/tools/Mirage` 仅为开发仓库；生产自包含在 `/home/Mirage`。

## 1. 拓扑

```
浏览器 ──HTTPS 8443──▶ mirage-panel（/home/Mirage/bin/mirage serve --panel-config /home/Mirage/config/panel.yaml）
                          │  同源 /api/v1/*、/healthz、/sub/{token}；内嵌前端
                          │  SSE 上游（traffic/connections/logs）├─ 读 state.json / profiles / history
                          ▼
mihomo controller 127.0.0.1:9091 ──▶ mihomo -d /home/Mirage/mihomo（mixed 127.0.0.1:7891）
                                     ▲ ExecStartPre: mirage sync --no-reload（/home/Mirage/mihomo/config.yaml）
systemd: mirage-kernel（mihomo + ExecStartPre sync） + mirage-panel（serve）；仅两服务
```

- 无 nginx、无 `mirage-dashboard`、无 `mirage-sync.timer`（面板模式）；sync-only 才用 `mirage-sync.service/.timer`。
- 同步流水线不依赖面板：`mirage sync` 独立 oneshot，读 `/home/Mirage/config`、写 `/home/Mirage/mihomo/config.yaml` 与 `/home/Mirage/state`；面板仅通过 controller/state 观测与发起受控同步。
- 数据流：订阅/内联 → 规范化 → 追加 `source.extra_proxies_file`（面板额外节点）→ overlay 合并 → patches → L1 → `mihomo -t` → 原子写 → 重载 → 探测 → 失败回滚 `last-good`。

## 2. 服务与权限（`/etc/systemd/system/`）

| 服务 | 状态 | 关键配置 |
|---|---|---|
| `mirage-kernel.service` | active | `ExecStartPre=/home/Mirage/bin/mirage sync --dir /home/Mirage/config --config /home/Mirage/mihomo/config.yaml --state-dir /home/Mirage/state --mihomo /home/Mirage/bin/mihomo --no-reload`；`ExecStart=/home/Mirage/bin/mihomo -d /home/Mirage/mihomo`；root；`CAP_CHOWN CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE`；`DeviceAllow=/dev/net/tun rw`；`LimitNOFILE=1000000`；`NoNewPrivileges=yes`、`ProtectSystem=strict`、`ProtectHome=no`、`PrivateTmp=yes`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`；`Restart=on-failure`；`Wants/After=network-online.target` |
| `mirage-panel.service` | active | `ExecStartPre=/bin/test -f /home/Mirage/config/panel.yaml`；`ExecStart=/home/Mirage/bin/mirage serve --panel-config /home/Mirage/config/panel.yaml`；`After/Wants=mirage-kernel.service`；`Restart=always`；`NoNewPrivileges=yes`、`ProtectSystem=strict`、`ProtectHome=no`、`PrivateTmp=yes`、`ReadOnlyPaths=/home/Mirage/config`、`ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state`；`LimitNOFILE=65536` |

- 仅两常驻服务；生产 TUN 关闭（`--no-tun`）；`ProtectHome=no` 因生产位于 `/home/Mirage`。
- 旧布局（`/opt/mirage`、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`、旧 www/nginx/timer）与旧 `/home/Mirage` 归档均已清理；迁移前快照在 `/home/Mirage/backup/pre-home-migration-20261215-1628.tar.gz`。

## 3. 文件、端口与权限

| 路径 | 权限 | 说明 |
|---|---|---|
| `/home/Mirage/bin/mirage`、`bin/mihomo` | 0755 root | 当前二进制（`0.3.4-dev`/`5159466`；mihomo v1.19.34）；`/usr/local/bin/{mirage,mihomo}` 软链 |
| `/home/Mirage/config/*.yaml` | 0600 root；目录 0700 | sources/overlay/patches/panel/panel-users |
| `/home/Mirage/config/tls/panel.{crt,key}` | 0644 / 0600；目录 0700 | 自签或复用证书 |
| `/home/Mirage/mihomo/config.yaml` | 0640 `root:mihomo` | live（D15 生成）；mihomo 工作目录 |
| `/home/Mirage/mihomo/{Country.mmdb,cache.db}` | 0644 root / 内核写 | geodata、缓存 |
| `/home/Mirage/state/{state.json,last-good.yaml,lock}` | 0600 | 状态、回滚源、锁 |
| `/home/Mirage/state/panel-history/` | 0600 | actions/audit/下发备份；无自动轮转 |
| `/home/Mirage/state/panel-profiles/` | 0600 | 订阅档案（含节点凭据） |
| `/home/Mirage/state/panel-extra-nodes.yaml` + `panel-extra-manifest.json` | 0600 | 面板额外节点与远程导入清单；同步器读取合并 |
| `/home/Mirage/backup/` | 0700 | 回滚备份/迁移快照（当前 `mirage-b543ef6.bak`、`pre-home-migration-20261215-1628.tar.gz`） |
| 端口 | — | `0.0.0.0:8443` 面板 HTTPS；`127.0.0.1:7891` mixed；`127.0.0.1:9091` controller；无 8081/6060/nginx |
| 日志 | journald | `journalctl -u mirage-kernel -u mirage-panel` |

- 旧布局配置（`/home/Mirage/config` 旧 www 布局、`/etc/mirage`、`/etc/mihomo`、`/var/lib/mirage`）已清理；有效 `Country.mmdb` 已复制到 `/home/Mirage/mihomo/`。

## 4. 模块职责（`internal/` + `web/` + `scripts/`）

| 模块 | 职责 |
|---|---|
| `cmd/mirage`、`internal/cli` | 入口与子命令（init/sync/status/rollback/serve/version）；`serve` 原生 HTTPS/调度生命周期；退出码 64/65/69/70/71/74/75/78 |
| `internal/app` | 同步编排；`prepareSource`（拉取/内联→规范化→追加 `source.extra_proxies_file`）；`applyExtraProxies`（按 name 去重、失败 69 不动 live、仅追加时重渲染） |
| `internal/config`、`internal/model` | 严格解析 sources/overlay/patches/panel；`source.extra_proxies_file` 必须绝对路径；`source.nodes` 校验不回显 URI |
| `internal/subconv` | D17：Clash YAML 透传/base64/明文 URI/单 URI→proxies；确定性命名/去重；错误只含行号/协议/字段名 |
| `internal/fetch`、`merge`、`patch` | 订阅拉取/TLS 分类；合并/补丁/默认分组/悬空检查 |
| `internal/validate`、`deploy`、`state` | L1+`mihomo -t`；原子写/重载/探测/回滚；state+锁 |
| `internal/panel`（server/hub/core/adapters/configstore/auth/webui/panelcfg/profiles/syncview/audit/mock） | 原生 HTTPS、鉴权/CSRF/TOTP、统一 Core Adapter、D15 下发、订阅/节点、内置调度、额外节点维护（`server/extra_nodes.go`）、写审计、mock；登录后 `debug.FreeOSMemory()` |
| `web/` | SolidJS 壳层/三页/图表（uPlot+SVG）；`summary.ts`/`profile-utils.ts`/`proxy-utils.ts` 纯函数；连接/日志按 tab 持有；长列表虚拟化；**v3.2** 总览流量图缩小、移除内核内存趋势图/内存 SSE（KPI 内核内存保留）、新增快捷切换卡（代理模式 规则/全局/直连 + PROXY 节点切换），导入/删除节点后触发同步 |
| `scripts/install.sh`、`deploy/` | 默认 `/home/Mirage` 的一条命令安装/卸载（自动构建/下载校验 mihomo v1.19.34+geodata、自签、随机密码、healthz；`--keep-data`）；两服务 units |

## 5. 当前实例快照（2026-12-15 16:28 迁移后，只读；第五轮额外节点/总览 v3.2 由 lead 最终部署与复核）

| 项 | 值 |
|---|---|
| 二进制/内核 | `/home/Mirage/bin/mirage` = `0.3.4-dev`（`5159466`，built 08:52:19Z = 16:52 +08）；`bin/mihomo` = v1.19.34；`/usr/local/bin` 软链 |
| 服务 | `mirage-kernel` + `mirage-panel` active；端口 8443/7891/9091；无 nginx/timer |
| `/healthz` | `{"commit":"5159466","status":"ok",...,"version":"0.3.4-dev"}` |
| 状态 | `last_result=ok`（初始同步 7 节点后；定时无变化为 no-op）、`proxy_count=7`、`last_config_sha256=4c9b4dae…`、live=`last-good`（4116 字节）、`reload_pending=false`、`controller=v1.19.34`、`last_error` 空；PROXY `all`=9、自动 `all`=7；6/6 订阅节点延迟 102–192ms（历史实测） |
| 目录 | `/home/Mirage/{bin,config,mihomo,state,backup}`；`state/panel-profiles` 两份档案（`p-3e8be7d2`、`p-eadf052a`）；`state/panel-extra-nodes.yaml`（754 字节，含旧手动档案 B 的导入节点）与 `panel-extra-manifest.json`；`backup/` 含 `mirage-b543ef6.bak`、`mirage-d5a1d23.bak`、`pre-home-migration-20261215-1628.tar.gz` |
| RSS | 面板 15–28MB（当前约 17MB）；mihomo 内核 58.5–73MB（当前约 58.5MB，迁移后新进程；内核进程另计） |
| 浏览器 | 生产 CDP（5159466）：登录 200、9 tab、console error/warning 0、横向溢出 0；总览无内核内存趋势/KPI 在、快捷切换卡（规则/全局/直连 + 9 个 PROXY 选项）、模式切换 toast/真实 runtime global→rule、节点 DIRECT→自动并恢复；订阅页有导入节点/自动同步提示；总览页面高 1273 |

## 6. 历史与变更

- 2026-12-15 第二轮：D17/D18、标准布局（`/opt/mirage` 等）与生产迁移；第三轮：UI v3 + 登录内存归还（`b543ef6`）；第四轮：表单/单节点/代理页、内核内存说明、一条命令安装（`d5a1d23`）。
- **2026-12-15 第五轮（16:28 迁移；16:52 部署 `5159466`）**：`8c9900b` 生产迁移自包含 `/home/Mirage`（旧布局目录/旧归档/旧备份清理；迁移快照 + 两个二进制备份在 `backup/`）；`11e2394` 面板额外节点自动应用到内核（`source.extra_proxies_file`；生产 7 真实节点，合成临时手动档案 8→7 验证）；`5159466` 总览 v3.2（流量图缩小、移除内存趋势图/内存 SSE、快捷切换卡、导入/删除触发同步）；README 精简 + 文档集 25→10。生产 E2E/CDP 与测试/预算见 CHANGELOG 与 design §16.20.10。
- 生产 E2E（2026-12-15 16:52）：初始同步 7 真实节点；PROXY all=9/自动 all=7；live=`last-good` 4116 字节、`last_result=ok`；合成 vless 临时手动档案创建 → sync exit 0/`proxy_count=8`，删除 → `proxy_count=7`；模式 API global→rule、节点 DIRECT→自动通过并恢复 rule/自动。
- 未完成：v0.3.0 tag/Release、24h soak、Debian 12 arm64 VPS/TUN、@5000 目标机堆、Xray 真机、新布局回滚演练；发布验证构建仍在 `3c439d8`（不含第三/四/五轮逻辑），最终 tag 提交上重建。

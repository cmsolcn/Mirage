#!/usr/bin/env bash
# Mirage 安装脚本（幂等）— 一条命令安装 / 一条命令卸载；自包含生产根 /home/Mirage。
# 推荐：sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<password>']
#       （默认完成：--panel --enable --init --tls 自签 --no-tun、0.0.0.0:8443、内置 30m 同步；
#         自动定位/构建 mirage、自动发现/下载并校验 mihomo v1.19.34 与 geodata）
# 卸载：sudo ./scripts/install.sh --uninstall [--keep-data]
#       默认删除 /home/Mirage 全部、两 unit/enable 软链与 /usr/local/bin/{mirage,mihomo} 软链；
#       --keep-data 保留 config/mihomo/state 与 bin/mihomo（删 bin/mirage/backup/units/软链）。
# sync-only 兼容保留：--sync-only 或旧写法 --init --url ...（无 --panel），同样落在 /home/Mirage + mirage-sync unit/timer。
# 运行 sudo ./scripts/install.sh --help 查看完整用法与示例。
#
# 生产布局（/home/Mirage 自包含；旧 /home/Mirage 归档、/opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage 不再使用）：
#   /home/Mirage/bin/{mirage,mihomo}
#   /home/Mirage/config/{sources,overlay,patches,panel,panel-users}.yaml、config/tls/panel.{crt,key}
#   /home/Mirage/mihomo/{config.yaml,Country.mmdb,cache.db}
#   /home/Mirage/state/{state.json,last-good.yaml,lock,panel-history/,panel-profiles/}
#   /home/Mirage/backup/（升级时旧 mirage 二进制备份）
#   /usr/local/bin/{mirage,mihomo} → /home/Mirage/bin/{mirage,mihomo}（软链）
#   /etc/systemd/system/mirage-{kernel,panel}.service
# 仅 root 可运行；不覆盖已有 sources/overlay/patches（除非 --init 后带 --force）；
# 已有 panel-users.yaml 且未显式 --admin-password 时保留；变更 sources/panel.yaml/users 前自动备份。
set -euo pipefail
umask 022

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="${DEPLOY_DIR:-$(dirname "$SCRIPT_DIR")/deploy}"
# MIRAGE_ROOT 仅用于隔离测试/打包：把所有系统路径前缀到该目录；生产留空即标准路径。
RAW_ROOT="${MIRAGE_ROOT:-}"
if [[ -n "$RAW_ROOT" ]]; then
	case "$RAW_ROOT" in
	/*) ;;
	*) echo "错误：MIRAGE_ROOT 必须是绝对路径（隔离测试目录）：$RAW_ROOT" >&2; exit 64 ;;
	esac
	if [[ "$RAW_ROOT" == "/" || "${RAW_ROOT%/}" == "" ]]; then
		echo "错误：MIRAGE_ROOT 不能为 /（隔离测试请指向临时目录，勿指向宿主机根）" >&2
		exit 64
	fi
fi
ROOT="${RAW_ROOT%/}"

# 逻辑路径（写入 unit / panel.yaml / 输出；MIRAGE_ROOT 隔离时内容仍写这些逻辑路径）。
LOGICAL_MIRAGE_HOME=/home/Mirage
LOGICAL_BIN_DIR=/usr/local/bin
LOGICAL_MIRAGE_BIN=/home/Mirage/bin/mirage
LOGICAL_MIHOMO_BIN=/home/Mirage/bin/mihomo
LOGICAL_CONF_DIR=/home/Mirage/config
LOGICAL_MIHOMO_DIR=/home/Mirage/mihomo
LOGICAL_STATE_DIR=/home/Mirage/state
LOGICAL_BACKUP_DIR=/home/Mirage/backup
LOGICAL_UNIT_DIR=/etc/systemd/system
# 物理路径 = ROOT 前缀 + 逻辑路径（ROOT 生产为空；隔离测试时为临时目录）。
MIRAGE_HOME="${ROOT}${LOGICAL_MIRAGE_HOME}"
BIN_DIR="${ROOT}${LOGICAL_BIN_DIR}"
MIRAGE_BIN="${ROOT}${LOGICAL_MIRAGE_BIN}"
CONF_DIR="${ROOT}${LOGICAL_CONF_DIR}"
MIHOMO_DIR="${ROOT}${LOGICAL_MIHOMO_DIR}"
STATE_DIR="${ROOT}${LOGICAL_STATE_DIR}"
BACKUP_DIR="${ROOT}${LOGICAL_BACKUP_DIR}"
UNIT_DIR="${ROOT}${LOGICAL_UNIT_DIR}"
MIHOMO_DEST="${ROOT}${LOGICAL_MIHOMO_BIN}"
PANEL_YAML="${CONF_DIR}/panel.yaml"
USERS_FILE="${CONF_DIR}/panel-users.yaml"
TLS_DIR="${CONF_DIR}/tls"
TLS_CERT_DEST="${TLS_DIR}/panel.crt"
TLS_KEY_DEST="${TLS_DIR}/panel.key"
# 旧标准布局的只读发现来源（/usr/local/bin/mihomo 若仍是普通可执行文件，可作为迁移来源；不写旧 /etc/mihomo）。
OLD_STD_MIHOMO="${BIN_DIR}/mihomo"
SYSTEMCTL="${SYSTEMCTL:-systemctl}"
CURL="${CURL:-curl}"
HEALTH_TIMEOUT="${MIRAGE_HEALTH_TIMEOUT:-20}"
STATE_WAIT="${MIRAGE_STATE_WAIT:-15}"

# ---- 自动下载/发现配置（固定 mihomo v1.19.34；SHA256 来自 GitHub Release API digest 字段）----
MIHOMO_VERSION="v1.19.34"
MIHOMO_VERSION_NUM="1.19.34"
MIHOMO_BASE_URL="${MIRAGE_MIHOMO_BASE_URL:-https://github.com/MetaCubeX/mihomo/releases/download/v1.19.34}"
MIHOMO_URL_OVERRIDE="${MIRAGE_MIHOMO_URL:-}"
MIHOMO_SHA256_OVERRIDE="${MIRAGE_MIHOMO_SHA256:-}"
# 官方资产：mihomo-linux-amd64-v1.19.34.gz / mihomo-linux-arm64-v1.19.34.gz（GitHub API digest）
MIHOMO_SHA256_AMD64="223fab877e5795ce780ba39902e5f0b1113c1256ae244a7160f1165e017e9ccc"
MIHOMO_SHA256_ARM64="daaf78a6240a282cdfd75bcbf98fe321f6bd52765cc29e79f344191198f0b50f"
GEODATA_URL="${MIRAGE_GEODATA_URL:-https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb}"
GEODATA_SHA256_OVERRIDE="${MIRAGE_GEODATA_SHA256:-}"
GEODATA_SHA256SUM_URL="${MIRAGE_GEODATA_SHA256SUM_URL:-${GEODATA_URL}.sha256sum}"
TMP_FILES=()

cleanup() {
	local f
	for f in "${TMP_FILES[@]+"${TMP_FILES[@]}"}"; do
		if [[ -n "$f" ]]; then rm -rf -- "$f"; fi
	done
}
trap cleanup EXIT

die() {
	echo "错误：$*" >&2
	exit 1
}
die_usage() {
	echo "错误：$*" >&2
	echo "使用 --help 查看用法。" >&2
	exit 64
}

warn() { echo "提示：$*" >&2; }
info() { echo "==> $*"; }

# sysctl 是 systemctl 的安全包装：MIRAGE_ROOT 隔离测试下若解析到宿主机真实 systemctl，
# 直接拒绝调用（返回失败），避免隔离测试误操作宿主 systemd；测试请提供 PATH stub systemctl。
SYSTEMCTL_SKIP=0
if [[ -n "$ROOT" ]]; then
	_sc_resolved="$(command -v "$SYSTEMCTL" 2>/dev/null || true)"
	case "$_sc_resolved" in
	/usr/bin/systemctl | /bin/systemctl) SYSTEMCTL_SKIP=1 ;;
	esac
fi
SYSTEMCTL_WARNED=0
sysctl() {
	if [[ $SYSTEMCTL_SKIP -eq 1 ]]; then
		if [[ $SYSTEMCTL_WARNED -eq 0 ]]; then
			SYSTEMCTL_WARNED=1
			echo "提示：MIRAGE_ROOT 隔离模式下检测到宿主机真实 systemctl（$SYSTEMCTL），已跳过全部 systemd 操作；测试请用 PATH stub systemctl" >&2
		fi
		return 1
	fi
	"$SYSTEMCTL" "$@"
}

usage() {
	cat <<'USAGE'
Mirage 安装脚本（幂等）— 一条命令安装 / 一条命令卸载；自包含生产根 /home/Mirage（默认）。
开发仓库 /code/tools/Mirage 仅开发目录，不参与生产运行；旧 /opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage 不再使用。

生产布局（/home/Mirage 自包含 + 两服务）：
  /home/Mirage/bin/{mirage,mihomo}
  /home/Mirage/config/{sources,overlay,patches,panel,panel-users}.yaml、config/tls/panel.{crt,key}
  /home/Mirage/mihomo/{config.yaml,Country.mmdb,cache.db}
  /home/Mirage/state/{state.json,last-good.yaml,lock,panel-history/,panel-profiles/}
  /home/Mirage/backup/（升级时旧 mirage 二进制备份）
  /usr/local/bin/{mirage,mihomo} → /home/Mirage/bin/{mirage,mihomo}（软链）
  /etc/systemd/system/mirage-{kernel,panel}.service（ProtectHome=no；ReadOnlyPaths=/home/Mirage/config；
  ReadWritePaths=/home/Mirage/mihomo /home/Mirage/state；kernel ExecStartPre 显式 --dir/--config/--state-dir/--mihomo）

用法（推荐）：
  # 一条命令安装面板（自动完成：--panel --enable --init --tls 自签 --no-tun、0.0.0.0:8443、内置 30m 同步）：
  sudo ./scripts/install.sh --url '<订阅URL或节点URI>' [--admin-password '<password>']

    · 自动定位 mirage 二进制：BIN / ./mirage / 仓库根 mirage；缺失时在仓库内自动 make build（无 make 则 go build；
      --no-build 跳过自动构建并报错）。安装到 /home/Mirage/bin/mirage，/usr/local/bin/mirage 软链。
    · 自动发现/下载 mihomo v1.19.34：--mihomo-bin > 已有 /home/Mirage/bin/mihomo > 旧 /usr/local/bin/mihomo（只读迁移复制）；
      否则下载官方 linux-amd64/arm64 资产并校验 SHA256、gzip 完整性、mihomo -v 版本；安装到 /home/Mirage/bin/mihomo 并建软链。
    · 自动发现/下载 geodata：--geodata > 已有 /home/Mirage/mihomo/Country.mmdb（或小写 country.mmdb 规范化）；
      否则下载 MetaCubeX/meta-rules-dat 的 country.mmdb 并校验大小/MMDB 结构/SHA256 sidecar。
    · 管理员密码未传且无 panel-users.yaml 时随机生成并仅打印一次；已有配置/证书/用户文件不覆盖（见下）。
    · 一条命令默认关闭 TUN（--no-tun，D18）；需要 TUN 加 --with-tun。
    · 生成的 panel.yaml 全部使用 /home/Mirage/... 路径；sources.yaml 的 mihomo.config_path/state.dir 规范化为新布局。

  # 一条命令彻底卸载（默认删除生产根全部、两 unit/enable 软链与 /usr/local/bin 两软链）：
  sudo ./scripts/install.sh --uninstall [--keep-data]

    · 默认清理：stop/disable/reset-failed 并删除 mirage-kernel/panel（及残留 sync/dashboard）units 与 enable 软链；
      删除 /home/Mirage 全部（bin/config/mihomo/state/backup）；删除 /usr/local/bin/{mirage,mihomo} 软链；daemon-reload。
    · --keep-data：保留 /home/Mirage/config、/home/Mirage/mihomo、/home/Mirage/state 与 /home/Mirage/bin/mihomo；
      仍删除 /home/Mirage/bin/mirage、/home/Mirage/backup、units 与 /usr/local/bin/{mirage,mihomo} 软链。
    · 不触碰 /root 备份、/code/tools/Mirage 仓库与旧布局目录 /opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage。
    · --purge-legacy：已废弃（旧 /home/Mirage 归档已删除）；仅为兼容保留，配合 --uninstall 时无额外效果。
    · 升级/回滚：覆盖旧 mirage 二进制前自动备份到 /home/Mirage/backup/mirage-<时间>.bak。

兼容用法（旧完整旗标仍可用；路径同样落在 /home/Mirage）：
  # 显式面板模式：
  sudo ./scripts/install.sh --panel --enable --init --url '<订阅URL或节点URI>' \
    --mihomo-bin /path/to/mihomo [--geodata /path/to/Country.mmdb] \
    --listen 0.0.0.0:8443 --tls [--tls-san 'host,192.0.2.10'] \
    --admin-password '<password>' [--auto-interval 30m] [--no-tun|--with-tun] [--no-kernel]
  # 复用已有证书（不重新生成；证书复制到 /home/Mirage/config/tls/panel.crt|key）：
  sudo ./scripts/install.sh --panel --enable --init --url '<订阅URL或节点URI>' \
    --mihomo-bin /path/to/mihomo --listen 0.0.0.0:8443 \
    --tls-cert /path/to/panel.crt --tls-key /path/to/panel.key --admin-password '<password>'
  # 仅同步器（同根 /home/Mirage；安装并启用 mirage-sync.service/.timer；不安装面板/内核）：
  sudo ./scripts/install.sh --sync-only --url '<订阅URL>' --enable
  sudo ./scripts/install.sh --init --url '<订阅URL>' --enable      # 旧写法等价（--init 且未 --panel → sync-only）

    · sync-only 使用 /home/Mirage/bin/mirage + /home/Mirage/config + /home/Mirage/mihomo + /home/Mirage/state；
      mirage-sync.service 由 install.sh 生成并显式传 --dir/--config/--state-dir（发现/指定 mihomo 时含 --mihomo）；
      不自动下载 mihomo/geodata：显式 --mihomo-bin/--geodata 或已有 /home/Mirage/bin/mihomo 可复用，缺失只警告（兼容旧行为）。

面板模式选项：
  --panel                     显式面板模式（兼容旧旗标；不自动启用一条命令的默认项）
  --enable                    安装后 systemctl enable --now mirage-kernel.service mirage-panel.service
                              （面板模式不安装/启用 sync timer，并停用移除旧 mirage-sync.timer 与 mirage-dashboard.service）
  --init                      执行 mirage init；--init 之后的未知参数透传给 mirage init（如 --panel-url/--sub-id/--force）
  --url <url|uri>             订阅 URL 或节点 URI；未显式 --init/--panel 时触发“一条命令”默认面板安装
  --sync-only                 强制 sync-only（仅同步器 + timer；与 --panel 互斥；等价旧 --init --url 不带 --panel）
  --mihomo-bin <path>         显式使用/复制 mihomo 到 /home/Mirage/bin/mihomo（优先于自动发现/下载）
  --geodata <path>            显式复制 geodata（如 Country.mmdb）到 /home/Mirage/mihomo/（优先于自动发现/下载；缺失只警告）
  --listen <addr>             面板监听地址；默认：启用 TLS → 0.0.0.0:8443，否则 127.0.0.1:8081
  --tls                       生成自签 10 年证书到 /home/Mirage/config/tls/panel.crt|key；已有证书时复用、不重新生成
  --tls-cert <file>           使用已有证书（与 --tls-key 成对；复制到 /home/Mirage/config/tls/panel.crt）
  --tls-key <file>            使用已有私钥（0600 复制到 /home/Mirage/config/tls/panel.key）
  --tls-san <list>            自签证书附加 SAN（逗号分隔；IPv4/IPv6 自动写为 IP:，其余为 DNS:）
  --no-tls                    一条命令模式下不自动启用 TLS（仅 loopback 可用；与 --tls/--tls-cert/--tls-key 互斥）
  --admin-password <pw>       设置 admin 密码；哈希经 stdin 交给 mirage serve --hash-password（不出现于进程参数）
  --auto-interval <dur>       内置定时同步间隔，默认 30m；0 表示关闭（不推荐）
  --mixed-port <port>         改写 overlay.yaml 的 mixed-port（默认 7890；已有 overlay 且未显式传时保持原值）
  --controller-port <port>    改写 overlay.yaml 的 external-controller 为 127.0.0.1:<port>（默认 9090；同上）
  --no-tun / --with-tun       关闭 / 开启 overlay.yaml 的 tun.enable（一条命令默认 --no-tun；--with-tun 可覆盖）
  --no-auth                   关闭面板鉴权（仅允许 loopback 监听；与 --admin-password 互斥）
  --no-kernel                 不安装/启用 mirage-kernel.service（内核由外部管理；--mihomo-bin 仍会复制；
                              一条命令仍会发现/下载 mihomo 供 sync 校验，可加 --no-download 禁止下载）
  --no-build                  找不到 mirage 二进制时不自动构建，直接报错
  --no-download               一条命令模式不自动下载 mihomo/geodata（仅本地发现/显式路径）

通用选项：
  --xray                      使用 Xray 能力变体二进制（自动构建时 make build-xray）
  --uninstall                 彻底卸载（见上）；配合 --keep-data 保留 config/mihomo/state 与 bin/mihomo
  --keep-data                 仅与 --uninstall 连用：保留 /home/Mirage/config、/home/Mirage/mihomo、/home/Mirage/state、
                              /home/Mirage/bin/mihomo；仍删 bin/mirage、backup/、units 与两软链
  --purge-legacy              已废弃（旧归档已删）；兼容保留，仅与 --uninstall 连用，无额外效果
  -h, --help                  显示本帮助
  BIN=<path>                  指定 mirage 二进制（默认 ./mirage，其次仓库根 mirage；缺失时自动构建）
  MIRAGE_ROOT=<dir>           仅测试用：物理路径前缀到该目录（/home/Mirage、/etc/systemd/system、/usr/local/bin）；
                              必须绝对路径且非 /；单元/配置内容仍写逻辑 /home/Mirage 路径
  MIRAGE_HEALTH_TIMEOUT=<s>   等待 /healthz 的秒数（默认 20）
  MIRAGE_STATE_WAIT=<s>       面板模式等待 state.json 的秒数（默认 15；0 跳过）
  MIRAGE_MIHOMO_URL / MIRAGE_MIHOMO_SHA256     覆盖 mihomo 下载地址/期望 SHA256（镜像或测试；默认官方 v1.19.34）
  MIRAGE_GEODATA_URL / MIRAGE_GEODATA_SHA256   覆盖 geodata 下载地址/期望 SHA256（默认 MetaCubeX/meta-rules-dat latest）
  MIRAGE_GEODATA_SHA256SUM_URL                 覆盖 geodata 的 .sha256sum sidecar 地址

行为说明：
  - 一条命令模式仅在“给了 --url 且未显式 --panel/--init/--sync-only”时触发；显式 --panel 保持旧行为
    （不自动 enable / 不自动 TLS / 不自动下载），显式 --init（无 --panel）保持 sync-only 旧路径（新根 /home/Mirage）。
  - 面板部署从 overlay.yaml 读取 external-controller 与 secret 生成 /home/Mirage/config/panel.yaml
    （core.controller、config live/binary/workdir/history、profiles.dir、auth、sync state_dir/run_command/auto_interval、tls；
    所有路径均为 /home/Mirage/...；run_command 显式含 --dir/--config/--state-dir/--mihomo）。
    每次运行按当前 overlay 与参数重建；内容变化前把旧 panel.yaml 备份为 panel.yaml.bak-<时间>。
  - sources.yaml 的 mihomo.config_path 规范化为 /home/Mirage/mihomo/config.yaml、state.dir 规范化为 /home/Mirage/state
    （内容变化前备份）。已有 sources.yaml/overlay.yaml 时跳过 --init（保留现有配置；显式 --init 后带 --force 才重建）。
  - 已有 panel-users.yaml 且未传 --admin-password 时保留；显式传 --admin-password 会重写为 admin 单用户
    （旧文件先备份为 panel-users.yaml.bak-<时间>）。
  - 已有 panel.crt+panel.key 时 --tls 复用、不重新生成；--tls 与 --tls-cert/--tls-key 互斥。
  - 非 loopback 监听必须启用原生 HTTPS；--no-auth 仅允许 loopback；tls + auth 强制 cookie_secure=true。
  - 面板模式会移除旧的 mirage-sync.service/.timer（改由内置定时同步替代）与旧 mirage-dashboard.service
    （nginx 反代；改由原生 HTTPS 替代）；原已 active 的 mirage-kernel/mirage-panel 会被重启以应用新 unit/配置。
  - 一条命令自动下载源固定：mihomo v1.19.34（GitHub MetaCubeX/mihomo release，amd64/arm64 官方资产，SHA256 内嵌）；
    geodata（MetaCubeX/meta-rules-dat latest/country.mmdb，SHA256 sidecar + MMDB 校验）。下载失败时 mihomo 为致命错误
    （用 --mihomo-bin 可离线安装）；geodata 失败为警告（可 --geodata 指定本地文件）。
  - --uninstall 默认彻底清理（见上）；--keep-data 保留 config/mihomo/state 与 bin/mihomo；不触碰 /root 备份与旧布局目录
    （/opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage）；--purge-legacy 已废弃，无额外效果。
USAGE
}

# ---------- 参数预处理：支持 --flag=value 写法 ----------
NORMALIZED=()
for arg in "$@"; do
	case "$arg" in
	--url=* | --mihomo-bin=* | --geodata=* | --listen=* | --tls-cert=* | --tls-key=* | --tls-san=* | --admin-password=* | --auto-interval=* | --mixed-port=* | --controller-port=* | --panel-url=* | --sub-id=* | --mihomo=*)
		NORMALIZED+=("${arg%%=*}" "${arg#*=}")
		;;
	*)
		NORMALIZED+=("$arg")
		;;
	esac
done
if [[ ${#NORMALIZED[@]} -gt 0 ]]; then set -- "${NORMALIZED[@]}"; fi

# ---------- 默认值与参数解析 ----------
BIN_DEFAULT="$(pwd)/mirage"
BIN_ENV_SET=0
if [[ -n "${BIN:-}" ]]; then BIN_ENV_SET=1; fi
BIN="${BIN:-$BIN_DEFAULT}"
DO_INIT=0
DO_ENABLE=0
DO_PANEL=0
PANEL_EXPLICIT=0
INIT_EXPLICIT=0
SYNC_ONLY=0
DO_XRAY=0
UNINSTALL=0
SEEN_INIT=0
URL=""
MIHOMO_BIN=""
GEODATA=""
LISTEN=""
LISTEN_SET=0
DO_TLS=0
DO_NO_TLS=0
TLS_CERT=""
TLS_KEY=""
TLS_CERT_SET=0
TLS_KEY_SET=0
TLS_SAN=""
TLS_SAN_SET=0
ADMIN_PASSWORD=""
ADMIN_PASSWORD_SET=0
DO_NO_TUN=0
DO_WITH_TUN=0
DO_NO_AUTH=0
DO_NO_KERNEL=0
NO_BUILD=0
NO_DOWNLOAD=0
KEEP_DATA=0
PURGE_LEGACY=0
AUTO_INTERVAL="30m"
AUTO_INTERVAL_SET=0
MIXED_PORT="7890"
MIXED_PORT_SET=0
CONTROLLER_PORT="9090"
CONTROLLER_PORT_SET=0
INIT_ARGS=()

while [[ $# -gt 0 ]]; do
	case "$1" in
	--panel)
		DO_PANEL=1
		PANEL_EXPLICIT=1
		shift
		;;
	--enable)
		DO_ENABLE=1
		shift
		;;
	--init)
		DO_INIT=1
		SEEN_INIT=1
		INIT_EXPLICIT=1
		shift
		;;
	--sync-only | --no-panel)
		SYNC_ONLY=1
		shift
		;;
	--xray)
		DO_XRAY=1
		shift
		;;
	--uninstall)
		UNINSTALL=1
		shift
		;;
	--keep-data)
		KEEP_DATA=1
		shift
		;;
	--purge-legacy)
		PURGE_LEGACY=1
		shift
		;;
	--no-tun)
		DO_NO_TUN=1
		shift
		;;
	--with-tun | --tun)
		DO_WITH_TUN=1
		shift
		;;
	--no-auth)
		DO_NO_AUTH=1
		shift
		;;
	--no-kernel)
		DO_NO_KERNEL=1
		shift
		;;
	--no-build)
		NO_BUILD=1
		shift
		;;
	--no-download)
		NO_DOWNLOAD=1
		shift
		;;
	--tls)
		DO_TLS=1
		shift
		;;
	--no-tls)
		DO_NO_TLS=1
		shift
		;;
	--url)
		[[ $# -ge 2 ]] || die_usage "--url 需要一个值"
		URL="$2"
		DO_INIT=1
		SEEN_INIT=1
		shift 2
		;;
	--mihomo-bin)
		[[ $# -ge 2 ]] || die_usage "--mihomo-bin 需要一个值"
		MIHOMO_BIN="$2"
		shift 2
		;;
	--geodata)
		[[ $# -ge 2 ]] || die_usage "--geodata 需要一个值"
		GEODATA="$2"
		shift 2
		;;
	--listen)
		[[ $# -ge 2 ]] || die_usage "--listen 需要一个值（如 0.0.0.0:8443 或 127.0.0.1:8081）"
		LISTEN="$2"
		LISTEN_SET=1
		shift 2
		;;
	--tls-cert)
		[[ $# -ge 2 ]] || die_usage "--tls-cert 需要一个文件路径"
		TLS_CERT="$2"
		TLS_CERT_SET=1
		shift 2
		;;
	--tls-key)
		[[ $# -ge 2 ]] || die_usage "--tls-key 需要一个文件路径"
		TLS_KEY="$2"
		TLS_KEY_SET=1
		shift 2
		;;
	--tls-san)
		[[ $# -ge 2 ]] || die_usage "--tls-san 需要逗号分隔的 SAN 列表"
		TLS_SAN="$2"
		TLS_SAN_SET=1
		shift 2
		;;
	--admin-password)
		[[ $# -ge 2 ]] || die_usage "--admin-password 需要一个值"
		ADMIN_PASSWORD="$2"
		ADMIN_PASSWORD_SET=1
		shift 2
		;;
	--auto-interval)
		[[ $# -ge 2 ]] || die_usage "--auto-interval 需要一个时长（如 30m；0 表示关闭）"
		AUTO_INTERVAL="$2"
		AUTO_INTERVAL_SET=1
		shift 2
		;;
	--mixed-port)
		[[ $# -ge 2 ]] || die_usage "--mixed-port 需要一个端口"
		MIXED_PORT="$2"
		MIXED_PORT_SET=1
		shift 2
		;;
	--controller-port)
		[[ $# -ge 2 ]] || die_usage "--controller-port 需要一个端口"
		CONTROLLER_PORT="$2"
		CONTROLLER_PORT_SET=1
		shift 2
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		if [[ $SEEN_INIT -eq 1 ]]; then
			INIT_ARGS+=("$1")
			shift
		else
			die_usage "未知参数：$1（--init 之后的未知参数会透传给 mirage init）"
		fi
		;;
	esac
done

# --xray 默认取 ./mirage-xray（仅在未显式设置 BIN 时；真正的定位/自动构建见 resolve_mirage_binary）
if [[ $DO_XRAY -eq 1 && $BIN_ENV_SET -eq 0 ]]; then
	BIN="$(pwd)/mirage-xray"
fi

# ---------- 模式判定：一条命令 vs 显式兼容 ----------
# 一条命令仅在“给了 --url 且未显式 --panel/--init/--sync-only”时触发；显式 --panel 保持旧行为；
# 显式 --init（无 --panel）保持 sync-only 旧路径。
ONE_COMMAND=0
AUTO_DOWNLOAD=0
if [[ $UNINSTALL -eq 1 ]]; then
	: # 卸载不切换安装模式；忽略安装类旗标
elif [[ $SYNC_ONLY -eq 1 && $PANEL_EXPLICIT -eq 1 ]]; then
	die_usage "--sync-only 与 --panel 不能同时使用"
elif [[ $SYNC_ONLY -eq 1 ]]; then
	DO_PANEL=0
elif [[ $DO_PANEL -eq 0 && $INIT_EXPLICIT -eq 0 && -n "$URL" ]]; then
	ONE_COMMAND=1
	DO_PANEL=1
	DO_ENABLE=1
	DO_INIT=1
	if [[ $DO_NO_TLS -eq 0 && $DO_TLS -eq 0 && $TLS_CERT_SET -eq 0 && $TLS_KEY_SET -eq 0 ]]; then DO_TLS=1; fi
	if [[ $DO_NO_TUN -eq 0 && $DO_WITH_TUN -eq 0 ]]; then DO_NO_TUN=1; fi
fi
if [[ $ONE_COMMAND -eq 1 && $NO_DOWNLOAD -eq 0 ]]; then AUTO_DOWNLOAD=1; fi
if [[ $KEEP_DATA -eq 1 && $UNINSTALL -ne 1 ]]; then die_usage "--keep-data 仅能与 --uninstall 一起使用"; fi
if [[ $PURGE_LEGACY -eq 1 && $UNINSTALL -ne 1 ]]; then die_usage "--purge-legacy 仅能与 --uninstall 一起使用"; fi
if [[ $DO_NO_TLS -eq 1 && ( $DO_TLS -eq 1 || $TLS_CERT_SET -eq 1 || $TLS_KEY_SET -eq 1 ) ]]; then
	die_usage "--no-tls 与 --tls / --tls-cert / --tls-key 不能同时使用"
fi
if [[ $DO_NO_TUN -eq 1 && $DO_WITH_TUN -eq 1 ]]; then
	die_usage "--no-tun 与 --with-tun 不能同时使用"
fi

# ---------- 参数校验（在 root 检查前给出用法错误） ----------
is_loopback_host() {
	case "$1" in
	localhost | ::1) return 0 ;;
	127.*) if [[ "$1" =~ ^127(\.[0-9]{1,3}){3}$ ]]; then return 0; fi ;;
	esac
	return 1
}

validate_port() {
	local name="$1" val="$2"
	if ! [[ "$val" =~ ^[0-9]{1,5}$ ]] || (( 10#$val < 1 || 10#$val > 65535 )); then
		die_usage "$name 非法端口：$val（应为 1-65535）"
	fi
}

parse_listen() {
	local addr="$1"
	if [[ "$addr" == *[[:space:]]* || "$addr" != *:* ]]; then
		die_usage "--listen 格式非法：$addr（示例：0.0.0.0:8443、127.0.0.1:8081）"
	fi
	if [[ "$addr" == \[*\]:* ]]; then
		LISTEN_HOST="${addr%]:*}"
		LISTEN_HOST="${LISTEN_HOST#[}"
		LISTEN_PORT="${addr##*]:}"
	else
		LISTEN_HOST="${addr%:*}"
		LISTEN_PORT="${addr##*:}"
	fi
	if ! [[ "$LISTEN_PORT" =~ ^[0-9]{1,5}$ ]] || (( 10#$LISTEN_PORT < 1 || 10#$LISTEN_PORT > 65535 )); then
		die_usage "--listen 端口非法：$addr（应为 1-65535）"
	fi
	if is_loopback_host "$LISTEN_HOST"; then LISTEN_LOOPBACK=1; else LISTEN_LOOPBACK=0; fi
}

if [[ $DO_PANEL -ne 1 ]]; then
	[[ $LISTEN_SET -eq 0 ]] || die_usage "--listen 仅用于 --panel 模式"
	[[ $DO_TLS -eq 0 && $TLS_CERT_SET -eq 0 && $TLS_KEY_SET -eq 0 ]] || die_usage "--tls / --tls-cert / --tls-key 仅用于 --panel 模式"
	[[ $DO_NO_TLS -eq 0 ]] || die_usage "--no-tls 仅用于 --panel 模式"
	[[ $TLS_SAN_SET -eq 0 ]] || die_usage "--tls-san 仅用于 --panel 模式"
	[[ $ADMIN_PASSWORD_SET -eq 0 ]] || die_usage "--admin-password 仅用于 --panel 模式"
	[[ $DO_NO_AUTH -eq 0 ]] || die_usage "--no-auth 仅用于 --panel 模式"
	[[ $DO_NO_KERNEL -eq 0 ]] || die_usage "--no-kernel 仅用于 --panel 模式"
	[[ $AUTO_INTERVAL_SET -eq 0 ]] || die_usage "--auto-interval 仅用于 --panel 模式"
fi
if [[ $DO_TLS -eq 1 && ( $TLS_CERT_SET -eq 1 || $TLS_KEY_SET -eq 1 ) ]]; then
	die_usage "--tls（自签生成）与 --tls-cert/--tls-key（使用已有证书）不能同时使用"
fi
if [[ $TLS_CERT_SET -ne $TLS_KEY_SET ]]; then
	die_usage "--tls-cert 与 --tls-key 必须成对提供"
fi
if [[ $TLS_SAN_SET -eq 1 && $DO_TLS -eq 0 ]]; then
	die_usage "--tls-san 仅与 --tls 一起使用（--tls-cert/--tls-key 复用已有证书，不需要 SAN）"
fi
if [[ $DO_NO_AUTH -eq 1 && $ADMIN_PASSWORD_SET -eq 1 ]]; then
	die_usage "--no-auth 与 --admin-password 不能同时使用"
fi
if [[ $ADMIN_PASSWORD_SET -eq 1 && -z "$ADMIN_PASSWORD" ]]; then
	die_usage "--admin-password 不能为空"
fi
if [[ $MIXED_PORT_SET -eq 1 ]]; then validate_port "--mixed-port" "$MIXED_PORT"; fi
if [[ $CONTROLLER_PORT_SET -eq 1 ]]; then validate_port "--controller-port" "$CONTROLLER_PORT"; fi

TLS_ENABLED=0
if [[ $DO_TLS -eq 1 || $TLS_CERT_SET -eq 1 ]]; then TLS_ENABLED=1; fi

EFFECTIVE_LISTEN=""
LISTEN_HOST=""
LISTEN_PORT=""
LISTEN_LOOPBACK=0
AUTO_DISABLED=0
AUTO_INTERVAL_VALUE="30m"
if [[ $DO_PANEL -eq 1 ]]; then
	if [[ $LISTEN_SET -eq 1 ]]; then
		EFFECTIVE_LISTEN="$LISTEN"
	elif [[ $TLS_ENABLED -eq 1 ]]; then
		EFFECTIVE_LISTEN="0.0.0.0:8443"
	else
		EFFECTIVE_LISTEN="127.0.0.1:8081"
	fi
	parse_listen "$EFFECTIVE_LISTEN"
	if [[ $DO_NO_AUTH -eq 1 && $LISTEN_LOOPBACK -ne 1 ]]; then
		die_usage "--no-auth 仅允许 loopback 监听（当前 --listen $EFFECTIVE_LISTEN）；请改为 127.0.0.1:<port>，或启用鉴权"
	fi
	if [[ $TLS_ENABLED -eq 0 && $LISTEN_LOOPBACK -ne 1 ]]; then
		die_usage "非 loopback 监听必须启用原生 HTTPS（--tls 或 --tls-cert/--tls-key）；对外禁止明文 HTTP（当前 --listen $EFFECTIVE_LISTEN）"
	fi
	if [[ "$AUTO_INTERVAL" == "0" ]]; then
		AUTO_DISABLED=1
		AUTO_INTERVAL_VALUE="0s"
	elif [[ "$AUTO_INTERVAL" =~ ^[0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h)([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))*$ ]]; then
		if [[ "$AUTO_INTERVAL" =~ ^0+(\.0+)?(ns|us|µs|ms|s|m|h)$ ]]; then
			AUTO_DISABLED=1
			AUTO_INTERVAL_VALUE="0s"
		else
			AUTO_DISABLED=0
			AUTO_INTERVAL_VALUE="$AUTO_INTERVAL"
		fi
	else
		die_usage "--auto-interval 非法：$AUTO_INTERVAL（示例：30m、1h；0 表示关闭）"
	fi
fi

# ---------- root 检查 ----------
if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
	die "需要 root 权限运行（sudo $0 ...）"
fi

# ---------- 卸载（一条命令彻底清理 /home/Mirage；--keep-data 保留配置/状态/mihomo；--purge-legacy 已废弃） ----------
if [[ $UNINSTALL -eq 1 ]]; then
	UNINSTALL_UNITS=(mirage-panel.service mirage-kernel.service mirage-sync.timer mirage-sync.service mirage-dashboard.service)
	UNINSTALL_UNIT_FILES=(mirage-kernel.service mirage-panel.service mirage-sync.service mirage-sync.timer mirage-dashboard.service)
	UNINSTALL_WANTS=(
		multi-user.target.wants/mirage-kernel.service
		multi-user.target.wants/mirage-panel.service
		multi-user.target.wants/mirage-sync.service
		multi-user.target.wants/mirage-dashboard.service
		timers.target.wants/mirage-sync.timer
	)
	for unit in "${UNINSTALL_UNITS[@]}"; do
		sysctl disable --now "$unit" >/dev/null 2>&1 || true
		sysctl stop "$unit" >/dev/null 2>&1 || true
		sysctl reset-failed "$unit" >/dev/null 2>&1 || true
	done
	for uf in "${UNINSTALL_UNIT_FILES[@]}"; do rm -f "$UNIT_DIR/$uf"; done
	for w in "${UNINSTALL_WANTS[@]}"; do rm -f "$UNIT_DIR/$w"; done
	sysctl daemon-reload >/dev/null 2>&1 || true
	for unit in "${UNINSTALL_UNITS[@]}"; do sysctl reset-failed "$unit" >/dev/null 2>&1 || true; done

	# /usr/local/bin/{mirage,mihomo}：安装器管理的命令入口（软链；旧布局下可能是普通二进制），默认彻底清理时一并删除。
	for fb in "$BIN_DIR/mirage" "$BIN_DIR/mihomo"; do
		if [[ -L "$fb" ]]; then
			rm -f "$fb"
		elif [[ -e "$fb" ]]; then
			warn "$LOGICAL_BIN_DIR/$(basename "$fb") 不是软链（旧布局/手工安装的二进制）；已按彻底清理删除"
			rm -f "$fb"
		fi
	done

	if [[ $KEEP_DATA -eq 1 ]]; then
		# 保留 config/、mihomo/、state/ 与 bin/mihomo；移除 bin/mirage、backup/ 及临时文件。
		rm -f "$MIRAGE_BIN" "$MIRAGE_HOME"/.mirage.new.* 2>/dev/null || true
		rm -rf "$BACKUP_DIR"
		echo "已卸载 Mirage（--keep-data；保留数据）"
		echo "  - 服务：已 stop/disable/reset-failed mirage-kernel、mirage-panel（及残留的 mirage-sync、mirage-dashboard，若存在）"
		echo "  - units：已删除 $LOGICAL_UNIT_DIR/mirage-{kernel,panel,sync,dashboard}.service 与 mirage-sync.timer（及 enable 软链）"
		echo "  - 程序：已删除 $LOGICAL_MIRAGE_BIN、$LOGICAL_BACKUP_DIR 与 $LOGICAL_BIN_DIR/{mirage,mihomo} 软链"
		echo "  - --keep-data：已保留 $LOGICAL_CONF_DIR（配置/TLS/panel-users）、$LOGICAL_MIHOMO_DIR（live/geodata/cache）、$LOGICAL_STATE_DIR（state/历史/档案）与 $LOGICAL_MIHOMO_BIN"
	else
		rm -rf "$MIRAGE_HOME"
		echo "已卸载 Mirage（一条命令卸载；生产根 $LOGICAL_MIRAGE_HOME 已删除）"
		echo "  - 服务：已 stop/disable/reset-failed mirage-kernel、mirage-panel（及残留的 mirage-sync、mirage-dashboard，若存在）"
		echo "  - units：已删除 $LOGICAL_UNIT_DIR/mirage-{kernel,panel,sync,dashboard}.service 与 mirage-sync.timer（及 enable 软链）"
		echo "  - 生产根：已删除 $LOGICAL_MIRAGE_HOME（bin/config/mihomo/state/backup 全部，含旧二进制备份）"
		echo "  - 命令入口：已删除 $LOGICAL_BIN_DIR/{mirage,mihomo} 软链"
	fi
	if [[ $PURGE_LEGACY -eq 1 ]]; then
		warn "--purge-legacy 已废弃：旧 /home/Mirage 归档已删除；当前 /home/Mirage 为生产根，已按 --uninstall 语义处理（--keep-data 时保留数据）"
	fi
	if [[ -n "$ROOT" ]]; then
		echo "  - 隔离模式：仅清理 MIRAGE_ROOT=$ROOT 内 /home/Mirage、/etc/systemd/system、/usr/local/bin；未触碰宿主路径"
	fi
	echo "  - 已保留（未触碰）：/root 下备份（如有）、/code/tools/Mirage 仓库与旧布局目录（/opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage）"
	echo "  - 重新安装：sudo $0 --url '<订阅URL或节点URI>' [--admin-password '<password>']"
	exit 0
fi

# ---------- 基础检查 ----------
[[ -f "$DEPLOY_DIR/mirage-sync.timer" && -f "$DEPLOY_DIR/patches.example.yaml" ]] || die "找不到 deploy 模板：$DEPLOY_DIR（需要 mirage-sync.timer 与 patches.example.yaml；mirage-sync.service 由本脚本按 /home/Mirage 布局生成）"
if [[ $DO_PANEL -eq 1 ]]; then
	[[ -f "$DEPLOY_DIR/mirage-panel.service" ]] || die "找不到 deploy 模板：$DEPLOY_DIR/mirage-panel.service"
	[[ $DO_NO_KERNEL -eq 1 || -f "$DEPLOY_DIR/mirage-kernel.service" ]] || die "找不到 deploy 模板：$DEPLOY_DIR/mirage-kernel.service"
fi
if [[ $DO_XRAY -eq 1 ]]; then
	warn "--xray 使用 Xray 能力变体二进制；面板配置仍按 mihomo 内核生成（core.kind=mihomo），Xray 面板需手工调整。"
fi
if [[ $ONE_COMMAND -eq 1 ]]; then
	info "一条命令模式：自动启用面板标准布局（--panel --enable --init；默认 --tls 自签 --no-tun；0.0.0.0:8443、内置 30m 同步）"
fi

# 自动定位/构建 mirage 二进制：BIN > ./mirage > 仓库根 mirage > 自动 make build / go build（--no-build 跳过）。
resolve_mirage_binary() {
	if [[ $BIN_ENV_SET -eq 1 ]]; then
		[[ -f "$BIN" ]] || die "找不到 BIN 指定的二进制：$BIN（请检查路径，或先执行 make build）"
		return 0
	fi
	local repo_root c
	repo_root="$(cd "$SCRIPT_DIR/.." 2>/dev/null && pwd || true)"
	local -a candidates=()
	if [[ $DO_XRAY -eq 1 ]]; then
		candidates+=("$(pwd)/mirage-xray")
		if [[ -n "$repo_root" ]]; then candidates+=("$repo_root/mirage-xray"); fi
	else
		candidates+=("$(pwd)/mirage")
		if [[ -n "$repo_root" ]]; then candidates+=("$repo_root/mirage"); fi
	fi
	for c in "${candidates[@]}"; do
		if [[ -f "$c" ]]; then
			BIN="$c"
			return 0
		fi
	done
	if [[ $NO_BUILD -eq 1 ]]; then
		die "找不到 mirage 二进制（已检查 BIN、./mirage 与仓库根 mirage；--no-build 跳过自动构建）。请先 make build，或用 BIN=/path/to/mirage 指定"
	fi
	local build_dir="" target="build" out_name="mirage"
	if [[ $DO_XRAY -eq 1 ]]; then target="build-xray"; out_name="mirage-xray"; fi
	if [[ -n "$repo_root" && -f "$repo_root/Makefile" && -f "$repo_root/go.mod" ]]; then
		build_dir="$repo_root"
	elif [[ -f "$(pwd)/Makefile" && -f "$(pwd)/go.mod" ]]; then
		build_dir="$(pwd)"
	fi
	if [[ -n "$build_dir" ]]; then
		if command -v make >/dev/null 2>&1; then
			info "未找到 mirage 二进制：自动构建（make -C $build_dir $target BIN=$out_name）..."
			if ! make -C "$build_dir" "$target" "BIN=$out_name" >&2; then
				die "自动构建失败（make $target）；请手动执行 make build 后用 BIN=/path/to/mirage 指定，或修复构建环境后重试"
			fi
			if [[ -f "$build_dir/$out_name" ]]; then BIN="$build_dir/$out_name"; return 0; fi
			if [[ -f "$build_dir/mirage" ]]; then BIN="$build_dir/mirage"; return 0; fi
			die "自动构建完成但未找到产物 $build_dir/$out_name；请检查 Makefile"
		fi
		if command -v go >/dev/null 2>&1; then
			info "未找到 mirage 二进制且无 make：自动 go build..."
			local -a goargs=(build -trimpath -o "$build_dir/$out_name")
			if [[ $DO_XRAY -eq 1 ]]; then goargs+=(-tags xray); fi
			goargs+=(./cmd/mirage)
			if ! (cd "$build_dir" && CGO_ENABLED=0 go "${goargs[@]}"); then
				die "自动 go build 失败；请手动执行 make build 后重试，或用 BIN=/path/to/mirage 指定"
			fi
			BIN="$build_dir/$out_name"
			[[ -f "$BIN" ]] || die "自动 go build 完成但未找到产物 $BIN"
			return 0
		fi
	fi
	die "找不到 mirage 二进制：$BIN（已检查 BIN、./mirage 与仓库根；未发现可用的仓库 Makefile/go 工具链）。请先 make build，或用 BIN=/path/to/mirage 指定（已安装可复用：BIN=$MIRAGE_BIN）"
}

resolve_mirage_binary

# ---------- 公共小工具 ----------
same_file() {
	[[ -e "$1" && -e "$2" ]] || return 1
	if [[ "$(readlink -f "$1" 2>/dev/null || printf '%s' "$1")" == "$(readlink -f "$2" 2>/dev/null || printf '%s' "$2")" ]]; then return 0; fi
	return 1
}

backup_file() {
	local file="$1"
	[[ -f "$file" ]] || return 0
	local ts dst i
	ts="$(date +%Y%m%d-%H%M%S)"
	dst="${file}.bak-$ts"
	i=1
	while [[ -e "$dst" ]]; do
		dst="${file}.bak-$ts-$i"
		i=$((i + 1))
	done
	cp -p "$file" "$dst"
	chmod 0600 "$dst" 2>/dev/null || true
	echo "已备份现有 $(basename "$file") → $(dirname "$file")/$(basename "$dst")" >&2
}

# 读取 overlay.yaml 顶层标量（去引号与行尾注释）。
top_level_scalar() {
	local file="$1" key="$2"
	awk -v key="$key" '
		$0 ~ "^" key "[[:space:]]*:" {
			line = $0
			sub("^" key "[[:space:]]*:[[:space:]]*", "", line)
			sub(/[[:space:]]+#.*$/, "", line)
			gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
			first = substr(line, 1, 1)
			last = substr(line, length(line), 1)
			sq = sprintf("%c", 39)
			if ((first == "\"" && last == "\"") || (first == sq && last == sq)) {
				line = substr(line, 2, length(line) - 2)
			}
			print line
			exit
		}' "$file"
}

# 改写 overlay.yaml 顶层标量（key 必须已存在；返回 3 表示未找到）。
set_top_level_scalar() {
	local file="$1" key="$2" value="$3" tmp
	tmp="$(mktemp "${file}.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	if ! awk -v key="$key" -v val="$value" '
		BEGIN { found = 0 }
		$0 ~ "^" key "[[:space:]]*:" { print key ": " val; found = 1; next }
		{ print }
		END { if (!found) exit 3 }
	' "$file" >"$tmp"; then
		rm -f "$tmp"
		return 3
	fi
	chmod 0600 "$tmp"
	mv -f "$tmp" "$file"
	return 0
}

# 设置 overlay.yaml 的 tun.enable（target: true|false；返回 3 表示未找到 tun.enable）。
set_tun_enable() {
	local file="$1" target="$2" tmp
	case "$target" in true | false) ;; *) return 2 ;; esac
	tmp="$(mktemp "${file}.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	if ! awk -v target="$target" '
		BEGIN { in_tun = 0; done = 0 }
		/^tun:[[:space:]]*(#.*)?$/ { in_tun = 1; print; next }
		in_tun && /^[^[:space:]#]/ { in_tun = 0 }
		in_tun && !done && /^[[:space:]]+enable:[[:space:]]*(true|false)([[:space:]]*(#.*)?)?$/ {
			sub(/enable:[[:space:]]*(true|false)/, "enable: " target)
			done = 1
		}
		{ print }
		END { if (!done) exit 3 }
	' "$file" >"$tmp"; then
		rm -f "$tmp"
		return 3
	fi
	chmod 0600 "$tmp"
	mv -f "$tmp" "$file"
	return 0
}

# 读取/设置嵌套 YAML 标量（parent 为顶层键，key 为二级键；返回 3 表示未找到）。
set_nested_scalar() {
	local file="$1" parent="$2" key="$3" value="$4" tmp
	tmp="$(mktemp "${file}.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	if ! awk -v parent="$parent" -v key="$key" -v val="$value" '
		BEGIN { in_parent = 0; found = 0 }
		$0 ~ "^" parent ":[[:space:]]*$" { in_parent = 1; print; next }
		in_parent && /^[^[:space:]#]/ { in_parent = 0 }
		in_parent && $0 ~ "^[[:space:]]+" key ":[[:space:]]*" {
			match($0, /^[[:space:]]+/)
			indent = substr($0, RSTART, RLENGTH)
			print indent key ": \"" val "\""
			found = 1
			next
		}
		{ print }
		END { if (!found) exit 3 }
	' "$file" >"$tmp"; then
		rm -f "$tmp"
		return 3
	fi
	chmod 0600 "$tmp"
	mv -f "$tmp" "$file"
	return 0
}

# 设置嵌套 YAML 标量；若 key 不存在则在 parent: 行后插入（用于 source.extra_proxies_file）。
ensure_nested_scalar() {
	local file="$1" parent="$2" key="$3" value="$4" tmp
	if set_nested_scalar "$file" "$parent" "$key" "$value"; then return 0; fi
	tmp="$(mktemp "${file}.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	if ! awk -v parent="$parent" -v key="$key" -v val="$value" '
		BEGIN { found = 0 }
		$0 ~ "^" parent ":[[:space:]]*$" {
			print
			print "  " key ": \"" val "\""
			found = 1
			next
		}
		{ print }
		END { if (!found) exit 3 }
	' "$file" >"$tmp"; then
		rm -f "$tmp"
		return 3
	fi
	chmod 0600 "$tmp"
	mv -f "$tmp" "$file"
	return 0
}

# 规范化 sources.yaml：mihomo.config_path、state.dir 与 source.extra_proxies_file 统一到 /home/Mirage 布局。
# 内容变化前备份原文件；未找到字段时只警告（服务/同步命令仍显式传 --config/--state-dir）。
normalize_sources_paths() {
	local file="$CONF_DIR/sources.yaml"
	[[ -f "$file" ]] || return 0
	local tmp
	tmp="$(mktemp "$CONF_DIR/.sources.yaml.norm.XXXXXX")"
	TMP_FILES+=("$tmp")
	cp -p "$file" "$tmp"
	set_nested_scalar "$tmp" mihomo config_path "$LOGICAL_MIHOMO_DIR/config.yaml" || warn "sources.yaml 未找到 mihomo.config_path（新布局期望 $LOGICAL_MIHOMO_DIR/config.yaml；服务与同步命令已显式传 --config）"
	set_nested_scalar "$tmp" state dir "$LOGICAL_STATE_DIR" || warn "sources.yaml 未找到 state.dir（新布局期望 $LOGICAL_STATE_DIR；服务与同步命令已显式传 --state-dir）"
	if ! ensure_nested_scalar "$tmp" source extra_proxies_file "$LOGICAL_STATE_DIR/panel-extra-nodes.yaml"; then
		warn "sources.yaml 未找到 source 段，无法写入 source.extra_proxies_file=$LOGICAL_STATE_DIR/panel-extra-nodes.yaml（面板额外节点功能需该字段）"
	fi
	if cmp -s "$tmp" "$file"; then
		rm -f "$tmp"
		return 0
	fi
	backup_file "$file"
	chmod 0600 "$tmp"
	mv -f "$tmp" "$file"
	info "已规范化 sources.yaml：mihomo.config_path=$LOGICAL_MIHOMO_DIR/config.yaml、state.dir=$LOGICAL_STATE_DIR、source.extra_proxies_file=$LOGICAL_STATE_DIR/panel-extra-nodes.yaml"
}

# ---------- 下载/校验工具（一条命令安装用；可用环境变量覆盖镜像/测试） ----------
download_file() {
	local url="$1" out="$2"
	rm -f "$out"
	if command -v curl >/dev/null 2>&1; then
		local -a cargs=(-fsSL -o "$out")
		case "$url" in
		http://* | https://*) cargs+=(--retry 2 --connect-timeout 15 --max-time 600) ;;
		esac
		if ! curl "${cargs[@]}" "$url"; then rm -f "$out"; return 1; fi
	elif command -v wget >/dev/null 2>&1; then
		if ! wget -q -O "$out" "$url"; then rm -f "$out"; return 1; fi
	else
		echo "错误：需要 curl 或 wget 才能下载 $url" >&2
		return 1
	fi
	[[ -s "$out" ]]
}

sha256_of() { sha256sum "$1" | awk '{print $1}'; }

mihomo_arch() {
	case "$(uname -m)" in
	x86_64 | amd64) echo amd64 ;;
	aarch64 | arm64) echo arm64 ;;
	*) return 1 ;;
	esac
}

# 下载官方 mihomo v1.19.34 资产：校验 SHA256 → gzip -t → 解压 → mihomo -v 版本 → 安装到标准路径。
# 任一校验失败即致命错误（拒绝安装）；离线场景请用 --mihomo-bin。
download_and_install_mihomo() {
	local arch asset url expected tmpdir gz bin got ver
	if ! arch="$(mihomo_arch)"; then
		die "不支持自动下载 mihomo 的 CPU 架构：$(uname -m)；请用 --mihomo-bin /path/to/mihomo 指定"
	fi
	if [[ -n "$MIHOMO_URL_OVERRIDE" ]]; then
		url="$MIHOMO_URL_OVERRIDE"
	else
		if [[ "$arch" == "arm64" ]]; then asset="mihomo-linux-arm64-$MIHOMO_VERSION.gz"; else asset="mihomo-linux-amd64-$MIHOMO_VERSION.gz"; fi
		url="$MIHOMO_BASE_URL/$asset"
	fi
	if [[ -n "$MIHOMO_SHA256_OVERRIDE" ]]; then
		expected="$MIHOMO_SHA256_OVERRIDE"
	elif [[ "$arch" == "arm64" ]]; then
		expected="$MIHOMO_SHA256_ARM64"
	else
		expected="$MIHOMO_SHA256_AMD64"
	fi
	[[ -n "$expected" ]] || die "缺少 mihomo $MIHOMO_VERSION（架构 $arch）的 SHA256 校验值；请用 --mihomo-bin 指定本地二进制"
	command -v sha256sum >/dev/null 2>&1 || die "缺少 sha256sum，无法校验下载的 mihomo；请安装 coreutils 或用 --mihomo-bin"
	command -v gzip >/dev/null 2>&1 || die "缺少 gzip，无法解压 mihomo；请安装 gzip 或用 --mihomo-bin"
	tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/mirage-mihomo.XXXXXX")"
	TMP_FILES+=("$tmpdir")
	gz="$tmpdir/mihomo.gz"
	info "未找到本地 mihomo，下载 $url（架构 $arch，$MIHOMO_VERSION）..."
	if ! download_file "$url" "$gz"; then
		rm -rf "$tmpdir"
		die "下载 mihomo 失败：$url（可改用 --mihomo-bin /path/to/mihomo，或检查网络/代理后重试）"
	fi
	got="$(sha256_of "$gz")"
	if [[ "$got" != "$expected" ]]; then
		rm -rf "$tmpdir"
		die "mihomo SHA256 校验失败：期望 $expected，实际 $got（拒绝安装；请检查下载源/镜像，或改用 --mihomo-bin）"
	fi
	if ! gzip -t "$gz" >/dev/null 2>&1; then
		rm -rf "$tmpdir"
		die "mihomo 下载文件不是有效的 gzip 包（gzip -t 失败）；已拒绝安装"
	fi
	bin="$tmpdir/mihomo"
	if ! gzip -dc "$gz" >"$bin"; then
		rm -rf "$tmpdir"
		die "解压 mihomo 失败；已拒绝安装"
	fi
	chmod 0755 "$bin"
	ver="$("$bin" -v 2>&1 | head -n 1 || true)"
	if [[ -z "$ver" ]]; then ver="无法执行 -v"; fi
	if [[ "$ver" != *"$MIHOMO_VERSION_NUM"* ]]; then
		rm -rf "$tmpdir"
		die "下载的 mihomo 版本校验失败（期望含 $MIHOMO_VERSION_NUM，实际：$ver）；已拒绝安装"
	fi
	install -d -m 0755 "$(dirname "$MIHOMO_DEST")"
	install -m 0755 "$bin" "$MIHOMO_DEST"
	info "已下载并校验 mihomo $MIHOMO_VERSION（SHA256 通过；版本：$ver）→ $LOGICAL_MIHOMO_BIN"
	rm -rf "$tmpdir"
}

# 下载 MetaCubeX/meta-rules-dat 的 country.mmdb：大小 >1MB + MaxMind.com 标记 + SHA256 sidecar 校验。
# 下载/校验失败只警告（不阻止安装）；随后请用 --geodata 指定本地有效文件。
download_and_install_geodata() {
	local url="$GEODATA_URL" sum_url="$GEODATA_SHA256SUM_URL" expected="$GEODATA_SHA256_OVERRIDE"
	local tmpdir raw got size
	tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/mirage-geodata.XXXXXX")"
	TMP_FILES+=("$tmpdir")
	raw="$tmpdir/country.mmdb"
	info "未找到本地 geodata，下载 $url ..."
	if ! download_file "$url" "$raw"; then
		rm -rf "$tmpdir"
		warn "geodata 下载失败：$url（GEOIP 规则可能依赖 mihomo 联网下载，或用 --geodata 指定本地 Country.mmdb）"
		return 1
	fi
	if [[ -z "$expected" ]]; then
		if download_file "$sum_url" "$tmpdir/country.mmdb.sha256sum" 2>/dev/null; then
			expected="$(awk 'NR==1 {print $1}' "$tmpdir/country.mmdb.sha256sum" | tr -d '[:space:]')"
		else
			warn "未能获取 geodata SHA256 sidecar（$sum_url）；将按 MMDB 结构/大小校验"
		fi
	fi
	size="$(stat -c '%s' "$raw" 2>/dev/null || echo 0)"
	if ((size < 1048576)); then
		rm -rf "$tmpdir"
		warn "geodata 文件过小（$size 字节，期望 >1MB），已拒绝安装；请用 --geodata 指定有效的 Country.mmdb"
		return 1
	fi
	if ! grep -a -q 'MaxMind.com' "$raw"; then
		rm -rf "$tmpdir"
		warn "geodata 不是有效的 MaxMind MMDB（缺少 MaxMind.com 元数据），已拒绝安装；请用 --geodata 指定有效的 Country.mmdb"
		return 1
	fi
	if [[ -n "$expected" ]]; then
		got="$(sha256_of "$raw")"
		if [[ "$got" != "$expected" ]]; then
			rm -rf "$tmpdir"
			warn "geodata SHA256 校验失败（期望 $expected，实际 $got），已拒绝安装；请用 --geodata 指定本地文件"
			return 1
		fi
	fi
	install -m 0644 "$raw" "$MIHOMO_DIR/Country.mmdb"
	local mb
	mb=$((size / 1024 / 1024))
	if [[ -n "$expected" ]]; then
		info "已下载并校验 geodata country.mmdb（${mb}MB；SHA256 通过）→ $LOGICAL_MIHOMO_DIR/Country.mmdb"
	else
		info "已下载并校验 geodata country.mmdb（${mb}MB；MMDB 结构/大小校验通过）→ $LOGICAL_MIHOMO_DIR/Country.mmdb"
	fi
	info "geodata 来源：MetaCubeX/meta-rules-dat（latest）；离线/固定版本可用 --geodata 指定本地文件"
	rm -rf "$tmpdir"
}

# ---------- 目录与二进制 ----------
install -d -m 0755 "$MIRAGE_HOME" "$MIRAGE_HOME/bin" "$BIN_DIR"
install -d -m 0700 "$CONF_DIR" "$STATE_DIR" "$BACKUP_DIR"
install -d -m 0750 "$MIHOMO_DIR"
install -d -m 0755 "$UNIT_DIR"
MIHOMO_GROUP=""
if getent group mihomo >/dev/null 2>&1; then
	MIHOMO_GROUP="mihomo"
	chgrp mihomo "$MIHOMO_DIR" 2>/dev/null || true
else
	warn "系统组 mihomo 不存在，跳过 $LOGICAL_MIHOMO_DIR 属组设置；live 文件将保持 root 属组（mihomo 以 root 运行不受影响）"
fi
if [[ $DO_PANEL -eq 1 ]]; then
	install -d -m 0700 "$STATE_DIR/panel-history" "$STATE_DIR/panel-profiles"
fi

# 升级/回滚备份：已有 mirage 二进制与新二进制不同则备份到 /home/Mirage/backup/。
if [[ -f "$MIRAGE_BIN" ]] && ! cmp -s "$BIN" "$MIRAGE_BIN"; then
	bak_base="$BACKUP_DIR/mirage-$(date +%Y%m%d-%H%M%S)"
	bak="$bak_base.bak"
	bak_i=1
	while [[ -e "$bak" ]]; do bak="$bak_base-$bak_i.bak"; bak_i=$((bak_i + 1)); done
	cp -p "$MIRAGE_BIN" "$bak"
	chmod 0755 "$bak"
	info "已备份旧 mirage 二进制：$LOGICAL_BACKUP_DIR/$(basename "$bak")（升级/回滚用）"
fi
# 原子替换运行中的二进制（先装临时名再 mv），避免覆盖正在执行的 inode。
install -m 0755 "$BIN" "$MIRAGE_HOME/bin/.mirage.new.$$"
mv -f "$MIRAGE_HOME/bin/.mirage.new.$$" "$MIRAGE_BIN"
ln -sfn "$MIRAGE_BIN" "$BIN_DIR/mirage"
info "已安装 mirage 二进制：$LOGICAL_MIRAGE_BIN（入口 $LOGICAL_BIN_DIR/mirage → $LOGICAL_MIRAGE_BIN）"

# ---------- mihomo 二进制（显式 > /home/Mirage/bin 已有 > 旧 /usr/local/bin/mihomo 迁移复制 > 自动下载） ----------
MIHOMO_INSTALLED=0
MIHOMO_SOURCE=""
if [[ -n "$MIHOMO_BIN" ]]; then
	[[ -f "$MIHOMO_BIN" && -r "$MIHOMO_BIN" ]] || die "找不到可读的 --mihomo-bin 文件：$MIHOMO_BIN"
	install -d -m 0755 "$(dirname "$MIHOMO_DEST")"
	if same_file "$MIHOMO_BIN" "$MIHOMO_DEST"; then
		chmod 0755 "$MIHOMO_DEST" 2>/dev/null || true
		info "复用已有 mihomo：$LOGICAL_MIHOMO_BIN（--mihomo-bin 指向同一文件）"
	else
		install -m 0755 "$MIHOMO_BIN" "$MIHOMO_DEST"
		info "已安装 mihomo：$LOGICAL_MIHOMO_BIN（来自 --mihomo-bin $MIHOMO_BIN）"
	fi
	MIHOMO_INSTALLED=1
	MIHOMO_SOURCE="explicit"
elif [[ -x "$MIHOMO_DEST" ]]; then
	info "复用已有 mihomo：$LOGICAL_MIHOMO_BIN"
	MIHOMO_INSTALLED=1
	MIHOMO_SOURCE="existing"
elif [[ -x "$OLD_STD_MIHOMO" ]] && ! same_file "$OLD_STD_MIHOMO" "$MIHOMO_DEST"; then
	# 迁移来源：旧标准布局把 mihomo 直接装在 /usr/local/bin/mihomo（普通文件）；只读复制到新根后改为软链接管。
	install -d -m 0755 "$(dirname "$MIHOMO_DEST")"
	install -m 0755 "$OLD_STD_MIHOMO" "$MIHOMO_DEST"
	info "发现旧 /usr/local/bin/mihomo：只读复制到 $LOGICAL_MIHOMO_BIN（随后由软链接管 /usr/local/bin/mihomo）"
	MIHOMO_INSTALLED=1
	MIHOMO_SOURCE="old-std"
elif [[ $AUTO_DOWNLOAD -eq 1 ]]; then
	download_and_install_mihomo
	MIHOMO_INSTALLED=1
	MIHOMO_SOURCE="download"
fi
if [[ $MIHOMO_INSTALLED -eq 1 ]]; then
	install -d -m 0755 "$BIN_DIR"
	ln -sfn "$MIHOMO_DEST" "$BIN_DIR/mihomo"
	info "mihomo 命令入口：$LOGICAL_BIN_DIR/mihomo → $LOGICAL_MIHOMO_BIN"
fi
if [[ $DO_PANEL -eq 1 && $DO_NO_KERNEL -eq 0 && $MIHOMO_INSTALLED -ne 1 ]]; then
	die "找不到 mihomo 可执行文件：$LOGICAL_MIHOMO_BIN；请用 --mihomo-bin /path/to/mihomo 指定，或先安装到该路径；如不需要本脚本管理内核 unit，可加 --no-kernel；一条命令模式可去掉 --no-download 自动下载 $MIHOMO_VERSION"
fi
if [[ $DO_PANEL -eq 1 && $MIHOMO_INSTALLED -ne 1 ]]; then
	warn "未找到 mihomo：$LOGICAL_MIHOMO_BIN（--no-kernel）；panel.yaml 与 sync 仍指向该路径，请确保内核/校验环境可用"
fi
if [[ $DO_PANEL -eq 0 && $MIHOMO_INSTALLED -ne 1 ]]; then
	warn "sync-only 未找到 mihomo：$LOGICAL_MIHOMO_BIN（sync-only 不自动下载；将回退 sources.yaml 的 mihomo.binary/PATH；可加 --mihomo-bin 指定）"
fi

# ---------- geodata（显式 > 目标已有 > 自动下载） ----------
GEODATA_SOURCE=""
if [[ -n "$GEODATA" ]]; then
	if [[ -f "$GEODATA" ]]; then
		geo_base="$(basename "$GEODATA")"
		# mihomo v1.19 在 Linux 上查找 Country.mmdb（大写 C）；把常见的小写 country.mmdb 规范为目标名。
		case "$geo_base" in
		country.mmdb | Country.mmdb) geo_base="Country.mmdb" ;;
		esac
		if [[ "$geo_base" == "Country.mmdb" ]] && same_file "$GEODATA" "$MIHOMO_DIR/Country.mmdb"; then
			info "复用已有 geodata：$LOGICAL_MIHOMO_DIR/Country.mmdb（--geodata 指向同一文件）"
		else
			install -m 0644 "$GEODATA" "$MIHOMO_DIR/$geo_base"
			info "已复制 geodata：$GEODATA → $LOGICAL_MIHOMO_DIR/$geo_base（--geodata）"
		fi
		GEODATA_SOURCE="explicit"
	else
		warn "geodata 文件不存在：$GEODATA（跳过；GEOIP 规则可能需要 Country.mmdb 或 geoip.metadb）"
	fi
elif [[ -f "$MIHOMO_DIR/Country.mmdb" ]]; then
	info "复用已有 geodata：$LOGICAL_MIHOMO_DIR/Country.mmdb"
	GEODATA_SOURCE="existing"
elif [[ -f "$MIHOMO_DIR/country.mmdb" ]]; then
	install -m 0644 "$MIHOMO_DIR/country.mmdb" "$MIHOMO_DIR/Country.mmdb"
	info "已规范化 geodata：$LOGICAL_MIHOMO_DIR/country.mmdb → Country.mmdb"
	GEODATA_SOURCE="existing"
elif [[ -e "$MIHOMO_DIR/geoip.metadb" ]]; then
	info "复用已有 geodata：$LOGICAL_MIHOMO_DIR/geoip.metadb"
	GEODATA_SOURCE="existing"
elif [[ $DO_PANEL -eq 1 && $AUTO_DOWNLOAD -eq 1 ]]; then
	if download_and_install_geodata; then GEODATA_SOURCE="download"; else GEODATA_SOURCE="download-failed"; fi
else
	warn "$LOGICAL_MIHOMO_DIR 下未发现 Country.mmdb/geoip.metadb；GEOIP 规则可能依赖 mihomo 联网下载或需用 --geodata 提供"
fi

# ---------- init 输入配置 ----------
run_init() {
	local -a cmd=("$MIRAGE_BIN" init --dir "$CONF_DIR")
	if [[ -n "$URL" ]]; then cmd+=(--url "$URL"); fi
	if [[ $DO_PANEL -eq 1 || $MIHOMO_INSTALLED -eq 1 ]]; then cmd+=(--mihomo "$LOGICAL_MIHOMO_BIN"); fi
	cmd+=("${INIT_ARGS[@]+"${INIT_ARGS[@]}"}")
	info "执行 mirage init（生成 $LOGICAL_CONF_DIR 输入配置）..."
	if ! "${cmd[@]}"; then
		echo "错误：mirage init 失败（见上方输出）；请检查 --url / --panel-url / --sub-id 与已有配置。" >&2
		exit 1
	fi
}

INIT_FORCE=0
for a in "${INIT_ARGS[@]+"${INIT_ARGS[@]}"}"; do
	if [[ "$a" == "--force" || "$a" == "-force" ]]; then INIT_FORCE=1; fi
done
RUN_INIT=0
if [[ $DO_INIT -eq 1 ]]; then
	if [[ ( -f "$CONF_DIR/sources.yaml" || -f "$CONF_DIR/overlay.yaml" ) && $INIT_FORCE -eq 0 ]]; then
		warn "已存在 sources.yaml/overlay.yaml，跳过 --init（保留现有配置；如需重建请备份后加 --init ... --force 或手工执行 mirage init --force）"
		if [[ -n "$URL" ]]; then warn "本次 --url 未应用（现有配置保留）"; fi
	else
		RUN_INIT=1
	fi
fi
if [[ $RUN_INIT -eq 1 ]]; then run_init; fi
if [[ ! -f "$CONF_DIR/patches.yaml" ]]; then
	install -m 0600 "$DEPLOY_DIR/patches.example.yaml" "$CONF_DIR/patches.yaml"
	info "已播种 $LOGICAL_CONF_DIR/patches.yaml"
fi
if [[ ! -f "$CONF_DIR/sources.yaml" ]]; then
	if [[ $DO_PANEL -eq 1 ]]; then
		warn "缺少 $LOGICAL_CONF_DIR/sources.yaml：内置定时同步会失败；请补充 sources.yaml 后重启 mirage-panel（或加 --init --url）"
	else
		warn "$LOGICAL_CONF_DIR/sources.yaml 不存在，可执行 sudo $LOGICAL_MIRAGE_BIN init --dir $LOGICAL_CONF_DIR 生成。"
	fi
fi
# 新布局规范化：sources.yaml 的配置/状态路径与面板额外节点文件（/home/Mirage 自包含）。
normalize_sources_paths

# ---------- overlay 端口 / TUN 改写 ----------
OVERLAY="$CONF_DIR/overlay.yaml"
if [[ -f "$OVERLAY" ]]; then
	if [[ $MIXED_PORT_SET -eq 1 ]]; then
		if ! set_top_level_scalar "$OVERLAY" "mixed-port" "$MIXED_PORT"; then
			die "overlay.yaml 缺少 mixed-port，无法应用 --mixed-port $MIXED_PORT；请检查配置"
		fi
		info "已设置 overlay.yaml mixed-port: $MIXED_PORT"
	fi
	if [[ $CONTROLLER_PORT_SET -eq 1 ]]; then
		if ! set_top_level_scalar "$OVERLAY" "external-controller" "127.0.0.1:$CONTROLLER_PORT"; then
			die "overlay.yaml 缺少 external-controller，无法应用 --controller-port $CONTROLLER_PORT；请检查配置"
		fi
		info "已设置 overlay.yaml external-controller: 127.0.0.1:$CONTROLLER_PORT"
	fi
	if [[ $DO_NO_TUN -eq 1 || $DO_WITH_TUN -eq 1 ]]; then
		tun_target="false"
		tun_flag="--no-tun"
		if [[ $DO_WITH_TUN -eq 1 ]]; then tun_target="true"; tun_flag="--with-tun"; fi
		if set_tun_enable "$OVERLAY" "$tun_target"; then
			if [[ "$tun_target" == "true" ]]; then
				info "已开启 overlay.yaml 的 tun.enable（$tun_flag）"
			else
				info "已关闭 overlay.yaml 的 tun.enable（$tun_flag）"
			fi
		else
			warn "overlay.yaml 未找到 tun.enable（$tun_flag 未生效）"
		fi
	fi
elif [[ $MIXED_PORT_SET -eq 1 || $CONTROLLER_PORT_SET -eq 1 || $DO_NO_TUN -eq 1 || $DO_WITH_TUN -eq 1 ]]; then
	die "缺少 $LOGICAL_CONF_DIR/overlay.yaml，无法应用 --mixed-port/--controller-port/--no-tun/--with-tun；请先加 --init --url 生成配置"
fi

# ---------- 面板配置 / TLS / 用户 ----------
CONTROLLER_URL=""
CONTROLLER_SECRET=""
TLS_MODE="none"
TLS_SOURCE_NOTE=""
HEALTH_OK=0
HEALTH_ERR=""
HEALTH_BODY=""
ENABLE_FAILED=0
KERNEL_STARTED=0
KERNEL_INSTALLED=0
ADMIN_PASSWORD_DISPLAY=""
PASSWORD_NOTE=""
AUTH_ENABLED="false"
COOKIE_SECURE="false"
SYNC_RESULT=""
SYNC_NODES=""
SYNC_ATTEMPT=""
SYNC_SUCCESS=""
SYNC_ERROR=""
STATE_JSON="$STATE_DIR/state.json"

yaml_escape() {
	local s="$1"
	s="${s//\\/\\\\}"
	s="${s//\"/\\\"}"
	printf '%s' "$s"
}

controller_url_from() {
	local addr="$1" host port
	case "$addr" in
	http://* | https://*)
		printf '%s\n' "${addr%/}"
		return 0
		;;
	esac
	if [[ "$addr" != *:* ]]; then
		die "overlay.yaml 的 external-controller 格式非法：$addr（应为 host:port，如 127.0.0.1:9090）"
	fi
	if [[ "$addr" == \[*\]:* ]]; then
		host="${addr%]:*}"
		host="${host#[}"
		port="${addr##*]:}"
	else
		host="${addr%:*}"
		port="${addr##*:}"
	fi
	case "$host" in
	"" | 0.0.0.0 | :: | '*') host=127.0.0.1 ;;
	esac
	if [[ "$host" == *:* ]]; then host="[$host]"; fi
	printf 'http://%s:%s\n' "$host" "$port"
}

add_san() {
	local v="$1" e
	[[ -n "$v" ]] || return 0
	for e in "${SAN_ITEMS[@]+"${SAN_ITEMS[@]}"}"; do
		if [[ "$e" == "$v" ]]; then return 0; fi
	done
	SAN_ITEMS+=("$v")
}

build_san() {
	SAN_ITEMS=()
	local hn fqdn ips ip item
	hn="$(hostname -s 2>/dev/null || true)"
	[[ -n "$hn" ]] || hn="$(uname -n 2>/dev/null || true)"
	fqdn="$(hostname 2>/dev/null || true)"
	[[ -n "$fqdn" ]] || fqdn="$hn"
	add_san "DNS:localhost"
	add_san "DNS:$fqdn"
	if [[ "$hn" != "$fqdn" ]]; then add_san "DNS:$hn"; fi
	add_san "IP:127.0.0.1"
	ips="$(hostname -I 2>/dev/null || true)"
	for ip in $ips; do
		if [[ "$ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]]; then add_san "IP:$ip"; fi
	done
	if [[ -n "$TLS_SAN" ]]; then
		local IFS=','
		for item in $TLS_SAN; do
			item="$(printf '%s' "$item" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
			[[ -n "$item" ]] || continue
			if [[ "$item" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ || "$item" == *:* ]]; then
				add_san "IP:$item"
			else
				add_san "DNS:$item"
			fi
		done
	fi
	local out="" e
	for e in "${SAN_ITEMS[@]+"${SAN_ITEMS[@]}"}"; do
		if [[ -z "$out" ]]; then out="$e"; else out="$out,$e"; fi
	done
	printf '%s\n' "$out"
}

generate_self_signed() {
	command -v openssl >/dev/null 2>&1 || die "找不到 openssl，无法生成自签证书；请安装 openssl，或改用 --tls-cert/--tls-key 提供已有证书"
	local san cn
	san="$(build_san)"
	cn="$(hostname 2>/dev/null || true)"
	[[ -n "$cn" ]] || cn="localhost"
	install -d -m 0700 "$TLS_DIR"
	if ! openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 3650 \
		-keyout "$TLS_KEY_DEST" -out "$TLS_CERT_DEST" \
		-subj "/CN=$cn" -addext "subjectAltName=$san" >/dev/null 2>&1; then
		rm -f "$TLS_KEY_DEST" "$TLS_CERT_DEST"
		die "生成自签证书失败（openssl req；需要 OpenSSL 1.1.1+ 支持 -addext）"
	fi
	chmod 0600 "$TLS_KEY_DEST"
	chmod 0644 "$TLS_CERT_DEST"
	info "已生成自签证书（10 年）：$LOGICAL_CONF_DIR/tls/panel.crt / panel.key（SAN: $san）"
}

write_admin_user() {
	local hash="$1" tmp
	tmp="$(mktemp "$CONF_DIR/.panel-users.yaml.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	{
		echo "# Mirage 面板用户文件（argon2id PHC 哈希；0600；由 scripts/install.sh 写入）"
		echo "# 用户名：admin；重跑 --admin-password 会重写为 admin 单用户（旧文件自动备份）"
		echo "users:"
		echo "  - username: admin"
		printf '    password_hash: "%s"\n' "$hash"
	} >"$tmp"
	chmod 0600 "$tmp"
	if [[ -f "$USERS_FILE" ]]; then backup_file "$USERS_FILE"; fi
	mv -f "$tmp" "$USERS_FILE"
}

hash_password() {
	local pw="$1" out
	if ! out="$(printf '%s\n' "$pw" | "$MIRAGE_BIN" serve --hash-password 2>/dev/null)"; then
		die "生成密码哈希失败（mirage serve --hash-password）"
	fi
	out="${out//$'\r'/}"
	out="${out//$'\n'/}"
	[[ "$out" == '$argon2id$'* ]] || die "生成的密码哈希格式异常（缺少 argon2id 前缀）"
	printf '%s\n' "$out"
}

generate_password() {
	local pw
	if ! pw="$(od -An -N18 -tx1 /dev/urandom | tr -d ' \n')"; then
		die "生成随机密码失败（/dev/urandom）"
	fi
	[[ ${#pw} -ge 24 ]] || die "生成的随机密码长度异常"
	printf '%s' "$pw"
}

write_panel_yaml() {
	local tmp
	tmp="$(mktemp "$CONF_DIR/.panel.yaml.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	{
		echo "# Mirage 面板配置（由 scripts/install.sh 生成；重跑会按当前 overlay/参数重建，内容变化前自动备份）"
		echo "# 简化部署：原生 HTTPS 直接对外、内置定时同步；无 nginx / 无 sync timer。"
		echo "listen: \"$EFFECTIVE_LISTEN\""
		echo "title: \"Mirage\""
		echo
		echo "core:"
		echo "  kind: mihomo"
		echo "  controller: \"$CONTROLLER_URL\""
		printf '  secret: "%s"\n' "$SECRET_ESCAPED"
		echo "  timeout: 10s"
		echo
		if [[ $TLS_ENABLED -eq 1 ]]; then
			echo "tls:"
			echo "  cert_file: \"$LOGICAL_CONF_DIR/tls/panel.crt\""
			echo "  key_file: \"$LOGICAL_CONF_DIR/tls/panel.key\""
		else
			echo "# tls 未启用（仅 loopback 明文 HTTP）；启用时需同时配置 cert_file/key_file 且 auth.cookie_secure=true"
		fi
		echo "config:"
		echo "  live_path: \"$LOGICAL_MIHOMO_DIR/config.yaml\""
		echo "  binary: \"$LOGICAL_MIHOMO_BIN\""
		echo "  workdir: \"$LOGICAL_MIHOMO_DIR\""
		if [[ -n "$MIHOMO_GROUP" ]]; then echo "  group: \"$MIHOMO_GROUP\""; fi
		echo "  history_dir: \"$LOGICAL_STATE_DIR/panel-history\""
		echo "  validate_timeout: 10s"
		echo
		echo "profiles:"
		echo "  dir: \"$LOGICAL_STATE_DIR/panel-profiles\""
		echo
		echo "auth:"
		echo "  enabled: $AUTH_ENABLED"
		echo "  file: \"$LOGICAL_CONF_DIR/panel-users.yaml\""
		echo "  session_ttl: 12h"
		echo "  cookie_secure: $COOKIE_SECURE"
		echo "  totp: false"
		echo
		echo "sync:"
		echo "  state_dir: \"$LOGICAL_STATE_DIR\""
		echo "  run_command: [\"$LOGICAL_MIRAGE_BIN\", \"sync\", \"--dir\", \"$LOGICAL_CONF_DIR\", \"--config\", \"$LOGICAL_MIHOMO_DIR/config.yaml\", \"--state-dir\", \"$LOGICAL_STATE_DIR\", \"--mihomo\", \"$LOGICAL_MIHOMO_BIN\"]"
		echo "  timeout: 120s"
		if [[ $AUTO_DISABLED -eq 1 ]]; then
			echo "  auto_interval: 0s  # --auto-interval 0：内置定时同步已关闭"
		else
			echo "  auto_interval: \"$AUTO_INTERVAL_VALUE\""
		fi
	} >"$tmp"
	chmod 0600 "$tmp"
	if [[ -f "$PANEL_YAML" ]] && cmp -s "$tmp" "$PANEL_YAML"; then
		rm -f "$tmp"
		info "panel.yaml 未变化（保留现有文件）"
	else
		if [[ -f "$PANEL_YAML" ]]; then backup_file "$PANEL_YAML"; fi
		mv -f "$tmp" "$PANEL_YAML"
		info "已写入 $LOGICAL_CONF_DIR/panel.yaml（0600）"
	fi
}

if [[ $DO_PANEL -eq 1 ]]; then
	[[ -f "$OVERLAY" ]] || die "缺少 $LOGICAL_CONF_DIR/overlay.yaml；请加 --init --url '<订阅URL或节点URI>' 或先手工创建输入配置"

	if [[ $TLS_ENABLED -eq 1 ]]; then
		COOKIE_SECURE="true"
		if [[ $TLS_CERT_SET -eq 1 ]]; then
			[[ -f "$TLS_CERT" && -r "$TLS_CERT" ]] || die "找不到可读的 --tls-cert 文件：$TLS_CERT"
			[[ -f "$TLS_KEY" && -r "$TLS_KEY" ]] || die "找不到可读的 --tls-key 文件：$TLS_KEY"
			install -d -m 0700 "$TLS_DIR"
			if ! same_file "$TLS_CERT" "$TLS_CERT_DEST"; then install -m 0644 "$TLS_CERT" "$TLS_CERT_DEST"; fi
			chmod 0644 "$TLS_CERT_DEST" 2>/dev/null || true
			if ! same_file "$TLS_KEY" "$TLS_KEY_DEST"; then install -m 0600 "$TLS_KEY" "$TLS_KEY_DEST"; fi
			chmod 0600 "$TLS_KEY_DEST" 2>/dev/null || true
			TLS_MODE="copied"
			TLS_SOURCE_NOTE="复制自 --tls-cert/--tls-key（不重新生成）"
			info "已复制已有 TLS 证书到 $LOGICAL_CONF_DIR/tls/panel.crt|panel.key（key 0600、cert 0644）"
		elif [[ -s "$TLS_CERT_DEST" && -s "$TLS_KEY_DEST" ]]; then
			chmod 0644 "$TLS_CERT_DEST" 2>/dev/null || true
			chmod 0600 "$TLS_KEY_DEST" 2>/dev/null || true
			TLS_MODE="reused"
			TLS_SOURCE_NOTE="复用已有证书（--tls 不重新生成）"
			info "复用已有 TLS 证书：$LOGICAL_CONF_DIR/tls/panel.crt / panel.key（不重新生成）"
			if [[ $TLS_SAN_SET -eq 1 ]]; then warn "已复用现有证书，--tls-san 未生效（如需新 SAN 请先移除旧证书或使用 --tls-cert/--tls-key）"; fi
		elif [[ -e "$TLS_CERT_DEST" || -e "$TLS_KEY_DEST" ]]; then
			die "已有 TLS 证书不完整（$LOGICAL_CONF_DIR/tls 下缺 panel.crt 或 panel.key）；请补齐，或删除后重跑 --tls，或改用 --tls-cert/--tls-key"
		else
			generate_self_signed
			TLS_MODE="generated"
			TLS_SOURCE_NOTE="自签证书（10 年）"
		fi
	fi

	# 读取 overlay 中的 controller/secret（端口改写之后）。
	CONTROLLER_ADDR="$(top_level_scalar "$OVERLAY" external-controller)"
	CONTROLLER_SECRET="$(top_level_scalar "$OVERLAY" secret)"
	[[ -n "$CONTROLLER_ADDR" ]] || die "overlay.yaml 缺少 external-controller；请配置后重试（可用 --controller-port 写入 127.0.0.1:<port>）"
	if [[ "$CONTROLLER_SECRET" == "REPLACE_WITH_CONTROLLER_SECRET" ]]; then
		die "overlay.yaml 的 secret 仍为示例占位值；请设置真实 secret（或删除示例 overlay 后用 --init 重新生成）"
	fi
	if [[ -z "$CONTROLLER_SECRET" ]]; then
		warn "overlay.yaml 未配置 secret（core.secret 为空）；请确认 mihomo controller 未暴露到不可信网络"
	fi
	if [[ "$CONTROLLER_ADDR" == *$'\n'* || "$CONTROLLER_SECRET" == *$'\n'* || "$CONTROLLER_ADDR" == *$'\r'* || "$CONTROLLER_SECRET" == *$'\r'* ]]; then
		die "overlay.yaml 的 external-controller/secret 含换行或控制字符，无法生成 panel.yaml"
	fi
	CONTROLLER_URL="$(controller_url_from "$CONTROLLER_ADDR")"
	SECRET_ESCAPED="$(yaml_escape "$CONTROLLER_SECRET")"

	# 管理员账号与密码（哈希经 stdin 传递，不进入子进程 argv）。
	if [[ $DO_NO_AUTH -eq 1 ]]; then
		AUTH_ENABLED="false"
		COOKIE_SECURE="false"
		PASSWORD_NOTE="鉴权已关闭（--no-auth，仅 loopback 监听）"
	else
		AUTH_ENABLED="true"
		if [[ $ADMIN_PASSWORD_SET -eq 1 ]]; then
			ADMIN_HASH="$(hash_password "$ADMIN_PASSWORD")"
			if [[ -f "$USERS_FILE" ]]; then
				warn "显式传入 --admin-password：将重写 $LOGICAL_CONF_DIR/panel-users.yaml 为 admin 单用户（旧文件已备份；如含其它用户/TOTP 需手工合并）"
			fi
			write_admin_user "$ADMIN_HASH"
			info "已写入管理员密码哈希（admin）：$LOGICAL_CONF_DIR/panel-users.yaml（0600）"
			PASSWORD_NOTE="已按 --admin-password 设置（不回显明文）"
		elif [[ -f "$USERS_FILE" ]]; then
			perms="$(stat -c '%a' "$USERS_FILE" 2>/dev/null || true)"
			if [[ -n "$perms" && ! "$perms" =~ 00$ ]]; then
				warn "现有 panel-users.yaml 权限为 $perms（面板要求 0600）；请执行 chmod 600 $LOGICAL_CONF_DIR/panel-users.yaml"
			fi
			info "保留现有 $LOGICAL_CONF_DIR/panel-users.yaml（未改密码；如需重置请加 --admin-password）"
			PASSWORD_NOTE="保留现有 panel-users.yaml（未修改；如需重置请传 --admin-password）"
		else
			ADMIN_PASSWORD_DISPLAY="$(generate_password)"
			ADMIN_HASH="$(hash_password "$ADMIN_PASSWORD_DISPLAY")"
			write_admin_user "$ADMIN_HASH"
			info "已生成随机管理员密码并写入 $LOGICAL_CONF_DIR/panel-users.yaml（0600）"
		fi
	fi

	write_panel_yaml
fi

# ---------- systemd units ----------
if [[ $DO_PANEL -eq 1 ]]; then
	if [[ $DO_NO_KERNEL -eq 0 ]]; then
		install -m 0644 "$DEPLOY_DIR/mirage-kernel.service" "$UNIT_DIR/mirage-kernel.service"
		KERNEL_INSTALLED=1
		info "已安装 unit：mirage-kernel.service"
	fi
	install -m 0644 "$DEPLOY_DIR/mirage-panel.service" "$UNIT_DIR/mirage-panel.service"
	info "已安装 unit：mirage-panel.service"
	if [[ -e "$UNIT_DIR/mirage-sync.timer" || -e "$UNIT_DIR/mirage-sync.service" ]]; then
		sysctl disable --now mirage-sync.timer >/dev/null 2>&1 || true
		sysctl stop mirage-sync.service >/dev/null 2>&1 || true
		rm -f "$UNIT_DIR/mirage-sync.timer" "$UNIT_DIR/mirage-sync.service" "$UNIT_DIR/timers.target.wants/mirage-sync.timer" "$UNIT_DIR/multi-user.target.wants/mirage-sync.service"
		info "已停用并移除旧 mirage-sync.service/.timer（改由面板内置定时同步）"
	fi
	# 旧生产布局的 nginx TLS 反代（mirage-dashboard.service）会占用 8443；简化部署由面板原生 HTTPS 替代。
	if [[ -e "$UNIT_DIR/mirage-dashboard.service" || -L "$UNIT_DIR/multi-user.target.wants/mirage-dashboard.service" ]]; then
		sysctl disable --now mirage-dashboard.service >/dev/null 2>&1 || true
		rm -f "$UNIT_DIR/mirage-dashboard.service" "$UNIT_DIR/multi-user.target.wants/mirage-dashboard.service"
		info "已停用并移除旧 mirage-dashboard.service（nginx 反代；改由面板原生 HTTPS 替代；旧 nginx 配置与证书文件未删除）"
	fi
else
	# sync-only 同根 /home/Mirage：按当前根生成 sync unit（显式传入配置/状态；发现或指定 mihomo 时含 --mihomo），
	# timer 复用 deploy/mirage-sync.timer（无路径依赖）。
	{
		echo "[Unit]"
		echo "Description=Mirage sync (subscription -> mihomo config; /home/Mirage self-contained)"
		echo "Documentation=https://github.com/cmsolcn/Mirage/blob/main/docs/design.md"
		echo "Wants=network-online.target"
		echo "After=network-online.target mirage-kernel.service"
		echo
		echo "[Service]"
		echo "Type=oneshot"
		if [[ $MIHOMO_INSTALLED -eq 1 ]]; then
			echo "ExecStart=$LOGICAL_MIRAGE_BIN sync --dir $LOGICAL_CONF_DIR --config $LOGICAL_MIHOMO_DIR/config.yaml --state-dir $LOGICAL_STATE_DIR --mihomo $LOGICAL_MIHOMO_BIN"
		else
			echo "ExecStart=$LOGICAL_MIRAGE_BIN sync --dir $LOGICAL_CONF_DIR --config $LOGICAL_MIHOMO_DIR/config.yaml --state-dir $LOGICAL_STATE_DIR"
		fi
		echo "SuccessExitStatus=0 75"
		echo "NoNewPrivileges=yes"
		echo "PrivateTmp=yes"
		echo "ProtectSystem=strict"
		echo "ProtectHome=no"
		echo "ReadOnlyPaths=$LOGICAL_CONF_DIR"
		echo "ReadWritePaths=$LOGICAL_MIHOMO_DIR $LOGICAL_STATE_DIR"
	} >"$UNIT_DIR/.mirage-sync.service.new.$$"
	chmod 0644 "$UNIT_DIR/.mirage-sync.service.new.$$"
	mv -f "$UNIT_DIR/.mirage-sync.service.new.$$" "$UNIT_DIR/mirage-sync.service"
	install -m 0644 "$DEPLOY_DIR/mirage-sync.timer" "$UNIT_DIR/mirage-sync.timer"
	info "已安装 unit：mirage-sync.service（按 /home/Mirage 布局生成）/ mirage-sync.timer"
fi

if command -v "$SYSTEMCTL" >/dev/null 2>&1; then
	if ! sysctl daemon-reload; then
		echo "错误：systemctl daemon-reload 失败；请检查 systemd 状态后重试。" >&2
		exit 1
	fi
else
	warn "未找到 systemctl，跳过 daemon-reload（非 systemd 环境？）"
fi

# ---------- enable / 启动 ----------
if [[ $DO_ENABLE -eq 1 ]]; then
	if ! command -v "$SYSTEMCTL" >/dev/null 2>&1; then
		die "找不到 systemctl，无法 --enable；请在有 systemd 的主机上运行，或不传 --enable 仅安装 unit 与配置"
	fi
	if [[ $DO_PANEL -eq 1 ]]; then
		# 已存在的旧服务（如生产 /home/Mirage 布局的 mirage-kernel/mirage-panel）在 unit 被覆盖后
		# enable --now 不会重启正在运行的实例；检测到原先 active 时显式 restart，确保新 unit/二进制/配置生效。
		if [[ $KERNEL_INSTALLED -eq 1 ]]; then
			kernel_was_active=0
			if [[ "$(sysctl is-active mirage-kernel.service 2>/dev/null || true)" == "active" ]]; then kernel_was_active=1; fi
			if sysctl enable --now mirage-kernel.service; then
				KERNEL_STARTED=1
				if [[ $kernel_was_active -eq 1 ]]; then
					info "检测到原 mirage-kernel.service 处于 active：重启以应用新 unit/配置"
					if sysctl restart mirage-kernel.service; then
						:
					else
						KERNEL_STARTED=0
						ENABLE_FAILED=1
						warn "mirage-kernel.service 重启失败；查看 journalctl -u mirage-kernel -n 50 --no-pager"
					fi
				fi
			else
				ENABLE_FAILED=1
				warn "mirage-kernel.service 启动失败；稍后可查看 journalctl -u mirage-kernel -n 50 --no-pager（ExecStartPre 同步失败时会阻止内核启动）"
			fi
		fi
		panel_was_active=0
		if [[ "$(sysctl is-active mirage-panel.service 2>/dev/null || true)" == "active" ]]; then panel_was_active=1; fi
		if sysctl enable --now mirage-panel.service; then
			if [[ $panel_was_active -eq 1 ]]; then
				info "检测到原 mirage-panel.service 处于 active：重启以应用新 unit/二进制/panel.yaml"
				if ! sysctl restart mirage-panel.service; then
					ENABLE_FAILED=1
					warn "mirage-panel.service 重启失败；查看 journalctl -u mirage-panel -n 50 --no-pager"
				fi
			fi
		else
			ENABLE_FAILED=1
			warn "mirage-panel.service 启动失败；查看 journalctl -u mirage-panel -n 50 --no-pager"
		fi
	else
		if sysctl enable --now mirage-sync.timer; then
			:
		else
			ENABLE_FAILED=1
			warn "mirage-sync.timer 启用失败；查看 systemctl status mirage-sync.timer"
		fi
	fi
fi

# ---------- 面板：健康检查 / 同步状态 / 服务状态 ----------
if [[ $DO_PANEL -eq 1 ]]; then
	# 监听地址在健康检查/URL 展示中的主机名：通配监听取本机 IPv4，否则用监听主机。
	url_host_for_listen() {
		local host="$1" ip=""
		case "$host" in
		"" | 0.0.0.0 | :: | '*')
			ip="$(hostname -I 2>/dev/null | awk '{for (i = 1; i <= NF; i++) if ($i ~ /^[0-9]+(\.[0-9]+){3}$/) { print $i; exit }}')"
			if [[ -n "$ip" ]]; then host="$ip"; else host="$(hostname 2>/dev/null || printf '127.0.0.1')"; fi
			;;
		esac
		if [[ "$host" == *:* ]]; then host="[$host]"; fi
		printf '%s\n' "$host"
	}

	PROBE_HOST="$LISTEN_HOST"
	case "$PROBE_HOST" in
	"" | 0.0.0.0 | ::) PROBE_HOST="127.0.0.1" ;;
	esac
	if [[ "$PROBE_HOST" == *:* ]]; then PROBE_HOST="[$PROBE_HOST]"; fi
	if [[ $TLS_ENABLED -eq 1 ]]; then SCHEME="https"; else SCHEME="http"; fi
	PROBE_URL="$SCHEME://$PROBE_HOST:$LISTEN_PORT/healthz"
	PANEL_URL="$SCHEME://$(url_host_for_listen "$LISTEN_HOST"):$LISTEN_PORT/"

	if [[ $DO_ENABLE -eq 1 ]]; then
		if ! command -v "$CURL" >/dev/null 2>&1; then
			HEALTH_ERR="未找到 curl（$CURL），跳过健康检查"
		else
			echo "等待面板健康检查：$PROBE_URL（最长 ${HEALTH_TIMEOUT}s）..."
			deadline=$((SECONDS + HEALTH_TIMEOUT))
			while (( SECONDS < deadline )); do
				if [[ "$SCHEME" == "https" ]]; then
					if HEALTH_BODY="$("$CURL" -kfsS --max-time 3 "$PROBE_URL" 2>/dev/null)"; then HEALTH_OK=1; break; fi
				else
					if HEALTH_BODY="$("$CURL" -fsS --max-time 3 "$PROBE_URL" 2>/dev/null)"; then HEALTH_OK=1; break; fi
				fi
				sleep 1
			done
			if [[ $HEALTH_OK -ne 1 ]]; then
				HEALTH_ERR="${HEALTH_TIMEOUT}s 内未通过（$PROBE_URL）；查看 journalctl -u mirage-panel -n 50 --no-pager"
			fi
		fi
	else
		HEALTH_ERR="未执行（未传 --enable）"
	fi

	# 等待内核 ExecStartPre 生成 state.json（仅启用了内核时）。
	if [[ $DO_ENABLE -eq 1 && $KERNEL_STARTED -eq 1 && $STATE_WAIT -gt 0 ]]; then
		deadline=$((SECONDS + STATE_WAIT))
		while [[ ! -f "$STATE_JSON" ]] && (( SECONDS < deadline )); do sleep 1; done
	fi

	state_value() {
		local file="$1" key="$2"
		awk -v key="$key" '
			index($0, "\"" key "\"") > 0 {
				line = $0
				sub(/^[[:space:]]*"[^"]*"[[:space:]]*:[[:space:]]*/, "", line)
				sub(/,[[:space:]]*$/, "", line)
				if (substr(line, 1, 1) == "\"") {
					line = substr(line, 2)
					sub(/"[[:space:]]*$/, "", line)
				}
				print line
				exit
			}' "$file"
	}
	unit_state() {
		local unit="$1" s
		s="$(sysctl is-active "$unit" 2>/dev/null || true)"
		if [[ -z "$s" ]]; then s="unknown"; fi
		printf '%s' "$s"
	}

	if [[ -f "$STATE_JSON" ]]; then
		SYNC_RESULT="$(state_value "$STATE_JSON" last_result)"
		SYNC_NODES="$(state_value "$STATE_JSON" proxy_count)"
		SYNC_ATTEMPT="$(state_value "$STATE_JSON" last_attempt_at)"
		SYNC_SUCCESS="$(state_value "$STATE_JSON" last_success_at)"
		SYNC_ERROR="$(state_value "$STATE_JSON" last_error)"
	fi

	echo
	echo "================ Mirage 面板信息 ================"
	echo "  URL:          $PANEL_URL"
	echo "  监听:         $EFFECTIVE_LISTEN（$SCHEME）"
	if [[ $ONE_COMMAND -eq 1 ]]; then
		echo "  模式:         一条命令（自动：面板 + 内核 + 原生 HTTPS + 内置 30m 同步 + TUN 关闭）"
	fi
	if [[ "$AUTH_ENABLED" == "true" ]]; then
		echo "  用户名:       admin"
		if [[ -n "$ADMIN_PASSWORD_DISPLAY" ]]; then
			echo "  密码:         $ADMIN_PASSWORD_DISPLAY  ← 仅本次显示，请立即保存"
		else
			echo "  密码:         $PASSWORD_NOTE"
		fi
	else
		echo "  认证:         $PASSWORD_NOTE"
	fi
	case "$TLS_MODE" in
	generated | reused | copied)
		echo "  TLS:          $TLS_SOURCE_NOTE → $LOGICAL_CONF_DIR/tls/panel.crt（浏览器若提示证书不受信任，请手动信任或继续访问）"
		;;
	*)
		echo "  TLS:          未启用（仅 loopback 明文 HTTP；对外请启用 --tls 或 --tls-cert/--tls-key）"
		;;
	esac
	if [[ $DO_ENABLE -eq 1 ]]; then
		if [[ $HEALTH_OK -eq 1 ]]; then
			echo "  健康检查:     通过（$PROBE_URL）"
		else
			echo "  健康检查:     失败（$HEALTH_ERR）"
		fi
	else
		echo "  健康检查:     未执行（未传 --enable；unit 已安装但未启动）"
	fi
	if [[ -f "$STATE_JSON" ]]; then
		sync_line="result=${SYNC_RESULT:-?}，节点数=${SYNC_NODES:-?}，最近尝试=${SYNC_ATTEMPT:-?}，最近成功=${SYNC_SUCCESS:-?}"
		if [[ -n "$SYNC_ERROR" && "$SYNC_RESULT" != "ok" && "$SYNC_RESULT" != "no-op" && "$SYNC_RESULT" != "no-reload" ]]; then
			sync_line="$sync_line，最近错误=${SYNC_ERROR:0:200}"
		fi
		echo "  同步状态:     $sync_line"
	elif [[ $DO_ENABLE -eq 1 && $KERNEL_STARTED -eq 1 ]]; then
		echo "  同步状态:     尚未生成 $LOGICAL_STATE_DIR/state.json（ExecStartPre 同步可能仍在进行/失败；查看 journalctl -u mirage-kernel -n 50 --no-pager）"
	elif [[ $DO_ENABLE -eq 1 && $KERNEL_INSTALLED -eq 0 ]]; then
		echo "  同步状态:     未检查（--no-kernel；内核由外部管理）"
	else
		echo "  同步状态:     尚未生成 $LOGICAL_STATE_DIR/state.json（首次同步后可见）"
	fi
	if [[ $DO_ENABLE -eq 1 ]]; then
		if [[ $KERNEL_INSTALLED -eq 1 ]]; then
			echo "  服务状态:     mirage-kernel=$(unit_state mirage-kernel.service)，mirage-panel=$(unit_state mirage-panel.service)"
		else
			echo "  服务状态:     mirage-panel=$(unit_state mirage-panel.service)（mirage-kernel 未由本脚本管理：--no-kernel）"
		fi
	else
		echo "  服务状态:     未启动（未传 --enable）"
	fi
	echo "  生产根:       $LOGICAL_MIRAGE_HOME（bin/ config/ mihomo/ state/ backup/；旧 /opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage 不再使用）"
	echo "  配置文件:     $LOGICAL_CONF_DIR/panel.yaml（0600）/ panel-users.yaml / sources.yaml / overlay.yaml / patches.yaml"
	echo "  状态与历史:   $LOGICAL_STATE_DIR（state.json、last-good.yaml、panel-history/、panel-profiles/、panel-extra-nodes.yaml）"
	echo "  备份:         $LOGICAL_BACKUP_DIR（升级时旧 mirage 二进制备份）"
	echo "  日志:         journalctl -u mirage-panel -f"
	if [[ $KERNEL_INSTALLED -eq 1 ]]; then
		echo "                journalctl -u mirage-kernel -f"
	fi
	echo "  下一步:       浏览器打开 $PANEL_URL 登录；首次同步可等待内置定时同步（${AUTO_INTERVAL_VALUE}）或触发：systemctl restart mirage-kernel 或面板「立即同步」"
	echo "  卸载:         sudo $0 --uninstall                 # 彻底清理：$LOGICAL_MIRAGE_HOME、units、/usr/local/bin 两软链"
	echo "                sudo $0 --uninstall --keep-data   # 保留 config/mihomo/state 与 bin/mihomo"
	echo "  重装/升级:    sudo $0 --url '<订阅URL或节点URI>'"
	echo "=================================================="

	if [[ $ENABLE_FAILED -ne 0 ]]; then
		echo "错误：服务启用/启动存在失败项（见上方提示与 journalctl）；配置与 unit 已写入，修复后可 systemctl restart 对应服务。" >&2
		exit 1
	fi
	if [[ $DO_ENABLE -eq 1 && $HEALTH_OK -ne 1 ]]; then
		echo "错误：面板健康检查未通过：$HEALTH_ERR" >&2
		echo "      排查：systemctl status mirage-panel mirage-kernel --no-pager；journalctl -u mirage-panel -n 80 --no-pager；journalctl -u mirage-kernel -n 80 --no-pager" >&2
		echo "      常见原因：mihomo 未启动/controller 未就绪、panel.yaml 端口被占用、TLS 证书不匹配、同步失败导致内核退出。" >&2
		exit 1
	fi
else
	# sync-only 旧路径
	if [[ $DO_ENABLE -eq 1 && $ENABLE_FAILED -ne 0 ]]; then
		echo "错误：mirage-sync.timer 启用失败；查看 systemctl status mirage-sync.timer。" >&2
		exit 1
	fi
	echo
	echo "安装完成：$LOGICAL_MIRAGE_BIN"
	if [[ $DO_XRAY -eq 1 ]]; then
		echo "  变体：Xray 能力构建（mihomo + xray gRPC 统计/配置下发）"
	fi
	echo "  生产根：$LOGICAL_MIRAGE_HOME（/home/Mirage 自包含布局）"
	echo "  命令入口：$LOGICAL_BIN_DIR/mirage → $LOGICAL_MIRAGE_BIN（软链）"
	echo "  输入配置：$LOGICAL_CONF_DIR（0700，文件 0600）"
	echo "  live 配置：$LOGICAL_MIHOMO_DIR（mihomo -d 目录）"
	echo "  状态目录：$LOGICAL_STATE_DIR"
	if [[ $DO_ENABLE -eq 1 ]]; then
		echo "  定时同步：mirage-sync.timer 已启用（开机 45s 后首轮，此后每 30 分钟；mirage-sync.service 指向 /home/Mirage 路径）"
		sysctl list-timers mirage-sync.timer --no-pager 2>/dev/null || true
		echo "  日志：journalctl -u mirage-sync.service -f"
	else
		echo "  下一步：sudo systemctl enable --now mirage-sync.timer   # 或重新运行加 --enable"
	fi
	echo "  首次同步：sudo $LOGICAL_MIRAGE_BIN sync --dir $LOGICAL_CONF_DIR --dry-run   # 预览"
	echo "  说明：本次为 sync-only 兼容模式（同根 /home/Mirage；安装并启用 mirage-sync.service/.timer，不安装面板/内核）。"
	echo "        一条命令安装面板：sudo $0 --url '<订阅URL或节点URI>' [--admin-password '<password>']"
	echo "        彻底卸载：sudo $0 --uninstall [--keep-data]"
fi

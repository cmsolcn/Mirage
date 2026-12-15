#!/usr/bin/env bash
# Mirage 安装脚本（幂等）— 简化部署：mirage-kernel + mirage-panel 两个 systemd 服务。
# 原生 HTTPS（无需 nginx）、内置定时同步（无需 sync timer）；sync-only 旧路径仍保留 timer。
# 运行 sudo scripts/install.sh --help 查看完整用法与示例。
#
# 目录约定（标准布局，见 docs/design.md $6.1）：
#   /opt/mirage（二进制） /etc/mirage（输入配置/panel.yaml/TLS） /etc/mihomo（live 配置与 geodata）
#   /var/lib/mirage（状态/历史/订阅档案） /usr/local/bin/mihomo /usr/local/bin/mirage（软链）
# 仅 root 可运行；不覆盖已有 sources/overlay/patches（除非 --init 后带 --force）；
# 已有 panel-users.yaml 且未显式 --admin-password 时保留；变更 panel.yaml/users 前自动备份。
set -euo pipefail
umask 022

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="${DEPLOY_DIR:-$(dirname "$SCRIPT_DIR")/deploy}"
# MIRAGE_ROOT 仅用于隔离测试/打包：把所有系统路径前缀到该目录；生产留空即标准路径。
ROOT="${MIRAGE_ROOT:-}"
if [[ -n "$ROOT" ]]; then ROOT="${ROOT%/}"; fi

LOGICAL_MIRAGE_HOME=/opt/mirage
LOGICAL_BIN_DIR=/usr/local/bin
LOGICAL_MIHOMO_BIN=/usr/local/bin/mihomo
LOGICAL_CONF_DIR=/etc/mirage
LOGICAL_MIHOMO_DIR=/etc/mihomo
LOGICAL_STATE_DIR=/var/lib/mirage
LOGICAL_UNIT_DIR=/etc/systemd/system
MIRAGE_HOME="${ROOT}${LOGICAL_MIRAGE_HOME}"
BIN_DIR="${ROOT}${LOGICAL_BIN_DIR}"
CONF_DIR="${ROOT}${LOGICAL_CONF_DIR}"
MIHOMO_DIR="${ROOT}${LOGICAL_MIHOMO_DIR}"
STATE_DIR="${ROOT}${LOGICAL_STATE_DIR}"
UNIT_DIR="${ROOT}${LOGICAL_UNIT_DIR}"
MIHOMO_DEST="${ROOT}${LOGICAL_MIHOMO_BIN}"
PANEL_YAML="${CONF_DIR}/panel.yaml"
USERS_FILE="${CONF_DIR}/panel-users.yaml"
TLS_DIR="${CONF_DIR}/tls"
TLS_CERT_DEST="${TLS_DIR}/panel.crt"
TLS_KEY_DEST="${TLS_DIR}/panel.key"
SYSTEMCTL="${SYSTEMCTL:-systemctl}"
CURL="${CURL:-curl}"
HEALTH_TIMEOUT="${MIRAGE_HEALTH_TIMEOUT:-20}"
STATE_WAIT="${MIRAGE_STATE_WAIT:-15}"
TMP_FILES=()

cleanup() {
	local f
	for f in "${TMP_FILES[@]+"${TMP_FILES[@]}"}"; do
		if [[ -n "$f" ]]; then rm -f "$f"; fi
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

usage() {
	cat <<'USAGE'
Mirage 安装脚本（幂等）— 简化部署：mirage-kernel + mirage-panel 两个 systemd 服务，
原生 HTTPS（无需 nginx）、内置定时同步（无需 sync timer）；sync-only 旧路径仍保留 timer。

用法：
  # 一条命令部署面板（自签证书）：
  sudo scripts/install.sh --panel --enable --init --url '<订阅URL或节点URI>' \
    --mihomo-bin /path/to/mihomo [--geodata /path/to/Country.mmdb] \
    --listen 0.0.0.0:8443 --tls [--tls-san 'mirage.example.com,192.0.2.10'] \
    --admin-password '<password>' [--auto-interval 30m] [--no-tun] [--no-kernel]

  # 复用已有证书（不重新生成；证书复制到 /etc/mirage/tls/panel.crt|key）：
  sudo scripts/install.sh --panel --enable --init --url '<订阅URL或节点URI>' \
    --mihomo-bin /path/to/mihomo --listen 0.0.0.0:8443 \
    --tls-cert /path/to/panel.crt --tls-key /path/to/panel.key --admin-password '<password>'

  # 只装同步器（旧路径；仍安装并启用 mirage-sync.timer）：
  sudo scripts/install.sh --init --url '<订阅URL>' --enable [--mihomo-bin /path/to/mihomo]

  # 卸载（停止/禁用并删除 mirage-kernel/mirage-panel/mirage-sync units；保留配置/状态/mihomo）：
  sudo scripts/install.sh --uninstall

面板模式选项：
  --panel                     安装面板部署：mirage-panel.service（默认同时安装 mirage-kernel.service）
  --enable                    安装后 systemctl enable --now mirage-kernel.service mirage-panel.service
                              （面板模式不安装/启用 sync timer，并会停用移除旧的 mirage-sync.timer）
  --init                      执行 mirage init 生成 /etc/mirage/{sources,overlay,patches}.yaml；
                              --init 之后的未知参数透传给 mirage init（如 --panel-url/--sub-id/--force）
  --url <url|uri>             订阅 URL 或节点 URI（等价于 mirage init --url；会自动启用 --init）
  --mihomo-bin <path>         安装 mihomo 到 /usr/local/bin/mihomo（未指定时复用已有；内核 unit 需要）
  --geodata <path>            复制 geodata 文件（如 Country.mmdb）到 /etc/mihomo/；缺失只警告
  --listen <addr>             面板监听地址；默认：启用 TLS → 0.0.0.0:8443，否则 127.0.0.1:8081
  --tls                       生成自签 10 年证书到 /etc/mirage/tls/panel.crt|key；
                              已有 panel.crt+panel.key 时复用、不重新生成
  --tls-cert <file>           使用已有证书（与 --tls-key 成对；复制到 /etc/mirage/tls/panel.crt）
  --tls-key <file>            使用已有私钥（0600 复制到 /etc/mirage/tls/panel.key）
  --tls-san <list>            自签证书附加 SAN（逗号分隔；IPv4/IPv6 自动写为 IP:，其余为 DNS:）
  --admin-password <pw>       设置 admin 密码；哈希经 stdin 交给 mirage serve --hash-password（不出现于进程参数）
  --auto-interval <dur>       内置定时同步间隔，默认 30m；0 表示关闭（不推荐）
  --mixed-port <port>         改写 overlay.yaml 的 mixed-port（默认 7890；已有 overlay 且未显式传时保持原值）
  --controller-port <port>    改写 overlay.yaml 的 external-controller 为 127.0.0.1:<port>（默认 9090；同上）
  --no-tun                    关闭 overlay.yaml 的 tun.enable
  --no-auth                   关闭面板鉴权（仅允许 loopback 监听；与 --admin-password 互斥）
  --no-kernel                 不安装/启用 mirage-kernel.service（内核由外部管理；--mihomo-bin 仍会复制）

通用选项：
  --xray                      使用 Xray 能力变体二进制（默认 scripts/../mirage-xray；面板配置仍按 mihomo 内核生成）
  --uninstall                 停止/禁用并删除 mirage-kernel/mirage-panel/mirage-sync units；保留 /etc/mirage、/var/lib/mirage、/etc/mihomo 与 mihomo
  -h, --help                  显示本帮助
  BIN=<path>                  指定 mirage 二进制（默认 ./mirage）
  MIRAGE_ROOT=<dir>           仅测试用：所有系统路径前缀到该目录（默认空 = 生产标准路径）
  MIRAGE_HEALTH_TIMEOUT=<s>   等待 /healthz 的秒数（默认 20）
  MIRAGE_STATE_WAIT=<s>       面板模式等待 state.json 的秒数（默认 15；0 跳过）

行为说明：
  - 面板部署从 overlay.yaml 读取 external-controller 与 secret 生成 /etc/mirage/panel.yaml
    （core.controller、config live/binary/workdir/history、auth、sync state_dir/run_command/auto_interval、tls）。
    每次运行按当前 overlay 与参数重建；内容变化前把旧 panel.yaml 备份为 panel.yaml.bak-<时间>。
  - 已有 sources.yaml/overlay.yaml 时跳过 --init（保留现有配置；显式 --init 后带 --force 才重建）。
  - 已有 panel-users.yaml 且未传 --admin-password 时保留；显式传 --admin-password 会重写为 admin 单用户
    （旧文件先备份为 panel-users.yaml.bak-<时间>）。
  - 未提供 --admin-password 且无 panel-users.yaml 时生成随机强密码，仅在安装输出中打印一次。
  - --tls 与 --tls-cert/--tls-key 互斥；非 loopback 监听必须启用原生 HTTPS；--no-auth 仅允许 loopback。
  - 面板模式会移除旧的 mirage-sync.service/.timer（改由内置定时同步替代）与旧 mirage-dashboard.service
    （nginx 反代；改由原生 HTTPS 替代）；原已 active 的 mirage-kernel/mirage-panel 会被重启以应用新 unit/配置。
  - --uninstall 保留 /etc/mirage、/var/lib/mirage、/etc/mihomo 与 mihomo 二进制。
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
BIN="${BIN:-$BIN_DEFAULT}"
DO_INIT=0
DO_ENABLE=0
DO_PANEL=0
DO_XRAY=0
UNINSTALL=0
SEEN_INIT=0
URL=""
MIHOMO_BIN=""
GEODATA=""
LISTEN=""
LISTEN_SET=0
DO_TLS=0
TLS_CERT=""
TLS_KEY=""
TLS_CERT_SET=0
TLS_KEY_SET=0
TLS_SAN=""
TLS_SAN_SET=0
ADMIN_PASSWORD=""
ADMIN_PASSWORD_SET=0
DO_NO_TUN=0
DO_NO_AUTH=0
DO_NO_KERNEL=0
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
		shift
		;;
	--enable)
		DO_ENABLE=1
		shift
		;;
	--init)
		DO_INIT=1
		SEEN_INIT=1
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
	--no-tun)
		DO_NO_TUN=1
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
	--tls)
		DO_TLS=1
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

# --xray 默认取 ./mirage-xray
if [[ $DO_XRAY -eq 1 && "$BIN" == "$BIN_DEFAULT" ]]; then
	BIN="$(pwd)/mirage-xray"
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

# ---------- 卸载 ----------
if [[ $UNINSTALL -eq 1 ]]; then
	for unit in mirage-panel.service mirage-kernel.service mirage-sync.timer mirage-sync.service; do
		"$SYSTEMCTL" disable --now "$unit" >/dev/null 2>&1 || true
		"$SYSTEMCTL" stop "$unit" >/dev/null 2>&1 || true
	done
	rm -f "$UNIT_DIR/mirage-panel.service" "$UNIT_DIR/mirage-kernel.service" "$UNIT_DIR/mirage-sync.service" "$UNIT_DIR/mirage-sync.timer"
	"$SYSTEMCTL" daemon-reload >/dev/null 2>&1 || true
	if [[ -L "$BIN_DIR/mirage" && "$(readlink "$BIN_DIR/mirage")" == "$MIRAGE_HOME/mirage" ]]; then
		rm -f "$BIN_DIR/mirage"
	fi
	rm -rf "$MIRAGE_HOME"
	echo "已卸载 mirage-panel / mirage-kernel / mirage-sync units 与 $LOGICAL_MIRAGE_HOME（含 $LOGICAL_BIN_DIR/mirage 软链）。"
	echo "已保留 $LOGICAL_CONF_DIR（含 TLS 与 panel-users）、$LOGICAL_STATE_DIR、$LOGICAL_MIHOMO_DIR 与 $LOGICAL_MIHOMO_BIN。"
	echo "如需彻底清理：rm -rf $LOGICAL_CONF_DIR $LOGICAL_STATE_DIR $LOGICAL_MIHOMO_DIR"
	exit 0
fi

# ---------- 基础检查 ----------
[[ -f "$BIN" ]] || die "找不到二进制：$BIN（先执行 make build / make build-xray BIN=mirage-xray，或用 BIN=/path/to/mirage 指定）"
[[ -f "$DEPLOY_DIR/mirage-sync.service" && -f "$DEPLOY_DIR/mirage-sync.timer" && -f "$DEPLOY_DIR/patches.example.yaml" ]] || die "找不到 deploy 模板：$DEPLOY_DIR（需要 mirage-sync.service/.timer 与 patches.example.yaml）"
if [[ $DO_PANEL -eq 1 ]]; then
	[[ -f "$DEPLOY_DIR/mirage-panel.service" ]] || die "找不到 deploy 模板：$DEPLOY_DIR/mirage-panel.service"
	[[ $DO_NO_KERNEL -eq 1 || -f "$DEPLOY_DIR/mirage-kernel.service" ]] || die "找不到 deploy 模板：$DEPLOY_DIR/mirage-kernel.service"
fi
if [[ $DO_XRAY -eq 1 ]]; then
	warn "--xray 使用 Xray 能力变体二进制；面板配置仍按 mihomo 内核生成（core.kind=mihomo），Xray 面板需手工调整。"
fi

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

# 关闭 overlay.yaml 的 tun.enable（返回 3 表示未找到 tun.enable）。
set_tun_enable_false() {
	local file="$1" tmp
	tmp="$(mktemp "${file}.tmp.XXXXXX")"
	TMP_FILES+=("$tmp")
	if ! awk '
		BEGIN { in_tun = 0; done = 0 }
		/^tun:[[:space:]]*(#.*)?$/ { in_tun = 1; print; next }
		in_tun && /^[^[:space:]#]/ { in_tun = 0 }
		in_tun && !done && /^[[:space:]]+enable:[[:space:]]*(true|false)([[:space:]]*(#.*)?)?$/ {
			sub(/enable:[[:space:]]*(true|false)/, "enable: false")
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

# ---------- 目录与二进制 ----------
install -d -m 0755 "$MIRAGE_HOME"
# 原子替换运行中的二进制（先装临时名再 mv），避免覆盖正在执行的 inode。
install -m 0755 "$BIN" "$MIRAGE_HOME/.mirage.new.$$"
mv -f "$MIRAGE_HOME/.mirage.new.$$" "$MIRAGE_HOME/mirage"
install -d -m 0755 "$BIN_DIR"
ln -sfn "$MIRAGE_HOME/mirage" "$BIN_DIR/mirage"
info "已安装 mirage 二进制：$LOGICAL_MIRAGE_HOME/mirage（入口 $LOGICAL_BIN_DIR/mirage）"

install -d -m 0700 "$CONF_DIR" "$STATE_DIR"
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

# ---------- mihomo 二进制 ----------
MIHOMO_INSTALLED=0
if [[ -n "$MIHOMO_BIN" ]]; then
	[[ -f "$MIHOMO_BIN" && -r "$MIHOMO_BIN" ]] || die "找不到可读的 --mihomo-bin 文件：$MIHOMO_BIN"
	install -d -m 0755 "$(dirname "$MIHOMO_DEST")"
	if same_file "$MIHOMO_BIN" "$MIHOMO_DEST"; then
		chmod 0755 "$MIHOMO_DEST" 2>/dev/null || true
		info "复用已有 mihomo：$LOGICAL_MIHOMO_BIN"
	else
		install -m 0755 "$MIHOMO_BIN" "$MIHOMO_DEST"
		info "已安装 mihomo：$LOGICAL_MIHOMO_BIN"
	fi
	MIHOMO_INSTALLED=1
elif [[ -x "$MIHOMO_DEST" ]]; then
	info "复用已有 mihomo：$LOGICAL_MIHOMO_BIN"
	MIHOMO_INSTALLED=1
fi
if [[ $DO_PANEL -eq 1 && $DO_NO_KERNEL -eq 0 && $MIHOMO_INSTALLED -ne 1 ]]; then
	die "找不到 mihomo 可执行文件：$LOGICAL_MIHOMO_BIN；请用 --mihomo-bin /path/to/mihomo 指定，或先安装到该路径；如不需要本脚本管理内核 unit，可加 --no-kernel"
fi
if [[ $DO_PANEL -eq 1 && $MIHOMO_INSTALLED -ne 1 ]]; then
	warn "未找到 mihomo：$LOGICAL_MIHOMO_BIN（--no-kernel）；panel.yaml 与 sync 仍指向该路径，请确保内核/校验环境可用"
fi

# ---------- geodata ----------
if [[ -n "$GEODATA" ]]; then
	if [[ -f "$GEODATA" ]]; then
		geo_base="$(basename "$GEODATA")"
		# mihomo v1.19 在 Linux 上查找 Country.mmdb（大写 C）；把常见的小写 country.mmdb 规范为目标名。
		case "$geo_base" in
		country.mmdb | Country.mmdb) geo_base="Country.mmdb" ;;
		esac
		install -m 0644 "$GEODATA" "$MIHOMO_DIR/$geo_base"
		info "已复制 geodata：$LOGICAL_MIHOMO_DIR/$geo_base"
	else
		warn "geodata 文件不存在：$GEODATA（跳过；GEOIP 规则可能需要 Country.mmdb 或 geoip.metadb）"
	fi
elif [[ ! -e "$MIHOMO_DIR/Country.mmdb" && ! -e "$MIHOMO_DIR/geoip.metadb" ]]; then
	warn "$LOGICAL_MIHOMO_DIR 下未发现 Country.mmdb/geoip.metadb；GEOIP 规则可能依赖 mihomo 联网下载或需用 --geodata 提供"
fi

# ---------- init 输入配置 ----------
run_init() {
	local -a cmd=("$MIRAGE_HOME/mirage" init --dir "$CONF_DIR")
	if [[ -n "$URL" ]]; then cmd+=(--url "$URL"); fi
	if [[ $DO_PANEL -eq 1 || -n "$MIHOMO_BIN" ]]; then cmd+=(--mihomo "$LOGICAL_MIHOMO_BIN"); fi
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
		warn "$LOGICAL_CONF_DIR/sources.yaml 不存在，可执行 sudo $LOGICAL_MIRAGE_HOME/mirage init 生成。"
	fi
fi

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
	if [[ $DO_NO_TUN -eq 1 ]]; then
		if set_tun_enable_false "$OVERLAY"; then
			info "已关闭 overlay.yaml 的 tun.enable（--no-tun）"
		else
			warn "overlay.yaml 未找到 tun.enable（--no-tun 未生效）"
		fi
	fi
elif [[ $MIXED_PORT_SET -eq 1 || $CONTROLLER_PORT_SET -eq 1 || $DO_NO_TUN -eq 1 ]]; then
	die "缺少 $LOGICAL_CONF_DIR/overlay.yaml，无法应用 --mixed-port/--controller-port/--no-tun；请先加 --init --url 生成配置"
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
	if ! out="$(printf '%s\n' "$pw" | "$MIRAGE_HOME/mirage" serve --hash-password 2>/dev/null)"; then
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
		echo "  run_command: [\"$LOGICAL_MIRAGE_HOME/mirage\", \"sync\", \"--dir\", \"$LOGICAL_CONF_DIR\", \"--config\", \"$LOGICAL_MIHOMO_DIR/config.yaml\", \"--state-dir\", \"$LOGICAL_STATE_DIR\", \"--mihomo\", \"$LOGICAL_MIHOMO_BIN\"]"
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
		"$SYSTEMCTL" disable --now mirage-sync.timer >/dev/null 2>&1 || true
		"$SYSTEMCTL" stop mirage-sync.service >/dev/null 2>&1 || true
		rm -f "$UNIT_DIR/mirage-sync.timer" "$UNIT_DIR/mirage-sync.service"
		info "已停用并移除旧 mirage-sync.service/.timer（改由面板内置定时同步）"
	fi
	# 旧生产布局的 nginx TLS 反代（mirage-dashboard.service）会占用 8443；简化部署由面板原生 HTTPS 替代。
	if [[ -e "$UNIT_DIR/mirage-dashboard.service" ]]; then
		"$SYSTEMCTL" disable --now mirage-dashboard.service >/dev/null 2>&1 || true
		rm -f "$UNIT_DIR/mirage-dashboard.service"
		info "已停用并移除旧 mirage-dashboard.service（nginx 反代；改由面板原生 HTTPS 替代；旧 nginx 配置与证书文件未删除）"
	fi
else
	install -m 0644 "$DEPLOY_DIR/mirage-sync.service" "$UNIT_DIR/mirage-sync.service"
	install -m 0644 "$DEPLOY_DIR/mirage-sync.timer" "$UNIT_DIR/mirage-sync.timer"
	info "已安装 unit：mirage-sync.service / mirage-sync.timer"
fi

if command -v "$SYSTEMCTL" >/dev/null 2>&1; then
	if ! "$SYSTEMCTL" daemon-reload; then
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
			if [[ "$("$SYSTEMCTL" is-active mirage-kernel.service 2>/dev/null || true)" == "active" ]]; then kernel_was_active=1; fi
			if "$SYSTEMCTL" enable --now mirage-kernel.service; then
				KERNEL_STARTED=1
				if [[ $kernel_was_active -eq 1 ]]; then
					info "检测到原 mirage-kernel.service 处于 active：重启以应用新 unit/配置"
					if "$SYSTEMCTL" restart mirage-kernel.service; then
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
		if [[ "$("$SYSTEMCTL" is-active mirage-panel.service 2>/dev/null || true)" == "active" ]]; then panel_was_active=1; fi
		if "$SYSTEMCTL" enable --now mirage-panel.service; then
			if [[ $panel_was_active -eq 1 ]]; then
				info "检测到原 mirage-panel.service 处于 active：重启以应用新 unit/二进制/panel.yaml"
				if ! "$SYSTEMCTL" restart mirage-panel.service; then
					ENABLE_FAILED=1
					warn "mirage-panel.service 重启失败；查看 journalctl -u mirage-panel -n 50 --no-pager"
				fi
			fi
		else
			ENABLE_FAILED=1
			warn "mirage-panel.service 启动失败；查看 journalctl -u mirage-panel -n 50 --no-pager"
		fi
	else
		if "$SYSTEMCTL" enable --now mirage-sync.timer; then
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
		s="$("$SYSTEMCTL" is-active "$unit" 2>/dev/null || true)"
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
	echo "  配置文件:     $LOGICAL_CONF_DIR/panel.yaml（0600）/ panel-users.yaml / sources.yaml / overlay.yaml / patches.yaml"
	echo "  状态与历史:   $LOGICAL_STATE_DIR（state.json、last-good.yaml、panel-history/、panel-profiles/）"
	echo "  日志:         journalctl -u mirage-panel -f"
	if [[ $KERNEL_INSTALLED -eq 1 ]]; then
		echo "                journalctl -u mirage-kernel -f"
	fi
	echo "  下一步:       浏览器打开 $PANEL_URL 登录；首次同步可等待内置定时同步（${AUTO_INTERVAL_VALUE}）或触发：systemctl restart mirage-kernel 或面板「立即同步」"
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
	echo "安装完成：$LOGICAL_MIRAGE_HOME/mirage"
	if [[ $DO_XRAY -eq 1 ]]; then
		echo "  变体：Xray 能力构建（mihomo + xray gRPC 统计/配置下发）"
	fi
	echo "  命令入口：$LOGICAL_BIN_DIR/mirage（软链）"
	echo "  输入配置：$LOGICAL_CONF_DIR（0700，文件 0600）"
	echo "  live 配置：$LOGICAL_MIHOMO_DIR（mihomo -d 目录）"
	echo "  状态目录：$LOGICAL_STATE_DIR"
	if [[ $DO_ENABLE -eq 1 ]]; then
		echo "  定时同步：mirage-sync.timer 已启用（开机 45s 后首轮，此后每 30 分钟）"
		"$SYSTEMCTL" list-timers mirage-sync.timer --no-pager 2>/dev/null || true
		echo "  日志：journalctl -u mirage-sync.service -f"
	else
		echo "  下一步：sudo systemctl enable --now mirage-sync.timer   # 或重新运行加 --enable"
	fi
	echo "  首次同步：sudo $LOGICAL_MIRAGE_HOME/mirage sync --dir $LOGICAL_CONF_DIR --dry-run   # 预览"
	echo "  说明：面板安装（--panel）使用内置定时同步，不再需要 mirage-sync.timer；本机如需面板请加 --panel。"
fi

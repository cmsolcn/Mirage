#!/usr/bin/env bash
# Mirage systemd 安装脚本（可重复执行，幂等）。
#
# 用法：
#   sudo scripts/install.sh                 安装二进制 + 权限 + units（不 enable）
#   sudo scripts/install.sh --enable        额外 enable mirage-sync.timer
#   sudo scripts/install.sh --init ...      安装后执行 mirage init（参数透传）
#   sudo scripts/install.sh --panel         额外安装并启用 mirage-panel.service（面板）
#   sudo scripts/install.sh --xray          使用 Xray 能力变体（scripts/../mirage-xray，含 gRPC 统计/配置下发）
#   sudo scripts/install.sh --uninstall     停止/禁用服务并删除 unit（保留配置与状态）
#
# 目录约定见 docs/design.md §6.1：/opt/mirage、/etc/mirage、/etc/mihomo、/var/lib/mirage。
set -euo pipefail

BIN_DEFAULT="$(pwd)/mirage"
BIN="${BIN:-$BIN_DEFAULT}"
MIRAGE_HOME=/opt/mirage
BIN_DIR="${MIRAGE_BIN_DIR:-/usr/local/bin}"
BIN_LINK="$BIN_DIR/mirage"
CONF_DIR=/etc/mirage
MIHOMO_DIR=/etc/mihomo
STATE_DIR=/var/lib/mirage
UNIT_DIR=/etc/systemd/system
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="${DEPLOY_DIR:-$(dirname "$SCRIPT_DIR")/deploy}"
DO_INIT=0
DO_ENABLE=0
DO_PANEL=0
DO_XRAY=0
UNINSTALL=0
INIT_ARGS=()

usage() {
	sed -n '2,14p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

while [[ $# -gt 0 ]]; do
	case "$1" in
	--init)
		DO_INIT=1
		shift
		;;
	--enable)
		DO_ENABLE=1
		shift
		;;
	--panel)
		DO_PANEL=1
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
	-h | --help)
		usage
		exit 0
		;;
	*)
		if [[ $DO_INIT -eq 1 ]]; then
			INIT_ARGS+=("$1")
			shift
		else
			echo "未知参数: $1（--init 之后的参数会透传给 mirage init）" >&2
			exit 64
		fi
		;;
	esac
done

if [[ $DO_XRAY -eq 1 && "$BIN" == "$BIN_DEFAULT" ]]; then
	BIN="$(pwd)/mirage-xray"
fi
if [[ $DO_XRAY -eq 1 && ! -f "$BIN" && ! -f "$BIN_DEFAULT" ]]; then
	echo "提示：--xray 需要 Xray 能力变体二进制；可先执行 make build-xray BIN=mirage-xray" >&2
fi

if [[ $EUID -ne 0 ]]; then
	echo "需要 root 权限运行（sudo $0 ...）" >&2
	exit 1
fi

if [[ $UNINSTALL -eq 1 ]]; then
	systemctl disable --now mirage-sync.timer 2>/dev/null || true
	systemctl stop mirage-sync.service 2>/dev/null || true
	systemctl disable --now mirage-panel.service 2>/dev/null || true
	rm -f "$UNIT_DIR/mirage-sync.service" "$UNIT_DIR/mirage-sync.timer" "$UNIT_DIR/mirage-panel.service"
	systemctl daemon-reload
	if [[ -L "$BIN_LINK" && "$(readlink "$BIN_LINK")" == "$MIRAGE_HOME/mirage" ]]; then
		rm -f "$BIN_LINK"
	fi
	rm -rf "$MIRAGE_HOME"
	echo "已卸载 units 与 $MIRAGE_HOME（含 $BIN_LINK）；已保留 $CONF_DIR、$STATE_DIR 与 $MIHOMO_DIR。"
	echo "如需彻底清理：rm -rf $CONF_DIR $STATE_DIR $MIHOMO_DIR"
	exit 0
fi

if [[ ! -f "$BIN" ]]; then
	echo "找不到二进制：$BIN（先执行 make build 或 make build-xray BIN=mirage-xray，或用 BIN=/path/to/mirage 指定）" >&2
	exit 1
fi
if [[ ! -f "$DEPLOY_DIR/mirage-sync.service" ]]; then
	echo "找不到 deploy/ 目录：$DEPLOY_DIR" >&2
	exit 1
fi

install -d -m 0755 "$MIRAGE_HOME"
install -m 0755 "$BIN" "$MIRAGE_HOME/mirage"
install -d -m 0755 "$BIN_DIR"
ln -sfn "$MIRAGE_HOME/mirage" "$BIN_LINK"

install -d -m 0700 "$CONF_DIR"
install -d -m 0700 "$STATE_DIR"
install -d -m 0750 "$MIHOMO_DIR"
if getent group mihomo >/dev/null 2>&1; then
	chgrp mihomo "$MIHOMO_DIR"
else
	echo "提示：系统组 mihomo 不存在，跳过 /etc/mihomo 属组设置；" >&2
	echo "      Mirage 会把 live config 属主设为 root:mihomo（组缺失时仅警告）。" >&2
fi

# 不覆盖用户已有配置。--init 时三份输入交给 mirage init 生成：若先播种 patches.yaml，
# init 会因“输入文件已存在”拒绝（首次安装的常见路径）。已有 sources/overlay 时跳过 init，
# 避免误覆盖用户配置。
if [[ $DO_INIT -eq 1 && ( -f "$CONF_DIR/sources.yaml" || -f "$CONF_DIR/overlay.yaml" ) ]]; then
	echo "提示：$CONF_DIR 下已有 sources.yaml/overlay.yaml，跳过 --init（如需重建请先备份，再运行 mirage init --force）。" >&2
	DO_INIT=0
fi
if [[ $DO_INIT -eq 0 && ! -f "$CONF_DIR/patches.yaml" ]]; then
	install -m 0600 "$DEPLOY_DIR/patches.example.yaml" "$CONF_DIR/patches.yaml"
fi
if [[ $DO_INIT -eq 0 && ! -f "$CONF_DIR/sources.yaml" ]]; then
	echo "提示：$CONF_DIR/sources.yaml 不存在，可执行 sudo $MIRAGE_HOME/mirage init 生成。" >&2
fi

install -m 0644 "$DEPLOY_DIR/mirage-sync.service" "$UNIT_DIR/mirage-sync.service"
install -m 0644 "$DEPLOY_DIR/mirage-sync.timer" "$UNIT_DIR/mirage-sync.timer"

# 面板（P6）：unit 常驻；panel.yaml 缺失时播种示例（0600），需用户改 controller/secret 后再启用。
if [[ $DO_PANEL -eq 1 ]]; then
	if [[ ! -f "$CONF_DIR/panel.yaml" ]]; then
		install -m 0600 "$DEPLOY_DIR/panel.example.yaml" "$CONF_DIR/panel.yaml"
		echo "提示：已生成 $CONF_DIR/panel.yaml（含占位 secret），请修改 core.controller/secret 后再启动面板。" >&2
	fi
	install -m 0644 "$DEPLOY_DIR/mirage-panel.service" "$UNIT_DIR/mirage-panel.service"
fi
systemctl daemon-reload

if [[ $DO_INIT -eq 1 ]]; then
	"$MIRAGE_HOME/mirage" init --dir "$CONF_DIR" "${INIT_ARGS[@]}"
fi
if [[ $DO_PANEL -eq 1 && $DO_ENABLE -eq 1 ]]; then
	systemctl enable --now mirage-panel.service
	echo "已启用 mirage-panel.service（面板默认监听 127.0.0.1:8081；对外暴露前请启用 auth 并配置 HTTPS 反代）。"
fi
if [[ $DO_ENABLE -eq 1 ]]; then
	systemctl enable --now mirage-sync.timer
	echo "已启用 mirage-sync.timer："
	systemctl list-timers mirage-sync.timer --no-pager || true
fi

echo "安装完成：$MIRAGE_HOME/mirage"
if [[ $DO_XRAY -eq 1 ]]; then
	echo "  变体：Xray 能力构建（mihomo + xray gRPC 统计/配置下发）"
fi
echo "  命令入口：$BIN_LINK（软链）"
echo "  输入配置：$CONF_DIR（0700，文件 0600）"
echo "  live 配置：$MIHOMO_DIR（mihomo -d 目录）"
echo "  状态目录：$STATE_DIR"
echo "  下一步：sudo $MIRAGE_HOME/mirage sync --dry-run   # 首次预览"

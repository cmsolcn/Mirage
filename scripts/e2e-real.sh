#!/usr/bin/env bash
# Mirage 真机 E2E（手动执行，不进 CI；design §12.6 / plan M8）。
#
# 会访问真实订阅地址并启动真实 mihomo，但只在临时目录中操作、默认关闭 TUN，
# 不会修改本机 /etc 或路由。请在你自己的 VPS（或专门测试机）上以 root 执行。
#
# 用法:
#   sudo scripts/e2e-real.sh --url https://panel.example.com:2096/mihomo/SUBID \
#        --mihomo /usr/local/bin/mihomo [--with-tun] [--keep]
set -euo pipefail

usage() {
	cat <<'EOF'
用法: sudo scripts/e2e-real.sh --url <订阅URL> [--mihomo <路径>] [--with-tun] [--keep]

  --url        3x-ui 订阅 URL（必需；建议使用专门给测试机建的 sub，勿与手机复用）
  --mihomo     mihomo 二进制路径（默认在 PATH 中查找）
  --geodata    Country.mmdb / GeoIP.dat 路径（可选；缺省自动探测，找不到会移除 GEOIP 规则）
  --with-tun   使用 overlay 中的 TUN 配置（会改动路由；仅在目标 VPS 做 POC-4 时使用）
  --keep       保留临时目录便于排查（默认清理）
EOF
}

die() {
	echo "e2e: $*" >&2
	exit 1
}

URL=""
MIHOMO=""
GEODATA=""
WITH_TUN=0
KEEP=0
while [[ $# -gt 0 ]]; do
	case "$1" in
	--url)
		URL="${2:-}"
		shift 2
		;;
	--mihomo)
		MIHOMO="${2:-}"
		shift 2
		;;
	--geodata)
		GEODATA="${2:-}"
		shift 2
		;;
	--with-tun)
		WITH_TUN=1
		shift
		;;
	--keep)
		KEEP=1
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		die "未知参数: $1"
		;;
	esac
done

[[ $EUID -eq 0 ]] || die "需要 root（mihomo 启动/终止与目录权限）"
command -v curl >/dev/null || die "需要 curl（Debian: apt-get install -y curl）"
command -v make >/dev/null || die "需要 make（Debian: apt-get install -y make）"
command -v sha256sum >/dev/null || die "需要 coreutils（sha256sum）"
[[ -n "$URL" ]] || {
	usage
	exit 64
}
MIHOMO="${MIHOMO:-$(command -v mihomo || true)}"
[[ -n "$MIHOMO" && -x "$MIHOMO" ]] || die "找不到可执行的 mihomo（用 --mihomo 指定）"
[[ -x "$MIHOMO" ]] || die "mihomo 不可执行: $MIHOMO"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/mirage"
WORK="$(mktemp -d /tmp/mirage-e2e.XXXXXX)"
INPUT="$WORK/input"
HOME_DIR="$WORK/mihomo-home"
STATE="$WORK/state"
MIHOMO_PID=""
PASS=0
FAIL=0

cleanup() {
	if [[ -n "$MIHOMO_PID" ]]; then
		kill "$MIHOMO_PID" 2>/dev/null || true
		wait "$MIHOMO_PID" 2>/dev/null || true
	fi
	if [[ $KEEP -eq 1 ]]; then
		echo "e2e: 保留临时目录 $WORK"
	else
		rm -rf "$WORK"
	fi
}
trap cleanup EXIT

check() {
	local name="$1"
	shift
	if "$@"; then
		echo "  PASS  $name"
		PASS=$((PASS + 1))
	else
		echo "  FAIL  $name" >&2
		FAIL=$((FAIL + 1))
	fi
}

sha() {
	sha256sum "$1" | cut -d' ' -f1
}

echo "== 构建 =="
make -C "$ROOT" build

mkdir -p "$INPUT" "$HOME_DIR" "$STATE"

echo "== init =="
"$BIN" init --non-interactive --url "$URL" --dir "$INPUT"

# 沙箱化：live 与 state 都放进临时目录；默认关闭 TUN、错开常用端口。
sed -i \
	-e "s#config_path: \"/etc/mihomo/config.yaml\"#config_path: \"$HOME_DIR/config.yaml\"#" \
	-e "s#dir: \"/var/lib/mirage\"#dir: \"$STATE\"#" \
	"$INPUT/sources.yaml"
sed -i \
	-e 's#mixed-port: 7890#mixed-port: 17890#' \
	-e 's#external-controller: 127.0.0.1:9090#external-controller: 127.0.0.1:19090#' \
	"$INPUT/overlay.yaml"
if [[ $WITH_TUN -eq 0 ]]; then
	# overlay 中第一个 "  enable: true" 是 tun.enable，改为 false 避免改动本机网络。
	sed -i '0,/^  enable: true$/s//  enable: false/' "$INPUT/overlay.yaml"
fi
# geodata（Country.mmdb / geoip.metadb / GeoIP.dat）：mihomo -t 在规则含 GEOIP 时需要。
# 首次运行 mihomo 会尝试联网下载，受限网络会卡住直到超时；因此沙箱优先预置 geodata，
# 找不到时把 GEOIP 规则换成等价的本地 IP 段规则，不依赖联网（不影响流水线验证）。
GEO_MODE=""
if [[ -n "$GEODATA" ]]; then
	[[ -f "$GEODATA" ]] || die "--geodata 文件不存在: $GEODATA"
	# mihomo v1.19 在 Linux 下按大小写查找 Country.mmdb；部分安装（如旧生产）文件名是小写 country.mmdb，
	# 直接 cp 会让 mihomo -t 找不到 MMDB 并尝试联网下载（受限网络会超时）。统一规范为 Country.mmdb。
	geo_name="$(basename "$GEODATA")"
	case "$geo_name" in
	country.mmdb | Country.mmdb) geo_name="Country.mmdb" ;;
	esac
	cp "$GEODATA" "$HOME_DIR/$geo_name"
	GEO_MODE="使用预置 geodata: $GEODATA（安装为 $geo_name）"
else
	for cand in "$(dirname "$MIHOMO")/Country.mmdb" "$(dirname "$MIHOMO")/geoip.metadb" \
		"/etc/mihomo/Country.mmdb" "/etc/mihomo/geoip.metadb" "/etc/mihomo/GeoIP.dat"; do
		if [[ -f "$cand" ]]; then
			cp "$cand" "$HOME_DIR/$(basename "$cand")"
			GEO_MODE="自动使用 geodata: $cand"
			break
		fi
	done
	if [[ -z "$GEO_MODE" ]]; then
		sed -i 's#^  - GEOIP,CN,DIRECT#  - IP-CIDR,127.0.0.0/8,DIRECT#' "$INPUT/overlay.yaml"
		GEO_MODE="未找到 geodata，已把 GEOIP 规则替换为 IP-CIDR（可用 --geodata 预置）"
		echo "e2e: 警告：$GEO_MODE"
	fi
fi
echo "e2e: geodata: $GEO_MODE"
SECRET="$(grep -E '^secret:' "$INPUT/overlay.yaml" | head -1 | sed -E 's/^secret: *"?([^"]+)"?/\1/')"
CONTROLLER="127.0.0.1:19090"

SYNC=("$BIN" sync --dir "$INPUT" --config "$HOME_DIR/config.yaml" --state-dir "$STATE" --mihomo "$MIHOMO")

echo "== 1. dry-run + 真实 mihomo -t =="
"${SYNC[@]}" --dry-run >"$WORK/candidate.yaml"
check "dry-run 生成候选配置" test -s "$WORK/candidate.yaml"
check "mihomo -t 通过候选配置" "$MIHOMO" -t -d "$HOME_DIR" -f "$WORK/candidate.yaml"

echo "== 2. 首次同步（--no-reload 写 live）=="
"${SYNC[@]}" --no-reload
check "live 已存在且非空" test -s "$HOME_DIR/config.yaml"
LIVE_SHA1="$(sha "$HOME_DIR/config.yaml")"

echo "== 3. 启动 mihomo 并等待 controller =="
"$MIHOMO" -d "$HOME_DIR" >"$WORK/mihomo.log" 2>&1 &
MIHOMO_PID=$!
READY=0
for _ in $(seq 1 30); do
	if curl -fsS -H "Authorization: Bearer $SECRET" "http://$CONTROLLER/version" >/dev/null 2>&1; then
		READY=1
		break
	fi
	sleep 0.5
done
check "controller 就绪 ($CONTROLLER)" test "$READY" -eq 1

echo "== 4. 完整同步（重载 + 探测）=="
"${SYNC[@]}"
check "重载后 live 仍非空" test -s "$HOME_DIR/config.yaml"
check "state 记录 ok" grep -q '"last_result": "ok"' "$STATE/state.json"
LIVE_SHA2="$(sha "$HOME_DIR/config.yaml")"

echo "== 5. 幂等 no-op =="
NOOP_OUT="$WORK/noop.out"
"${SYNC[@]}" >"$NOOP_OUT" 2>&1
check "第二次同步为 no-op" grep -q "no-op" "$NOOP_OUT"
check "no-op 不改 live" test "$LIVE_SHA2" = "$(sha "$HOME_DIR/config.yaml")"

echo "== 6. 故障演练：面板不可达 =="
cp -r "$INPUT" "$WORK/bad-input"
sed -i -E 's#^  url: .*#  url: "http://127.0.0.1:1/mihomo/FAKE"#' "$WORK/bad-input/sources.yaml"
set +e
"$BIN" sync --dir "$WORK/bad-input" --config "$HOME_DIR/config.yaml" --state-dir "$STATE" --mihomo "$MIHOMO" >"$WORK/bad1.out" 2>&1
BAD_CODE=$?
"$BIN" sync --dir "$WORK/bad-input" --config "$HOME_DIR/config.yaml" --state-dir "$STATE" --mihomo "$MIHOMO" --no-reload >"$WORK/bad2.out" 2>&1
BAD_NORELOAD_CODE=$?
set -e
check "面板不可达正常模式退出 75" test "$BAD_CODE" -eq 75
check "面板不可达 live 不变" test "$LIVE_SHA2" = "$(sha "$HOME_DIR/config.yaml")"
check "--no-reload 下失败退出 0（保留旧 live）" test "$BAD_NORELOAD_CODE" -eq 0

echo "== 7. 恢复并确认状态 =="
"${SYNC[@]}" --force >/dev/null 2>&1 || die "恢复同步失败"
check "恢复后 live 与候选一致" test "$(sha "$HOME_DIR/config.yaml")" = "$LIVE_SHA1"
check "日志无 secret 泄露" bash -c "! grep -q '$SECRET' '$WORK'/*.out '$WORK'/mihomo.log 2>/dev/null"

echo
echo "e2e-real: PASS=$PASS FAIL=$FAIL"
[[ $FAIL -eq 0 ]] || die "存在失败项，请保留日志排查"
TUN_STATE="未启用（如需 POC-4 TUN 冒烟请加 --with-tun 并在目标 VPS 执行）"
if [[ $WITH_TUN -eq 1 ]]; then
	TUN_STATE="已启用"
fi
echo "e2e-real: OK（TUN: $TUN_STATE）"

#!/usr/bin/env bash
# Mirage 面板性能与内存预算验证（P7，design §16.4/§16.11）
#
# 用法：
#   scripts/perf.sh [--connections N] [--duration SEC] [--soak SEC] [--sse-clients N] [--port PORT] [--out FILE]
#
# 行为：
#   1. 构建二进制，以 mock 内核启动 serve（--mock-core --mock-connections N --pprof）
#   2. 预热后测量 /api/v1/connections、/api/v1/overview 的 p50/p95 延迟与响应体大小
#   3. 开 N 个 SSE 客户端 + 持续请求，测量 RSS/goroutine/CPU
#   4. --soak 时按 5s 采样 RSS/goroutine，输出增长趋势，并抓 heap profile
#   5. 结果打印到 stdout；--out 额外写一份
set -euo pipefail

CONNS=5000
DURATION=15
SOAK=0
SSE_CLIENTS=10
PORT=18095
OUT=""
while [ $# -gt 0 ]; do
  case "$1" in
    --connections) CONNS="$2"; shift 2 ;;
    --duration) DURATION="$2"; shift 2 ;;
    --soak) SOAK="$2"; shift 2 ;;
    --sse-clients) SSE_CLIENTS="$2"; shift 2 ;;
    --port) PORT="$2"; shift 2 ;;
    --out) OUT="$2"; shift 2 ;;
    -h|--help) sed -n '2,14p' "$0"; exit 0 ;;
    *) echo "未知参数: $1" >&2; exit 64 ;;
  esac
done

command -v curl >/dev/null || { echo "需要 curl" >&2; exit 71; }
command -v python3 >/dev/null || { echo "需要 python3" >&2; exit 71; }
cd "$(dirname "$0")/.."
[ -x ./mirage ] || { echo "缺少 ./mirage，先 make build" >&2; exit 71; }

WORK=$(mktemp -d /tmp/mirage-perf.XXXXXX)
LOG="$WORK/serve.log"
PID=""
cleanup() {
  [ -n "$PID" ] && kill "$PID" 2>/dev/null || true
  wait 2>/dev/null || true
  rm -rf "$WORK"
}
trap cleanup EXIT

./mirage serve --mock-core --mock-connections "$CONNS" --listen "127.0.0.1:$PORT" --pprof >"$LOG" 2>&1 &
PID=$!
BASE="http://127.0.0.1:$PORT"
PPROF="http://127.0.0.1:6060"
for _ in $(seq 1 60); do
  curl -sf -o /dev/null "$BASE/api/v1/meta" && break
  sleep 0.2
done
curl -sf -o /dev/null "$BASE/api/v1/meta" || { echo "面板启动失败" >&2; tail -5 "$LOG" >&2; exit 1; }

rss_kb() { awk '/VmRSS/{print $2}' "/proc/$PID/status" 2>/dev/null || echo 0; }
cpu_ticks() { awk '{print $14+$15}' "/proc/$PID/stat" 2>/dev/null || echo 0; }
goroutines() { curl -s --max-time 3 "$PPROF/debug/pprof/goroutine?debug=1" 2>/dev/null | head -1 | awk '{print $4}'; }

latency_stats() {
  local url="$1" n="${2:-40}"
  python3 - "$url" "$n" <<'PY'
import subprocess, sys, statistics
url, n = sys.argv[1], int(sys.argv[2])
vals, size = [], 0
for _ in range(n):
    out = subprocess.run(["curl","-s","-o","/dev/null","-w","%{time_total} %{size_download}",url],
                         capture_output=True, text=True).stdout.split()
    vals.append(float(out[0])); size = int(out[1])
vals.sort()
p95 = vals[min(len(vals)-1, int(len(vals)*0.95))]
print(f"{statistics.median(vals)*1000:.2f}ms p95={p95*1000:.2f}ms body={size}B")
PY
}

# 预热
for _ in $(seq 1 20); do curl -sf -o /dev/null "$BASE/api/v1/connections" || true; done
BASE_RSS=$(rss_kb); BASE_GORO=$(goroutines)
CONN_LAT=$(latency_stats "$BASE/api/v1/connections")
OVERVIEW_LAT=$(latency_stats "$BASE/api/v1/overview")
FILTER_LAT=$(latency_stats "$BASE/api/v1/connections?search=github&limit=100")
CPU0=$(cpu_ticks)

# 并发负载：SSE 客户端 + 持续请求
pids=()
for _ in $(seq 1 "$SSE_CLIENTS"); do
  curl -sN --max-time "$DURATION" "$BASE/api/v1/events" >/dev/null 2>&1 &
  pids+=($!)
done
REQ=0
END=$(( $(date +%s) + DURATION ))
while [ "$(date +%s)" -lt "$END" ]; do
  curl -sf -o /dev/null "$BASE/api/v1/connections?limit=100" || true
  curl -sf -o /dev/null "$BASE/api/v1/overview" || true
  REQ=$((REQ+2))
  # 约 10 请求/秒，贴近真实页面轮询（SSE 承担大流量，REST 仅小载荷）
  sleep 0.1
done
wait "${pids[@]}" 2>/dev/null || true
LOAD_RSS=$(rss_kb); LOAD_GORO=$(goroutines); CPU1=$(cpu_ticks)
CPU_PCT=$(python3 -c "print(f'{(($CPU1-$CPU0)/100)/$DURATION*100:.1f}')")

{
  echo "== Mirage 面板 perf (mock core) =="
  echo "date=$(date -u +%Y-%m-%dT%H:%M:%SZ) kernel=$(uname -r) cpu_cores=$(nproc)"
  echo "connections=$CONNS sse_clients=$SSE_CLIENTS duration=${DURATION}s reqs=$REQ"
  echo "latency: connections $CONN_LAT | overview $OVERVIEW_LAT | filtered $FILTER_LAT"
  echo "rss: baseline=${BASE_RSS}KB load=${LOAD_RSS}KB delta=$((LOAD_RSS-BASE_RSS))KB"
  echo "goroutines: baseline=$BASE_GORO load=$LOAD_GORO"
  echo "cpu: ${CPU_PCT}% ($(( CPU1-CPU0 )) ticks / ${DURATION}s)"
} | tee "$WORK/summary.txt"

if [ "$SOAK" -gt 0 ]; then
  echo "-- soak ${SOAK}s：保持 SSE 负载 + 1rps overview，每 5s 采样 RSS/goroutine --"
  soak_pids=()
  for _ in $(seq 1 "$SSE_CLIENTS"); do
    curl -sN --max-time "$SOAK" "$BASE/api/v1/events" >/dev/null 2>&1 &
    soak_pids+=($!)
  done
  : > "$WORK/soak.csv"
  echo "t_s,rss_kb,goroutines" >> "$WORK/soak.csv"
  for ((t=0; t<=SOAK; t+=5)); do
    printf '%s,%s,%s\n' "$t" "$(rss_kb)" "$(goroutines)" >> "$WORK/soak.csv"
    curl -sf -o /dev/null "$BASE/api/v1/overview" || true
    sleep 5
  done
  wait "${soak_pids[@]}" 2>/dev/null || true
  python3 - "$WORK/soak.csv" <<'PY' | tee -a "$WORK/summary.txt"
import csv, sys
rows = list(csv.DictReader(open(sys.argv[1])))
rss = [int(r["rss_kb"]) for r in rows]
gor = [int(r["goroutines"]) for r in rows]
print(f"soak: samples={len(rows)} duration={rows[-1]['t_s']}s "
      f"rss_start={rss[0]}KB rss_end={rss[-1]}KB max={max(rss)}KB "
      f"growth={rss[-1]-rss[0]}KB goroutines_start={gor[0]} end={gor[-1]}")
PY
  curl -s --max-time 10 "$PPROF/debug/pprof/heap?gc=1" -o "$WORK/heap.pprof" || true
  if [ -s "$WORK/heap.pprof" ]; then
    echo "-- heap top（inuse_space，前 8 行）--"
    go tool pprof -top -inuse_space ./mirage "$WORK/heap.pprof" 2>/dev/null | sed -n '1,10p' | tee -a "$WORK/summary.txt" || true
  fi
fi

[ -n "$OUT" ] && cp "$WORK/summary.txt" "$OUT" && echo "written: $OUT"
[ -n "$OUT" ] && [ -f "$WORK/soak.csv" ] && cp "$WORK/soak.csv" "$OUT.soak.csv" && echo "written: $OUT.soak.csv"
exit 0

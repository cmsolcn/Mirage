import { createMemo, createSignal, Show } from "solid-js";
import { api } from "../api";
import { fmtTime } from "../format";
import type { LogEntry } from "../api";

const KERNEL_LEVELS = ["silent", "error", "warning", "info", "debug"];

// 日志页：SSE 实时日志 + 本地过滤 + 内核日志级别热更新（P2 交互）。
export default function LogsPage(props: { logs: LogEntry[] }) {
  const [level, setLevel] = createSignal("");
  const [kernelLevel, setKernelLevel] = createSignal("info");
  const [error, setError] = createSignal("");
  const filtered = createMemo(() => {
    const want = level();
    if (!want) return props.logs;
    return props.logs.filter((l) => l.level.toLowerCase() === want);
  });

  const applyLevel = async (value: string) => {
    setError("");
    try {
      await api.setLogLevel(value);
      setKernelLevel(value);
    } catch (e: unknown) {
      setError(String(e));
    }
  };

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <section class="panel">
        <div class="panel-head">
          <h2>日志</h2>
          <div class="toolbar-inline">
            <span class="muted">内核级别</span>
            <select
              class="input input-sm"
              value={kernelLevel()}
              onChange={(e) => applyLevel(e.currentTarget.value)}
            >
              {KERNEL_LEVELS.map((lv) => (
                <option value={lv}>{lv}</option>
              ))}
            </select>
            <span class="muted">过滤</span>
            <select class="input input-sm" value={level()} onChange={(e) => setLevel(e.currentTarget.value)}>
              <option value="">全部</option>
              <option value="debug">debug</option>
              <option value="info">info</option>
              <option value="warning">warning</option>
              <option value="error">error</option>
            </select>
            <span class="muted">{filtered().length} 条</span>
          </div>
        </div>
        <div class="log-list">
          {filtered()
            .slice()
            .reverse()
            .map((l) => (
              <div class="log-row">
                <span class="muted">{fmtTime(l.time)}</span>
                <span classList={{ "log-level": true, [`level-${l.level.toLowerCase()}`]: true }}>{l.level}</span>
                <span class="log-msg">{l.message}</span>
              </div>
            ))}
        </div>
      </section>
    </div>
  );
}

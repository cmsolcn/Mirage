import { createMemo, createSignal } from "solid-js";
import { fmtTime } from "../format";
import type { LogEntry } from "../api";

// 日志页：SSE 实时日志 + 级别过滤（最多保留 500 条）。
export default function LogsPage(props: { logs: LogEntry[] }) {
  const [level, setLevel] = createSignal("");
  const filtered = createMemo(() => {
    const want = level();
    if (!want) return props.logs;
    return props.logs.filter((l) => l.level.toLowerCase() === want);
  });
  return (
    <div class="page">
      <section class="panel">
        <div class="panel-head">
          <h2>日志</h2>
          <div class="toolbar-inline">
            <select class="input" value={level()} onChange={(e) => setLevel(e.currentTarget.value)}>
              <option value="">全部级别</option>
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

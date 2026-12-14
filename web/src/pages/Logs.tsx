import { createMemo, createSignal, Show } from "solid-js";
import { api } from "../api";
import { fmtTime } from "../format";
import { t } from "../i18n";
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
    return props.logs.filter((item) => item.level.toLowerCase() === want);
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
        <div class="error-banner" role="alert">
          {error()}
        </div>
      </Show>
      <section class="panel" aria-labelledby="logs-title">
        <div class="panel-head">
          <h2 id="logs-title">{t("logs.title")}</h2>
          <div class="toolbar-inline">
            <label class="muted" for="kernel-level">
              {t("logs.kernelLevel")}
            </label>
            <select
              id="kernel-level"
              class="input input-sm"
              value={kernelLevel()}
              onChange={(e) => applyLevel(e.currentTarget.value)}
            >
              {KERNEL_LEVELS.map((lv) => (
                <option value={lv}>{lv}</option>
              ))}
            </select>
            <label class="muted" for="log-filter">
              {t("logs.filter")}
            </label>
            <select
              id="log-filter"
              class="input input-sm"
              value={level()}
              onChange={(e) => setLevel(e.currentTarget.value)}
            >
              <option value="">{t("logs.all")}</option>
              <option value="debug">debug</option>
              <option value="info">info</option>
              <option value="warning">warning</option>
              <option value="error">error</option>
            </select>
            <span class="muted">{t("logs.count", { n: filtered().length })}</span>
          </div>
        </div>
        <div class="log-list" role="log" aria-live="polite">
          {filtered()
            .slice()
            .reverse()
            .map((entry) => (
              <div class="log-row">
                <span class="muted">{fmtTime(entry.time)}</span>
                <span classList={{ "log-level": true, [`level-${entry.level.toLowerCase()}`]: true }}>
                  {entry.level}
                </span>
                <span class="log-msg">{entry.message}</span>
              </div>
            ))}
        </div>
      </section>
    </div>
  );
}

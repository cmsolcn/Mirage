import { createMemo, createSignal, Show } from "solid-js";
import { api, type LogEntry } from "../api";
import { t } from "../i18n";
import { fmtTime } from "../format";
import { EmptyState, Select } from "../components/ui";

const KERNEL_LEVELS = ["silent", "error", "warning", "info", "debug"];

// 日志页：内核日志（SSE 推送）+ 级别过滤与热更新。
export default function LogsPage(props: { logs: LogEntry[] }) {
  const [level, setLevel] = createSignal("");
  const [kernelLevel, setKernelLevel] = createSignal("info");
  const [error, setError] = createSignal("");

  const filtered = createMemo(() => (level() ? props.logs.filter((log) => log.level === level()) : props.logs));

  const applyLevel = async (value: string) => {
    setError("");
    try {
      await api.setLogLevel(value);
      setKernelLevel(value);
    } catch (err) {
      setError(String(err));
    }
  };

  const kernelOptions = KERNEL_LEVELS.map((item) => ({ value: item, label: item }));
  const filterOptions = [{ value: "", label: t("logs.all") }, ...KERNEL_LEVELS.map((item) => ({ value: item, label: item }))];

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner" role="alert">{error()}</div>
      </Show>
      <section class="panel" aria-labelledby="logs-title">
        <div class="panel-head">
          <h2 id="logs-title">{t("logs.title")}</h2>
          <div class="toolbar-inline">
            <label class="field-label">
              {t("logs.kernelLevel")}
              <Select value={kernelLevel()} options={kernelOptions} size="sm" ariaLabel={t("logs.kernelLevel")} onChange={(value) => void applyLevel(value)} />
            </label>
            <label class="field-label">
              {t("logs.filter")}
              <Select value={level()} options={filterOptions} size="sm" ariaLabel={t("logs.filter")} onChange={setLevel} />
            </label>
            <span class="muted">{t("logs.count", { n: filtered().length })}</span>
          </div>
        </div>
        <Show when={filtered().length === 0}>
          <EmptyState icon="logs" title={t("logs.empty")} hint={t("logs.emptyHint")} />
        </Show>
        <div class="log-list" role="log" aria-live="polite">
          {filtered()
            .slice()
            .reverse()
            .map((log) => (
              <div class="log-row">
                <span class="muted">{fmtTime(log.time)}</span>
                <span class={`log-level level-${log.level}`}>{log.level}</span>
                <span class="log-msg">{log.message}</span>
              </div>
            ))}
        </div>
      </section>
    </div>
  );
}

import { createEffect, createMemo, createSignal, Show } from "solid-js";
import { api, type LogEntry } from "../api";
import { t } from "../i18n";
import { fmtTime } from "../format";
import { Button, EmptyState, Input, Select, toast } from "../components/ui";
import { downloadCSV, exportFilename } from "../export";
import { persistedChoice } from "../persist";

const KERNEL_LEVELS = ["silent", "error", "warning", "info", "debug"];

// 日志页：内核日志（SSE 推送）+ 级别过滤、搜索、暂停/继续、清空与自动滚动。
export default function LogsPage(props: { logs: LogEntry[] }) {
  const [level, setLevel] = persistedChoice("mirage.logs.level", "", ["", "silent", "error", "warning", "info", "debug"] as const);
  const [kernelLevel, setKernelLevel] = createSignal("info");
  const [query, setQuery] = createSignal("");
  const [paused, setPaused] = createSignal(false);
  const [frozen, setFrozen] = createSignal<LogEntry[]>([]);
  const [clearedAt, setClearedAt] = createSignal(0);
  const [error, setError] = createSignal("");
  let listEl: HTMLDivElement | undefined;

  const source = createMemo(() => (paused() ? frozen() : props.logs));
  const filtered = createMemo(() => {
    const q = query().trim().toLowerCase();
    const since = clearedAt();
    return source().filter((log) => {
      if (level() && log.level !== level()) return false;
      if (since && Date.parse(log.time) <= since) return false;
      if (q && !log.message.toLowerCase().includes(q)) return false;
      return true;
    });
  });

  const togglePause = () => {
    if (!paused()) {
      setFrozen(props.logs.slice());
      setPaused(true);
    } else {
      setPaused(false);
      setFrozen([]);
    }
  };

  const clear = () => {
    setClearedAt(Date.now());
    if (paused()) setFrozen([]);
  };

  const applyLevel = async (value: string) => {
    setError("");
    try {
      await api.setLogLevel(value);
      setKernelLevel(value);
    } catch (err) {
      setError(String(err));
    }
  };

  createEffect(() => {
    filtered().length;
    if (!paused() && listEl) listEl.scrollTop = listEl.scrollHeight;
  });

  const kernelOptions = KERNEL_LEVELS.map((item) => ({ value: item, label: item }));
  const filterOptions = [{ value: "", label: t("logs.all") }, ...KERNEL_LEVELS.map((item) => ({ value: item, label: item }))];

  const exportCSV = () => {
    const rows: (string | number)[][] = [
      [t("logs.thTime"), t("logs.thLevel"), t("logs.thMessage")],
      ...filtered().map((log) => [fmtTime(Date.parse(log.time)), log.level, log.message]),
    ];
    downloadCSV(exportFilename("logs", "csv"), rows);
    toast(t("logs.exported", { n: filtered().length }), "ok");
  };

  return (
    <div class="page">
      <div class="page-head">
        <div>
          <h2>{t("tab.logs")}</h2>
          <p class="sub">{t("pages.logsSub")}</p>
        </div>
      </div>
      <Show when={error()}>
        <div class="error-banner" role="alert">{error()}</div>
      </Show>
      <section class="panel" aria-labelledby="logs-title">
        <div class="panel-head">
          <h2 id="logs-title">{t("logs.listTitle")}</h2>
          <div class="toolbar-inline">
            <label class="field-label">
              {t("logs.kernelLevel")}
              <Select value={kernelLevel()} options={kernelOptions} size="sm" ariaLabel={t("logs.kernelLevel")} onChange={(value) => void applyLevel(value)} />
            </label>
            <Select value={level()} options={filterOptions} size="sm" ariaLabel={t("logs.filter")} onChange={setLevel} />
            <Input id="page-search" size="sm" value={query()} icon="search" placeholder={t("logs.searchPlaceholder")} ariaLabel={t("logs.searchPlaceholder")} onInput={setQuery} />
            <Button size="xs" variant={paused() ? "brand" : "ghost"} icon={paused() ? "play" : "pause"} onClick={togglePause}>
              {paused() ? t("logs.resume") : t("logs.pause")}
            </Button>
            <Button size="xs" variant="ghost" icon="trash" onClick={clear}>
              {t("logs.clear")}
            </Button>
            <Button size="xs" variant="ghost" icon="download" disabled={filtered().length === 0} onClick={exportCSV}>
              {t("logs.export")}
            </Button>
            <span class="muted">{t("logs.count", { n: filtered().length })}</span>
            <Show when={paused()}>
              <span class="badge warn">{t("logs.paused")}</span>
            </Show>
          </div>
        </div>
        <Show when={filtered().length === 0}>
          <EmptyState icon="logs" title={t("logs.empty")} hint={t("logs.emptyHint")} />
        </Show>
        <div ref={listEl} class="log-list" role="log" aria-live="polite">
          {filtered()
            .slice()
            .reverse()
            .map((log) => (
              <div class="log-row">
                <span class="muted">{fmtTime(Date.parse(log.time))}</span>
                <span class={`log-level level-${log.level}`}>{log.level}</span>
                <span class="log-msg">{log.message}</span>
              </div>
            ))}
        </div>
      </section>
    </div>
  );
}

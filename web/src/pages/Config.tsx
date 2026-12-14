import { createSignal, For, onMount, Show } from "solid-js";
import { api, type AuditEntry, type ConfigDiff } from "../api";
import { fmtTime } from "../format";
import { t } from "../i18n";

/** 配置页：双模式编辑（原文）+ 校验 + diff + 安全下发 + 审计（P3）。 */
export default function ConfigPage() {
  const [content, setContent] = createSignal("");
  const [original, setOriginal] = createSignal("");
  const [sha, setSha] = createSignal("");
  const [path, setPath] = createSignal("");
  const [error, setError] = createSignal("");
  const [notice, setNotice] = createSignal("");
  const [diff, setDiff] = createSignal<ConfigDiff | null>(null);
  const [history, setHistory] = createSignal<AuditEntry[]>([]);
  const [busy, setBusy] = createSignal(false);

  const load = async () => {
    setError("");
    try {
      const snap = await api.editConfig();
      setContent(snap.content);
      setOriginal(snap.content);
      setSha(snap.sha256);
      setPath(snap.path);
    } catch (err) {
      setError(String(err));
    }
  };
  const loadHistory = async () => {
    try {
      setHistory(await api.configHistory());
    } catch {
      /* 历史读取失败不阻塞编辑 */
    }
  };
  onMount(() => {
    void load();
    void loadHistory();
  });

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const validate = () =>
    run(async () => {
      await api.validateConfig(content());
      setNotice(t("config.validPassed"));
    });

  const makeDiff = () =>
    run(async () => {
      setDiff(await api.diffConfig(content()));
    });

  const apply = () =>
    run(async () => {
      if (!confirm(t("config.confirmApply"))) return;
      const res = await api.applyConfig(content());
      setNotice(res.message);
      if (res.applied && !res.rolled_back) {
        setOriginal(content());
        setSha(res.sha256_after);
        setDiff(null);
      }
      await loadHistory();
    });

  const reset = () => {
    setContent(original());
    setDiff(null);
    setNotice(t("config.restored"));
  };

  return (
    <div class="page config-page">
      <div class="page-head">
        <h2>{t("config.title")}</h2>
        <p class="sub">
          {t("config.sub", {
            path: path() || t("config.liveFallback"),
            sha: sha().slice(0, 12) || "-",
          })}
        </p>
      </div>

      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <Show when={notice()}>
        <div class="notice-banner">{notice()}</div>
      </Show>

      <div class="config-toolbar">
        <button type="button" onClick={() => void validate()} disabled={busy()}>
          {t("config.validate")}
        </button>
        <button type="button" onClick={() => void makeDiff()} disabled={busy()}>
          {t("config.diff")}
        </button>
        <button type="button" onClick={() => void apply()} disabled={busy()}>
          {t("config.apply")}
        </button>
        <button type="button" onClick={reset} disabled={busy()}>
          {t("config.reset")}
        </button>
      </div>

      <textarea
        class="config-editor"
        spellcheck={false}
        value={content()}
        onInput={(e) => setContent(e.currentTarget.value)}
      />

      <Show when={diff()}>
        {(d) => (
          <section class="panel">
            <h3>{t("config.diffTitle", { added: d().added, removed: d().removed })}</h3>
            <pre class="config-diff">{d().unified || t("config.diffSame")}</pre>
          </section>
        )}
      </Show>

      <section class="panel">
        <h3>{t("config.audit")}</h3>
        <table class="data-table">
          <thead>
            <tr>
              <th scope="col">{t("config.thTime")}</th>
              <th scope="col">{t("config.thActor")}</th>
              <th scope="col">{t("config.thResult")}</th>
              <th scope="col">{t("config.thSha")}</th>
              <th scope="col">{t("config.thMessage")}</th>
            </tr>
          </thead>
          <tbody>
            <For each={history()}>
              {(item) => (
                <tr>
                  <td class="mono">{fmtTime(item.time)}</td>
                  <td>{item.actor}</td>
                  <td>
                    <span class={`log-level ${item.result === "applied" ? "info" : "warning"}`}>{item.result}</span>
                  </td>
                  <td class="mono">
                    {(item.sha256_before ?? "-").slice(0, 8)} → {(item.sha256_after ?? "-").slice(0, 8)}
                  </td>
                  <td class="cell-ellipsis" title={item.message}>
                    {item.message ?? "-"}
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={history().length === 0}>
          <p class="empty">{t("config.emptyAudit")}</p>
        </Show>
      </section>
    </div>
  );
}

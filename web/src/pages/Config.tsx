import { createSignal, For, onMount, Show } from "solid-js";
import { api, type AuditEntry, type ConfigDiff, type RuntimeConfig } from "../api";
import { fmtTime } from "../format";
import { t } from "../i18n";
import { Badge, Button, Dialog, EmptyState, Select, Switch, toast } from "../components/ui";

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
  const [applyHint, setApplyHint] = createSignal("");
  const [runtime, setRuntime] = createSignal<RuntimeConfig | null>(null);
  const [runtimeBusy, setRuntimeBusy] = createSignal(false);
  const [cacheBusy, setCacheBusy] = createSignal("");
  const [isXray, setIsXray] = createSignal(false);
  const [confirming, setConfirming] = createSignal(false);
  // P12 备份与恢复：整包导出/导入订阅档案。
  const [bundle, setBundle] = createSignal<unknown | null>(null);
  const [bundleName, setBundleName] = createSignal("");
  const [importMode, setImportMode] = createSignal<"merge" | "replace">("merge");
  const [importing, setImporting] = createSignal(false);
  let fileInput: HTMLInputElement | undefined;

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
  const loadRuntime = async () => {
    try {
      setRuntime(await api.runtimeConfig());
    } catch {
      /* Xray 模式或未实现时忽略 */
    }
  };
  onMount(() => {
    void load();
    void loadHistory();
    void loadRuntime();
    api
      .meta()
      .then((m) => setIsXray(m.kind === "xray"))
      .catch(() => undefined);
  });

  const exportBackup = () => {
    const a = document.createElement("a");
    a.href = api.exportBackupURL;
    a.download = "";
    document.body.appendChild(a);
    a.click();
    a.remove();
    toast(t("config.backupExportHint"), "ok");
  };
  const pickBackup = () => fileInput?.click();
  const onBackupFile = async (event: Event) => {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    try {
      const parsed: unknown = JSON.parse(await file.text());
      if (!parsed || typeof parsed !== "object" || !Array.isArray((parsed as { profiles?: unknown }).profiles)) {
        throw new Error("invalid backup");
      }
      setBundle(parsed);
      setBundleName(file.name);
      setImportMode("merge");
    } catch {
      toast(t("config.backupInvalid"), "danger");
    }
  };
  const confirmImport = async () => {
    if (bundle() === null) return;
    setImporting(true);
    try {
      const res = await api.importBackup(importMode(), bundle());
      toast(t("config.backupDone", { imported: res.imported, skipped: res.skipped }), "ok");
      if (res.skipped > 0 && res.skipped_names?.length) {
        toast(t("config.backupSkipped", { names: res.skipped_names.join("、") }), "default");
      }
      setBundle(null);
    } catch (err) {
      toast(String(err), "danger");
    } finally {
      setImporting(false);
    }
  };

  const patchRuntime = async (patch: Partial<RuntimeConfig>) => {
    const current = runtime();
    if (!current) return;
    setRuntimeBusy(true);
    setError("");
    try {
      await api.patchRuntime(patch);
      setRuntime({ ...current, ...patch });
      toast(t("config.runtimeSaved"), "ok");
    } catch (err) {
      setError(String(err));
      toast(String(err), "danger");
    } finally {
      setRuntimeBusy(false);
    }
  };

  const flush = async (kind: "fakeip" | "dns") => {
    setCacheBusy(kind);
    try {
      if (kind === "fakeip") await api.flushFakeIP();
      else await api.flushDNSCache();
      toast(t(kind === "fakeip" ? "config.flushFakeIPDone" : "config.flushDNSDone"), "ok");
    } catch (err) {
      toast(String(err), "danger");
    } finally {
      setCacheBusy("");
    }
  };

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

  const apply = () => setConfirming(true);

  const doApply = () => {
    setApplyHint(t("config.applying"));
    let timer = 0;
    const poll = async () => {
      try {
        const progress = await api.applyProgress();
        if (progress.finished) {
          window.clearInterval(timer);
          return;
        }
        setApplyHint(t(`config.stage.${progress.stage}`));
      } catch {
        /* 进度查询失败不阻塞应用 */
      }
    };
    timer = window.setInterval(() => void poll(), 400);
    void poll();
    void run(async () => {
      setConfirming(false);
      const res = await api.applyConfig(content());
      setNotice(res.message);
      if (res.applied && !res.rolled_back) {
        toast(t("config.applied"), "ok");
        setOriginal(content());
        setSha(res.sha256_after);
        setDiff(null);
      } else if (res.rolled_back) {
        toast(t("config.applyRejected"), "danger");
      } else {
        toast(t("config.applyNoop"));
      }
      await loadHistory();
    }).finally(() => {
      window.clearInterval(timer);
      setApplyHint("");
    });
  };

  const reset = () => {
    setContent(original());
    setDiff(null);
    setNotice(t("config.restored"));
  };

  return (
    <div class="page config-page">
      <div class="page-head">
        <div>
        <h2>{t("config.title")}</h2>
        <p class="sub">
          {isXray()
            ? t("config.subXray", {
                path: path() || t("config.liveFallback"),
                sha: sha().slice(0, 12) || "-",
              })
            : t("config.sub", {
                path: path() || t("config.liveFallback"),
                sha: sha().slice(0, 12) || "-",
              })}
        </p>
        </div>
      </div>

      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <Show when={notice()}>
        <div class="notice-banner">{notice()}</div>
      </Show>

      <Show when={isXray()}>
        <div class="notice">{t("config.xrayNotice")}</div>
      </Show>

      <Show when={isXray() ? null : runtime()}>
        {(rt) => (
          <section class="panel">
            <div class="panel-head">
              <h2>{t("config.runtimeTitle")}</h2>
              <div class="toolbar-inline">
                <Badge>{t("config.runtimeLive")}</Badge>
                <Button size="xs" icon="trash" disabled={cacheBusy() === "fakeip"} onClick={() => void flush("fakeip")}>
                  {t("config.flushFakeIP")}
                </Button>
                <Button size="xs" variant="ghost" icon="trash" disabled={cacheBusy() === "dns"} onClick={() => void flush("dns")}>
                  {t("config.flushDNSCache")}
                </Button>
              </div>
            </div>
            <div class="runtime-grid">
              <label class="field-label">
                {t("config.mode")}
                <Select
                  value={rt().mode ?? "rule"}
                  disabled={runtimeBusy()}
                  ariaLabel={t("config.mode")}
                  onChange={(value) => void patchRuntime({ mode: value })}
                  options={[
                    { value: "rule", label: "rule" },
                    { value: "global", label: "global" },
                    { value: "direct", label: "direct" },
                  ]}
                />
              </label>
              <label class="field-label">
                {t("config.logLevel")}
                <Select
                  value={rt()["log-level"] ?? "info"}
                  disabled={runtimeBusy()}
                  ariaLabel={t("config.logLevel")}
                  onChange={(value) => void patchRuntime({ "log-level": value })}
                  options={["silent", "error", "warning", "info", "debug"].map((item) => ({ value: item, label: item }))}
                />
              </label>
              <label class="field-label">
                {t("config.mixedPort")}
                <input
                  class="input input-sm"
                  type="number"
                  value={rt()["mixed-port"] ?? 7890}
                  disabled={runtimeBusy()}
                  aria-label={t("config.mixedPort")}
                  onChange={(e) => void patchRuntime({ "mixed-port": Number(e.currentTarget.value) })}
                />
              </label>
              <label class="field-label">
                {t("config.bindAddress")}
                <input
                  class="input input-sm"
                  value={rt()["bind-address"] ?? "*"}
                  disabled={runtimeBusy()}
                  aria-label={t("config.bindAddress")}
                  onChange={(e) => void patchRuntime({ "bind-address": e.currentTarget.value })}
                />
              </label>
              <div class="field-label switch-row">
                {t("config.allowLan")}
                <Switch checked={rt()["allow-lan"] ?? false} disabled={runtimeBusy()} onChange={(checked) => void patchRuntime({ "allow-lan": checked })} />
              </div>
              <div class="field-label switch-row">
                {t("config.ipv6")}
                <Switch checked={rt().ipv6 ?? false} disabled={runtimeBusy()} onChange={(checked) => void patchRuntime({ ipv6: checked })} />
              </div>
              <div class="field-label switch-row">
                {t("config.tcpConcurrent")}
                <Switch
                  checked={rt()["tcp-concurrent"] ?? false}
                  disabled={runtimeBusy()}
                  onChange={(checked) => void patchRuntime({ "tcp-concurrent": checked })}
                />
              </div>
              <div class="field-label switch-row">
                {t("config.unifiedDelay")}
                <Switch
                  checked={rt()["unified-delay"] ?? false}
                  disabled={runtimeBusy()}
                  onChange={(checked) => void patchRuntime({ "unified-delay": checked })}
                />
              </div>
            </div>
            <p class="muted">{t("config.runtimeHint")}</p>
          </section>
        )}
      </Show>

      <Show when={applyHint()}>
        <div class="notice">{applyHint()}</div>
      </Show>

      <section class="panel editor-card">
        <div class="panel-head">
          <h2>{t("pages.editor")}</h2>
          <div class="toolbar-inline">
            <Button size="sm" icon="check" disabled={busy()} onClick={() => void validate()}>
              {t("config.validate")}
            </Button>
            <Button size="sm" icon="diff" disabled={busy()} onClick={() => void makeDiff()}>
              {t("config.diff")}
            </Button>
            <Button size="sm" variant="brand" icon="save" disabled={busy()} onClick={() => apply()}>
              {t("config.apply")}
            </Button>
            <Button size="sm" variant="ghost" icon="refresh" disabled={busy()} onClick={reset}>
              {t("config.reset")}
            </Button>
          </div>
        </div>
        <textarea
          class="config-editor"
          spellcheck={false}
          value={content()}
          onInput={(e) => setContent(e.currentTarget.value)}
        />
      </section>

      <Show when={diff()}>
        {(d) => (
          <section class="panel">
            <div class="panel-head">
              <h2>{t("config.diffTitle", { added: d().added, removed: d().removed })}</h2>
            </div>
            <pre class="config-diff">{d().unified || t("config.diffSame")}</pre>
          </section>
        )}
      </Show>

      <section class="panel">
        <div class="panel-head">
          <h2>{t("config.audit")}</h2>
        </div>
        <div class="table-wrap">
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
                    <Badge tone={item.result === "applied" ? "ok" : item.result === "no-op" ? "neutral" : "warn"}>
                      {item.result}
                    </Badge>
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
        </div>
        <Show when={history().length === 0}>
          <EmptyState icon="logs" title={t("config.emptyAudit")} />
        </Show>
      </section>

      <section class="panel" aria-labelledby="config-backup-title">
        <div class="panel-head">
          <h2 id="config-backup-title">{t("config.backupTitle")}</h2>
          <div class="toolbar-inline">
            <Button icon="download" size="sm" onClick={exportBackup}>
              {t("config.backupExport")}
            </Button>
            <Button icon="upload" size="sm" variant="ghost" onClick={pickBackup}>
              {t("config.backupImport")}
            </Button>
          </div>
        </div>
        <p class="card-subline">{t("config.backupHint")}</p>
        <input
          ref={fileInput}
          type="file"
          accept=".json,application/json"
          class="sr-only"
          aria-hidden="true"
          tabindex="-1"
          onChange={(e) => void onBackupFile(e)}
        />
      </section>

      <Dialog
        open={confirming()}
        title={t("config.apply")}
        icon="save"
        confirmIcon="save"
        confirmLabel={t("dialog.confirm")}
        cancelLabel={t("dialog.cancel")}
        danger
        busy={busy()}
        onCancel={() => setConfirming(false)}
        onConfirm={() => void doApply()}
      >
        <p>{t("config.confirmApply")}</p>
      </Dialog>

      <Dialog
        open={bundle() !== null}
        title={t("config.backupImportTitle")}
        icon="upload"
        confirmLabel={t("config.backupConfirm")}
        cancelLabel={t("dialog.cancel")}
        danger={importMode() === "replace"}
        busy={importing()}
        onCancel={() => setBundle(null)}
        onConfirm={() => void confirmImport()}
      >
        <p class="backup-file">{t("config.backupFile", { name: bundleName() })}</p>
        <div class="backup-modes">
          <label class="backup-mode">
            <input
              type="radio"
              name="backup-mode"
              checked={importMode() === "merge"}
              onChange={() => setImportMode("merge")}
            />
            <span>
              <strong>{t("config.backupModeMerge")}</strong>
              <em>{t("config.backupModeMergeHint")}</em>
            </span>
          </label>
          <label class="backup-mode">
            <input
              type="radio"
              name="backup-mode"
              checked={importMode() === "replace"}
              onChange={() => setImportMode("replace")}
            />
            <span>
              <strong>{t("config.backupModeReplace")}</strong>
              <em>{t("config.backupModeReplaceHint")}</em>
            </span>
          </label>
        </div>
      </Dialog>
    </div>
  );
}

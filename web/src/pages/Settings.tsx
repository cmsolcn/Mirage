import { createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { api, authAPI, type AuditAction, type DNSResult, type Meta, type PanelInfo } from "../api";
import { Badge, Button, Dialog, Icon, Input, Select, SkeletonRows, toast } from "../components/ui";
import { fmtTime, fmtUptime } from "../format";
import { locale, setLocale, t } from "../i18n";
import { ACCENT_OPTIONS, accent, setAccent, setThemeMode, themeMode, type ThemeMode } from "../theme";

const THEME_OPTIONS: { value: ThemeMode; icon: "monitor" | "sun" | "moon"; label: string }[] = [
  { value: "auto", icon: "monitor", label: "settings.theme.auto" },
  { value: "light", icon: "sun", label: "settings.theme.light" },
  { value: "dark", icon: "moon", label: "settings.theme.dark" },
];

/** DNS 查询测试支持的记录类型（P14，与后端白名单一致）。 */
const DNS_TYPES = ["A", "AAAA", "CNAME", "MX", "NS", "PTR", "TXT", "SRV", "HTTPS", "SVCB", "CAA"];

/** 设置页：外观与语言、网络工具（DNS 查询测试）、备份与恢复（P12 迁移）、关于（P13）。 */
export default function SettingsPage() {
  const [panel, setPanel] = createSignal<PanelInfo | null>(null);
  const [meta, setMeta] = createSignal<Meta | null>(null);
  const [user, setUser] = createSignal("");
  const [now, setNow] = createSignal(Date.now());
  // DNS 查询测试（P14）
  const [dnsName, setDnsName] = createSignal("");
  const [dnsType, setDnsType] = createSignal("A");
  const [dnsBusy, setDnsBusy] = createSignal(false);
  const [dnsResult, setDnsResult] = createSignal<DNSResult | null>(null);
  const [dnsError, setDnsError] = createSignal("");
  const isXray = () => meta()?.kind === "xray";
  // 备份与恢复（P12，原配置页迁移至此）
  const [bundle, setBundle] = createSignal<unknown | null>(null);
  const [bundleName, setBundleName] = createSignal("");
  const [importMode, setImportMode] = createSignal<"merge" | "replace">("merge");
  const [importing, setImporting] = createSignal(false);
  // 操作审计（O4/F5）
  const [auditActions, setAuditActions] = createSignal<AuditAction[]>([]);
  const [auditLoading, setAuditLoading] = createSignal(true);
  const [auditError, setAuditError] = createSignal("");
  let fileInput: HTMLInputElement | undefined;

  const loadAudit = async () => {
    setAuditLoading(true);
    setAuditError("");
    try {
      setAuditActions(await api.auditActions(30));
    } catch (err) {
      setAuditError(String(err));
    } finally {
      setAuditLoading(false);
    }
  };

  onMount(() => {
    void api.panelInfo().then(setPanel).catch(() => undefined);
    void api.meta().then(setMeta).catch(() => undefined);
    void authAPI
      .session()
      .then((s) => setUser(s.user ?? ""))
      .catch(() => undefined);
    void loadAudit();
    const timer = window.setInterval(() => setNow(Date.now()), 30000);
    onCleanup(() => window.clearInterval(timer));
  });

  const uptime = () => {
    const raw = panel()?.started_at;
    if (!raw) return "-";
    const ms = now() - Date.parse(raw);
    return Number.isFinite(ms) ? fmtUptime(ms / 1000) : "-";
  };

  const exportBackup = () => {
    const a = document.createElement("a");
    a.href = api.exportBackupURL;
    a.download = "";
    document.body.appendChild(a);
    a.click();
    a.remove();
    toast(t("settings.backupExportHint"), "ok");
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
      toast(t("settings.backupInvalid"), "danger");
    }
  };
  const confirmImport = async () => {
    if (bundle() === null) return;
    setImporting(true);
    try {
      const res = await api.importBackup(importMode(), bundle());
      toast(t("settings.backupDone", { imported: res.imported, skipped: res.skipped }), "ok");
      if (res.skipped > 0 && res.skipped_names?.length) {
        toast(t("settings.backupSkipped", { names: res.skipped_names.join("、") }), "default");
      }
      setBundle(null);
    } catch (err) {
      toast(String(err), "danger");
    } finally {
      setImporting(false);
    }
  };

  const rcodeTone = (rcode: string): "ok" | "neutral" | "danger" => {
    if (rcode === "NOERROR") return "ok";
    if (rcode === "NXDOMAIN") return "neutral";
    return "danger";
  };

  const runDNS = async () => {
    const name = dnsName().trim();
    if (!name) {
      setDnsError(t("settings.dns.emptyName"));
      setDnsResult(null);
      return;
    }
    setDnsBusy(true);
    setDnsError("");
    try {
      setDnsResult(await api.dnsQuery(name, dnsType()));
    } catch (err) {
      setDnsResult(null);
      setDnsError(`${t("settings.dns.error")}：${String(err)}`);
    } finally {
      setDnsBusy(false);
    }
  };

  const versionText = () => {
    const p = panel();
    if (!p) return "-";
    const commit = p.commit && p.commit !== "unknown" ? ` · ${p.commit.slice(0, 7)}` : "";
    return `${p.version || "-"}${commit}`;
  };

  return (
    <div class="page settings-page">
      <div class="page-head">
        <div>
          <h2>{t("settings.title")}</h2>
          <p class="sub">{t("settings.sub")}</p>
        </div>
      </div>

      <section class="panel" aria-labelledby="settings-appearance-title">
        <div class="panel-head">
          <h2 id="settings-appearance-title">{t("settings.appearance")}</h2>
        </div>
        <div class="settings-grid">
          <div class="settings-field">
            <span class="settings-label">
              {t("settings.theme")}
              <em>{t("settings.themeHint")}</em>
            </span>
            <div class="option-row" role="group" aria-label={t("settings.theme")}>
              <For each={THEME_OPTIONS}>
                {(opt) => (
                  <button
                    type="button"
                    class="option-card"
                    aria-pressed={themeMode() === opt.value}
                    title={t(opt.label)}
                    onClick={() => setThemeMode(opt.value)}
                  >
                    <Icon name={opt.icon} size={15} />
                    <span>{t(opt.label)}</span>
                  </button>
                )}
              </For>
            </div>
          </div>
          <div class="settings-field">
            <span class="settings-label">
              {t("settings.language")}
              <em>{t("settings.languageHint")}</em>
            </span>
            <div class="option-row" role="group" aria-label={t("settings.language")}>
              <button
                type="button"
                class="option-card"
                aria-pressed={locale() === "zh"}
                onClick={() => setLocale("zh")}
              >
                <Icon name="globe" size={15} />
                <span>中文</span>
              </button>
              <button
                type="button"
                class="option-card"
                aria-pressed={locale() === "en"}
                onClick={() => setLocale("en")}
              >
                <Icon name="globe" size={15} />
                <span>English</span>
              </button>
            </div>
          </div>
          <div class="settings-field settings-field-wide">
            <span class="settings-label">
              {t("settings.accent")}
              <em>{t("settings.accentHint")}</em>
            </span>
            <div class="option-row" role="group" aria-label={t("settings.accent")}>
              <For each={ACCENT_OPTIONS}>
                {(opt) => (
                  <button
                    type="button"
                    class="option-card"
                    aria-pressed={accent() === opt.value}
                    title={t(`accent.${opt.value}`)}
                    onClick={() => setAccent(opt.value)}
                  >
                    <span class="accent-swatch" style={`--swatch:${opt.color}`} aria-hidden="true" />
                    <span>{t(`accent.${opt.value}`)}</span>
                  </button>
                )}
              </For>
            </div>
          </div>
        </div>
      </section>

      <section class="panel" aria-labelledby="settings-tools-title">
        <div class="panel-head">
          <h2 id="settings-tools-title">{t("settings.tools")}</h2>
        </div>
        <p class="card-subline settings-hint">{t("settings.toolsHint")}</p>
        <div class="dns-form">
          <span class="settings-label dns-label">{t("settings.dns.title")}</span>
          <Show
            when={!isXray()}
            fallback={<p class="settings-note dns-xray">{t("settings.dns.xray")}</p>}
          >
            <div class="dns-controls">
              <Input
                value={dnsName()}
                placeholder={t("settings.dns.namePlaceholder")}
                icon="search"
                disabled={dnsBusy()}
                ariaLabel={t("settings.dns.name")}
                onInput={setDnsName}
                onEnter={() => void runDNS()}
              />
              <Select
                value={dnsType()}
                options={DNS_TYPES.map((ty) => ({ value: ty, label: ty }))}
                disabled={dnsBusy()}
                ariaLabel={t("settings.dns.type")}
                onChange={setDnsType}
              />
              <Button icon="search" size="sm" disabled={dnsBusy()} onClick={() => void runDNS()}>
                {dnsBusy() ? t("settings.dns.querying") : t("settings.dns.query")}
              </Button>
            </div>
            <p class="settings-hint dns-hint">{t("settings.dns.hint")}</p>
            <Show when={dnsError()}>
              <div class="error-banner dns-error" role="alert">{dnsError()}</div>
            </Show>
            <Show when={dnsResult()}>
              {(res) => (
                <div class="dns-result">
                  <div class="dns-result-head">
                    <span class="mono">{res().name}</span>
                    <Badge tone="neutral">{res().type}</Badge>
                    <span class="muted small">{t("settings.dns.rcode")}</span>
                    <Badge tone={rcodeTone(res().rcode)}>{res().rcode}</Badge>
                  </div>
                  <Show
                    when={res().answers.length > 0}
                    fallback={<p class="empty dns-empty">{t("settings.dns.empty")}</p>}
                  >
                    <div class="table-wrap">
                      <table class="data-table dns-table">
                        <thead>
                          <tr>
                            <th scope="col">{t("settings.dns.colType")}</th>
                            <th scope="col">{t("settings.dns.colName")}</th>
                            <th scope="col">{t("settings.dns.colTTL")}</th>
                            <th scope="col">{t("settings.dns.colData")}</th>
                          </tr>
                        </thead>
                        <tbody>
                          <For each={res().answers}>
                            {(ans) => (
                              <tr>
                                <td><Badge tone="neutral">{ans.type}</Badge></td>
                                <td class="mono">{ans.name}</td>
                                <td class="num">{ans.ttl}s</td>
                                <td class="mono dns-data">{ans.data}</td>
                              </tr>
                            )}
                          </For>
                        </tbody>
                      </table>
                    </div>
                  </Show>
                </div>
              )}
            </Show>
          </Show>
        </div>
      </section>

      <section class="panel" aria-labelledby="settings-backup-title">
        <div class="panel-head">
          <h2 id="settings-backup-title">{t("settings.backupTitle")}</h2>
          <div class="toolbar-inline">
            <Button icon="download" size="sm" onClick={exportBackup}>
              {t("settings.backupExport")}
            </Button>
            <Button icon="upload" size="sm" variant="ghost" onClick={pickBackup}>
              {t("settings.backupImport")}
            </Button>
          </div>
        </div>
        <p class="card-subline settings-hint">{t("settings.backupHint")}</p>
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

      <section class="panel" aria-labelledby="settings-audit-title">
        <div class="panel-head">
          <div class="panel-head-main">
            <h2 id="settings-audit-title">{t("settings.auditTitle")}</h2>
            <p class="card-subline">{t("settings.auditHint")}</p>
          </div>
          <div class="toolbar-inline">
            <Button icon="refresh" size="sm" variant="ghost" disabled={auditLoading()} onClick={() => void loadAudit()}>
              {t("settings.auditRefresh")}
            </Button>
          </div>
        </div>
        <Show when={auditError()}>
          <div class="error-banner" role="alert">
            {auditError()}
          </div>
        </Show>
        <Show when={auditLoading() && auditActions().length === 0}>
          <SkeletonRows rows={3} />
        </Show>
        <Show when={!auditLoading() && auditActions().length === 0}>
          <p class="empty">{t("settings.auditEmpty")}</p>
        </Show>
        <Show when={auditActions().length > 0}>
          <div class="table-wrap">
            <table class="data-table audit-table">
              <thead>
                <tr>
                  <th scope="col">{t("settings.auditThTime")}</th>
                  <th scope="col">{t("settings.auditThActor")}</th>
                  <th scope="col">{t("settings.auditThAction")}</th>
                  <th scope="col">{t("settings.auditThTarget")}</th>
                  <th scope="col">{t("settings.auditThResult")}</th>
                  <th scope="col">{t("settings.auditThDetail")}</th>
                </tr>
              </thead>
              <tbody>
                <For each={auditActions()}>
                  {(item) => (
                    <tr>
                      <td class="mono">{fmtTime(item.time)}</td>
                      <td>{item.actor}</td>
                      <td class="mono">{item.action}</td>
                      <td class="mono cell-ellipsis" title={item.target}>
                        {item.target || "-"}
                      </td>
                      <td>
                        <Badge tone={item.result === "ok" ? "ok" : "danger"}>
                          {item.result === "ok" ? t("settings.auditOk") : t("settings.auditError")}
                        </Badge>
                      </td>
                      <td class="cell-ellipsis" title={item.detail ?? ""}>
                        {item.detail || "-"}
                      </td>
                    </tr>
                  )}
                </For>
              </tbody>
            </table>
          </div>
        </Show>
      </section>

      <section class="panel" aria-labelledby="settings-about-title">
        <div class="panel-head">
          <h2 id="settings-about-title">{t("settings.about")}</h2>
        </div>
        <p class="card-subline settings-hint">{t("settings.aboutHint")}</p>
        <div class="about-grid">
          <div class="about-item">
            <span class="about-label">{t("settings.panelVersion")}</span>
            <span class="about-value mono">{versionText()}</span>
          </div>
          <div class="about-item">
            <span class="about-label">{t("settings.core")}</span>
            <span class="about-value mono">{meta() ? `${meta()!.kind} ${meta()!.version}` : "-"}</span>
          </div>
          <div class="about-item">
            <span class="about-label">{t("settings.uptime")}</span>
            <span class="about-value">{uptime()}</span>
          </div>
          <div class="about-item">
            <span class="about-label">{t("settings.auth")}</span>
            <span class="about-value">
              {panel() ? (panel()!.auth_enabled ? t("settings.authOn") : t("settings.authOff")) : "-"}
            </span>
          </div>
          <div class="about-item">
            <span class="about-label">{t("settings.totp")}</span>
            <span class="about-value">
              {panel() ? (panel()!.totp_enabled ? t("settings.totpOn") : t("settings.totpOff")) : "-"}
            </span>
          </div>
          <div class="about-item">
            <span class="about-label">{t("settings.user")}</span>
            <span class="about-value mono">{user() || "-"}</span>
          </div>
          <div class="about-item about-wide">
            <span class="about-label">{t("settings.budget")}</span>
            <span class="about-value">{t("settings.budgetValue")}</span>
          </div>
        </div>
        <p class="settings-note">{t("settings.advancedHint")}</p>
      </section>

      <Dialog
        open={bundle() !== null}
        title={t("settings.backupImportTitle")}
        icon="upload"
        confirmLabel={t("settings.backupConfirm")}
        cancelLabel={t("dialog.cancel")}
        danger={importMode() === "replace"}
        busy={importing()}
        onCancel={() => setBundle(null)}
        onConfirm={() => void confirmImport()}
      >
        <p class="backup-file">{t("settings.backupFile", { name: bundleName() })}</p>
        <div class="backup-modes">
          <label class="backup-mode">
            <input
              type="radio"
              name="backup-mode"
              checked={importMode() === "merge"}
              onChange={() => setImportMode("merge")}
            />
            <span>
              <strong>{t("settings.backupModeMerge")}</strong>
              <em>{t("settings.backupModeMergeHint")}</em>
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
              <strong>{t("settings.backupModeReplace")}</strong>
              <em>{t("settings.backupModeReplaceHint")}</em>
            </span>
          </label>
        </div>
      </Dialog>
    </div>
  );
}

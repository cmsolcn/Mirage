import { createSignal, For, onCleanup, onMount } from "solid-js";
import { api, authAPI, type Meta, type PanelInfo } from "../api";
import { Button, Dialog, Icon, toast } from "../components/ui";
import { fmtUptime } from "../format";
import { locale, setLocale, t } from "../i18n";
import { setThemeMode, themeMode, type ThemeMode } from "../theme";

const THEME_OPTIONS: { value: ThemeMode; icon: "monitor" | "sun" | "moon"; label: string }[] = [
  { value: "auto", icon: "monitor", label: "settings.theme.auto" },
  { value: "light", icon: "sun", label: "settings.theme.light" },
  { value: "dark", icon: "moon", label: "settings.theme.dark" },
];

/** 设置页：外观与语言、备份与恢复（P12 迁移）、关于（P13）。 */
export default function SettingsPage() {
  const [panel, setPanel] = createSignal<PanelInfo | null>(null);
  const [meta, setMeta] = createSignal<Meta | null>(null);
  const [user, setUser] = createSignal("");
  const [now, setNow] = createSignal(Date.now());
  // 备份与恢复（P12，原配置页迁移至此）
  const [bundle, setBundle] = createSignal<unknown | null>(null);
  const [bundleName, setBundleName] = createSignal("");
  const [importMode, setImportMode] = createSignal<"merge" | "replace">("merge");
  const [importing, setImporting] = createSignal(false);
  let fileInput: HTMLInputElement | undefined;

  onMount(() => {
    void api.panelInfo().then(setPanel).catch(() => undefined);
    void api.meta().then(setMeta).catch(() => undefined);
    void authAPI
      .session()
      .then((s) => setUser(s.user ?? ""))
      .catch(() => undefined);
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

  const versionText = () => {
    const p = panel();
    if (!p) return "-";
    const commit = p.commit && p.commit !== "unknown" ? ` · ${p.commit.slice(0, 7)}` : "";
    return `${p.version || "-"}${commit}`;
  };

  return (
    <div class="page settings-page">
      <div class="page-head">
        <h2>{t("settings.title")}</h2>
        <p class="sub">{t("settings.sub")}</p>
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

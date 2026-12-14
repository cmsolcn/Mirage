import { createSignal, For, onMount, Show } from "solid-js";
import {
  api,
  ApiError,
  type AddNodesResult,
  type ProfileDetail,
  type ProfileInput,
  type ProfileSummary,
  type ProfileUsage,
} from "../api";
import { Badge, Button, Dialog, EmptyState, Input, Select, SkeletonRows, toast } from "../components/ui";
import { fmtTotal } from "../format";
import { t } from "../i18n";

/** 已用流量（上传 + 下载）。 */
function usedBytes(usage: ProfileUsage): number {
  return usage.upload + usage.download;
}

/** 已用百分比（0–100；total 未知时返回 0）。 */
function usagePercent(usage: ProfileUsage): number {
  if (!usage.total || usage.total <= 0) return 0;
  return Math.min(100, Math.round((usedBytes(usage) / usage.total) * 100));
}

/** 到期剩余天数；null 表示长期有效，<=0 表示已过期。 */
function remainingDays(expire: number): number | null {
  if (!expire || expire <= 0) return null;
  return Math.ceil((expire * 1000 - Date.now()) / 86400000);
}

function expiryText(days: number | null): string {
  if (days === null) return t("profiles.usageNoExpire");
  if (days <= 0) return t("profiles.usageExpired", { days: Math.abs(days) });
  return t("profiles.usageRemaining", { days });
}

type FormMode = "create" | "edit";

interface FormState {
  id: string;
  mode: FormMode;
  name: string;
  type: "remote" | "manual";
  url: string;
  userAgent: string;
  interval: string;
  content: string;
}

interface DeleteState {
  id: string;
  name: string;
}

// 订阅页：订阅档案 CRUD、远程刷新、节点导入/导出与内置订阅链接（P9）。
export default function SubscriptionsPage() {
  const [profiles, setProfiles] = createSignal<ProfileSummary[]>([]);
  const [loading, setLoading] = createSignal(true);
  const [exportFormat, setExportFormat] = createSignal<"yaml" | "json">("yaml");
  const [error, setError] = createSignal("");
  const [busy, setBusy] = createSignal(false);

  const [form, setForm] = createSignal<FormState | null>(null);
  const [formError, setFormError] = createSignal("");
  const [saving, setSaving] = createSignal(false);

  const [detail, setDetail] = createSignal<ProfileDetail | null>(null);
  const [nodeYAML, setNodeYAML] = createSignal("");
  const [replace, setReplace] = createSignal(false);
  const [importing, setImporting] = createSignal(false);
  const [nodeError, setNodeError] = createSignal("");

  const [remove, setRemove] = createSignal<DeleteState | null>(null);
  const [removing, setRemoving] = createSignal(false);

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      setProfiles(await api.profiles());
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };
  onMount(() => void load());

  const fail = (err: unknown) => {
    if (err instanceof ApiError) return err.message;
    return String(err);
  };

  const openCreate = () => {
    setFormError("");
    setForm({ id: "", mode: "create", name: "", type: "remote", url: "", userAgent: "", interval: "12", content: "" });
  };

  const openEdit = (profile: ProfileSummary) => {
    setFormError("");
    setForm({
      id: profile.id,
      mode: "edit",
      name: profile.name,
      type: profile.type,
      url: profile.url ?? "",
      userAgent: profile.user_agent ?? "",
      interval: String(profile.interval_hours || 12),
      content: "",
    });
  };

  const submitForm = async () => {
    const state = form();
    if (!state) return;
    const name = state.name.trim();
    if (!name) {
      setFormError(t("profiles.name") + ": -");
      return;
    }
    const interval = Number.parseInt(state.interval, 10);
    const payload: ProfileInput = {
      name,
      type: state.type,
      url: state.url.trim(),
      user_agent: state.userAgent.trim(),
      interval_hours: Number.isFinite(interval) ? interval : 12,
    };
    if (state.mode === "create" && state.type === "manual") payload.content = state.content;
    setSaving(true);
    setFormError("");
    try {
      if (state.mode === "create") {
        await api.createProfile(payload);
        toast(t("profiles.saved"), "ok");
      } else {
        await api.updateProfile(state.id, payload);
        toast(t("profiles.saved"), "ok");
      }
      setForm(null);
      await load();
    } catch (err) {
      setFormError(fail(err));
    } finally {
      setSaving(false);
    }
  };

  const refresh = async (profile: ProfileSummary) => {
    setBusy(true);
    setError("");
    try {
      await api.refreshProfile(profile.id);
      toast(t("profiles.saved"), "ok");
      await load();
    } catch (err) {
      setError(fail(err));
    } finally {
      setBusy(false);
    }
  };

  const openNodes = async (profile: ProfileSummary) => {
    setNodeError("");
    setNodeYAML("");
    setReplace(false);
    try {
      setDetail(await api.profile(profile.id));
    } catch (err) {
      setError(fail(err));
    }
  };

  const importNodes = async () => {
    const current = detail();
    if (!current) return;
    if (!nodeYAML().trim()) {
      setNodeError(t("profiles.importPlaceholder"));
      return;
    }
    setImporting(true);
    setNodeError("");
    try {
      const result: AddNodesResult = await api.addProfileNodes(current.id, nodeYAML(), replace());
      toast(t("profiles.imported", { added: result.added, replaced: result.replaced }), "ok");
      setNodeYAML("");
      setDetail(await api.profile(current.id));
      await load();
    } catch (err) {
      setNodeError(fail(err));
    } finally {
      setImporting(false);
    }
  };

  const removeNode = async (name: string) => {
    const current = detail();
    if (!current) return;
    setImporting(true);
    setNodeError("");
    try {
      setDetail(await api.removeProfileNode(current.id, name));
      toast(t("profiles.removed"), "ok");
      await load();
    } catch (err) {
      setNodeError(fail(err));
    } finally {
      setImporting(false);
    }
  };

  const subscriptionURL = (profile: ProfileSummary) => `${window.location.origin}${profile.sub_path}`;

  const copyLink = async (profile: ProfileSummary) => {
    try {
      await navigator.clipboard.writeText(subscriptionURL(profile));
      toast(t("profiles.copied"), "ok");
    } catch {
      window.prompt(t("profiles.copyLink"), subscriptionURL(profile));
    }
  };

  const duplicate = async (profile: ProfileSummary) => {
    setError("");
    try {
      const detail = await api.duplicateProfile(profile.id);
      toast(t("profiles.duplicated", { name: detail.name }), "ok");
      await load();
    } catch (err) {
      setError(String(err));
    }
  };

  const exportAll = async () => {
    if (profiles().length === 0) {
      toast(t("profiles.exportAllEmpty"), "default");
      return;
    }
    setError("");
    try {
      const format = exportFormat();
      await download(api.profilesExportAllURL(format), `profiles-nodes.${format}`);
      toast(t("profiles.exportAllDone", { n: profiles().length }), "ok");
    } catch (err) {
      setError(String(err));
    }
  };

  const download = async (path: string, filename: string) => {
    try {
      const res = await fetch(path, { credentials: "same-origin" });
      if (!res.ok) throw new ApiError(res.status, `HTTP ${res.status}`);
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = filename;
      anchor.click();
      URL.revokeObjectURL(url);
      toast(t("profiles.saved"), "ok");
    } catch (err) {
      setError(fail(err));
    }
  };

  const confirmRemove = async () => {
    const target = remove();
    if (!target) return;
    setRemoving(true);
    try {
      await api.deleteProfile(target.id);
      setRemove(null);
      await load();
    } catch (err) {
      setError(fail(err));
    } finally {
      setRemoving(false);
    }
  };

  return (
    <div class="page">
      <div class="page-head">
        <div>
          <h2>{t("tab.subscriptions")}</h2>
          <p class="sub">{t("pages.subscriptionsSub")}</p>
        </div>
        <div class="tools">
          <Select
            value={exportFormat()}
            options={[
              { value: "yaml", label: t("profiles.exportAllYaml") },
              { value: "json", label: t("profiles.exportAllJson") },
            ]}
            size="sm"
            ariaLabel={t("profiles.exportAll")}
            onChange={(next) => setExportFormat(next === "json" ? "json" : "yaml")}
          />
          <Button variant="ghost" icon="download" title={t("profiles.exportAllHint")} onClick={() => void exportAll()}>
            {t("profiles.exportAll")}
          </Button>
          <Button variant="brand" icon="plus" onClick={openCreate}>
            {t("profiles.new")}
          </Button>
        </div>
      </div>

      <Show when={error()}>
        <div class="error-banner" role="alert">
          {error()}
        </div>
      </Show>

      <Show when={loading()}>
        <div class="card">
          <SkeletonRows rows={4} />
        </div>
      </Show>

      <Show when={!loading() && profiles().length === 0}>
        <div class="card">
          <EmptyState icon="cloud" title={t("profiles.empty")} hint={t("profiles.emptyHint")} />
        </div>
      </Show>

      <div class="profile-grid">
        <For each={profiles()}>
          {(profile) => (
            <section class="card profile-card">
              <div class="profile-card-head">
                <span class="profile-card-name" title={profile.name}>
                  {profile.name}
                </span>
                <Badge tone={profile.type === "remote" ? "brand" : "neutral"}>
                  {profile.type === "remote" ? t("profiles.remote") : t("profiles.manual")}
                </Badge>
                <Badge>{t("profiles.nodes")} {profile.node_count}</Badge>
              </div>
              <div class="profile-meta">
                <Show when={profile.url}>
                  <span class="mono" title={profile.url}>
                    {profile.url}
                  </span>
                </Show>
                <span>{t("profiles.interval", { n: profile.interval_hours })}</span>
                <span>
                  {profile.updated_at
                    ? t("profiles.updated", { time: profile.updated_at.replace("T", " ").slice(0, 19) })
                    : t("profiles.never")}
                </span>
              </div>
              <Show when={profile.usage}>
                {(u) => {
                  const pct = usagePercent(u());
                  const days = remainingDays(u().expire);
                  const expired = days !== null && days <= 0;
                  return (
                    <div class="usage">
                      <div
                        class="usage-bar"
                        role="progressbar"
                        aria-valuemin="0"
                        aria-valuemax="100"
                        aria-valuenow={pct}
                        aria-label={t("profiles.usagePercent", { pct })}
                      >
                        <span
                          classList={{ warn: pct >= 80 && pct < 95 && !expired, danger: pct >= 95 || expired }}
                          style={`width:${pct}%`}
                        />
                      </div>
                      <div class="usage-meta">
                        <span class="usage-pct">{t("profiles.usagePercent", { pct })}</span>
                        <Show
                          when={u().total > 0}
                          fallback={<span>{t("profiles.usageUsedOnly", { used: fmtTotal(usedBytes(u())) })}</span>}
                        >
                          <span>{t("profiles.usageUsed", { used: fmtTotal(usedBytes(u())), total: fmtTotal(u().total) })}</span>
                        </Show>
                        <span classList={{ "usage-warn": expired }}>{expiryText(days)}</span>
                        <span class="usage-up">{t("profiles.usageUpload", { v: fmtTotal(u().upload) })}</span>
                        <span class="usage-down">{t("profiles.usageDownload", { v: fmtTotal(u().download) })}</span>
                      </div>
                    </div>
                  );
                }}
              </Show>
              <Show when={profile.last_error}>
                <div class="profile-error">{t("profiles.lastError", { msg: profile.last_error ?? "" })}</div>
              </Show>
              <div class="profile-actions">
                <Show when={profile.type === "remote"}>
                  <Button size="xs" variant="ghost" icon="refresh" disabled={busy()} onClick={() => void refresh(profile)}>
                    {t("profiles.refresh")}
                  </Button>
                </Show>
                <Button size="xs" variant="ghost" icon="server" onClick={() => void openNodes(profile)}>
                  {t("profiles.nodesBtn")}
                </Button>
                <Button size="xs" variant="ghost" icon="link" title={t("profiles.copyLink")} onClick={() => void copyLink(profile)} />
                <Button
                  size="xs"
                  variant="ghost"
                  icon="download"
                  title={t("profiles.exportYaml")}
                  onClick={() => void download(api.profileExportURL(profile.id, "yaml"), `${profile.name}.yaml`)}
                />
                <Button size="xs" variant="ghost" icon="copy" title={t("profiles.duplicate")} onClick={() => void duplicate(profile)} />
                <Button size="xs" variant="ghost" icon="edit" title={t("profiles.edit")} onClick={() => openEdit(profile)} />
                <Button size="xs" variant="ghost" icon="trash" title={t("profiles.delete")} onClick={() => setRemove({ id: profile.id, name: profile.name })} />
              </div>
            </section>
          )}
        </For>
      </div>

      {/* 新建/编辑表单 */}
      <Dialog
        open={form() !== null}
        title={form()?.mode === "edit" ? t("profiles.editTitle") : t("profiles.createTitle")}
        icon="cloud"
        confirmLabel={form()?.mode === "edit" ? t("profiles.save") : t("profiles.create")}
        busy={saving()}
        onCancel={() => setForm(null)}
        onConfirm={() => void submitForm()}
      >
        <Show when={form()}>
          {(state) => (
            <div class="form-grid">
              <label>
                {t("profiles.name")}
                <Input value={state().name} onInput={(value) => setForm({ ...state(), name: value })} />
              </label>
              <label>
                {t("profiles.intervalHours")}
                <Input type="number" value={state().interval} onInput={(value) => setForm({ ...state(), interval: value })} />
              </label>
              <label class="full">
                {t("profiles.url")}
                <Input
                  value={state().url}
                  disabled={state().type === "manual"}
                  onInput={(value) => setForm({ ...state(), url: value })}
                />
              </label>
              <Show when={state().mode === "create"}>
                <label class="full">
                  {t("profiles.content")}
                  <textarea
                    class="code-input"
                    spellcheck={false}
                    placeholder={t("profiles.contentHint")}
                    value={state().content}
                    onInput={(event) => setForm({ ...state(), content: event.currentTarget.value })}
                  />
                </label>
              </Show>
              <Show when={formError()}>
                <div class="error-banner full" role="alert">
                  {formError()}
                </div>
              </Show>
            </div>
          )}
        </Show>
      </Dialog>

      {/* 节点管理 */}
      <Dialog
        open={detail() !== null}
        title={t("profiles.nodeTitle", { name: detail()?.name ?? "" })}
        subtitle={t("profiles.linkHint", { url: detail() ? subscriptionURL(detail()!) : "" })}
        icon="server"
        size="lg"
        hideCancel
        closeLabel={t("action.close")}
        onCancel={() => setDetail(null)}
      >
        <Show when={detail()}>
          {(current) => (
            <div class="node-manage">
              <Show when={current().nodes.length === 0}>
                <EmptyState icon="proxies" title={t("profiles.noNodes")} />
              </Show>
              <div class="node-rows">
                <For each={current().nodes}>
                  {(node) => (
                    <div class="node-row">
                      <span class="grow" title={node.name}>
                        {node.name}
                      </span>
                      <Badge>{node.type}</Badge>
                      <Button
                        size="xs"
                        variant="ghost"
                        icon="trash"
                        disabled={importing()}
                        onClick={() => void removeNode(node.name)}
                      >
                        {t("profiles.delete")}
                      </Button>
                    </div>
                  )}
                </For>
              </div>
              <div class="import-box">
                <h4>{t("profiles.importTitle")}</h4>
                <p class="small">{t("profiles.importHint")}</p>
                <textarea
                  class="code-input"
                  spellcheck={false}
                  placeholder={t("profiles.importPlaceholder")}
                  value={nodeYAML()}
                  onInput={(event) => setNodeYAML(event.currentTarget.value)}
                />
                <div class="import-actions">
                  <label class="check-row">
                    <input type="checkbox" checked={replace()} onChange={(event) => setReplace(event.currentTarget.checked)} />
                    {t("profiles.replace")}
                  </label>
                  <Button size="sm" variant="brand" icon="upload" disabled={importing()} onClick={() => void importNodes()}>
                    {t("profiles.importBtn")}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    icon="download"
                    onClick={() => void download(api.profileExportURL(current().id, "yaml"), `${current().name}.yaml`)}
                  >
                    {t("profiles.exportYaml")}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    icon="download"
                    onClick={() => void download(api.profileExportURL(current().id, "json"), `${current().name}.json`)}
                  >
                    {t("profiles.exportJson")}
                  </Button>
                </div>
                <Show when={nodeError()}>
                  <div class="error-banner" role="alert">
                    {nodeError()}
                  </div>
                </Show>
              </div>
            </div>
          )}
        </Show>
      </Dialog>

      {/* 删除确认 */}
      <Dialog
        open={remove() !== null}
        title={t("profiles.deleteTitle")}
        icon="alert"
        danger
        confirmLabel={t("profiles.delete")}
        busy={removing()}
        onCancel={() => setRemove(null)}
        onConfirm={() => void confirmRemove()}
      >
        <p>{t("profiles.deleteHint", { name: remove()?.name ?? "" })}</p>
      </Dialog>
    </div>
  );
}

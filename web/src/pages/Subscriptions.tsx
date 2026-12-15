import { createMemo, createSignal, For, onMount, Show } from "solid-js";
import {
  api,
  ApiError,
  type AddNodesResult,
  type ProfileDetail,
  type ProfileInput,
  type ProfileSummary,
  type ProfileUsage,
} from "../api";
import { Badge, Button, Dialog, EmptyState, Icon, Input, Select, SkeletonRows, StatCard, toast } from "../components/ui";
import { virtualRange } from "../virtual";
import { fmtTotal } from "../format";
import { t } from "../i18n";
import { isNodeUri, resolveProfileSubmission } from "../profile-utils";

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

  // v3：KPI / 筛选排序 / 批量刷新 / 节点类型分布 / 节点管理虚拟列表。
  const [details, setDetails] = createSignal<Record<string, ProfileDetail>>({});
  const [filterType, setFilterType] = createSignal<"all" | "remote" | "manual">("all");
  const [sortMode, setSortMode] = createSignal<"updated" | "name" | "nodes">("updated");
  const [batchBusy, setBatchBusy] = createSignal(false);
  const [nodeQuery, setNodeQuery] = createSignal("");
  const [nodeType, setNodeType] = createSignal("all");
  const [nodeSelected, setNodeSelected] = createSignal<Set<string>>(new Set());
  const [nodeScroll, setNodeScroll] = createSignal(0);

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      const list = await api.profiles();
      setProfiles(list);
      const loaded = await Promise.all(list.map((profile) => api.profile(profile.id).catch(() => null)));
      const map: Record<string, ProfileDetail> = {};
      for (const item of loaded) if (item) map[item.id] = item;
      setDetails(map);
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };
  onMount(() => void load());

  const visibleProfiles = createMemo(() => {
    const type = filterType();
    const q = "";
    void q;
    const list = profiles().filter((profile) => type === "all" || profile.type === type);
    if (sortMode() === "name") return list.slice().sort((a, b) => a.name.localeCompare(b.name));
    if (sortMode() === "nodes") return list.slice().sort((a, b) => b.node_count - a.node_count || a.name.localeCompare(b.name));
    return list.slice().sort((a, b) => Number(b.type === "remote") - Number(a.type === "remote") || (b.updated_at ?? "").localeCompare(a.updated_at ?? "") || a.name.localeCompare(b.name));
  });
  const totalNodes = createMemo(() => profiles().reduce((sum, profile) => sum + profile.node_count, 0));
  const expiringSoon = createMemo(
    () =>
      profiles().filter((profile) => {
        const days = profile.usage ? remainingDays(profile.usage.expire) : null;
        return days !== null && days <= 7;
      }).length,
  );
  const avgUsage = createMemo(() => {
    const values = profiles().map((profile) => profile.usage).filter((usage): usage is ProfileUsage => !!usage && usage.total > 0);
    if (values.length === 0) return 0;
    return Math.round(values.reduce((sum, usage) => sum + usagePercent(usage), 0) / values.length);
  });
  const refreshRemote = async () => {
    const list = visibleProfiles().filter((profile) => profile.type === "remote");
    if (list.length === 0 || batchBusy()) return;
    setBatchBusy(true);
    try {
      for (const profile of list) await api.refreshProfile(profile.id);
      await load();
      await toastWithSync(t("subs.batchDone", { n: list.length }));
    } catch (err) {
      setError(fail(err));
    } finally {
      setBatchBusy(false);
    }
  };
  const openNodesSafe = async (profile: ProfileSummary) => {
    setNodeQuery("");
    setNodeType("all");
    setNodeSelected(new Set<string>());
    setNodeScroll(0);
    await openNodes(profile);
  };
  const fail = (err: unknown) => {
    if (err instanceof ApiError) return err.message;
    return String(err);
  };

  type KernelSyncOutcome =
    | { kind: "silent" }
    | { kind: "ok" }
    | { kind: "busy" }
    | { kind: "warn" }
    | { kind: "failed"; code?: number; message?: string };

  /** 订阅变更后触发一次同步：未配置/不可用（mock、501）静默跳过；成功/失败与保存结果合并为一条 toast。 */
  const syncKernel = async (): Promise<KernelSyncOutcome> => {
    try {
      const report = await api.syncStatus();
      if (!report.available || !report.can_run) return { kind: "silent" };
      if (report.running) return { kind: "busy" };
    } catch {
      return { kind: "silent" };
    }
    try {
      const out = await api.runSync();
      const code = out.result.exit_code;
      if (code === 0) return { kind: "ok" };
      if (code === 75) return { kind: "warn" };
      return { kind: "failed", code };
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 501) return { kind: "silent" };
        if (err.status === 409) return { kind: "busy" };
        return { kind: "failed", message: err.message };
      }
      return { kind: "failed", message: String(err) };
    }
  };

  const toastWithSync = async (base: string) => {
    const outcome = await syncKernel();
    let suffix = "";
    let tone: "ok" | "default" | "danger" = "ok";
    if (outcome.kind === "ok") suffix = t("sync.applied");
    else if (outcome.kind === "busy") {
      suffix = t("sync.busy");
      tone = "default";
    } else if (outcome.kind === "warn") {
      suffix = t("sync.warn");
      tone = "default";
    } else if (outcome.kind === "failed") {
      suffix = outcome.code !== undefined ? t("sync.failed", { code: outcome.code }) : t("sync.failedReason", { err: outcome.message ?? "" });
      tone = "danger";
    }
    toast(suffix ? `${base} · ${suffix}` : base, tone);
  };

  const nodeTypeCounts = (detail?: ProfileDetail) => {
    const counts = new Map<string, number>();
    for (const node of detail?.nodes ?? []) counts.set(node.type || "-", (counts.get(node.type || "-") ?? 0) + 1);
    return [...counts.entries()].map(([type, count]) => ({ type, count })).sort((a, b) => b.count - a.count);
  };
  const filteredNodes = (detail: ProfileDetail) => {
    const q = nodeQuery().trim().toLowerCase();
    const type = nodeType();
    return detail.nodes.filter((node) => (type === "all" || node.type === type) && (!q || node.name.toLowerCase().includes(q)));
  };
  const nodeTypeOptions = (detail: ProfileDetail) => [
    { value: "all", label: t("subs.allTypes") },
    ...nodeTypeCounts(detail).map((item) => ({ value: item.type, label: item.type })),
  ];
  const nodeRange = (detail: ProfileDetail) => virtualRange(filteredNodes(detail).length, nodeScroll(), 240, 38);
  const nodeRows = (detail: ProfileDetail) => {
    const range = nodeRange(detail);
    return filteredNodes(detail).slice(range.start, range.end);
  };
  const removeSelectedNodes = async (detail: ProfileDetail) => {
    const names = [...nodeSelected()];
    if (names.length === 0) return;
    setImporting(true);
    setNodeError("");
    let removed = 0;
    try {
      for (const name of names) {
        await api.removeProfileNode(detail.id, name);
        removed += 1;
      }
      setNodeSelected(new Set<string>());
      setDetail(await api.profile(detail.id));
      await load();
      await toastWithSync(t("subs.batchDeleted", { n: removed }));
    } catch (err) {
      setNodeError(fail(err));
    } finally {
      setImporting(false);
    }
  };

  const openCreate = (source: "remote" | "manual" = "remote") => {
    setFormError("");
    setForm({ id: "", mode: "create", name: "", type: source, url: "", userAgent: "", interval: "12", content: "" });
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
    // 自动判定来源：节点 URI（vless://、ss://、…）或 URL 为空且内容非空 → manual；远程仅接受 http(s)。
    const resolved = resolveProfileSubmission({ mode: state.mode, source: state.type, url: state.url, content: state.content });
    if (!resolved.ok) {
      setFormError(t(resolved.errorKey));
      return;
    }
    const payload: ProfileInput = {
      name,
      type: resolved.value.type,
      url: resolved.value.type === "remote" ? resolved.value.url ?? "" : "",
      user_agent: resolved.value.type === "remote" ? state.userAgent.trim() : "",
      interval_hours: Number.isFinite(interval) ? interval : 12,
    };
    if (state.mode === "create" && resolved.value.type === "manual") payload.content = resolved.value.content ?? "";
    const previous = state.mode === "edit" ? profiles().find((profile) => profile.id === state.id) : undefined;
    const needSync =
      state.mode === "create"
        ? resolved.value.type === "manual"
        : resolved.value.type === "remote" && state.url.trim() !== (previous?.url ?? "");
    setSaving(true);
    setFormError("");
    try {
      if (state.mode === "create") {
        await api.createProfile(payload);
      } else {
        await api.updateProfile(state.id, payload);
      }
      setForm(null);
      await load();
      if (needSync) await toastWithSync(t("profiles.saved"));
      else toast(t("profiles.saved"), "ok");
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
      await load();
      await toastWithSync(t("profiles.refreshed"));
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
      setNodeYAML("");
      setDetail(await api.profile(current.id));
      await load();
      await toastWithSync(t("profiles.imported", { added: result.added, replaced: result.replaced }));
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
      await load();
      await toastWithSync(t("profiles.removed"));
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
      await load();
      if (detail.type === "manual") await toastWithSync(t("profiles.duplicated", { name: detail.name }));
      else toast(t("profiles.duplicated", { name: detail.name }), "ok");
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
      await toastWithSync(t("profiles.deleted"));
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
            value={filterType()}
            options={[
              { value: "all", label: t("subs.filterAll") },
              { value: "remote", label: t("profiles.remote") },
              { value: "manual", label: t("profiles.manual") },
            ]}
            size="sm"
            ariaLabel={t("subs.filter")}
            onChange={(next) => setFilterType(next as "all" | "remote" | "manual")}
          />
          <Select
            value={sortMode()}
            options={[
              { value: "updated", label: t("subs.sortUpdated") },
              { value: "name", label: t("subs.sortName") },
              { value: "nodes", label: t("subs.sortNodes") },
            ]}
            size="sm"
            ariaLabel={t("subs.sort")}
            onChange={(next) => setSortMode(next as "updated" | "name" | "nodes")}
          />
          <Button variant="ghost" icon="refresh" disabled={batchBusy() || profiles().every((profile) => profile.type !== "remote")} onClick={() => void refreshRemote()}>
            {batchBusy() ? t("subs.batchRefreshing") : t("subs.batchRefresh")}
          </Button>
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
          <Button variant="ghost" icon="upload" onClick={() => openCreate("manual")}>
            {t("profiles.importNodeBtn")}
          </Button>
          <Button variant="brand" icon="plus" onClick={() => openCreate("remote")}>
            {t("profiles.new")}
          </Button>
        </div>
      </div>

      <Show when={error()}>
        <div class="error-banner" role="alert">
          {error()}
        </div>
      </Show>

      <Show when={!loading()}>
        <div class="stat-grid stat-grid-4">
          <StatCard label={t("subs.kpiProfiles")} value={profiles().length} icon="cloud" tone="var(--brand)" sub={t("subs.kpiProfilesSub", { remote: profiles().filter((profile) => profile.type === "remote").length, manual: profiles().filter((profile) => profile.type === "manual").length })} />
          <StatCard label={t("subs.kpiNodes")} value={totalNodes()} icon="server" tone="var(--chart-cat-1)" sub={t("subs.kpiNodesSub")} />
          <StatCard label={t("subs.kpiUsage")} value={avgUsage()} unit="%" icon="traffic" tone="var(--down)" sub={t("subs.kpiUsageSub")} />
          <StatCard label={t("subs.kpiExpiring")} value={expiringSoon()} icon="clock" tone="var(--warn)" sub={t("subs.kpiExpiringSub")} />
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
        <For each={visibleProfiles()}>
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
              <Show when={details()[profile.id]}>
                <div class="node-type-chips">
                  <span class="muted small">{t("subs.nodeTypes")}</span>
                  <For each={nodeTypeCounts(details()[profile.id])}>
                    {(item) => <span class="type-chip">{item.type}<b>{item.count}</b></span>}
                  </For>
                </div>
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
                <Button size="xs" variant="ghost" icon="server" onClick={() => void openNodesSafe(profile)}>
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
              <Show when={state().mode === "create"}>
                <div class="full">
                  <span class="field-label">{t("profiles.source")}</span>
                  <div class="option-row" role="group" aria-label={t("profiles.source")}>
                    <button
                      type="button"
                      class="option-card"
                      aria-pressed={state().type === "remote"}
                      onClick={() => setForm({ ...state(), type: "remote" })}
                    >
                      <Icon name="cloud" size={15} />
                      <span>{t("profiles.remote")}</span>
                    </button>
                    <button
                      type="button"
                      class="option-card"
                      aria-pressed={state().type === "manual"}
                      onClick={() => setForm({ ...state(), type: "manual" })}
                    >
                      <Icon name="upload" size={15} />
                      <span>{t("profiles.sourceManual")}</span>
                    </button>
                  </div>
                  <p class="form-hint">{t("profiles.sourceHint")}</p>
                </div>
              </Show>
              <Show when={state().type === "remote"}>
                <label class="full">
                  {t("profiles.url")}
                  <Input
                    value={state().url}
                    placeholder="https://example.com/sub/mock"
                    onInput={(value) => setForm({ ...state(), url: value })}
                  />
                  <Show when={isNodeUri(state().url)}>
                    <p class="form-hint">{t("profiles.detectUriHint")}</p>
                  </Show>
                </label>
              </Show>
              <Show when={state().mode === "edit" && state().type === "manual"}>
                <p class="form-hint full">{t("profiles.manualEditHint")}</p>
              </Show>
              <Show when={state().mode === "create" && state().type === "manual"}>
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
                <p class="form-hint full">{t("profiles.autoApplyHint")}</p>
              </Show>
              <Show when={state().mode === "create" && state().type === "remote"}>
                <p class="form-hint full">{t("profiles.autoDetectHint")}</p>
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
              <div class="node-toolbar">
                <Input
                  value={nodeQuery()}
                  size="sm"
                  icon="search"
                  placeholder={t("subs.nodeSearch")}
                  ariaLabel={t("subs.nodeSearch")}
                  onInput={(value) => {
                    setNodeQuery(value);
                    setNodeScroll(0);
                  }}
                />
                <Select
                  value={nodeType()}
                  options={nodeTypeOptions(current())}
                  size="sm"
                  ariaLabel={t("subs.nodeTypeFilter")}
                  onChange={(value) => {
                    setNodeType(value);
                    setNodeScroll(0);
                  }}
                />
                <Button
                  size="xs"
                  variant="ghost"
                  icon="check"
                  disabled={filteredNodes(current()).length === 0}
                  onClick={() => {
                    const all = current().nodes.every((node) => nodeSelected().has(node.name));
                    setNodeSelected(all ? new Set<string>() : new Set(current().nodes.map((node) => node.name)));
                  }}
                >
                  {current().nodes.every((node) => nodeSelected().has(node.name)) ? t("subs.clearSelection") : t("profiles.selectAll")}
                </Button>
                <Button
                  size="xs"
                  variant="danger"
                  icon="trash"
                  disabled={importing() || nodeSelected().size === 0}
                  onClick={() => void removeSelectedNodes(current())}
                >
                  {importing() ? t("subs.batchDeleting") : t("subs.batchDelete", { n: nodeSelected().size })}
                </Button>
              </div>
              <Show when={filteredNodes(current()).length === 0}>
                <EmptyState icon="proxies" title={t("profiles.noNodes")} />
              </Show>
              <Show when={filteredNodes(current()).length > 0}>
                <div class="vtable node-vtable">
                  <div class="vtable-head node-grid-cols">
                    <span class="cell-check">
                      <input
                        type="checkbox"
                        checked={filteredNodes(current()).every((node) => nodeSelected().has(node.name))}
                        aria-label={t("profiles.selectAll")}
                        onChange={() => {
                          const all = filteredNodes(current()).every((node) => nodeSelected().has(node.name));
                          const next = new Set(nodeSelected());
                          for (const node of filteredNodes(current())) {
                            if (all) next.delete(node.name);
                            else next.add(node.name);
                          }
                          setNodeSelected(next);
                        }}
                      />
                    </span>
                    <span>{t("proxies.nodeName")}</span>
                    <span>{t("proxies.nodeType")}</span>
                    <span class="num">{t("proxies.nodeActions")}</span>
                  </div>
                  <div class="vtable-scroll" style="height: 240px" onScroll={(event) => setNodeScroll(event.currentTarget.scrollTop)}>
                    <div style={`height: ${nodeRange(current()).totalHeight}px; position: relative`}>
                      <div style={`transform: translateY(${nodeRange(current()).offsetY}px)`}>
                        <For each={nodeRows(current())}>
                          {(node) => (
                            <div class="vtable-row node-grid-cols" style="height: 38px">
                              <span class="cell-check">
                                <input
                                  type="checkbox"
                                  checked={nodeSelected().has(node.name)}
                                  aria-label={node.name}
                                  onChange={() => {
                                    const next = new Set(nodeSelected());
                                    if (next.has(node.name)) next.delete(node.name);
                                    else next.add(node.name);
                                    setNodeSelected(next);
                                  }}
                                />
                              </span>
                              <span class="ellipsis" title={node.name}>{node.name}</span>
                              <span><Badge>{node.type}</Badge></span>
                              <span class="row-actions">
                                <Button size="xs" variant="ghost" icon="trash" disabled={importing()} onClick={() => void removeNode(node.name)}>
                                  {t("profiles.delete")}
                                </Button>
                              </span>
                            </div>
                          )}
                        </For>
                      </div>
                    </div>
                  </div>
                </div>
              </Show>
              <div class="import-box">
                <h4>{t("profiles.importTitle")}</h4>
                <p class="small">{t("profiles.importHint")}</p>
                <p class="small auto-apply-hint">{t("profiles.autoApplyHint")}</p>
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

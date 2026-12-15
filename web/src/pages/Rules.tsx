import { createMemo, createSignal, For, onMount, Show } from "solid-js";
import { api, type Rule, type RuleProvider } from "../api";
import { t } from "../i18n";
import { fmtTime, ruleZh } from "../format";
import { Badge, Button, EmptyState, Input, Select, SkeletonRows, Switch, toast } from "../components/ui";
import { persistedChoice } from "../persist";

type RuleFilter = "all" | "enabled" | "disabled";
type RuleSort = "index" | "hits";

// 规则页：搜索/过滤/排序 + 临时启停 + 规则 Provider 更新（P2/P8.6 交互，重启后内核复位）。
export default function RulesPage() {
  const [rules, setRules] = createSignal<Rule[]>([]);
  const [providers, setProviders] = createSignal<RuleProvider[]>([]);
  const [busy, setBusy] = createSignal<number | null>(null);
  const [providerBusy, setProviderBusy] = createSignal("");
  const [query, setQuery] = createSignal("");
  const [filter, setFilter] = persistedChoice<RuleFilter>("mirage.rules.filter", "all", ["all", "enabled", "disabled"] as const);
  const [sortMode, setSortMode] = persistedChoice<RuleSort>("mirage.rules.sort", "index", ["index", "hits"] as const);
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(true);

  const load = async () => {
    setLoading(true);
    try {
      setRules(await api.rules());
      setError("");
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };
  const loadProviders = async () => {
    try {
      setProviders(await api.ruleProviders());
    } catch {
      /* 规则 Provider 不可用不影响规则列表 */
    }
  };
  onMount(() => {
    void load();
    void loadProviders();
  });

  const filtered = createMemo(() => {
    const q = query().trim().toLowerCase();
    const mode = filter();
    const list = rules().filter((rule) => {
      if (mode === "enabled" && rule.disabled) return false;
      if (mode === "disabled" && !rule.disabled) return false;
      if (!q) return true;
      return `${rule.type} ${rule.payload} ${rule.proxy}`.toLowerCase().includes(q);
    });
    if (sortMode() === "hits") {
      return list.slice().sort((a, b) => b.hit_count - a.hit_count || a.index - b.index);
    }
    return list;
  });

  const totalHits = createMemo(() => rules().reduce((sum, rule) => sum + rule.hit_count, 0));

  const toggle = async (rule: Rule) => {
    setBusy(rule.index);
    try {
      await api.setRuleDisabled(rule.index, !rule.disabled);
      toast(!rule.disabled ? t("rules.disabled") : t("rules.enabled"), "ok");
      await load();
    } catch (err) {
      setError(String(err));
      toast(String(err), "danger");
    } finally {
      setBusy(null);
    }
  };

  const updateProvider = async (name: string) => {
    setProviderBusy(name);
    try {
      await api.updateRuleProvider(name);
      toast(t("rules.providerUpdated"), "ok");
      await loadProviders();
    } catch (err) {
      toast(String(err), "danger");
    } finally {
      setProviderBusy("");
    }
  };

  const filterOptions = [
    { value: "all", label: t("rules.filterAll") },
    { value: "enabled", label: t("rules.filterEnabled") },
    { value: "disabled", label: t("rules.filterDisabled") },
  ];
  const sortOptions = [
    { value: "index", label: t("rules.sortIndex") },
    { value: "hits", label: t("rules.sortHits") },
  ];

  return (
    <div class="page">
      <div class="page-head">
        <div>
          <h2>{t("tab.rules")}</h2>
          <p class="sub">{t("pages.rulesSub")}</p>
        </div>
      </div>
      <Show when={error()}>
        <div class="error-banner" role="alert">{error()}</div>
      </Show>
      <Show when={loading()}>
        <div class="panel">
          <SkeletonRows rows={6} />
        </div>
      </Show>
      <Show when={!loading()}>
      <section class="panel" aria-labelledby="rules-title">
        <div class="panel-head">
          <div class="head-stack">
            <h2 id="rules-title">{t("rules.listTitle")}</h2>
            <span class="card-subline muted">
              {t("rules.count", { n: filtered().length })} · {t("rules.hits")}: {totalHits()}
            </span>
          </div>
          <div class="toolbar-inline">
            <Input
              id="page-search"
              size="sm"
              icon="search"
              value={query()}
              placeholder={t("rules.searchPlaceholder")}
              ariaLabel={t("rules.searchPlaceholder")}
              onInput={setQuery}
            />
            <Select value={filter()} options={filterOptions} size="sm" ariaLabel={t("rules.filterAll")} onChange={(v) => setFilter(v)} />
            <Select value={sortMode()} options={sortOptions} size="sm" ariaLabel={t("rules.sortIndex")} onChange={(v) => setSortMode(v)} />
          </div>
        </div>
        <Show when={filtered().length === 0}>
          <EmptyState icon="filter" title={t("rules.empty")} hint={t("rules.emptyHint")} />
        </Show>
        <div class="rule-head rule-head-5">
          <span>{t("rules.enable")}</span>
          <span>{t("rules.index")}</span>
          <span>{t("rules.type")}</span>
          <span>{t("rules.policy")}</span>
          <span>{t("rules.hits")}</span>
        </div>
        <div class="rule-list">
          <For each={filtered()}>
            {(rule) => (
              <div class="rule-row rule-row-5" classList={{ disabled: rule.disabled }}>
                <span>
                  <Switch
                    checked={!rule.disabled}
                    disabled={busy() === rule.index}
                    ariaLabel={`${ruleZh(rule.type, rule.payload)} ${rule.proxy}`}
                    onChange={() => void toggle(rule)}
                  />
                </span>
                <span class="muted">{rule.index}</span>
                <span class="ellipsis" title={rule.payload}>{ruleZh(rule.type, rule.payload)}</span>
                <Badge
                  tone={rule.proxy === "REJECT" || rule.proxy === "REJECT-DROP" ? "danger" : rule.proxy === "DIRECT" ? "neutral" : "brand"}
                >
                  {rule.proxy}
                </Badge>
                <span class="muted num" title={rule.hit_count > 0 && rule.hit_at && Date.parse(rule.hit_at) > 0 ? `${t("rules.hitAt")}: ${fmtTime(Date.parse(rule.hit_at))}` : ""}>
                  {rule.hit_count}
                </span>
              </div>
            )}
          </For>
        </div>
      </section>

      <section class="panel rules-providers" aria-labelledby="rule-providers-title">
        <div class="panel-head">
          <h2 id="rule-providers-title">{t("rules.providers")}</h2>
          <span class="muted">{providers().length}</span>
        </div>
        <Show when={providers().length === 0}>
          <EmptyState icon="filter" title={t("rules.emptyProviders")} hint={t("rules.emptyHint")} />
        </Show>
        <div class="provider-list">
          <div class="provider-head">
            <span>{t("rules.providerThProvider")}</span>
            <span>{t("rules.providerThRules")}</span>
            <span>{t("rules.providerThUpdated")}</span>
            <span>{t("rules.providerThActions")}</span>
          </div>
          <For each={providers()}>
            {(provider) => (
              <div class="provider-row">
                <span class="ellipsis">
                  <b>{provider.name}</b> <Badge>{provider.behavior || provider.type}</Badge>
                </span>
                <span class="muted">{provider.rule_count} rules</span>
                <span class="muted">{provider.updated_at ? fmtTime(Date.parse(provider.updated_at)) : "-"}</span>
                <span class="provider-actions">
                  <Button size="xs" icon="refresh" disabled={providerBusy() === provider.name} onClick={() => void updateProvider(provider.name)}>
                    {t("rules.providerUpdate")}
                  </Button>
                </span>
              </div>
            )}
          </For>
        </div>
      </section>
      </Show>
    </div>
  );
}

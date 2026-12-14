import { createSignal, For, onMount, Show } from "solid-js";
import { api, type Rule } from "../api";
import { t } from "../i18n";
import { ruleZh } from "../format";
import { Badge, EmptyState, Switch, toast } from "../components/ui";

// 规则页：展示规则列表并支持临时启停（P2 交互，重启后由内核复位）。
export default function RulesPage() {
  const [rules, setRules] = createSignal<Rule[]>([]);
  const [busy, setBusy] = createSignal<number | null>(null);
  const [error, setError] = createSignal("");

  const load = async () => {
    try {
      setRules(await api.rules());
      setError("");
    } catch (err) {
      setError(String(err));
    }
  };
  onMount(load);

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

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner" role="alert">{error()}</div>
      </Show>
      <section class="panel" aria-labelledby="rules-title">
        <div class="panel-head">
          <h2 id="rules-title">{t("rules.title")}</h2>
          <span class="muted">{t("rules.count", { n: rules().length })}</span>
        </div>
        <div class="rule-head">
          <span>{t("rules.enable")}</span>
          <span>{t("rules.index")}</span>
          <span>{t("rules.type")}</span>
          <span>{t("rules.policy")}</span>
        </div>
        <Show when={rules().length === 0}>
          <EmptyState icon="filter" title={t("rules.empty")} hint={t("rules.emptyHint")} />
        </Show>
        <div class="rule-list">
          <For each={rules()}>
            {(rule) => (
              <div class="rule-row" classList={{ disabled: rule.disabled }}>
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
              </div>
            )}
          </For>
        </div>
      </section>
    </div>
  );
}

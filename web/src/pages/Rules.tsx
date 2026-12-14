import { createSignal, onMount, Show } from "solid-js";
import { api, type Rule } from "../api";
import { ruleZh } from "../format";
import { t } from "../i18n";

// 规则页：列表 + 临时启停（mihomo 运行态，重启复位）。
export default function RulesPage() {
  const [rules, setRules] = createSignal<Rule[]>([]);
  const [busy, setBusy] = createSignal<number | null>(null);
  const [error, setError] = createSignal("");

  const load = async () => {
    try {
      setRules(await api.rules());
    } catch (e: unknown) {
      setError(String(e));
    }
  };
  onMount(load);

  const toggle = async (rule: Rule) => {
    setBusy(rule.index);
    setError("");
    try {
      await api.setRuleDisabled(rule.index, !rule.disabled);
      await load();
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner" role="alert">
          {error()}
        </div>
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
        <div class="rule-list">
          {rules().map((rule) => (
            <div class="rule-row" classList={{ disabled: rule.disabled }}>
              <span>
                <input
                  type="checkbox"
                  checked={!rule.disabled}
                  disabled={busy() === rule.index}
                  aria-label={`${t("rules.enable")} ${ruleZh(rule.type, rule.payload)}`}
                  onChange={() => toggle(rule)}
                />
              </span>
              <span class="muted">{rule.index}</span>
              <span class="ellipsis">{ruleZh(rule.type, rule.payload)}</span>
              <span>{rule.proxy}</span>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

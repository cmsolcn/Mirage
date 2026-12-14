import { createSignal, onMount, Show } from "solid-js";
import { api, type Rule } from "../api";
import { ruleZh } from "../format";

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
        <div class="error-banner">{error()}</div>
      </Show>
      <section class="panel">
        <div class="panel-head">
          <h2>规则</h2>
          <span class="muted">{rules().length} 条（临时启停，重启后复位）</span>
        </div>
        <div class="rule-head">
          <span>启用</span>
          <span>#</span>
          <span>类型</span>
          <span>策略</span>
        </div>
        <div class="rule-list">
          {rules().map((r) => (
            <div class="rule-row" classList={{ disabled: r.disabled }}>
              <span>
                <input
                  type="checkbox"
                  checked={!r.disabled}
                  disabled={busy() === r.index}
                  onChange={() => toggle(r)}
                />
              </span>
              <span class="muted">{r.index}</span>
              <span class="ellipsis">{ruleZh(r.type, r.payload)}</span>
              <span>{r.proxy}</span>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

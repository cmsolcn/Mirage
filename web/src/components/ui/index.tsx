import type { JSX } from "solid-js";
import { For, Show } from "solid-js";
import Icon, { type IconName } from "./Icon";

/** 基础按钮：variant=default|brand|ghost|danger。 */
export function Button(props: {
  children?: JSX.Element;
  variant?: "default" | "brand" | "ghost" | "danger";
  size?: "md" | "sm" | "xs";
  icon?: IconName;
  disabled?: boolean;
  title?: string;
  type?: "button" | "submit";
  onClick?: (event: MouseEvent) => void;
}) {
  const cls = () => [
    "btn",
    props.variant && props.variant !== "default" ? `btn-${props.variant}` : "",
    props.size && props.size !== "md" ? `btn-${props.size}` : "",
    props.icon && !props.children ? "btn-icon" : "",
  ].filter(Boolean).join(" ");
  return (
    <button type={props.type ?? "button"} class={cls()} disabled={props.disabled} title={props.title} onClick={props.onClick}>
      <Show when={props.icon}>{(name) => <Icon name={name() as IconName} />}</Show>
      {props.children}
    </button>
  );
}

/** 状态/类型标签。 */
export function Badge(props: { children?: JSX.Element; tone?: "neutral" | "ok" | "warn" | "danger" | "brand" | "up" | "down" | "memory"; title?: string }) {
  return (
    <span class={`badge ${props.tone && props.tone !== "neutral" ? props.tone : ""}`} title={props.title}>
      {props.children}
    </span>
  );
}

/** 指标卡（Kumo Card 模式：图标 + 标签 + 值 + 辅助 + 迷你趋势）。 */
export function StatCard(props: {
  label: string;
  value: JSX.Element;
  unit?: string;
  sub?: JSX.Element;
  icon: IconName;
  tone?: string;
  spark?: number[];
  sparkTone?: string;
}) {
  return (
    <div class="stat-card">
      <div class="stat-top">
        <span class="stat-icon" style={`--tone: ${props.tone ?? "var(--brand)"}`}>
          <Icon name={props.icon} />
        </span>
        {props.label}
      </div>
      <div class="stat-value">
        {props.value}
        <Show when={props.unit}><small>{props.unit}</small></Show>
      </div>
      <Show when={props.sub}><div class="stat-sub">{props.sub}</div></Show>
      <Show when={props.spark && props.spark!.length > 1}>
        <div class="stat-spark">
          <Sparkline values={props.spark!} tone={props.sparkTone} />
        </div>
      </Show>
    </div>
  );
}

/** 页区块卡片：标题 + 右上操作 + 内容。 */
export function Widget(props: {
  title: string;
  hint?: JSX.Element;
  actions?: JSX.Element;
  span?: 4 | 6 | 8 | 12;
  children?: JSX.Element;
}) {
  return (
    <section class={`widget span-${props.span ?? 12}`}>
      <div class="widget-head">
        <h3>{props.title}</h3>
        <Show when={props.hint}><span class="hint">{props.hint}</span></Show>
        <Show when={props.actions}><div class="actions">{props.actions}</div></Show>
      </div>
      <div class="widget-body">{props.children}</div>
    </section>
  );
}

/** 空态。 */
export function EmptyState(props: { icon?: IconName; title: string; hint?: string }) {
  return (
    <div class="empty-state">
      <Show when={props.icon}><Icon name={props.icon!} size={26} /></Show>
      <div class="title">{props.title}</div>
      <Show when={props.hint}><div class="small">{props.hint}</div></Show>
    </div>
  );
}

/** 迷你趋势线（指标卡右下角）。 */
export function Sparkline(props: { values: number[]; tone?: string; width?: number; height?: number }) {
  const width = () => props.width ?? 62;
  const height = () => props.height ?? 20;
  const path = () => {
    const values = props.values;
    if (values.length < 2) return "";
    const max = Math.max(...values, 1);
    const stepX = width() / (values.length - 1);
    return values
      .map((value, index) => `${index === 0 ? "M" : "L"}${(index * stepX).toFixed(1)},${(height() - (value / max) * (height() - 3) - 1).toFixed(1)}`)
      .join(" ");
  };
  return (
    <svg width={width()} height={height()} viewBox={`0 0 ${width()} ${height()}`} aria-hidden="true">
      <path d={path()} fill="none" stroke={props.tone ?? "var(--brand)"} stroke-width="1.6" stroke-linecap="round" opacity="0.85" />
    </svg>
  );
}

/** 折线风格的小标签列表。 */
export function MiniList(props: { children: JSX.Element }) {
  return <div class="mini-list">{props.children}</div>;
}

export { Icon, For };
export type { IconName };

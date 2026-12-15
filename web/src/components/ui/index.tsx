import type { JSX } from "solid-js";
import { createEffect, createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { t } from "../../i18n";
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

/** 指标卡（Kumo Card 模式：图标 + 标签 + 值 + 辅助 + 迷你趋势，等高对齐）。 */
export function StatCard(props: {
  label: string;
  value: JSX.Element;
  unit?: string;
  sub?: JSX.Element;
  icon: IconName;
  tone?: string;
  spark?: number[];
  sparkTone?: string;
  title?: string;
}) {
  return (
    <div class="stat-card" title={props.title}>
      <div class="stat-top">
        <span class="stat-icon" style={`--tone: ${props.tone ?? "var(--brand)"}`}>
          <Icon name={props.icon} />
        </span>
        <span class="stat-label">{props.label}</span>
      </div>
      <div class="stat-value-row">
        <div class="stat-value">
          {props.value}
          <Show when={props.unit}><small>{props.unit}</small></Show>
        </div>
        <Show when={props.spark && props.spark!.length > 1}>
          <span class="stat-spark" aria-hidden="true">
            <Sparkline values={props.spark!} tone={props.sparkTone} />
          </span>
        </Show>
      </div>
      <Show when={props.sub}><div class="stat-sub">{props.sub}</div></Show>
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

let sparkSeq = 0;

/** 把点列转换为平滑的三次贝塞尔路径（Catmull-Rom，控制点做边界钳制避免溢出）。 */
function smoothPoints(points: Array<[number, number]>, height: number, tension = 0.42): string {
  if (points.length === 0) return "";
  if (points.length === 1) return `M${points[0][0].toFixed(1)},${points[0][1].toFixed(1)}`;
  const clampY = (value: number) => Math.min(height - 1, Math.max(1, value));
  let d = `M${points[0][0].toFixed(1)},${points[0][1].toFixed(1)}`;
  for (let i = 0; i < points.length - 1; i += 1) {
    const p0 = points[Math.max(0, i - 1)];
    const p1 = points[i];
    const p2 = points[i + 1];
    const p3 = points[Math.min(points.length - 1, i + 2)];
    const c1x = p1[0] + ((p2[0] - p0[0]) * tension) / 3;
    const c1y = clampY(p1[1] + ((p2[1] - p0[1]) * tension) / 3);
    const c2x = p2[0] - ((p3[0] - p1[0]) * tension) / 3;
    const c2y = clampY(p2[1] - ((p3[1] - p1[1]) * tension) / 3);
    d += ` C${c1x.toFixed(1)},${c1y.toFixed(1)} ${c2x.toFixed(1)},${c2y.toFixed(1)} ${p2[0].toFixed(1)},${p2[1].toFixed(1)}`;
  }
  return d;
}

/** 迷你趋势线（指标卡右上角：平滑线 + 渐变面积 + 末点圆点）。 */
export function Sparkline(props: { values: number[]; tone?: string; width?: number; height?: number }) {
  const gradientId = `spark-${(sparkSeq += 1)}`;
  const width = () => props.width ?? 64;
  const height = () => props.height ?? 20;
  const color = () => {
    const raw = props.tone ?? "var(--brand)";
    return /^[a-z]+$/.test(raw) ? `var(--${raw})` : raw;
  };
  const points = (): Array<[number, number]> => {
    const values = props.values;
    if (values.length < 2) return [];
    const max = Math.max(...values, 1);
    const left = 1;
    const right = width() - 2;
    const top = 2.5;
    const bottom = height() - 2.5;
    const stepX = (right - left) / (values.length - 1);
    return values.map((value, index) => [
      left + index * stepX,
      bottom - (Math.max(0, value) / max) * (bottom - top),
    ]);
  };
  const line = () => smoothPoints(points(), height());
  const area = () => {
    const pts = points();
    if (pts.length === 0) return "";
    const first = pts[0];
    const last = pts[pts.length - 1];
    return `${line()} L${last[0].toFixed(1)},${height()} L${first[0].toFixed(1)},${height()} Z`;
  };
  const last = () => points()[points().length - 1];
  return (
    <svg width={width()} height={height()} viewBox={`0 0 ${width()} ${height()}`} aria-hidden="true" class="sparkline">
      <defs>
        <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color={color()} stop-opacity="0.26" />
          <stop offset="100%" stop-color={color()} stop-opacity="0" />
        </linearGradient>
      </defs>
      <path d={area()} fill={`url(#${gradientId})`} />
      <path d={line()} fill="none" stroke={color()} stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" />
      <Show when={last()}>
        {(point) => <circle cx={point()[0].toFixed(1)} cy={point()[1].toFixed(1)} r="1.9" fill={color()} />}
      </Show>
    </svg>
  );
}

/** 折线风格的小标签列表。 */
export function MiniList(props: { children: JSX.Element }) {
  return <div class="mini-list">{props.children}</div>;
}

export { Icon, For };
export type { IconName };

/* ==========================================================================
 * Kumo 对齐组件补充（2026-12-14）：Input / Select / Switch / Tooltip / Dialog / Toast / Skeleton
 * 视觉规则见 docs/kumo-reference.md §3；均为无依赖的 Solid 组件。
 * ========================================================================== */

/** 文本输入（受控，可带前置图标）。 */
export function Input(props: {
  id?: string;
  value: string;
  placeholder?: string;
  size?: "md" | "sm";
  type?: string;
  invalid?: boolean;
  disabled?: boolean;
  ariaLabel?: string;
  icon?: IconName;
  autocomplete?: string;
  inputmode?: "text" | "numeric" | "decimal" | "tel" | "url" | "email" | "search" | "none";
  required?: boolean;
  onInput?: (value: string) => void;
  onEnter?: () => void;
}) {
  return (
    <span class="input-wrap">
      <Show when={props.icon}>
        <span class="input-icon" aria-hidden="true">
          <Icon name={props.icon!} size={14} />
        </span>
      </Show>
      <input
        id={props.id}
        type={props.type ?? "text"}
        class={`input${props.size === "sm" ? " input-sm" : ""}`}
        autocomplete={props.autocomplete}
        inputmode={props.inputmode}
        required={props.required}
        value={props.value}
        placeholder={props.placeholder}
        disabled={props.disabled}
        aria-label={props.ariaLabel ?? props.placeholder}
        aria-invalid={props.invalid ? "true" : undefined}
        onInput={(e) => props.onInput?.(e.currentTarget.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") props.onEnter?.();
        }}
      />
    </span>
  );
}

/** 下拉选择（Kumo Select 配方）。 */
export function Select(props: {
  value: string;
  options: { value: string; label: string }[];
  size?: "md" | "sm";
  disabled?: boolean;
  ariaLabel?: string;
  onChange?: (value: string) => void;
}) {
  return (
    <select
      class={`input${props.size === "sm" ? " input-sm" : ""}`}
      value={props.value}
      disabled={props.disabled}
      aria-label={props.ariaLabel}
      onChange={(e) => props.onChange?.(e.currentTarget.value)}
    >
      <For each={props.options}>{(option) => <option value={option.value}>{option.label}</option>}</For>
    </select>
  );
}

/** 开关（Kumo Switch：圆角轨道 + 滑块）。 */
export function Switch(props: {
  checked: boolean;
  label?: string;
  ariaLabel?: string;
  disabled?: boolean;
  onChange?: (checked: boolean) => void;
}) {
  return (
    <label class="switch">
      <input
        type="checkbox"
        checked={props.checked}
        disabled={props.disabled}
        aria-label={props.ariaLabel ?? props.label}
        onChange={(e) => props.onChange?.(e.currentTarget.checked)}
      />
      <Show when={props.label}>{props.label}</Show>
    </label>
  );
}

/** 轻量 Tooltip：hover/focus 显示（无 JS 定位，适合行内短提示）。 */
export function Tooltip(props: { label: string; children: JSX.Element }) {
  return (
    <span class="tooltip-wrap" tabindex="0">
      {props.children}
      <span class="tooltip" role="tooltip">
        {props.label}
      </span>
    </span>
  );
}

/** 确认/详情对话框（Kumo Dialog：头部关闭 + 可滚动内容区 + 底部操作）。 */
export function Dialog(props: {
  open: boolean;
  title: string;
  subtitle?: string;
  icon?: IconName;
  children?: JSX.Element;
  confirmLabel?: string;
  cancelLabel?: string;
  confirmIcon?: IconName;
  cancelIcon?: IconName;
  closeLabel?: string;
  danger?: boolean;
  busy?: boolean;
  hideCancel?: boolean;
  size?: "sm" | "md" | "lg";
  onCancel?: () => void;
  onConfirm?: () => void;
}) {
  let panelRef: HTMLDivElement | undefined;
  let previousFocus: HTMLElement | null = null;
  const titleId = `dialog-title-${Math.random().toString(36).slice(2, 8)}`;
  // 边沿检测：父组件常在输入时 setForm({...}) 重建 open 派生表达式；memo 只在布尔值真正变化时通知，
  // 避免每次输入都把焦点抢回 dialog 面板（修复表单输入一个字母就失焦）。
  const open = createMemo(() => !!props.open);

  createEffect(() => {
    if (open()) {
      previousFocus = document.activeElement as HTMLElement | null;
      queueMicrotask(() => {
        if (!open() || !panelRef) return;
        // 若焦点仍在面板内（用户已聚焦输入框），不要抢回面板本身。
        if (panelRef.contains(document.activeElement)) return;
        if (document.activeElement === panelRef) return;
        panelRef.focus();
      });
    } else {
      const target = previousFocus;
      previousFocus = null;
      if (target && target.isConnected) target.focus?.();
    }
  });

  onMount(() => {
    const onKey = (event: KeyboardEvent) => {
      if (!props.open) return;
      if (event.key === "Escape") {
        props.onCancel?.();
        return;
      }
      if (event.key === "Tab" && panelRef) {
        const focusables = panelRef.querySelectorAll<HTMLElement>(
          "button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex='-1'])",
        );
        if (focusables.length === 0) return;
        const first = focusables[0];
        const last = focusables[focusables.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      }
    };
    window.addEventListener("keydown", onKey);
    onCleanup(() => window.removeEventListener("keydown", onKey));
  });

  return (
    <Show when={props.open}>
      <div class="dialog-backdrop" onClick={(e) => e.target === e.currentTarget && props.onCancel?.()}>
        <div
          class={`dialog dialog-${props.size ?? "md"}`}
          role="dialog"
          aria-modal="true"
          aria-labelledby={titleId}
          tabindex="-1"
          ref={panelRef}
        >
          <header class="dialog-head">
            <div class="dialog-heading">
              <Show when={props.icon}>
                <span class="dialog-icon" aria-hidden="true">
                  <Icon name={props.icon!} size={16} />
                </span>
              </Show>
              <div>
                <h3 id={titleId}>{props.title}</h3>
                <Show when={props.subtitle}>
                  <p class="dialog-sub">{props.subtitle}</p>
                </Show>
              </div>
            </div>
            <button
              type="button"
              class="dialog-close"
              aria-label={props.closeLabel ?? props.cancelLabel ?? t("dialog.close")}
              onClick={props.onCancel}
            >
              <Icon name="close" size={15} />
            </button>
          </header>
          <div class="dialog-body">{props.children}</div>
          <footer class="dialog-actions">
            <Show when={!props.hideCancel}>
              <Button variant="ghost" size="sm" icon={props.cancelIcon} onClick={props.onCancel}>
                {props.cancelLabel ?? t("dialog.cancel")}
              </Button>
            </Show>
            <Button
              variant={props.danger ? "danger" : "brand"}
              size="sm"
              icon={props.confirmIcon}
              disabled={props.busy}
              onClick={props.onConfirm}
            >
              {props.confirmLabel ?? t("dialog.confirm")}
            </Button>
          </footer>
        </div>
      </div>
    </Show>
  );
}

/** 详情列表项（定义行，Kumo 表面 + 细分隔线）。 */
export interface DetailItem {
  label: string;
  value: string;
  mono?: boolean;
  tone?: "neutral" | "ok" | "warn" | "danger" | "brand";
}

export interface DetailSection {
  title?: string;
  items: DetailItem[];
}

/** 分组详情列表：用于弹窗/抽屉内容，标签列固定、值列自动换行。 */
export function DetailList(props: { sections: DetailSection[] }) {
  return (
    <div class="detail-sections">
      <For each={props.sections}>
        {(section) => (
          <section class="detail-section">
            <Show when={section.title}>
              <h4>{section.title}</h4>
            </Show>
            <dl class="detail-grid">
              <For each={section.items}>
                {(item) => (
                  <div class="detail-row">
                    <dt>{item.label}</dt>
                    <dd classList={{ mono: item.mono }}>
                      <Show when={item.tone} fallback={item.value}>
                        <Badge tone={item.tone}>{item.value}</Badge>
                      </Show>
                    </dd>
                  </div>
                )}
              </For>
            </dl>
          </section>
        )}
      </For>
    </div>
  );
}

/** 全局轻量 Toast（模块级信号 + 自动消失）。 */
export type ToastTone = "default" | "ok" | "danger";
interface ToastItem {
  id: number;
  message: string;
  tone: ToastTone;
}

const [toasts, setToasts] = createSignal<ToastItem[]>([]);
let toastSeq = 0;

/** 显示一条 3.2s 自动消失的提示。 */
export function toast(message: string, tone: ToastTone = "default") {
  const id = ++toastSeq;
  setToasts([...toasts(), { id, message, tone }]);
  window.setTimeout(() => setToasts(toasts().filter((t) => t.id !== id)), 3200);
}

/** 挂在应用根部的 Toast 容器。 */
export function ToastHost() {
  return (
    <div class="toast-stack" aria-live="polite">
      <For each={toasts()}>
        {(item) => (
          <div class={`toast ${item.tone}`}>
            <Icon name={item.tone === "ok" ? "check" : item.tone === "danger" ? "alert" : "info"} size={15} />
            <span>{item.message}</span>
          </div>
        )}
      </For>
    </div>
  );
}

/** 骨架占位。 */
export function Skeleton(props: { width?: string; height?: string }) {
  return <span class="skeleton" style={`width:${props.width ?? "100%"};height:${props.height ?? "12px"};display:block`} />;
}

/** 多行骨架（列表/表格加载态，role=status 供读屏播报）。 */
export function SkeletonRows(props: { rows?: number; height?: string }) {
  return (
    <div class="skeleton-rows" role="status" aria-label={t("common.loading")}>
      <For each={Array.from({ length: props.rows ?? 5 })}>{() => <Skeleton height={props.height ?? "14px"} />}</For>
    </div>
  );
}

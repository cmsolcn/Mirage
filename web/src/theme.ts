// 主题：auto/light/dark，持久化到 localStorage，auto 跟随 prefers-color-scheme。
import { createSignal } from "solid-js";

export type ThemeMode = "auto" | "light" | "dark";
export type ResolvedTheme = "light" | "dark";
export type Accent = "orange" | "blue" | "green" | "violet";

/** 强调色选项（O2）：色值与 tokens.css 的 data-accent 调色板一致。 */
export const ACCENT_OPTIONS: { value: Accent; color: string }[] = [
  { value: "orange", color: "#f6821f" },
  { value: "blue", color: "#4f6bff" },
  { value: "green", color: "#10b981" },
  { value: "violet", color: "#8b5cf6" },
];

const STORAGE_KEY = "mirage.theme";
const ACCENT_KEY = "mirage.accent";

/** 纯函数：根据模式与系统偏好解析实际主题（便于测试）。 */
export function resolveTheme(mode: ThemeMode, prefersDark: boolean): ResolvedTheme {
  if (mode === "auto") return prefersDark ? "dark" : "light";
  return mode;
}

function storedMode(): ThemeMode {
  if (typeof localStorage === "undefined") return "auto";
  const v = localStorage.getItem(STORAGE_KEY);
  return v === "light" || v === "dark" || v === "auto" ? v : "auto";
}

export const [themeMode, setThemeModeSignal] = createSignal<ThemeMode>(storedMode());

/** 纯函数：把任意存储值规整为合法强调色（默认 orange）。 */
export function normalizeAccent(value: string | null | undefined): Accent {
  return value === "blue" || value === "green" || value === "violet" || value === "orange" ? value : "orange";
}

function storedAccent(): Accent {
  if (typeof localStorage === "undefined") return "orange";
  return normalizeAccent(localStorage.getItem(ACCENT_KEY));
}

export const [accent, setAccentSignal] = createSignal<Accent>(storedAccent());

function prefersDark(): boolean {
  return typeof window !== "undefined" && !!window.matchMedia?.("(prefers-color-scheme: dark)").matches;
}

function apply(): void {
  if (typeof document === "undefined") return;
  const resolved = resolveTheme(themeMode(), prefersDark());
  document.documentElement.dataset.theme = resolved;
  document.documentElement.style.colorScheme = resolved;
}

function applyAccent(): void {
  if (typeof document === "undefined") return;
  document.documentElement.dataset.accent = accent();
}

/** 切换强调色（立即生效并持久化）。 */
export function setAccent(next: Accent): void {
  setAccentSignal(normalizeAccent(next));
  if (typeof localStorage !== "undefined") localStorage.setItem(ACCENT_KEY, accent());
  applyAccent();
}

export function setThemeMode(mode: ThemeMode): void {
  setThemeModeSignal(mode);
  if (typeof localStorage !== "undefined") localStorage.setItem(STORAGE_KEY, mode);
  apply();
}

/** 初始化：应用当前主题并监听系统主题变化（auto 模式实时跟随）。 */
export function initTheme(): () => void {
  apply();
  applyAccent();
  if (typeof window === "undefined" || !window.matchMedia) return () => undefined;
  const mq = window.matchMedia("(prefers-color-scheme: dark)");
  const handler = () => apply();
  mq.addEventListener?.("change", handler);
  return () => mq.removeEventListener?.("change", handler);
}

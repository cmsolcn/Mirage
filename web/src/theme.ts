// 主题：auto/light/dark，持久化到 localStorage，auto 跟随 prefers-color-scheme。
import { createSignal } from "solid-js";

export type ThemeMode = "auto" | "light" | "dark";
export type ResolvedTheme = "light" | "dark";

const STORAGE_KEY = "mirage.theme";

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

function prefersDark(): boolean {
  return typeof window !== "undefined" && !!window.matchMedia?.("(prefers-color-scheme: dark)").matches;
}

function apply(): void {
  if (typeof document === "undefined") return;
  const resolved = resolveTheme(themeMode(), prefersDark());
  document.documentElement.dataset.theme = resolved;
  document.documentElement.style.colorScheme = resolved;
}

export function setThemeMode(mode: ThemeMode): void {
  setThemeModeSignal(mode);
  if (typeof localStorage !== "undefined") localStorage.setItem(STORAGE_KEY, mode);
  apply();
}

/** 初始化：应用当前主题并监听系统主题变化（auto 模式实时跟随）。 */
export function initTheme(): () => void {
  apply();
  if (typeof window === "undefined" || !window.matchMedia) return () => undefined;
  const mq = window.matchMedia("(prefers-color-scheme: dark)");
  const handler = () => apply();
  mq.addEventListener?.("change", handler);
  return () => mq.removeEventListener?.("change", handler);
}

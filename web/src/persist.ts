// 持久化选择与 hash 路由辅助（O3）：localStorage 读写做白名单校验，损坏/不可用时回退默认值。
import { createSignal, type Accessor } from "solid-js";

/** 最小存储接口（便于测试注入）。 */
export interface KeyValueStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

/** 浏览器 localStorage 的安全包装；隐私模式/无存储环境返回 null。 */
export function localStore(): KeyValueStorage | null {
  try {
    return typeof localStorage === "undefined" ? null : localStorage;
  } catch {
    return null;
  }
}

/** 从存储读取白名单内的枚举值；缺失/非法/异常时返回 fallback。 */
export function readChoice<T extends string>(
  storage: KeyValueStorage | null | undefined,
  key: string,
  fallback: T,
  allowed: readonly T[],
): T {
  try {
    const raw = storage?.getItem(key);
    return raw && (allowed as readonly string[]).includes(raw) ? (raw as T) : fallback;
  } catch {
    return fallback;
  }
}

/** 写入枚举值；配额满/隐私模式等异常静默忽略（不影响功能）。 */
export function writeChoice(storage: KeyValueStorage | null | undefined, key: string, value: string): void {
  try {
    storage?.setItem(key, value);
  } catch {
    /* 忽略：存储不可用不应影响面板使用 */
  }
}

/** 响应式持久化枚举：读取时校验白名单，变更时写回 localStorage。 */
export function persistedChoice<T extends string>(
  key: string,
  fallback: T,
  allowed: readonly T[],
): [Accessor<T>, (next: string) => void] {
  const storage = localStore();
  const [value, setValue] = createSignal<T>(readChoice(storage, key, fallback, allowed));
  const set = (next: string) => {
    const safe = (allowed as readonly string[]).includes(next) ? (next as T) : fallback;
    setValue(() => safe);
    writeChoice(storage, key, safe);
  };
  return [value, set];
}

/** 从 location.hash 解析 tab：`#/connections` → connections；非法/缺失回退 fallback。 */
export function readHashTab<T extends string>(hash: string, allowed: readonly T[], fallback: T): T {
  const raw = hash.replace(/^#\/?/, "").split("?")[0].trim();
  return (allowed as readonly string[]).includes(raw) ? (raw as T) : fallback;
}

import type { Proxy } from "./api";

/** mihomo 内置策略/伪节点类型（不属于真实订阅节点）。 */
const BUILTIN_TYPES = new Set(["direct", "reject", "rejectdrop", "pass", "passrule", "compatible", "dns", "block"]);
const BUILTIN_NAMES = new Set(["DIRECT", "REJECT", "REJECT-DROP", "REJECTDROP", "PASS", "PASS-RULE", "PASSRULE", "COMPATIBLE", "DNS", "BLOCK"]);

/** 是否为内置策略/伪节点（按 type 优先，名称兜底；分组不算内置节点）。 */
export function isBuiltinProxy(proxy: Proxy): boolean {
  if (proxy.group) return false;
  const type = (proxy.type ?? "").toLowerCase();
  if (BUILTIN_TYPES.has(type)) return true;
  return BUILTIN_NAMES.has((proxy.name ?? "").trim().toUpperCase());
}

/** 真实节点：去掉分组与内置策略（DIRECT/REJECT/PASS/COMPATIBLE 等）。 */
export function realNodes(proxies: Proxy[]): Proxy[] {
  return proxies.filter((proxy) => !proxy.group && !isBuiltinProxy(proxy));
}

/** 可见分组：隐藏 GLOBAL 内置组；若只剩 GLOBAL（或全部被过滤）则回退显示，避免空列表。 */
export function visibleGroups(proxies: Proxy[]): Proxy[] {
  const groups = proxies.filter((proxy) => proxy.group);
  const filtered = groups.filter((group) => group.name.trim().toUpperCase() !== "GLOBAL");
  return filtered.length > 0 ? filtered : groups;
}

/** 可手动切换的分组类型（selector）；url-test/fallback/load-balance 等交给内核自动选择。 */
export function canSwitchGroup(group: Proxy): boolean {
  return !group.group || (group.type ?? "").toLowerCase() === "select";
}

/** 可切换分组（selector）列表。 */
export function selectorGroups(proxies: Proxy[]): Proxy[] {
  return visibleGroups(proxies).filter(canSwitchGroup);
}

/** 分组可选成员：优先使用内核返回的 all；缺失时回退当前项（兼容旧适配器）。 */
export function groupMembers(group: Proxy, proxies: Proxy[]): string[] {
  if (Array.isArray(group.all) && group.all.length > 0) return [...group.all];
  if (group.now) return [group.now];
  return proxies.filter((proxy) => proxy.group && canSwitchGroup(proxy)).map((proxy) => proxy.name);
}

export type MemberKind = "group" | "builtin" | "node";

export interface GroupMember {
  name: string;
  kind: MemberKind;
}

/** 将 all 中的成员名分类（分组 / 内置策略 / 真实节点），用于下拉与展示。 */
export function describeMembers(group: Proxy, proxies: Proxy[]): GroupMember[] {
  return groupMembers(group, proxies).map((name) => {
    const found = proxies.find((proxy) => proxy.name === name);
    if (found?.group) return { name, kind: "group" as const };
    if (found && isBuiltinProxy(found)) return { name, kind: "builtin" as const };
    if (BUILTIN_NAMES.has(name.trim().toUpperCase())) return { name, kind: "builtin" as const };
    return { name, kind: "node" as const };
  });
}

/** 解析最终出口：沿 now 链路追踪分组直到真实节点/内置策略（带环路保护）。 */
export function resolveFinalNode(name: string, proxies: Proxy[], depth = 0): string {
  if (!name || depth > 8) return name;
  const group = proxies.find((proxy) => proxy.group && proxy.name === name);
  if (!group) return name;
  const next = group.now ?? "";
  if (!next || next === name) return name;
  return resolveFinalNode(next, proxies, depth + 1);
}

export interface GroupEgress {
  /** 分组当前选中的成员（可能仍是子分组，如 PROXY → 自动）。 */
  selected: string;
  /** 沿 now 链路解析出的最终出口（如 自动 → node-a）。 */
  final: string;
}

/** 计算分组当前选择与最终解析出口；用于分组卡与当前分组提示。 */
export function groupEgress(group: Proxy, proxies: Proxy[]): GroupEgress {
  const selected = group.now ?? "";
  return { selected, final: resolveFinalNode(selected, proxies) };
}

/** 节点是否属于分组可选成员（all）。 */
export function isMemberOfGroup(nodeName: string, group: Proxy, proxies: Proxy[]): boolean {
  return groupMembers(group, proxies).includes(nodeName);
}

/** 是否允许把当前分组切到该节点：仅 selector 组且节点在其 all 成员中。 */
export function canSwitchTo(group: Proxy, nodeName: string, proxies: Proxy[]): boolean {
  return canSwitchGroup(group) && isMemberOfGroup(nodeName, group, proxies);
}

/** 默认当前分组：首个 selector 组（PROXY）；否则首个可见分组。 */
export function defaultCurrentGroup(proxies: Proxy[]): Proxy | undefined {
  return selectorGroups(proxies)[0] ?? visibleGroups(proxies)[0];
}


/** 代理模式（与 mihomo runtime.mode 一致）。 */
export const PROXY_MODES = ["rule", "global", "direct"] as const;
export type ProxyMode = (typeof PROXY_MODES)[number];

/** 判断字符串是否为受支持代理模式。 */
export function isProxyMode(value: unknown): value is ProxyMode {
  return typeof value === "string" && (PROXY_MODES as readonly string[]).includes(value);
}

export interface QuickSelector {
  group: Proxy;
  members: GroupMember[];
}

/** 总览快捷切换使用的 selector 分组：优先 PROXY，否则首个 selector；无则返回 null。 */
export function resolveProxySelector(proxies: Proxy[]): QuickSelector | null {
  const groups = visibleGroups(proxies);
  const group = groups.find((item) => item.name.trim().toUpperCase() === "PROXY" && canSwitchGroup(item)) ?? groups.find(canSwitchGroup);
  if (!group) return null;
  return { group, members: describeMembers(group, proxies) };
}

import type { Connection, Proxy, Rule } from "./api";
import { resolveFinalNode } from "./proxy-utils";

/** 连接聚合摘要：仅在内存中保留计数与 Top N，不保留完整连接对象。 */
export interface ConnProxyRow {
  name: string;
  count: number;
  up: number;
  down: number;
}

export interface ConnSummary {
  total: number;
  tcp: number;
  udp: number;
  other: number;
  topProxies: ConnProxyRow[];
}

export const EMPTY_CONN_SUMMARY: ConnSummary = { total: 0, tcp: 0, udp: 0, other: 0, topProxies: [] };

/** 把一次 SSE 连接快照聚合为 Overview 所需的最小摘要（单次遍历，Top N 排序）。 */
export function summarizeConnections(list: Connection[], topN = 5): ConnSummary {
  const rows = new Map<string, ConnProxyRow>();
  let tcp = 0;
  let udp = 0;
  let other = 0;
  for (const connection of list) {
    const network = (connection.network ?? "").toLowerCase();
    if (network === "tcp") tcp += 1;
    else if (network === "udp") udp += 1;
    else other += 1;
    const chains = connection.chains ?? [];
    const name = chains.length > 0 ? chains[chains.length - 1] : connection.rule ?? "-";
    const row = rows.get(name);
    if (row) {
      row.count += 1;
      row.up += connection.upload_speed ?? 0;
      row.down += connection.download_speed ?? 0;
    } else {
      rows.set(name, {
        name,
        count: 1,
        up: connection.upload_speed ?? 0,
        down: connection.download_speed ?? 0,
      });
    }
  }
  const topProxies = [...rows.values()]
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
    .slice(0, topN)
    .map((row) => ({ ...row }));
  return { total: list.length, tcp, udp, other, topProxies };
}

/** 当前出口摘要（Overview 只需出口节点名与延迟）。 */
export interface EgressSummary {
  name: string;
  delay: number;
}

export const EMPTY_EGRESS: EgressSummary = { name: "", delay: 0 };

/** 从代理列表解析 PROXY 分组的最终出口节点（沿 自动/嵌套分组 now 链路）及其延迟。 */
export function summarizeEgress(list: Proxy[]): EgressSummary {
  const group = list.find((proxy) => proxy.name === "PROXY" && proxy.group);
  const selected = group?.now ?? "";
  const name = selected ? resolveFinalNode(selected, list) : "";
  const node = name ? list.find((proxy) => proxy.name === name && !proxy.group) : undefined;
  return { name, delay: node && node.delay > 0 ? node.delay : 0 };
}

/** 取命中数最高的 N 条规则（Overview 只保留 Top N，不长期持有完整规则列表）。 */
export function topRulesByHits(list: Rule[], topN = 5): Rule[] {
  return list
    .filter((rule) => rule.hit_count > 0)
    .sort((a, b) => b.hit_count - a.hit_count || a.index - b.index)
    .slice(0, topN);
}

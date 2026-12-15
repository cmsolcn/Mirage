import { describe, expect, it } from "vitest";
import type { Connection, Proxy, Rule } from "./api";
import { summarizeConnections, summarizeEgress, topRulesByHits } from "./summary";

function conn(overrides: Partial<Connection>): Connection {
  return {
    id: "c",
    start: "2026-12-15T00:00:00Z",
    upload: 0,
    download: 0,
    ...overrides,
  } as Connection;
}

describe("summarizeConnections", () => {
  it("统计协议数量与 Top N 代理，且不保留输入对象", () => {
    const list = [
      conn({ network: "tcp", chains: ["PROXY", "node-a"], upload_speed: 10, download_speed: 20 }),
      conn({ network: "tcp", chains: ["PROXY", "node-a"], upload_speed: 1 }),
      conn({ network: "udp", chains: ["PROXY", "node-b"] }),
      conn({ network: "udp", chains: ["PROXY", "node-b"] }),
      conn({ network: "", rule: "MATCH" }),
      conn({ network: "tcp", chains: ["PROXY", "node-c"] }),
      conn({ network: "tcp", chains: ["PROXY", "node-d"] }),
    ];
    const summary = summarizeConnections(list, 2);
    expect(summary.total).toBe(7);
    expect([summary.tcp, summary.udp, summary.other]).toEqual([4, 2, 1]);
    expect(summary.topProxies.map((row) => row.name)).toEqual(["node-a", "node-b"]);
    expect(summary.topProxies[0].count).toBe(2);
    expect(summary.topProxies[0].up).toBe(11);
  });

  it("空列表返回零值", () => {
    expect(summarizeConnections([])).toEqual({ total: 0, tcp: 0, udp: 0, other: 0, topProxies: [] });
  });
});

describe("summarizeEgress", () => {
  it("读取 PROXY 当前节点延迟，忽略分组成员项", () => {
    const list = [
      { name: "PROXY", group: true, now: "node-a" },
      { name: "node-a", delay: 120 },
      { name: "node-b", delay: 240 },
    ] as unknown as Proxy[];
    expect(summarizeEgress(list)).toEqual({ name: "node-a", delay: 120 });
    expect(summarizeEgress([])).toEqual({ name: "", delay: 0 });
  });

  it("PROXY 选中自动组时解析到最终节点与延迟", () => {
    const list = [
      { name: "PROXY", type: "select", group: true, now: "自动", all: ["自动", "node-a", "node-b"] },
      { name: "自动", type: "url-test", group: true, now: "node-a", all: ["node-a", "node-b"] },
      { name: "node-a", type: "vless", delay: 120, group: false },
      { name: "node-b", type: "vless", delay: 240, group: false },
    ] as unknown as Proxy[];
    expect(summarizeEgress(list)).toEqual({ name: "node-a", delay: 120 });
  });
});

describe("topRulesByHits", () => {
  it("按命中数排序并截断 Top N", () => {
    const rules = [
      { index: 1, hit_count: 5, type: "a", payload: "x", proxy: "P", miss_count: 0 },
      { index: 2, hit_count: 0, type: "b", payload: "y", proxy: "P", miss_count: 0 },
      { index: 3, hit_count: 9, type: "c", payload: "z", proxy: "D", miss_count: 0 },
    ] as Rule[];
    expect(topRulesByHits(rules, 1).map((rule) => rule.index)).toEqual([3]);
    expect(topRulesByHits(rules).map((rule) => rule.index)).toEqual([3, 1]);
  });
});

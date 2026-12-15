import { describe, expect, it } from "vitest";
import type { Proxy } from "./api";
import {
  canSwitchGroup,
  canSwitchTo,
  defaultCurrentGroup,
  describeMembers,
  groupEgress,
  groupMembers,
  isBuiltinProxy,
  realNodes,
  isProxyMode,
  resolveFinalNode,
  resolveProxySelector,
  selectorGroups,
  visibleGroups,
} from "./proxy-utils";

const proxies: Proxy[] = [
  { name: "GLOBAL", type: "select", now: "自动", alive: false, delay: 0, group: true, all: ["PROXY", "自动", "DIRECT", "node-a", "node-b"] },
  { name: "PROXY", type: "select", now: "自动", alive: false, delay: 0, group: true, all: ["自动", "DIRECT", "node-a", "node-b"] },
  { name: "自动", type: "url-test", now: "node-a", alive: false, delay: 0, group: true, all: ["node-a", "node-b"] },
  { name: "COMPATIBLE", type: "compatible", alive: true, delay: 0, group: false },
  { name: "DIRECT", type: "direct", alive: true, delay: 0, group: false },
  { name: "PASS", type: "pass", alive: true, delay: 0, group: false },
  { name: "PASS-RULE", type: "passrule", alive: true, delay: 0, group: false },
  { name: "REJECT", type: "reject", alive: true, delay: 0, group: false },
  { name: "REJECT-DROP", type: "rejectdrop", alive: true, delay: 0, group: false },
  { name: "node-a", type: "vless", alive: true, delay: 120, group: false },
  { name: "node-b", type: "vless", alive: true, delay: 240, group: false },
];

describe("proxy-utils 内置过滤", () => {
  it("过滤 6 个内置伪节点，只保留真实节点", () => {
    expect(realNodes(proxies).map((p) => p.name)).toEqual(["node-a", "node-b"]);
    for (const name of ["COMPATIBLE", "DIRECT", "PASS", "PASS-RULE", "REJECT", "REJECT-DROP"]) {
      expect(isBuiltinProxy(proxies.find((p) => p.name === name)!), name).toBe(true);
    }
    expect(isBuiltinProxy(proxies.find((p) => p.name === "node-a")!)).toBe(false);
  });

  it("隐藏 GLOBAL 分组；仅剩 GLOBAL 时回退显示", () => {
    expect(visibleGroups(proxies).map((g) => g.name)).toEqual(["PROXY", "自动"]);
    const onlyGlobal = proxies.filter((p) => p.name === "GLOBAL" || p.name === "node-a");
    expect(visibleGroups(onlyGlobal).map((g) => g.name)).toEqual(["GLOBAL"]);
  });
});

describe("proxy-utils 分组与切换", () => {
  it("selector 组才可切换；默认当前分组为首个 selector", () => {
    expect(selectorGroups(proxies).map((g) => g.name)).toEqual(["PROXY"]);
    expect(canSwitchGroup(proxies.find((g) => g.name === "PROXY")!)).toBe(true);
    expect(canSwitchGroup(proxies.find((g) => g.name === "自动")!)).toBe(false);
    expect(defaultCurrentGroup(proxies)?.name).toBe("PROXY");
  });

  it("成员只来自 all，并保留顺序与类型", () => {
    const proxy = proxies.find((g) => g.name === "PROXY")!;
    expect(groupMembers(proxy, proxies)).toEqual(["自动", "DIRECT", "node-a", "node-b"]);
    expect(describeMembers(proxy, proxies)).toEqual([
      { name: "自动", kind: "group" },
      { name: "DIRECT", kind: "builtin" },
      { name: "node-a", kind: "node" },
      { name: "node-b", kind: "node" },
    ]);
  });

  it("解析自动组/嵌套分组最终出口", () => {
    expect(resolveFinalNode("自动", proxies)).toBe("node-a");
    expect(resolveFinalNode("PROXY", proxies)).toBe("node-a");
    expect(resolveFinalNode("node-b", proxies)).toBe("node-b");
    expect(resolveFinalNode("DIRECT", proxies)).toBe("DIRECT");
    const auto = proxies.find((g) => g.name === "自动")!;
    expect(groupEgress(auto, proxies)).toEqual({ selected: "node-a", final: "node-a" });
    const proxy = proxies.find((g) => g.name === "PROXY")!;
    expect(groupEgress(proxy, proxies)).toEqual({ selected: "自动", final: "node-a" });
  });

  it("仅 selector 组的成员可切换；自动组禁用切换", () => {
    const proxy = proxies.find((g) => g.name === "PROXY")!;
    const auto = proxies.find((g) => g.name === "自动")!;
    expect(canSwitchTo(proxy, "node-b", proxies)).toBe(true);
    expect(canSwitchTo(proxy, "自动", proxies)).toBe(true);
    expect(canSwitchTo(proxy, "DIRECT", proxies)).toBe(true);
    expect(canSwitchTo(auto, "node-b", proxies)).toBe(false);
  });
});

describe("proxy-utils 快捷切换", () => {
  it("优先 PROXY selector，成员来自 all", () => {
    const quick = resolveProxySelector(proxies);
    expect(quick?.group.name).toBe("PROXY");
    expect(quick?.members.map((m) => m.name)).toEqual(["自动", "DIRECT", "node-a", "node-b"]);
  });

  it("无 PROXY 时回退首个 selector；仅自动组/空列表返回 null", () => {
    const onlyGlobal = proxies.filter((p) => p.name === "GLOBAL" || p.name === "node-a");
    expect(resolveProxySelector(onlyGlobal)?.group.name).toBe("GLOBAL");
    expect(resolveProxySelector([{ name: "自动", type: "url-test", now: "node-a", alive: false, delay: 0, group: true }])).toBeNull();
    expect(resolveProxySelector([])).toBeNull();
  });

  it("校验代理模式", () => {
    for (const mode of ["rule", "global", "direct"]) expect(isProxyMode(mode)).toBe(true);
    expect(isProxyMode("off")).toBe(false);
    expect(isProxyMode(null)).toBe(false);
  });
});

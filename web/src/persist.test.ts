import { describe, expect, it } from "vitest";
import { readChoice, readHashTab, writeChoice, type KeyValueStorage } from "./persist";

function memoryStorage(initial: Record<string, string> = {}): KeyValueStorage & { data: Record<string, string> } {
  const data: Record<string, string> = { ...initial };
  return {
    data,
    getItem: (key) => (key in data ? data[key] : null),
    setItem: (key, value) => {
      data[key] = value;
    },
  };
}

describe("readChoice / writeChoice", () => {
  const allowed = ["default", "traffic", "duration"] as const;
  it("读取白名单内的值", () => {
    expect(readChoice(memoryStorage({ k: "traffic" }), "k", "default", allowed)).toBe("traffic");
  });
  it("缺失、非法值回退默认", () => {
    expect(readChoice(memoryStorage(), "k", "default", allowed)).toBe("default");
    expect(readChoice(memoryStorage({ k: "bogus" }), "k", "default", allowed)).toBe("default");
  });
  it("存储抛异常（隐私模式）时回退默认", () => {
    const broken: KeyValueStorage = {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("denied");
      },
    };
    expect(readChoice(broken, "k", "default", allowed)).toBe("default");
    expect(() => writeChoice(broken, "k", "traffic")).not.toThrow();
  });
  it("写入后可以读回", () => {
    const storage = memoryStorage();
    writeChoice(storage, "k", "duration");
    expect(readChoice(storage, "k", "default", allowed)).toBe("duration");
  });
});

describe("readHashTab", () => {
  const allowed = ["overview", "connections", "config"] as const;
  it("解析 #/tab 形式", () => {
    expect(readHashTab("#/connections", allowed, "overview")).toBe("connections");
    expect(readHashTab("#connections", allowed, "overview")).toBe("connections");
    expect(readHashTab("#/config?x=1", allowed, "overview")).toBe("config");
  });
  it("空、非法或未知 tab 回退默认", () => {
    expect(readHashTab("", allowed, "overview")).toBe("overview");
    expect(readHashTab("#", allowed, "overview")).toBe("overview");
    expect(readHashTab("#/nope", allowed, "overview")).toBe("overview");
    expect(readHashTab("#main", allowed, "overview")).toBe("overview");
  });
});

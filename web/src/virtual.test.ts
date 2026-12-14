import { describe, expect, it } from "vitest";
import { virtualRange } from "./virtual";

describe("virtualRange", () => {
  it("空列表返回零窗口", () => {
    expect(virtualRange(0, 0, 520, 40)).toEqual({ start: 0, end: 0, offsetY: 0, totalHeight: 0 });
    expect(virtualRange(10, 0, 0, 40)).toEqual({ start: 0, end: 0, offsetY: 0, totalHeight: 0 });
  });
  it("顶部窗口含 overscan", () => {
    expect(virtualRange(1000, 0, 520, 40, 6)).toEqual({
      start: 0,
      end: 19, // ceil(520/40)=13 + 6
      offsetY: 0,
      totalHeight: 40000,
    });
  });
  it("滚动到中部", () => {
    expect(virtualRange(1000, 4000, 520, 40, 6)).toEqual({
      start: 94, // firstVisible=100 - 6
      end: 119, // 100 + 13 + 6
      offsetY: 3760,
      totalHeight: 40000,
    });
  });
  it("超出底部时截断到总数", () => {
    expect(virtualRange(1000, 999999, 520, 40, 6)).toEqual({
      start: 994,
      end: 1000,
      offsetY: 39760,
      totalHeight: 40000,
    });
  });
  it("负偏移钳制到 0", () => {
    expect(virtualRange(1000, -100, 520, 40, 0).start).toBe(0);
  });
});

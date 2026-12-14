import { describe, expect, it } from "vitest";
import { normalizeAccent, resolveTheme } from "./theme";

describe("theme", () => {
  it("auto 跟随系统偏好", () => {
    expect(resolveTheme("auto", true)).toBe("dark");
    expect(resolveTheme("auto", false)).toBe("light");
  });

  it("显式模式忽略系统偏好", () => {
    expect(resolveTheme("light", true)).toBe("light");
    expect(resolveTheme("dark", false)).toBe("dark");
  });

  it("强调色规整：未知值回退 orange", () => {
    expect(normalizeAccent("blue")).toBe("blue");
    expect(normalizeAccent("green")).toBe("green");
    expect(normalizeAccent("violet")).toBe("violet");
    expect(normalizeAccent("orange")).toBe("orange");
    expect(normalizeAccent("neon")).toBe("orange");
    expect(normalizeAccent(null)).toBe("orange");
  });
});

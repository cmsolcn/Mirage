import { describe, expect, it } from "vitest";
import { fmtRate, fmtTotal, ruleZh } from "./format";

describe("fmtTotal", () => {
  it("始终以 MB 起步", () => {
    expect(fmtTotal(0)).toBe("0 MB");
    expect(fmtTotal(-1)).toBe("0 MB");
    expect(fmtTotal(1024 * 1024)).toBe("1.00 MB");
  });
  it("GB/TB 换算", () => {
    expect(fmtTotal(1024 ** 3)).toBe("1.00 GB");
    expect(fmtTotal(1024 ** 4)).toBe("1.00 TB");
  });
});

describe("fmtRate", () => {
  it("零与字节", () => {
    expect(fmtRate(0)).toBe("0 B/s");
    expect(fmtRate(512)).toBe("512 B/s");
  });
  it("KB/MB 换算", () => {
    expect(fmtRate(1024)).toBe("1.0 KB/s");
    expect(fmtRate(1024 * 1024 * 1.5)).toBe("1.50 MB/s");
  });
});

describe("ruleZh", () => {
  it("已知规则翻译", () => {
    expect(ruleZh("Match")).toBe("匹配（兜底）");
    expect(ruleZh("RuleSet", "geoip-cn")).toBe("规则集 geoip-cn");
  });
  it("未知规则回退原类型", () => {
    expect(ruleZh("Weird", "x")).toBe("Weird x");
  });
});

import { describe, expect, it } from "vitest";
import { csvCell, exportFilename, toCSV, withBOM } from "./export";

describe("csvCell", () => {
  it("普通值直接输出", () => {
    expect(csvCell("hk-01")).toBe("hk-01");
    expect(csvCell(42)).toBe("42");
    expect(csvCell(null)).toBe("");
    expect(csvCell(undefined)).toBe("");
  });
  it("包含逗号/引号/换行时按 RFC4180 转义", () => {
    expect(csvCell("a,b")).toBe('"a,b"');
    expect(csvCell('say "hi"')).toBe('"say ""hi"""');
    expect(csvCell("line1\nline2")).toBe('"line1\nline2"');
  });
});

describe("toCSV", () => {
  it("按行拼接并用 CRLF 分隔", () => {
    const rows = [
      ["时间", "主机"],
      ["21:42:29", "www.gstatic.com:443"],
      ["a,b", 'x"y'],
    ];
    expect(toCSV(rows)).toBe('时间,主机\r\n21:42:29,www.gstatic.com:443\r\n"a,b","x""y"');
  });
});

describe("exportFilename", () => {
  it("生成带时间戳的文件名", () => {
    const fixed = new Date(2026, 11, 14, 22, 5, 9);
    expect(exportFilename("connections", "csv", fixed)).toBe("connections-20261214-220509.csv");
  });
});

describe("withBOM", () => {
  it("在文本前添加 UTF-8 BOM", () => {
    expect(withBOM("a,b")).toBe("\uFEFFa,b");
  });
});

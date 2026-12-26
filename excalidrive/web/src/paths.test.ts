import { describe, expect, it } from "vitest";
import { basename, conflictCopyPath, crumbs, dirname, displayName, join, toFileName } from "./paths";

describe("paths", () => {
  it("splits and joins root-relative paths", () => {
    expect(basename("a/b/c.excalidraw")).toBe("c.excalidraw");
    expect(basename("c.excalidraw")).toBe("c.excalidraw");
    expect(dirname("a/b/c.excalidraw")).toBe("a/b");
    expect(dirname("c.excalidraw")).toBe("");
    expect(join("", "x")).toBe("x");
    expect(join("a/b", "x")).toBe("a/b/x");
    expect(displayName("a/My Diagram.excalidraw")).toBe("My Diagram");
  });

  it("sanitizes new file names", () => {
    expect(toFileName("  Flow ")).toBe("Flow.excalidraw");
    expect(toFileName("flow.excalidraw")).toBe("flow.excalidraw");
    expect(toFileName("")).toBeNull();
    expect(toFileName("..")).toBeNull();
    expect(toFileName(".hidden")).toBeNull();
    expect(toFileName("a/b")).toBeNull();
    expect(toFileName("a:b")).toBeNull();
  });

  it("builds conflict copy names next to the original", () => {
    const d = new Date(2026, 11, 26, 14, 5, 9);
    expect(conflictCopyPath("docs/arch.excalidraw", d)).toBe(
      "docs/arch (conflict 2026-12-26 140509).excalidraw",
    );
    expect(conflictCopyPath("arch.excalidraw", d)).toBe("arch (conflict 2026-12-26 140509).excalidraw");
  });

  it("builds breadcrumbs", () => {
    expect(crumbs("", "My Drive")).toEqual([{ name: "My Drive", path: "" }]);
    expect(crumbs("a/b", "Root")).toEqual([
      { name: "Root", path: "" },
      { name: "a", path: "a" },
      { name: "b", path: "a/b" },
    ]);
  });
});

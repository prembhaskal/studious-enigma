// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { parseScene, serializeScene, EMPTY_SCENE } from "./scene";
import type { AppState, BinaryFiles } from "@excalidraw/excalidraw/types";

const PNG_1PX =
  "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";

const base = {
  angle: 0, strokeColor: "#1e1e1e", backgroundColor: "transparent", fillStyle: "solid",
  strokeWidth: 2, strokeStyle: "solid", roughness: 1, opacity: 100, groupIds: [],
  frameId: null, roundness: null, seed: 1, version: 3, versionNonce: 7, isDeleted: false,
  boundElements: null, updated: 1, link: null, locked: false,
};

const scene = {
  type: "excalidraw",
  version: 2,
  source: "test",
  elements: [
    { ...base, id: "rect1", type: "rectangle", x: 0, y: 0, width: 100, height: 50, index: "a0",
      customData: { docRef: "keep-me" } },
    { ...base, id: "img1", type: "image", x: 200, y: 0, width: 10, height: 10, index: "a1",
      fileId: "file-abc", status: "saved", scale: [1, 1], crop: null },
    { ...base, id: "gone", type: "ellipse", x: 0, y: 0, width: 5, height: 5, index: "a2", isDeleted: true },
  ],
  appState: { viewBackgroundColor: "#fafafa", gridSize: 20 },
  files: {
    "file-abc": { id: "file-abc", mimeType: "image/png", dataURL: PNG_1PX, created: 1 },
    "orphan": { id: "orphan", mimeType: "image/png", dataURL: PNG_1PX, created: 1 },
  },
};

describe("scene round trip", () => {
  it("preserves elements, custom data and embedded images", () => {
    const data = parseScene(JSON.stringify(scene));
    const live = (data.elements ?? []).filter((e) => !e.isDeleted);
    const out = JSON.parse(
      serializeScene(live, data.appState as AppState, data.files as BinaryFiles),
    );

    expect(out.type).toBe("excalidraw");
    expect(out.elements.map((e: { id: string }) => e.id)).toEqual(["rect1", "img1"]);
    expect(out.elements[0].customData).toEqual({ docRef: "keep-me" });
    expect(out.elements[1].fileId).toBe("file-abc");
    expect(out.files["file-abc"].dataURL).toBe(PNG_1PX);
    expect(out.files.orphan).toBeUndefined(); // unreferenced files are dropped, as Excalidraw does
    expect(out.appState.viewBackgroundColor).toBe("#fafafa");
  });

  it("rejects non-scenes", () => {
    expect(() => parseScene("not json")).toThrow(/JSON/);
    expect(() => parseScene(JSON.stringify({ type: "excalidrawlib", elements: [] }))).toThrow(/scene/);
    expect(() => parseScene(EMPTY_SCENE)).not.toThrow();
  });
});

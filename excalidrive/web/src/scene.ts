import { exportToBlob, hashElementsVersion, restore, serializeAsJSON } from "@excalidraw/excalidraw";
import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";
import type { AppState, BinaryFiles, ExcalidrawInitialDataState } from "@excalidraw/excalidraw/types";

export const EMPTY_SCENE = JSON.stringify({
  type: "excalidraw",
  version: 2,
  source: "excalidrive",
  elements: [],
  appState: { viewBackgroundColor: "#ffffff" },
  files: {},
});

/** Parse .excalidraw text into Excalidraw initial data. Throws on anything that isn't a scene. */
export function parseScene(text: string): ExcalidrawInitialDataState {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error("File is not valid JSON");
  }
  const d = data as { type?: unknown; elements?: unknown };
  if (!d || d.type !== "excalidraw" || !Array.isArray(d.elements)) {
    throw new Error("File is not an Excalidraw scene");
  }
  const restored = restore(data as never, null, null, { repairBindings: true });
  return { ...restored, scrollToContent: true };
}

export function serializeScene(
  elements: readonly ExcalidrawElement[],
  appState: AppState,
  files: BinaryFiles,
): string {
  return serializeAsJSON(elements, appState, files, "local");
}

/** Cheap fingerprint of user-visible content, used for the "edited" indicator. */
export function contentSignature(
  elements: readonly ExcalidrawElement[],
  appState: Pick<AppState, "viewBackgroundColor">,
): string {
  return `${hashElementsVersion(elements)}|${elements.length}|${appState.viewBackgroundColor}`;
}

/** PNG with the scene embedded, so it can be dragged back into Excalidraw. 2x for crisp Docs embeds. */
export async function exportPngBase64(
  elements: readonly ExcalidrawElement[],
  appState: AppState,
  files: BinaryFiles,
): Promise<string> {
  const blob = await exportToBlob({
    elements: elements.filter((e) => !e.isDeleted),
    appState: { ...appState, exportEmbedScene: true, exportBackground: true, exportWithDarkMode: false },
    files,
    mimeType: "image/png",
    exportPadding: 16,
    getDimensions: (width: number, height: number) => ({ width: width * 2, height: height * 2, scale: 2 }),
  });
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let binary = "";
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary);
}

// Runs inside the real app (async function body). Return "ok" or a failure description.
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const until = async (what, fn, ms = 8000) => {
  for (let t = 0; t < ms; t += 100) { const v = await fn(); if (v) return v; await sleep(100); }
  throw new Error("timed out waiting for " + what);
};
const nativeCall = (cmd, args = {}) => window.webkit.messageHandlers.native.postMessage({ cmd, ...args });
const clickButton = async (label) => {
  const b = await until(`button "${label}"`, () =>
    [...document.querySelectorAll(".dialog button")].find((x) => x.textContent === label));
  b.click();
};
const touch = () => document.querySelector(".canvas").dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
const addRect = (api, id, x) => {
  const els = api.getSceneElementsIncludingDeleted();
  const base = els.find((e) => e.type === "rectangle");
  api.updateScene({ elements: [...els, { ...base, id, x, y: 300, seed: x, versionNonce: x, index: null }], captureUpdate: "IMMEDIATELY" });
};
const PATH = "sub/diagram.excalidraw";

await until("app", () => window.excalidrive?.api());
// 1. open from the sidebar's folder listing
window.excalidrive.openPath(PATH);
await until("diagram loaded", () => window.excalidrive.api().getSceneElements().length === 2);
await sleep(500);
let api = window.excalidrive.api();
if (!api.getFiles()["img-file"]) return "embedded image not loaded";
if (window.excalidrive.isDirty()) return "dirty right after open";

// 2. edit + save
touch();
addRect(api, "added-1", 400);
await until("dirty", () => window.excalidrive.isDirty());
if (!(await window.excalidrive.save())) return "save 1 failed";
if (window.excalidrive.isDirty()) return "still dirty after save";
let doc = await nativeCall("read", { path: PATH });
let saved = JSON.parse(doc.content);
if (saved.elements.length !== 3) return "expected 3 elements, got " + saved.elements.length;
if (!saved.files["img-file"]?.dataURL?.startsWith("data:image/png")) return "image data lost on save";
if (saved.elements.find((e) => e.id === "rect-1")?.customData?.docRef !== "keep") return "customData lost";

// 3. someone else (Drive sync) changes the file, then we save -> conflict dialog -> save a copy
const remote = { ...saved, elements: saved.elements.slice(0, 1) };
const r = await nativeCall("save", { path: PATH, content: JSON.stringify(remote), fingerprint: doc.fingerprint, allowDataLoss: true });
if (r.status !== "saved") return "external write failed: " + JSON.stringify(r);
touch();
addRect(api, "added-2", 600);
const pending = window.excalidrive.save();
await clickButton("Save mine as a copy");
if (!(await pending)) return "conflict copy save failed";
const listing = await nativeCall("list", { dir: "sub" });
const copy = listing.entries.find((e) => e.name.startsWith("diagram (conflict "));
if (!copy) return "no conflict copy in " + JSON.stringify(listing.entries.map((e) => e.name));
const onDisk = JSON.parse((await nativeCall("read", { path: PATH })).content);
if (onDisk.elements.length !== 1) return "remote version was overwritten";
const copyDoc = JSON.parse((await nativeCall("read", { path: copy.path })).content);
if (copyDoc.elements.length !== 4 || !copyDoc.files["img-file"]) return "conflict copy incomplete";

// 4. reopen original, export PNG beside it
window.excalidrive.openPath(PATH);
await until("original reopened", () => window.excalidrive.api().getSceneElements().length === 1);
window.excalidrive.openPath(copy.path);
await until("copy reopened", () => window.excalidrive.api().getSceneElements().length === 4);
window.excalidrive.menu("exportPng");
const pngPath = copy.path.replace(/\.excalidraw$/, ".png");
await until("png", async () => (await nativeCall("exists", { path: pngPath })).exists);

// 5. emptying the diagram asks first; cancelling leaves the file alone
await sleep(300);
touch();
api = window.excalidrive.api();
api.updateScene({ elements: api.getSceneElementsIncludingDeleted().map((e) => ({ ...e, isDeleted: true, version: e.version + 1 })), captureUpdate: "IMMEDIATELY" });
const p2 = window.excalidrive.save();
await clickButton("Cancel");
if (await p2) return "emptying save went through without confirmation";
if (JSON.parse((await nativeCall("read", { path: copy.path })).content).elements.length !== 4) return "file changed after cancel";
return "ok";

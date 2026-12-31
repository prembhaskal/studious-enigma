import { useCallback, useEffect, useRef, useState } from "react";
import { Excalidraw, MainMenu, restoreLibraryItems, serializeLibraryAsJSON } from "@excalidraw/excalidraw";
import type { OrderedExcalidrawElement } from "@excalidraw/excalidraw/element/types";
import type {
  AppState,
  BinaryFiles,
  ExcalidrawImperativeAPI,
  ExcalidrawInitialDataState,
  LibraryItems,
} from "@excalidraw/excalidraw/types";
import "@excalidraw/excalidraw/index.css";

import { useDialog } from "./Dialog";
import { Sidebar } from "./Sidebar";
import { native, isNative, type Entry, type NativeState } from "./native";
import { basename, conflictCopyPath, dirname, displayName, join, toFileName } from "./paths";
import { EMPTY_SCENE, contentSignature, exportPngBase64, parseScene, serializeScene } from "./scene";

interface Current {
  path: string | null; // null = untitled scratch canvas
  fingerprint: string | null; // sha256 of the file as last read/written
}

type Toast = { text: string; kind: "info" | "error" };

declare global {
  interface Window {
    excalidrive?: {
      isDirty: () => boolean;
      save: () => Promise<boolean>;
      menu: (action: string) => void;
      openPath: (path: string) => void;
      reloadState: () => void;
      api: () => ExcalidrawImperativeAPI | null;
    };
  }
}

const IS_MAC = /Mac|iPhone|iPad/.test(navigator.platform);
const MOD = IS_MAC ? "⌘" : "Ctrl+";
const SHIFT_MOD = IS_MAC ? "⇧⌘" : "Ctrl+Shift+";
const REVEAL_LABEL = IS_MAC ? "Reveal in Finder" : /Win/.test(navigator.platform) ? "Show in Explorer" : "Show in file manager";

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

export function App() {
  const [state, setState] = useState<NativeState | null>(null);
  const [dir, setDir] = useState("");
  const [entries, setEntries] = useState<Entry[]>([]);
  const [listError, setListError] = useState<string | null>(null);
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [current, setCurrent] = useState<Current>({ path: null, fingerprint: null });
  const [scene, setScene] = useState<{ key: number; data: ExcalidrawInitialDataState }>({
    key: 0,
    data: parseScene(EMPTY_SCENE),
  });
  const [dirty, setDirty] = useState(false);
  const [changedOnDisk, setChangedOnDisk] = useState(false);
  const [toast, setToast] = useState<Toast | null>(null);
  const [theme, setTheme] = useState<"light" | "dark">("light");
  const { ask, view: dialog } = useDialog();

  const apiRef = useRef<ExcalidrawImperativeAPI | null>(null);
  const currentRef = useRef(current);
  currentRef.current = current;
  const dirRef = useRef(dir);
  dirRef.current = dir;
  const dirtyRef = useRef(false);
  const baselineRef = useRef(""); // content signature of what's on disk
  const touchedRef = useRef(false); // user has interacted since load
  const libraryRef = useRef<LibraryItems>([]);
  const libraryTimer = useRef<number>();
  const themeRef = useRef(theme);
  themeRef.current = theme;
  const busyRef = useRef(false);

  const flash = useCallback((text: string, kind: Toast["kind"] = "info") => {
    setToast({ text, kind });
    window.setTimeout(() => setToast((t) => (t?.text === text ? null : t)), kind === "error" ? 8000 : 3000);
  }, []);

  const markDirty = (d: boolean) => {
    dirtyRef.current = d;
    setDirty(d);
  };

  // ---- listing -----------------------------------------------------------

  const refreshList = useCallback(async (d: string) => {
    try {
      const l = await native.list(d);
      setDir(l.dir);
      setEntries(l.entries);
      setListError(null);
    } catch (e) {
      setEntries([]);
      setListError(errMsg(e));
    }
  }, []);

  const refreshState = useCallback(async () => {
    const s = await native.state();
    setState(s);
    return s;
  }, []);

  // ---- loading -------------------------------------------------------------

  const loadScene = useCallback((path: string | null, content: string, fingerprint: string | null) => {
    const data = parseScene(content);
    data.appState = { ...data.appState, theme: themeRef.current };
    data.libraryItems = libraryRef.current;
    touchedRef.current = false;
    baselineRef.current = "";
    markDirty(false);
    setChangedOnDisk(false);
    setCurrent({ path, fingerprint });
    setScene((s) => ({ key: s.key + 1, data }));
  }, []);

  const save = useCallback(
    async (opts: { saveAs?: boolean } = {}): Promise<boolean> => {
      const api = apiRef.current;
      if (!api || busyRef.current) return false;
      let { path, fingerprint } = currentRef.current;
      if (!path || opts.saveAs) {
        const r = await ask({
          title: path ? "Save a copy as" : "Save diagram",
          message: `In folder: ${dirRef.current || "/"}`,
          input: { initial: path ? `${displayName(path)} copy` : "Untitled", placeholder: "Diagram name" },
          buttons: [
            { label: "Cancel", value: "cancel" },
            { label: "Save", value: "save", kind: "primary" },
          ],
        });
        const name = r.value === "save" ? toFileName(r.text) : null;
        if (r.value !== "save") return false;
        if (!name) {
          flash("Invalid file name", "error");
          return false;
        }
        path = join(dirRef.current, name);
        fingerprint = null;
      }

      busyRef.current = true;
      try {
        const elements = api.getSceneElements();
        const appState = api.getAppState();
        const files = api.getFiles();
        const signature = contentSignature(api.getSceneElementsIncludingDeleted(), appState);
        const content = serializeScene(elements, appState, files);
        let pngBase64: string | null = null;
        if (state?.pngOnSave) {
          pngBase64 = await exportPngBase64(elements, appState, files).catch((e) => {
            flash(`PNG export failed: ${errMsg(e)}`, "error");
            return null;
          });
        }

        let force = false;
        let allowDataLoss = false;
        for (;;) {
          const r = await native.save({ path, content, fingerprint, force, allowDataLoss, pngBase64 });
          if (r.status === "saved") {
            setCurrent({ path, fingerprint: r.fingerprint });
            baselineRef.current = signature;
            markDirty(contentSignature(api.getSceneElementsIncludingDeleted(), api.getAppState()) !== signature);
            setChangedOnDisk(false);
            if (r.pngError) flash(`Saved, but PNG not written: ${r.pngError}`, "error");
            else flash(r.png ? "Saved · PNG updated" : "Saved");
            if (dirname(path) === dirRef.current) refreshList(dirRef.current);
            refreshState();
            return true;
          }
          if (r.status === "needsConfirmation") {
            const c = await ask({
              title: "This save would remove content",
              message: r.problems.join("\n"),
              buttons: [
                { label: "Cancel", value: "cancel" },
                { label: "Save anyway", value: "save", kind: "danger" },
              ],
            });
            if (c.value !== "save") return false;
            allowDataLoss = true;
            continue;
          }
          // conflict
          if (fingerprint === null && r.fingerprint !== null) {
            const c = await ask({
              title: "File already exists",
              message: `“${basename(path)}” already exists in this folder. Replace it?`,
              buttons: [
                { label: "Cancel", value: "cancel" },
                { label: "Replace", value: "replace", kind: "danger" },
              ],
            });
            if (c.value !== "replace") return false;
            force = true;
            continue;
          }
          const c = await ask({
            title: r.fingerprint ? "File changed on disk" : "File was moved or deleted",
            message: r.fingerprint
              ? `“${basename(path)}” was modified outside Excaliweb since you opened it ` +
                `(e.g. synced from another computer). Overwriting replaces that version ` +
                `(a backup is kept locally).`
              : `“${basename(path)}” no longer exists at its original location.`,
            buttons: [
              { label: "Cancel", value: "cancel" },
              { label: r.fingerprint ? "Overwrite" : "Recreate it", value: "overwrite", kind: "danger" },
              { label: "Save mine as a copy", value: "copy", kind: "primary" },
            ],
          });
          if (c.value === "copy") {
            path = conflictCopyPath(path);
            fingerprint = null;
            force = false;
          } else if (c.value === "overwrite") {
            force = true;
          } else {
            return false;
          }
        }
      } catch (e) {
        flash(`Save failed: ${errMsg(e)}`, "error");
        return false;
      } finally {
        busyRef.current = false;
      }
    },
    [ask, flash, refreshList, refreshState, state?.pngOnSave],
  );

  /** Resolve unsaved changes before replacing the canvas. Returns false to abort. */
  const settleDirty = useCallback(async (): Promise<boolean> => {
    if (!dirtyRef.current) return true;
    const c = await ask({
      title: "Unsaved changes",
      message: `Save changes to “${currentRef.current.path ? displayName(currentRef.current.path) : "Untitled"}” first?`,
      buttons: [
        { label: "Cancel", value: "cancel" },
        { label: "Discard", value: "discard", kind: "danger" },
        { label: "Save", value: "save", kind: "primary" },
      ],
    });
    if (c.value === "discard") return true;
    if (c.value === "save") return save();
    return false;
  }, [ask, save]);

  const openPath = useCallback(
    async (path: string) => {
      if (path === currentRef.current.path && !changedOnDisk) return;
      if (!(await settleDirty())) return;
      try {
        const doc = await native.read(path);
        loadScene(doc.path, doc.content, doc.fingerprint);
        if (dirname(doc.path) !== dirRef.current) refreshList(dirname(doc.path));
        refreshState();
      } catch (e) {
        flash(`Could not open ${basename(path)}: ${errMsg(e)}`, "error");
      }
    },
    [changedOnDisk, flash, loadScene, refreshList, refreshState, settleDirty],
  );

  const newDiagram = useCallback(async () => {
    if (!state?.root) return;
    if (!(await settleDirty())) return;
    const r = await ask({
      title: "New diagram",
      message: `In folder: ${dirRef.current || "/"}`,
      input: { initial: "Untitled", placeholder: "Diagram name" },
      buttons: [
        { label: "Cancel", value: "cancel" },
        { label: "Create", value: "create", kind: "primary" },
      ],
    });
    if (r.value !== "create") return;
    const name = toFileName(r.text);
    if (!name) return flash("Invalid file name", "error");
    const path = join(dirRef.current, name);
    try {
      const res = await native.save({ path, content: EMPTY_SCENE, fingerprint: null });
      if (res.status !== "saved") return flash(`“${name}” already exists`, "error");
      loadScene(path, EMPTY_SCENE, res.fingerprint);
      refreshList(dirRef.current);
      refreshState();
    } catch (e) {
      flash(`Could not create ${name}: ${errMsg(e)}`, "error");
    }
  }, [ask, flash, loadScene, refreshList, refreshState, settleDirty, state?.root]);

  const exportPng = useCallback(async () => {
    const api = apiRef.current;
    const path = currentRef.current.path;
    if (!api) return;
    if (!path) return flash("Save the diagram first, the PNG is written next to it", "error");
    try {
      const b64 = await exportPngBase64(api.getSceneElements(), api.getAppState(), api.getFiles());
      const r = await native.exportPng(path, b64);
      flash(`Exported ${basename(r.png)}`);
      refreshList(dirRef.current);
    } catch (e) {
      flash(`Export failed: ${errMsg(e)}`, "error");
    }
  }, [flash, refreshList]);

  const togglePngOnSave = useCallback(async () => {
    if (!state) return;
    await native.setPref("pngOnSave", !state.pngOnSave);
    refreshState();
  }, [refreshState, state]);

  const chooseRoot = useCallback(async () => {
    if (!(await settleDirty())) return;
    const r = await native.chooseRoot();
    if (!r.root) return;
    await refreshState();
    loadScene(null, EMPTY_SCENE, null);
    refreshList("");
  }, [loadScene, refreshList, refreshState, settleDirty]);

  // ---- change tracking -----------------------------------------------------

  const onChange = useCallback(
    (elements: readonly OrderedExcalidrawElement[], appState: AppState, _files: BinaryFiles) => {
      const sig = contentSignature(elements, appState);
      // Anything before the first user interaction (font loading reflowing
      // text, scene normalisation) is not a user edit.
      if (!touchedRef.current) baselineRef.current = sig;
      const d = sig !== baselineRef.current;
      if (d !== dirtyRef.current) markDirty(d);
      if (appState.theme !== themeRef.current) setTheme(appState.theme);
    },
    [],
  );

  const onLibraryChange = useCallback((items: LibraryItems) => {
    libraryRef.current = items;
    window.clearTimeout(libraryTimer.current);
    libraryTimer.current = window.setTimeout(() => {
      native.saveLibrary(serializeLibraryAsJSON(items)).catch((e) => flash(`Library not saved: ${errMsg(e)}`, "error"));
    }, 500);
  }, [flash]);

  // ---- startup & native hooks ---------------------------------------------

  useEffect(() => {
    if (!isNative()) return;
    (async () => {
      try {
        const lib = await native.loadLibrary();
        if (lib.content) {
          const parsed = JSON.parse(lib.content);
          libraryRef.current = restoreLibraryItems(parsed.libraryItems ?? parsed.library ?? [], "unpublished");
          setScene((s) => ({ ...s, data: { ...s.data, libraryItems: libraryRef.current } }));
        }
      } catch (e) {
        flash(`Library not loaded: ${errMsg(e)}`, "error");
      }
      const s = await refreshState();
      if (s.root) await refreshList(s.pendingOpen ? dirname(s.pendingOpen) : "");
      if (s.pendingOpen) openPath(s.pendingOpen);
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Detect edits made elsewhere (Drive sync) when the window regains focus.
  useEffect(() => {
    const onFocus = async () => {
      if (state?.root) refreshList(dirRef.current);
      const c = currentRef.current;
      if (!c.path || !c.fingerprint || busyRef.current) return;
      try {
        const { fingerprint } = await native.fingerprint(c.path);
        if (fingerprint === c.fingerprint) return;
        if (fingerprint && !dirtyRef.current) {
          const doc = await native.read(c.path);
          loadScene(doc.path, doc.content, doc.fingerprint);
          flash("Reloaded: the file changed on disk");
        } else {
          setChangedOnDisk(true);
        }
      } catch {
        /* transient (e.g. Drive still downloading) — ignore */
      }
    };
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [flash, loadScene, refreshList, state?.root]);

  const menu = useCallback(
    (action: string) => {
      if (action === "save") save();
      else if (action === "saveAs") save({ saveAs: true });
      else if (action === "new") newDiagram();
      else if (action === "exportPng") exportPng();
      else if (action === "toggleSidebar") setSidebarOpen((o) => !o);
      else if (action === "chooseRoot") chooseRoot();
      else if (action === "reveal" && currentRef.current.path) native.reveal(currentRef.current.path);
    },
    [chooseRoot, exportPng, newDiagram, save],
  );

  useEffect(() => {
    window.excalidrive = {
      isDirty: () => dirtyRef.current,
      save: () => save(),
      menu,
      openPath,
      reloadState: async () => {
        const s = await refreshState();
        if (s.pendingOpen) openPath(s.pendingOpen);
        else refreshList("");
      },
      api: () => apiRef.current,
    };
  }, [menu, openPath, refreshList, refreshState, save]);

  // Shortcuts. Capture phase so they win over Excalidraw's own handlers.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // ⌘ on macOS, Ctrl elsewhere. (Ctrl/⌘+N is reserved by browsers; use the New button.)
      const mod = IS_MAC ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
      if (!mod || e.altKey) return;
      const k = e.key.toLowerCase();
      const action =
        k === "s" ? (e.shiftKey ? "saveAs" : "save") : !e.shiftKey && k === "n" ? "new" : !e.shiftKey && k === "o" ? "chooseRoot" : !e.shiftKey && k === "b" ? "toggleSidebar" : null;
      if (!action) return;
      e.preventDefault();
      e.stopPropagation();
      menu(action);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [menu]);

  // The browser tab replaces the app window: warn before closing with unsaved edits.
  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (!dirtyRef.current) return;
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, []);

  const title = current.path ? displayName(current.path) : "Untitled";
  useEffect(() => {
    if (isNative()) native.setTitle(current.path ? `${title} — ${dirname(current.path) || "/"}` : title, dirty);
  }, [current.path, dirty, title]);

  if (!isNative()) {
    return <div className="not-native">Open this UI through Excaliweb (run <code>excaliweb</code>).</div>;
  }

  const touch = () => (touchedRef.current = true);

  return (
    <div className={`app theme-${theme}`}>
      {sidebarOpen && (
        <Sidebar
          root={state?.root ?? null}
          dir={dir}
          entries={entries}
          recent={state?.recent ?? []}
          listError={listError}
          currentPath={current.path}
          onNavigate={refreshList}
          onOpen={openPath}
          onNew={newDiagram}
          onChooseRoot={chooseRoot}
          onRefresh={() => refreshList(dir)}
        />
      )}
      <main>
        <header className="toolbar">
          <button className="icon" onClick={() => setSidebarOpen((o) => !o)} title={`Toggle sidebar (${MOD}B)`}>☰</button>
          <span className="title" title={current.path ?? "Not saved yet"}>
            {title}
            {dirty && <span className="dot" title="Unsaved changes"> ●</span>}
          </span>
          {changedOnDisk && (
            <span className="warn" title="Saving will ask how to resolve this">Changed on disk</span>
          )}
          <span className="spacer" />
          {toast && <span className={`toast ${toast.kind}`}>{toast.text}</span>}
          <label className="check" title="Also write <name>.png next to the diagram on every save">
            <input type="checkbox" checked={!!state?.pngOnSave} onChange={togglePngOnSave} /> PNG on save
          </label>
          <button onClick={exportPng} disabled={!current.path} title="Write <name>.png next to the diagram (for Google Docs)">
            Export PNG
          </button>
          <button className="primary" onClick={() => save()} title={`Save (${MOD}S)`}>Save</button>
        </header>
        <div
          className="canvas"
          onPointerDownCapture={touch}
          onKeyDownCapture={touch}
          onPasteCapture={touch}
          onDropCapture={touch}
        >
          <Excalidraw
            key={scene.key}
            initialData={scene.data}
            excalidrawAPI={(api) => (apiRef.current = api)}
            onChange={onChange}
            onLibraryChange={onLibraryChange}
            name={title}
            aiEnabled={false}
            UIOptions={{
              canvasActions: { loadScene: false, saveToActiveFile: false, export: false, saveAsImage: true },
            }}
          >
            <MainMenu>
              <MainMenu.Item onSelect={() => menu("new")} shortcut={IS_MAC ? "⌘N" : undefined}>New diagram…</MainMenu.Item>
              <MainMenu.Item onSelect={() => menu("save")} shortcut={`${MOD}S`}>Save</MainMenu.Item>
              <MainMenu.Item onSelect={() => menu("saveAs")} shortcut={`${SHIFT_MOD}S`}>Save a copy…</MainMenu.Item>
              <MainMenu.Item onSelect={() => menu("exportPng")}>Export PNG next to file</MainMenu.Item>
              <MainMenu.Item onSelect={() => menu("reveal")}>{REVEAL_LABEL}</MainMenu.Item>
              <MainMenu.Separator />
              <MainMenu.DefaultItems.SaveAsImage />
              <MainMenu.DefaultItems.SearchMenu />
              <MainMenu.DefaultItems.Help />
              <MainMenu.DefaultItems.ClearCanvas />
              <MainMenu.Separator />
              <MainMenu.DefaultItems.ToggleTheme />
              <MainMenu.DefaultItems.ChangeCanvasBackground />
            </MainMenu>
          </Excalidraw>
        </div>
      </main>
      {dialog}
    </div>
  );
}

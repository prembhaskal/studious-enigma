// Typed wrapper around the Swift bridge (WKScriptMessageHandlerWithReply).
// All file-system access happens natively; paths here are relative to the
// chosen root folder ("" is the root itself).

export interface Entry {
  name: string;
  path: string;
  kind: "dir" | "file";
  mtime: number; // seconds since epoch
}

export interface NativeState {
  root: string | null; // absolute path, for display
  recent: string[]; // relative paths under root, most recent first
  pendingOpen: string | null; // relative path requested via CLI / Finder
  pngOnSave: boolean;
}

export interface Listing {
  dir: string;
  entries: Entry[];
}

export interface Doc {
  path: string;
  content: string;
  fingerprint: string;
}

export type SaveResult =
  | { status: "saved"; fingerprint: string; backup: string | null; png: string | null; pngError: string | null }
  | { status: "conflict"; fingerprint: string | null }
  | { status: "needsConfirmation"; problems: string[] };

interface Bridge {
  postMessage(msg: unknown): Promise<unknown>;
}

function bridge(): Bridge | null {
  const w = window as unknown as {
    webkit?: { messageHandlers?: { native?: Bridge } };
  };
  return w.webkit?.messageHandlers?.native ?? null;
}

export const isNative = () => bridge() !== null;

function call<T>(cmd: string, args: Record<string, unknown> = {}): Promise<T> {
  const b = bridge();
  if (!b) return Promise.reject(new Error("Not running inside the Excalidrive app"));
  return b.postMessage({ cmd, ...args }) as Promise<T>;
}

export const native = {
  state: () => call<NativeState>("state"),
  chooseRoot: () => call<{ root: string | null }>("chooseRoot"),
  list: (dir: string) => call<Listing>("list", { dir }),
  read: (path: string) => call<Doc>("read", { path }),
  fingerprint: (path: string) => call<{ fingerprint: string | null }>("fingerprint", { path }),
  save: (a: {
    path: string;
    content: string;
    fingerprint: string | null;
    force?: boolean;
    allowDataLoss?: boolean;
    pngBase64?: string | null;
  }) => call<SaveResult>("save", a),
  exportPng: (path: string, base64: string) => call<{ png: string }>("exportPng", { path, base64 }),
  exists: (path: string) => call<{ exists: boolean }>("exists", { path }),
  reveal: (path: string) => call<null>("reveal", { path }),
  loadLibrary: () => call<{ content: string | null }>("loadLibrary"),
  saveLibrary: (content: string) => call<null>("saveLibrary", { content }),
  setTitle: (title: string, edited: boolean) => call<null>("setTitle", { title, edited }),
  setPref: (key: "pngOnSave", value: boolean) => call<null>("setPref", { key, value }),
  openExternal: (url: string) => call<null>("openExternal", { url }),
};

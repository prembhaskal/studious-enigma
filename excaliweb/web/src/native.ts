// Typed wrapper around the Go server API (POST /api/call).
// All file-system access happens in the Go process; paths here are relative to the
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

/** Thrown for errors reported by the server (as opposed to network failures). */
export class NativeError extends Error {}

async function call<T>(cmd: string, args: Record<string, unknown> = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch("api/call", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cmd, ...args }),
    });
  } catch {
    throw new NativeError("Can't reach the Excaliweb server. Is it still running?");
  }
  if (res.status === 403) {
    throw new NativeError("Session expired. Reopen Excaliweb using the URL it printed in the terminal.");
  }
  const body = (await res.json().catch(() => null)) as { result?: T; error?: string } | null;
  if (!body) throw new NativeError(`Server error (${res.status})`);
  if (body.error) throw new NativeError(body.error);
  return body.result as T;
}

// The UI is always served by the Go server, so it is always "native".
export const isNative = () => true;

export const native = {
  state: () => call<NativeState>("state"),
  // The server opens the OS folder dialog. If this machine has none (e.g. Linux without
  // zenity/kdialog), fall back to asking for a typed path.
  chooseRoot: async () => {
    const r = await call<{ root: string | null; unsupported?: boolean }>("chooseRoot");
    if (!r.unsupported) return { root: r.root };
    const path = window.prompt("Folder to browse (full path, e.g. ~/Google Drive/My Drive/excalidraw):");
    if (!path || !path.trim()) return { root: null };
    return call<{ root: string | null }>("chooseRoot", { path });
  },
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
  setTitle: async (title: string, _edited: boolean) => {
    document.title = (_edited ? "• " : "") + title + " — Excaliweb";
    return null;
  },
  setPref: (key: "pngOnSave", value: boolean) => call<null>("setPref", { key, value }),
  openExternal: async (url: string) => {
    window.open(url, "_blank", "noopener,noreferrer");
    return null;
  },
};

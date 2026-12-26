// Pure helpers for root-relative paths ("" = root, "a/b/c.excalidraw").

export const EXT = ".excalidraw";

export const basename = (p: string) => p.slice(p.lastIndexOf("/") + 1);

export const dirname = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");

export const join = (dir: string, name: string) => (dir ? `${dir}/${name}` : name);

export const displayName = (p: string) => basename(p).replace(/\.excalidraw$/i, "");

/** Turn user input into a safe file name ending in .excalidraw, or null if unusable. */
export function toFileName(input: string): string | null {
  const name = input.trim().replace(/\.excalidraw$/i, "").trim();
  if (!name || name === "." || name === ".." || /[/:\\]/.test(name) || name.startsWith(".")) {
    return null;
  }
  return name + EXT;
}

/** "a/b/diagram.excalidraw" -> "a/b/diagram (conflict 2026-12-26 1405).excalidraw" */
export function conflictCopyPath(p: string, now = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  const stamp =
    `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ` +
    `${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
  return join(dirname(p), `${displayName(p)} (conflict ${stamp})${EXT}`);
}

/** Breadcrumb segments for a directory: [{name, path}] starting at root. */
export function crumbs(dir: string, rootName: string): { name: string; path: string }[] {
  const out = [{ name: rootName, path: "" }];
  if (!dir) return out;
  const parts = dir.split("/");
  parts.forEach((part, i) => out.push({ name: part, path: parts.slice(0, i + 1).join("/") }));
  return out;
}

import { useState } from "react";
import type { Entry } from "./native";
import { basename, crumbs, displayName, dirname } from "./paths";

interface Props {
  root: string | null;
  dir: string;
  entries: Entry[];
  recent: string[];
  listError: string | null;
  currentPath: string | null;
  onNavigate: (dir: string) => void;
  onOpen: (path: string) => void;
  onNew: () => void;
  onChooseRoot: () => void;
  onRefresh: () => void;
}

function ago(mtime: number): string {
  const s = Date.now() / 1000 - mtime;
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 86400 * 30) return `${Math.floor(s / 86400)}d ago`;
  return new Date(mtime * 1000).toLocaleDateString();
}

export function Sidebar(p: Props) {
  const [filter, setFilter] = useState("");

  if (!p.root) {
    return (
      <aside className="sidebar">
        <div className="empty">
          <p>No Google Drive folder found.</p>
          <p className="muted">Install Google Drive for desktop, or pick any folder.</p>
          <button className="primary" onClick={p.onChooseRoot}>Choose folder…</button>
        </div>
      </aside>
    );
  }

  const rootName = basename(p.root) || p.root;
  const f = filter.trim().toLowerCase();
  const shown = f ? p.entries.filter((e) => e.name.toLowerCase().includes(f)) : p.entries;
  const recent = f ? [] : p.recent.slice(0, 6);

  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <div className="root" title={p.root}>
          <span className="root-name">{rootName}</span>
          <button className="link" onClick={p.onChooseRoot}>Change…</button>
        </div>
        <div className="row">
          <input
            className="filter"
            placeholder="Filter this folder"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            onKeyDown={(e) => e.key === "Escape" && setFilter("")}
          />
          <button onClick={p.onRefresh} title="Refresh">↻</button>
          <button className="primary" onClick={p.onNew} title="New diagram in this folder (⌘N)">New</button>
        </div>
      </div>

      {recent.length > 0 && (
        <section>
          <h3>Recent</h3>
          <ul>
            {recent.map((path) => (
              <li key={path}>
                <button
                  className={"item file" + (path === p.currentPath ? " active" : "")}
                  onClick={() => p.onOpen(path)}
                  title={path}
                >
                  <span className="name">{displayName(path)}</span>
                  <span className="meta">{dirname(path) || "/"}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section className="browser">
        <nav className="crumbs">
          {crumbs(p.dir, rootName).map((c, i, all) => (
            <span key={c.path}>
              <button className="link" onClick={() => p.onNavigate(c.path)} disabled={i === all.length - 1}>
                {c.name}
              </button>
              {i < all.length - 1 && <span className="sep">›</span>}
            </span>
          ))}
        </nav>
        {p.listError && <p className="error">{p.listError}</p>}
        <ul>
          {shown.map((e) => (
            <li key={e.path}>
              {e.kind === "dir" ? (
                <button className="item dir" onClick={() => p.onNavigate(e.path)}>
                  <span className="name">{e.name}</span>
                </button>
              ) : (
                <button
                  className={"item file" + (e.path === p.currentPath ? " active" : "")}
                  onClick={() => p.onOpen(e.path)}
                >
                  <span className="name">{displayName(e.name)}</span>
                  <span className="meta">{ago(e.mtime)}</span>
                </button>
              )}
            </li>
          ))}
          {shown.length === 0 && !p.listError && (
            <li className="muted pad">{f ? "No matches" : "No diagrams or folders here"}</li>
          )}
        </ul>
      </section>
    </aside>
  );
}

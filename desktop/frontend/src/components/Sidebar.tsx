import { useEffect, useRef, useState } from "react";
import type { SidebarGroup } from "../library/view";
import { AppArt } from "./AppArt";

/** The left column: Home, search, and every app grouped by collection. */
export function Sidebar({
  groups,
  total,
  selectedId,
  query,
  onQueryChange,
  onSelect,
  onHome,
  onAddApp,
}: {
  groups: SidebarGroup[];
  total: number;
  selectedId: string | null;
  query: string;
  onQueryChange: (query: string) => void;
  onSelect: (id: string) => void;
  onHome: () => void;
  onAddApp: () => void;
}) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const search = useFocusShortcut("k");

  const toggle = (id: string) =>
    setCollapsed((current) => {
      const next = new Set(current);
      if (!next.delete(id)) {
        next.add(id);
      }
      return next;
    });

  return (
    <nav className="sidebar" aria-label="Library">
      <div className="sidebar__top">
        <button
          type="button"
          className={`sidebar__home ${selectedId === null ? "is-active" : ""}`}
          onClick={onHome}
        >
          Home
        </button>
        <input
          ref={search}
          className="sidebar__search"
          type="search"
          placeholder="Search apps"
          aria-label="Search apps (⌘K)"
          value={query}
          onChange={(event) => onQueryChange(event.target.value)}
        />
      </div>

      <div className="sidebar__groups">
        {total > 0 && groups.length === 0 && <p className="sidebar__note">No apps match “{query}”.</p>}
        {groups.map((group) => {
          const open = !collapsed.has(group.id);
          return (
            <section key={group.id} className="group">
              <button
                type="button"
                className="group__header"
                aria-expanded={open}
                onClick={() => toggle(group.id)}
              >
                <span className="group__chevron" aria-hidden="true">
                  {open ? "▾" : "▸"}
                </span>
                {group.title}
                <span className="group__count">{group.apps.length}</span>
              </button>
              {open && (
                <ul className="group__apps">
                  {group.apps.map((app) => (
                    <li key={app.id}>
                      <button
                        type="button"
                        className={`row ${app.id === selectedId ? "is-selected" : ""} ${app.status === "running" ? "is-running" : ""}`}
                        onClick={() => onSelect(app.id)}
                      >
                        <AppArt app={app} variant="icon" />
                        <span className="row__name">{app.name}</span>
                        {app.status === "running" && <span className="row__state">Running</span>}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          );
        })}
      </div>

      <div className="sidebar__footer">
        <button type="button" className="sidebar__add" onClick={onAddApp}>
          <span aria-hidden="true">+</span> Add app
        </button>
      </div>
    </nav>
  );
}

/** Focuses the returned input on Cmd+key (macOS) or Ctrl+key (Windows). */
function useFocusShortcut(key: string) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === key) {
        event.preventDefault();
        ref.current?.focus();
        ref.current?.select();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [key]);
  return ref;
}

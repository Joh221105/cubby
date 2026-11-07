import { useState } from "react";
import type { SidebarGroup } from "../library/view";
import { AppArt } from "./AppArt";

/** The left column: Home, then favorites and every app. */
export function Sidebar({
  groups,
  selectedId,
  onSelect,
  onHome,
  onAddApp,
}: {
  groups: SidebarGroup[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  onHome: () => void;
  onAddApp: () => void;
}) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());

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
        <div className="sidebar__brand">
          <img src="/cubby.svg" alt="" draggable={false} />
          Cubby
        </div>
        <button
          type="button"
          className={`sidebar__home ${selectedId === null ? "is-active" : ""}`}
          onClick={onHome}
        >
          Home
        </button>
      </div>

      <div className="sidebar__groups">
        {groups.map((group) => {
          const open = !collapsed.has(group.id);
          return (
            <section key={group.id} className="group">
              <button type="button" className="group__header" aria-expanded={open} onClick={() => toggle(group.id)}>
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

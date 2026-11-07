import { useState } from "react";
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
  onRenameCollection,
  onDeleteCollection,
}: {
  groups: SidebarGroup[];
  total: number;
  selectedId: string | null;
  query: string;
  onQueryChange: (query: string) => void;
  onSelect: (id: string) => void;
  onHome: () => void;
  onAddApp: () => void;
  onRenameCollection: (id: number, name: string) => void;
  onDeleteCollection: (id: number) => void;
}) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const [editing, setEditing] = useState<number | null>(null);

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
          className="sidebar__search"
          type="search"
          placeholder="Filter apps"
          aria-label="Filter apps"
          value={query}
          onChange={(event) => onQueryChange(event.target.value)}
        />
      </div>

      <div className="sidebar__groups">
        {total > 0 && groups.length === 0 && <p className="sidebar__note">No apps match “{query}”.</p>}
        {groups.map((group) => {
          const open = !collapsed.has(group.id);
          const collectionId = group.collectionId;
          return (
            <section key={group.id} className="group">
              {collectionId !== undefined && editing === collectionId ? (
                <CollectionEditor
                  name={group.title}
                  onSave={(name) => {
                    setEditing(null);
                    if (name !== group.title) {
                      onRenameCollection(collectionId, name);
                    }
                  }}
                  onDelete={() => {
                    setEditing(null);
                    onDeleteCollection(collectionId);
                  }}
                  onCancel={() => setEditing(null)}
                />
              ) : (
                <div className="group__header-row">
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
                  {collectionId !== undefined && (
                    <button
                      type="button"
                      className="group__edit"
                      aria-label={`Rename or delete ${group.title}`}
                      onClick={() => setEditing(collectionId)}
                    >
                      ✎
                    </button>
                  )}
                </div>
              )}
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
                  {group.apps.length === 0 && <li className="group__empty">No apps yet</li>}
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

/** Inline rename for a collection: Enter saves, Escape cancels. */
function CollectionEditor({
  name,
  onSave,
  onDelete,
  onCancel,
}: {
  name: string;
  onSave: (name: string) => void;
  onDelete: () => void;
  onCancel: () => void;
}) {
  const [value, setValue] = useState(name);
  const save = () => (value.trim() ? onSave(value.trim()) : onCancel());
  return (
    <div className="group__editor">
      <input
        autoFocus
        aria-label="Collection name"
        value={value}
        onChange={(event) => setValue(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            save();
          } else if (event.key === "Escape") {
            onCancel();
          }
        }}
        onBlur={save}
      />
      <button
        type="button"
        className="group__delete"
        // Keep the input's blur from saving before the delete happens.
        onMouseDown={(event) => event.preventDefault()}
        onClick={onDelete}
      >
        Delete
      </button>
    </div>
  );
}

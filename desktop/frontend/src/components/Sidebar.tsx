import { useEffect, useRef, useState } from "react";
import { useKeyLayer } from "../dialog";
import type { GitHubAccount, LibraryApp } from "../library/types";
import { incomingBadges, type SidebarGroup } from "../library/view";
import { AppArt } from "./AppArt";
import { HomeIcon, PlusIcon, SearchIcon } from "./icons";

/**
 * The left column: the brand, finding an app (⌘K), Library Home, favorites
 * and every app, collections to narrow the list, then adding apps and the
 * GitHub account.
 */
export function Sidebar({
  groups,
  appCount,
  collections,
  filter,
  onFilter,
  selectedId,
  onSelect,
  onHome,
  onFind,
  onAddFolder,
  onAddFromGitHub,
  onOpenAppFile,
  account,
  onSignIn,
  onSignOut,
}: {
  groups: SidebarGroup[];
  appCount: number;
  /** Collections with apps in them, and how many. */
  collections: { name: string; count: number }[];
  /** The collection the list is narrowed to, if any. */
  filter: string | null;
  onFilter: (collection: string | null) => void;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onHome: () => void;
  /** Opens the ⌘K palette. */
  onFind: () => void;
  onAddFolder: () => void;
  onAddFromGitHub: () => void;
  onOpenAppFile: () => void;
  account: GitHubAccount | null;
  onSignIn: () => void;
  onSignOut: () => void;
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
        <button type="button" className="sidebar__find" onClick={onFind}>
          <SearchIcon />
          <span>Find an app…</span>
          <kbd aria-hidden="true">{shortcut}</kbd>
        </button>
        <button
          type="button"
          className={`sidebar__home ${selectedId === null ? "is-active" : ""}`}
          aria-label="Library Home"
          onClick={onHome}
        >
          <HomeIcon />
          <span>Library Home</span>
          <span className="sidebar__count">{appCount}</span>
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
                        <RowState app={app} />
                        {app.favorite && group.id !== "favorites" && (
                          <span className="row__star" role="img" aria-label="Favorite">
                            ★
                          </span>
                        )}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          );
        })}
        {groups.length === 0 && filter && <p className="sidebar__none">No apps in {filter}</p>}

        {collections.length > 0 && (
          <section className="sidebar__collections" aria-labelledby="collections-title">
            <div className="sidebar__collections-head">
              <h2 id="collections-title">Collections</h2>
              {filter && (
                <button type="button" className="sidebar__reset" onClick={() => onFilter(null)}>
                  Show all
                </button>
              )}
            </div>
            <div className="tags">
              {collections.map((c) => (
                <button
                  key={c.name}
                  type="button"
                  className={`tag ${filter === c.name ? "is-on" : ""}`}
                  aria-pressed={filter === c.name}
                  onClick={() => onFilter(filter === c.name ? null : c.name)}
                >
                  # {c.name}
                </button>
              ))}
            </div>
          </section>
        )}
      </div>

      <div className="sidebar__footer">
        <AddMenu onAddFolder={onAddFolder} onAddFromGitHub={onAddFromGitHub} onOpenAppFile={onOpenAppFile} />
        {account?.available && (
          <div className="account">
            {account.signedIn ? (
              <>
                <span className="account__name" title="Signed in to GitHub">
                  <GitHubMark /> {account.login || "Signed in"}
                  <span className="account__dot is-on" aria-hidden="true" />
                </span>
                <button type="button" className="link-button" onClick={onSignOut}>
                  Sign out
                </button>
              </>
            ) : (
              <button type="button" className="link-button account__signin" onClick={onSignIn}>
                <GitHubMark /> Sign in to GitHub
              </button>
            )}
          </div>
        )}
      </div>
    </nav>
  );
}

/** How the palette's shortcut is written on this platform. */
const shortcut = typeof navigator !== "undefined" && /Mac/i.test(navigator.platform) ? "⌘K" : "Ctrl K";

/** What's going on with an app, if anything. An update that failed shows even while the app runs. */
function RowState({ app }: { app: LibraryApp }) {
  const { incoming } = app;
  const badge = incoming && incomingBadges[incoming.status];
  const running = app.status === "running";
  return (
    <>
      {running && (
        <span className="row__state" title="Running">
          Running
        </span>
      )}
      {badge && !running && (
        <span className={`row__state row__state--${badge.kind}`} title={badge.label}>
          {badge.label}
        </span>
      )}
      {badge && running && incoming.status === "setup-failed" && (
        <span className="row__update row__update--failed" role="img" title={badge.label} aria-label={badge.label} />
      )}
      {!running && !badge && app.update && (
        <span className="row__update" role="img" title="Update available" aria-label="Update available" />
      )}
    </>
  );
}

/** "Add app", opening a menu: a folder on this computer, GitHub, or a .cubby file. */
function AddMenu({
  onAddFolder,
  onAddFromGitHub,
  onOpenAppFile,
}: {
  onAddFolder: () => void;
  onAddFromGitHub: () => void;
  onOpenAppFile: () => void;
}) {
  const [open, setOpen] = useState(false);
  const menu = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    const close = (event: MouseEvent) => {
      if (!menu.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    window.addEventListener("mousedown", close);
    return () => window.removeEventListener("mousedown", close);
  }, [open]);

  const choose = (action: () => void) => {
    setOpen(false);
    action();
  };

  return (
    <div className="add-menu" ref={menu}>
      {open && (
        <div className="add-menu__list" role="menu">
          <EscapeCloses onClose={() => setOpen(false)} />
          <button type="button" role="menuitem" onClick={() => choose(onAddFolder)}>
            From a folder…
            <span>An app on this computer</span>
          </button>
          <button type="button" role="menuitem" onClick={() => choose(onAddFromGitHub)}>
            From GitHub…
            <span>A public or private repository</span>
          </button>
          <button type="button" role="menuitem" onClick={() => choose(onOpenAppFile)}>
            From a .cubby file…
            <span>An app someone sent you</span>
          </button>
        </div>
      )}
      <button type="button" className="sidebar__add" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <PlusIcon /> Add app
      </button>
    </div>
  );
}

/** Closes the menu it's in with Escape, while it's open. */
function EscapeCloses({ onClose }: { onClose: () => void }) {
  useKeyLayer((event) => event.key === "Escape" && onClose());
  return null;
}

function GitHubMark() {
  return (
    <svg className="github-mark" viewBox="0 0 16 16" aria-hidden="true">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0 0 16 8c0-4.42-3.58-8-8-8z" />
    </svg>
  );
}

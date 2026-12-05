import { useMemo, useRef, useState } from "react";
import { useModal } from "../dialog";
import type { LibraryApp } from "../library/types";
import { appBadges, recentApps, searchApps } from "../library/view";
import { AppArt } from "./AppArt";

/**
 * The ⌘K / Ctrl+K palette: fuzzy search over app names, summaries, and
 * collections. Enter launches the highlighted app; Shift+Enter opens its
 * page. With no query it lists recent apps.
 */
export function CommandPalette({
  apps,
  onLaunch,
  onOpen,
  onClose,
}: {
  apps: LibraryApp[];
  onLaunch: (app: LibraryApp) => void;
  onOpen: (app: LibraryApp) => void;
  onClose: () => void;
}) {
  const dialog = useRef<HTMLDivElement>(null);
  useModal(dialog, { onClose });
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const results = useMemo(
    () => (query.trim() ? searchApps(apps, query) : recentApps(apps, 8)).slice(0, 8),
    [apps, query],
  );
  const highlighted = results[Math.min(active, results.length - 1)];

  const choose = (app: LibraryApp | undefined, open: boolean) => {
    if (!app) {
      return;
    }
    onClose();
    if (open) {
      onOpen(app);
    } else {
      onLaunch(app);
    }
  };

  return (
    <div className="palette__backdrop" onMouseDown={onClose}>
      <div
        ref={dialog}
        className="palette"
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label="Find an app"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <input
          autoFocus
          className="palette__input"
          placeholder="Find an app…"
          aria-label="Find an app"
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setActive(0);
          }}
          onKeyDown={(event) => {
            switch (event.key) {
              case "ArrowDown":
                event.preventDefault();
                setActive((i) => Math.min(i + 1, results.length - 1));
                break;
              case "ArrowUp":
                event.preventDefault();
                setActive((i) => Math.max(i - 1, 0));
                break;
              case "Enter":
                event.preventDefault();
                choose(highlighted, event.shiftKey);
                break;
            }
          }}
        />
        <ul className="palette__results" role="listbox">
          {results.map((app, i) => (
            <li
              key={app.id}
              role="option"
              aria-selected={app === highlighted}
              className={`palette__result ${app === highlighted ? "is-active" : ""}`}
              onMouseEnter={() => setActive(i)}
              onClick={(event) => choose(app, event.shiftKey)}
            >
              <AppArt app={app} variant="icon" />
              <span className="palette__name">{app.name}</span>
              <span className="palette__summary">{app.summary}</span>
              {appBadges(app).map(
                (badge) => badge.kind !== "update" && <span key={badge.kind} className="palette__status">{badge.label}</span>,
              )}
            </li>
          ))}
          {results.length === 0 && (
            <li className="palette__empty">{query.trim() ? `No apps match “${query}”.` : "No apps launched yet."}</li>
          )}
        </ul>
        <p className="palette__hint">
          <kbd>Enter</kbd> launch · <kbd>Shift</kbd>+<kbd>Enter</kbd> open page · <kbd>Esc</kbd> close
        </p>
      </div>
    </div>
  );
}

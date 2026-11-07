import { useState } from "react";
import type { LibraryApp } from "../library/types";
import { recentApps, sortApps, type SortOrder } from "../library/view";
import { AppCapsule } from "./AppCapsule";

/** The library home: a shelf of recent apps above a grid of every app. */
export function Home({
  apps,
  onOpen,
  onPlay,
  onAddApp,
}: {
  apps: LibraryApp[];
  onOpen: (app: LibraryApp) => void;
  onPlay: (app: LibraryApp) => void;
  onAddApp: () => void;
}) {
  const [order, setOrder] = useState<SortOrder>("name");

  if (apps.length === 0) {
    return <EmptyLibrary onAddApp={onAddApp} />;
  }

  const recent = recentApps(apps, 6);
  return (
    <div className="home">
      {recent.length > 0 && (
        <section className="shelf" aria-labelledby="recent-title">
          <header className="shelf__header">
            <h2 id="recent-title">Recent</h2>
          </header>
          <div className="shelf__row">
            {recent.map((app) => (
              <AppCapsule key={app.id} app={app} shape="wide" onOpen={onOpen} onPlay={onPlay} />
            ))}
          </div>
        </section>
      )}

      <section className="shelf" aria-labelledby="all-title">
        <header className="shelf__header">
          <h2 id="all-title">
            All apps <span className="shelf__count">({apps.length})</span>
          </h2>
          <label className="sort">
            Sort by
            <select value={order} onChange={(event) => setOrder(event.target.value as SortOrder)}>
              <option value="name">Name</option>
              <option value="recent">Last launched</option>
              <option value="playtime">Play time</option>
            </select>
          </label>
        </header>
        <div className="grid">
          {sortApps(apps, order).map((app) => (
            <AppCapsule key={app.id} app={app} shape="capsule" onOpen={onOpen} onPlay={onPlay} />
          ))}
        </div>
      </section>
    </div>
  );
}

function EmptyLibrary({ onAddApp }: { onAddApp: () => void }) {
  return (
    <section className="empty" aria-labelledby="empty-title">
      <h2 id="empty-title">Your library is empty</h2>
      <p>
        Add any folder with a <code>cubby.toml</code> at its root. Cubby copies it into your library, so
        the original can keep changing.
      </p>
      <button type="button" className="play play--play play--large" onClick={onAddApp}>
        Add app
      </button>
      <p className="empty__hint">
        Or from a terminal: <code>cubby import path/to/app</code>
      </p>
    </section>
  );
}

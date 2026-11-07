import { useEffect, useState } from "react";
import type { Collection, LastExit, LibraryApp } from "../library/types";
import { formatLastLaunched, formatPlayTime, networkLabels, runtimeLabels, statusLabels } from "../library/view";
import { AppArt } from "./AppArt";
import { PlayButton } from "./PlayButton";
import { Readme } from "./Readme";

const sourceLabels = { folder: "Local folder", github: "GitHub", file: ".cubby file" } as const;

export interface AppPageActions {
  onPlay: (app: LibraryApp) => void;
  onOpenLog: (app: LibraryApp) => void;
  onOpenSetupLog: (app: LibraryApp) => void;
  onToggleFavorite: (app: LibraryApp) => void;
  onAddToCollection: (app: LibraryApp, name: string) => void;
  onRemoveFromCollection: (app: LibraryApp, collectionId: number) => void;
  onOpenExternal: (url: string) => void;
  loadReadme: (id: string) => Promise<string>;
}

/** One app's page: hero art, the Play bar, its README, and its details. */
export function AppPage({
  app,
  collections,
  now,
  actions,
}: {
  app: LibraryApp;
  collections: Collection[];
  now: number;
  actions: AppPageActions;
}) {
  const [viewing, setViewing] = useState<number | null>(null);

  return (
    <article className="page">
      <header className="hero">
        <AppArt app={app} variant="hero" />
        <div className="hero__title">
          {app.iconUrl && <img className="hero__icon" src={app.iconUrl} alt="" draggable={false} />}
          <div>
            <h1>{app.name}</h1>
            {app.summary && <p>{app.summary}</p>}
          </div>
        </div>
      </header>

      <div className="playbar">
        <PlayButton app={app} size="large" onPlay={actions.onPlay} />
        <Stat label="Last launched" value={formatLastLaunched(app.lastLaunchedAt, now)} />
        <Stat label="Play time" value={formatPlayTime(app.playTimeMs)} />
        <Stat label="Status" value={statusLabels[app.status]} />
        <button
          type="button"
          className={`favorite ${app.favorite ? "is-on" : ""}`}
          aria-pressed={app.favorite}
          onClick={() => actions.onToggleFavorite(app)}
        >
          {app.favorite ? "★ Favorite" : "☆ Favorite"}
        </button>
      </div>

      <div className="page__body">
        <div className="page__main">
          {app.status === "crashed" && app.lastExit && (
            <CrashReport
              exit={app.lastExit}
              now={now}
              onOpenLog={app.logPath ? () => actions.onOpenLog(app) : undefined}
            />
          )}
          {app.screenshotUrls.length > 0 && (
            <section className="panel" aria-label="Screenshots">
              <div className="shots">
                {app.screenshotUrls.map((url, i) => (
                  <button key={url} type="button" className="shots__thumb" onClick={() => setViewing(i)}>
                    <img src={url} alt={`Screenshot ${i + 1}`} loading="lazy" draggable={false} />
                  </button>
                ))}
              </div>
            </section>
          )}
          <section className="panel">
            <h2>About</h2>
            {app.readmePath ? (
              <Readme app={app} load={actions.loadReadme} onOpenExternal={actions.onOpenExternal} />
            ) : (
              <p>{app.summary || "This app has no README or summary."}</p>
            )}
          </section>
        </div>

        <aside className="page__side">
          <section className="panel">
            <h2>Details</h2>
            <dl className="details">
              <dt>Version</dt>
              <dd>{app.version}</dd>
              <dt>Runtime</dt>
              <dd>{runtimeLabels[app.runtime]}</dd>
              <dt>Network</dt>
              <dd>{networkLabels[app.network]}</dd>
              <dt>Source</dt>
              <dd>
                {sourceLabels[app.source.kind]}
                <span className="details__sub">{app.source.label}</span>
              </dd>
              {app.repo && (
                <>
                  <dt>Repository</dt>
                  <dd>
                    <RepoLink url={app.repo} onOpen={actions.onOpenExternal} />
                  </dd>
                </>
              )}
              <dt>Added</dt>
              <dd>{new Date(app.addedAt).toLocaleDateString()}</dd>
            </dl>
            <div className="links">
              {app.logPath && (
                <button type="button" className="link-button" onClick={() => actions.onOpenLog(app)}>
                  Open latest log
                </button>
              )}
              {app.setupLogPath && (
                <button type="button" className="link-button" onClick={() => actions.onOpenSetupLog(app)}>
                  Open setup log
                </button>
              )}
            </div>
          </section>
          <CollectionsPanel app={app} collections={collections} actions={actions} />
        </aside>
      </div>

      {viewing !== null && (
        <Lightbox urls={app.screenshotUrls} index={viewing} onChange={setViewing} onClose={() => setViewing(null)} />
      )}
    </article>
  );
}

function RepoLink({ url, onOpen }: { url: string; onOpen: (url: string) => void }) {
  return (
    <button type="button" className="link-button link-button--inline" onClick={() => onOpen(url)}>
      {url.replace(/^https:\/\//, "")}
    </button>
  );
}

/** The app's collections, with a way to add it to more. */
function CollectionsPanel({
  app,
  collections,
  actions,
}: {
  app: LibraryApp;
  collections: Collection[];
  actions: AppPageActions;
}) {
  const [name, setName] = useState("");
  const add = () => {
    if (name.trim()) {
      actions.onAddToCollection(app, name.trim());
      setName("");
    }
  };
  const others = collections.filter((c) => !app.collections.includes(c.name));
  return (
    <section className="panel">
      <h2>Collections</h2>
      <ul className="chips">
        {collections
          .filter((c) => app.collections.includes(c.name))
          .map((c) => (
            <li key={c.id} className="chip">
              {c.name}
              <button
                type="button"
                className="chip__remove"
                aria-label={`Remove from ${c.name}`}
                onClick={() => actions.onRemoveFromCollection(app, c.id)}
              >
                ×
              </button>
            </li>
          ))}
        {app.collections.length === 0 && <li className="chips__empty">Not in any collection</li>}
      </ul>
      <div className="chips__add">
        <input
          list="collection-names"
          placeholder="Add to collection…"
          aria-label="Add to collection"
          value={name}
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => event.key === "Enter" && add()}
        />
        <datalist id="collection-names">
          {others.map((c) => (
            <option key={c.id} value={c.name} />
          ))}
        </datalist>
        <button type="button" onClick={add} disabled={!name.trim()}>
          Add
        </button>
      </div>
    </section>
  );
}

/** A screenshot at full size; arrow keys move between them, Escape closes. */
function Lightbox({
  urls,
  index,
  onChange,
  onClose,
}: {
  urls: string[];
  index: number;
  onChange: (index: number) => void;
  onClose: () => void;
}) {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      } else if (event.key === "ArrowRight") {
        onChange((index + 1) % urls.length);
      } else if (event.key === "ArrowLeft") {
        onChange((index - 1 + urls.length) % urls.length);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [index, urls.length, onChange, onClose]);

  return (
    <div className="lightbox" role="dialog" aria-modal="true" aria-label="Screenshot" onClick={onClose}>
      <img src={urls[index]} alt={`Screenshot ${index + 1} of ${urls.length}`} />
    </div>
  );
}

/** Why the last launch failed: its exit code and the end of its stderr. */
function CrashReport({ exit, now, onOpenLog }: { exit: LastExit; now: number; onOpenLog?: () => void }) {
  const code = exit.exitCode === undefined ? "" : ` with exit code ${exit.exitCode}`;
  return (
    <section className="panel panel--crash" aria-labelledby="crash-title">
      <h2 id="crash-title">Last launch crashed</h2>
      <p>
        Exited{code} · {formatLastLaunched(exit.endedAt, now)}
      </p>
      {exit.stderrTail && <pre className="stderr">{exit.stderrTail}</pre>}
      {onOpenLog && (
        <button type="button" className="link-button" onClick={onOpenLog}>
          Open the full log
        </button>
      )}
    </section>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="stat">
      <span className="stat__label">{label}</span>
      <span className="stat__value">{value}</span>
    </div>
  );
}

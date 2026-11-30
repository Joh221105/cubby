import { useState } from "react";
import type { AppVersion, Collection, ExportOutcome, LibraryApp } from "../library/types";
import { formatLastLaunched, incomingLabel, statusLabels, versionsLocked, type VersionChoice } from "../library/view";
import { AppArt } from "./AppArt";
import { AppDetails } from "./AppDetails";
import { CollectionsPanel } from "./CollectionsPanel";
import { CrashReport } from "./CrashReport";
import { IncomingPanel } from "./IncomingPanel";
import { Lightbox } from "./Lightbox";
import { PlayButton } from "./PlayButton";
import { Readme } from "./Readme";
import { SharePanel } from "./SharePanel";
import { VersionsPanel } from "./VersionsPanel";

export interface AppPageActions {
  onPlay: (app: LibraryApp) => void;
  onOpenLog: (app: LibraryApp) => void;
  onOpenSetupLog: (app: LibraryApp) => void;
  onToggleFavorite: (app: LibraryApp) => void;
  onAddToCollection: (app: LibraryApp, name: string) => void;
  onRemoveFromCollection: (app: LibraryApp, collectionId: number) => void;
  onOpenExternal: (url: string) => void;
  onReviewUpdate: (app: LibraryApp) => void;
  onCheckForUpdates: () => void;
  onCopy: (text: string) => Promise<void>;
  onUseVersion: (app: LibraryApp, version: VersionChoice) => void;
  /** Sets up the incoming version again. */
  onRetrySetup: (app: LibraryApp) => void;
  /** Gives up on an incoming version whose setup failed. */
  onDismissIncoming: (app: LibraryApp) => void;
  /** Asks, then uninstalls. */
  onUninstall: (app: LibraryApp) => void;
  onUpdateFromSource: (app: LibraryApp) => void;
  onExport: (app: LibraryApp) => Promise<ExportOutcome>;
  onShowFile: (path: string) => void;
  loadReadme: (id: string) => Promise<string>;
  loadVersions: (id: string) => Promise<AppVersion[]>;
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
  const [sharing, setSharing] = useState(false);
  const github = app.source.github;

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
        <Stat label="Status" value={statusLabels[app.status]} />
        <button
          type="button"
          className={`favorite ${app.favorite ? "is-on" : ""}`}
          aria-pressed={app.favorite}
          onClick={() => actions.onToggleFavorite(app)}
        >
          {app.favorite ? "★ Favorite" : "☆ Favorite"}
        </button>
        <div className="share">
          <button type="button" className="share__button" aria-expanded={sharing} onClick={() => setSharing(!sharing)}>
            Share
          </button>
          {sharing && <SharePanel app={app} actions={actions} onClose={() => setSharing(false)} />}
        </div>
      </div>

      <div className="page__body">
        <div className="page__main">
          {/* Always here, so that screen readers announce what changes in it. */}
          <p className="visually-hidden" role="status">
            {incomingLabel(app)}
          </p>
          <IncomingPanel app={app} actions={actions} />
          {app.accessLost && github && (
            <section className="panel panel--warning" aria-labelledby="access-title">
              <h2 id="access-title">You no longer have access to {github.repo}</h2>
              <p>
                {github.private
                  ? "GitHub stopped letting your account see this private repository. The copy you have still works, but it won't get updates. To get access back, ask the owner to invite you again."
                  : "The repository was deleted, renamed, or made private. The copy you have still works, but it won't get updates."}
              </p>
            </section>
          )}
          {app.update && !app.accessLost && app.incoming?.status !== "installing" && (
            <section className="update" aria-label="Update available">
              <div>
                <strong>Update available</strong>
                <span>
                  {app.update.ref} · commit {app.update.commit.slice(0, 7)}
                </span>
              </div>
              <button type="button" className="button button--primary" onClick={() => actions.onReviewUpdate(app)}>
                Review update
              </button>
            </section>
          )}
          {app.status === "crashed" && app.lastExit && (
            <CrashReport
              exit={app.lastExit}
              now={now}
              onOpenLog={app.logPath ? () => actions.onOpenLog(app) : undefined}
              rollback={
                app.previous && !versionsLocked(app)
                  ? { version: app.previous.version, onClick: () => app.previous && actions.onUseVersion(app, app.previous) }
                  : undefined
              }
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
          <AppDetails app={app} actions={actions} />
          <VersionsPanel app={app} now={now} actions={actions} />
          <CollectionsPanel app={app} collections={collections} actions={actions} />
        </aside>
      </div>

      {viewing !== null && (
        <Lightbox urls={app.screenshotUrls} index={viewing} onChange={setViewing} onClose={() => setViewing(null)} />
      )}
    </article>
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

import { useState, type CSSProperties } from "react";
import type { AppVersion, Collection, ExportOutcome, LibraryApp } from "../library/types";
import { formatLastLaunched, incomingLabel, runtimeLabels, statusLabels, versionsLocked, type VersionChoice } from "../library/view";
import { AppArt, hueFor } from "./AppArt";
import { AtAGlance, SourcePanel, TerminalPanel, sourceLabels } from "./AppDetails";
import { LockIcon } from "./badges";
import { CollectionsPanel } from "./CollectionsPanel";
import { CrashReport } from "./CrashReport";
import { CheckIcon, ShareIcon, StarIcon } from "./icons";
import { IncomingPanel } from "./IncomingPanel";
import { OverflowMenu, type MenuItem } from "./OverflowMenu";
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
  /** Shows a screenshot at full size. */
  onViewScreenshot: (app: LibraryApp, index: number) => void;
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

type Tab = "overview" | "developer";

/**
 * One app's page: a hero with what it is and its actions (Play, Favorite,
 * Share, and a menu for the rest), then an Overview tab for using it and a
 * Developer & Setup tab for its versions, source, and commands.
 */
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
  const [sharing, setSharing] = useState(false);
  const [tab, setTab] = useState<Tab>("overview");
  const github = app.source.github;
  const locked = versionsLocked(app);
  const hue = hueFor(app.id);

  const menu: MenuItem[] = [
    ...(github ? [{ label: "Check for updates", meta: `v${app.version}`, onSelect: actions.onCheckForUpdates }] : []),
    ...(app.source.kind === "folder" ? [{ label: "Update from folder", onSelect: () => actions.onUpdateFromSource(app) }] : []),
    ...(app.logPath ? [{ label: "Open latest log", separated: true, onSelect: () => actions.onOpenLog(app) }] : []),
    ...(app.setupLogPath
      ? [{ label: "Open setup log", separated: !app.logPath, onSelect: () => actions.onOpenSetupLog(app) }]
      : []),
    {
      label: "Uninstall…",
      danger: true,
      separated: true,
      unavailable: locked ? `${locked} to uninstall it.` : undefined,
      onSelect: () => actions.onUninstall(app),
    },
  ];

  return (
    <article className="page" style={{ "--hue": hue } as CSSProperties}>
      <header className="hero">
        <div className="hero__identity">
          <AppArt app={app} variant="tile" />
          <div className="hero__text">
            <div className="hero__name">
              <h1>{app.name}</h1>
              <span className="mono-badge mono-badge--hero">v{app.version}</span>
            </div>
            {app.summary && <p className="hero__summary">{app.summary}</p>}
            <ul className="pills" aria-label="About this app">
              {app.network === "none" && (
                <li className="pill pill--good">
                  <CheckIcon /> Offline ready
                </li>
              )}
              <li className="pill">{runtimeLabels[app.runtime]}</li>
              <li className="pill">
                {github ? "From GitHub" : sourceLabels[app.source.kind]}
                {github?.private && <LockIcon />}
              </li>
              {app.collections.slice(0, 3).map((name) => (
                <li key={name} className="pill">
                  {name}
                </li>
              ))}
            </ul>
          </div>
        </div>

        <div className="actionbar">
          <div className="actionbar__main">
            <PlayButton app={app} size="large" onPlay={actions.onPlay} />
            <div className="status-pill">
              <span className="status-pill__played">
                <span className="status-pill__label">Last played</span> {formatLastLaunched(app.lastLaunchedAt, now)}
              </span>
              <span className="status-pill__sep" aria-hidden="true">
                •
              </span>
              <span>
                <span className={`status-dot status-dot--${app.status}`} aria-hidden="true" />
                {statusLabels[app.status]}
              </span>
            </div>
          </div>
          <div className="actionbar__side">
            <button
              type="button"
              className={`chip-button favorite ${app.favorite ? "is-on" : ""}`}
              aria-pressed={app.favorite}
              onClick={() => actions.onToggleFavorite(app)}
            >
              <StarIcon filled={app.favorite} />
              <span className="chip-button__label">{app.favorite ? "Favorited" : "Favorite"}</span>
            </button>
            <div className="share">
              <button type="button" className="chip-button share__button" aria-expanded={sharing} onClick={() => setSharing(!sharing)}>
                <ShareIcon />
                <span className="chip-button__label">Share</span>
              </button>
              {sharing && <SharePanel app={app} actions={actions} onClose={() => setSharing(false)} />}
            </div>
            <OverflowMenu label="More actions" items={menu} />
          </div>
        </div>
      </header>

      <div className="page__content">
        {/* Always here, so that screen readers announce what changes in it. */}
        <p className="visually-hidden" role="status">
          {incomingLabel(app)}
        </p>

        {/* What's happening to the app concerns every tab, so it's above them. */}
        <div className="page__notices">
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
                app.previous && !locked
                  ? { version: app.previous.version, onClick: () => app.previous && actions.onUseVersion(app, app.previous) }
                  : undefined
              }
            />
          )}
        </div>

        <div className="tabs" role="tablist" aria-label={`${app.name} sections`}>
          {(
            [
              ["overview", "Overview"],
              ["developer", "Developer & Setup"],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              role="tab"
              id={`tab-${id}`}
              aria-selected={tab === id}
              aria-controls={`panel-${id}`}
              className={`tabs__tab ${tab === id ? "is-active" : ""}`}
              onClick={() => setTab(id)}
            >
              {label}
            </button>
          ))}
        </div>

        {tab === "overview" ? (
          <div className="page__body" role="tabpanel" id="panel-overview" aria-labelledby="tab-overview">
            <div className="page__main">
              {app.screenshotUrls.length > 0 && (
                <section className="card" aria-label="Screenshots">
                  <div className="shots">
                    {app.screenshotUrls.map((url, i) => (
                      <button key={url} type="button" className="shots__thumb" onClick={() => actions.onViewScreenshot(app, i)}>
                        <img src={url} alt={`Screenshot ${i + 1}`} loading="lazy" draggable={false} />
                      </button>
                    ))}
                  </div>
                </section>
              )}
              <section className="card" aria-labelledby="about-title">
                <h2 id="about-title">About</h2>
                {app.readmePath ? (
                  <Readme app={app} load={actions.loadReadme} onOpenExternal={actions.onOpenExternal} />
                ) : (
                  <p>{app.summary || "This app has no README or summary."}</p>
                )}
              </section>
            </div>

            <aside className="page__side">
              <AtAGlance app={app} actions={actions} />
              <CollectionsPanel app={app} collections={collections} actions={actions} />
            </aside>
          </div>
        ) : (
          <div className="page__dev" role="tabpanel" id="panel-developer" aria-labelledby="tab-developer">
            <TerminalPanel app={app} actions={actions} />
            <VersionsPanel app={app} now={now} actions={actions} />
            <SourcePanel app={app} actions={actions} />
          </div>
        )}
      </div>
    </article>
  );
}

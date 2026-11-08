import { useEffect, useState } from "react";
import type { AppVersion, Collection, ExportOutcome, LastExit, LibraryApp } from "../library/types";
import { formatLastLaunched, networkLabels, runtimeLabels, statusLabels } from "../library/view";
import { AppArt } from "./AppArt";
import { LockIcon, VisibilityBadge } from "./InstallDialog";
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
  onReviewUpdate: (app: LibraryApp) => void;
  onCheckForUpdates: () => void;
  onCopy: (text: string) => Promise<void>;
  onUseVersion: (app: LibraryApp, version: { id: number; version: string }) => void;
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
          {app.update && !app.accessLost && (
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
              rollback={app.previous && { version: app.previous.version, onClick: () => app.previous && actions.onUseVersion(app, app.previous) }}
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
                {github ? (
                  <>
                    <span className="source-badge">
                      From GitHub {github.private && <LockIcon />}
                    </span>
                    <button
                      type="button"
                      className="link-button link-button--inline details__sub"
                      onClick={() => actions.onOpenExternal(github.url)}
                    >
                      {github.repo}
                    </button>
                    <span className="details__sub">
                      {github.ref || "latest release"} · {github.commit.slice(0, 7)}
                    </span>
                  </>
                ) : (
                  <>
                    {sourceLabels[app.source.kind]}
                    <span className="details__sub">{app.source.label}</span>
                  </>
                )}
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
              {github && (
                <button type="button" className="link-button" onClick={actions.onCheckForUpdates}>
                  Check for updates
                </button>
              )}
              {app.source.kind === "folder" && (
                <button type="button" className="link-button" onClick={() => actions.onUpdateFromSource(app)}>
                  Update from folder
                </button>
              )}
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

/**
 * Ways to share the app: links for a GitHub app, with what a private
 * repository's recipients need, and a .cubby file for anyone.
 */
function SharePanel({ app, actions, onClose }: { app: LibraryApp; actions: AppPageActions; onClose: () => void }) {
  const github = app.source.github;
  const [copied, setCopied] = useState<string | null>(null);
  const [exported, setExported] = useState<ExportOutcome | "exporting" | null>(null);
  const copy = (text: string) =>
    void actions
      .onCopy(text)
      .then(() => setCopied(text))
      .catch(() => setCopied(null));
  const exportFile = () => {
    setExported("exporting");
    void actions.onExport(app).then(setExported);
  };

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  return (
    <div className="share__panel" role="dialog" aria-label={`Share ${app.name}`}>
      <h3>
        Share {app.name} {github && <VisibilityBadge isPrivate={github.private} />}
      </h3>
      {github && [
        { label: "Cubby link", hint: "Opens the install review in Cubby", value: github.shareLink },
        { label: "GitHub", hint: "For anyone without Cubby yet", value: github.url },
      ].map((link) => (
        <div key={link.label} className="share__link">
          <span className="share__label">
            {link.label}
            <span>{link.hint}</span>
          </span>
          <code>{link.value}</code>
          <button type="button" className="button" onClick={() => copy(link.value)}>
            {copied === link.value ? "Copied" : "Copy"}
          </button>
        </div>
      ))}
      {github?.private && (
        <p className="share__note">
          Only people you invite can install it. On GitHub, add them as collaborators on {github.repo}, and make sure the
          Cubby GitHub App is installed on the repository. They'll sign in to GitHub in Cubby to install.
        </p>
      )}
      <div className="share__file">
        <span className="share__label">
          As a file
          <span>A .cubby file anyone with Cubby can open, no GitHub needed</span>
        </span>
        <p>
          Version {app.version}, without its data. Send it any way you like; once sent, it can't be taken back.
        </p>
        <button type="button" className="button" disabled={exported === "exporting"} onClick={exportFile}>
          {exported === "exporting" ? "Exporting…" : "Export .cubby file…"}
        </button>
        {exported && exported !== "exporting" && exported.kind === "exported" && (
          <p className="share__saved">
            Saved {exported.path.split(/[\\/]/).at(-1)} ({formatSize(exported.size)}).{" "}
            <button type="button" className="link-button link-button--inline" onClick={() => actions.onShowFile(exported.path)}>
              Show in folder
            </button>
            {exported.large && (
              <span className="share__warning">
                That's large for an app: it may include build output or dependencies. List them under [package].exclude
                in cubby.toml.
              </span>
            )}
          </p>
        )}
        {exported && exported !== "exporting" && exported.kind === "failed" && (
          <p className="share__warning">{exported.message}</p>
        )}
      </div>
    </div>
  );
}

function formatSize(bytes: number): string {
  if (bytes >= 1 << 20) {
    return `${(bytes / (1 << 20)).toFixed(1)} MB`;
  }
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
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

/** Every installed version; any of them can be made current again. */
function VersionsPanel({ app, now, actions }: { app: LibraryApp; now: number; actions: AppPageActions }) {
  const [versions, setVersions] = useState<AppVersion[] | null>(null);
  const { loadVersions } = actions;

  // Reload whenever the app changes: an import, update, or rollback.
  useEffect(() => {
    let active = true;
    loadVersions(app.id)
      .then((v) => active && setVersions(v))
      .catch(() => active && setVersions([]));
    return () => {
      active = false;
    };
  }, [app, loadVersions]);

  if (!versions || versions.length < 2) {
    return null; // nothing to switch between
  }
  const busy = !["ready", "crashed", "setup-failed"].includes(app.status);
  return (
    <section className="panel">
      <h2>Versions</h2>
      <ul className="versions">
        {versions.map((v) => (
          <li key={v.id} className={v.current ? "is-current" : ""}>
            <div>
              <span className="versions__number">{v.version}</span>
              <span className="details__sub">
                {formatLastLaunched(v.importedAt, now)}
                {v.source.github ? ` · ${v.source.github.commit.slice(0, 7)}` : ""}
              </span>
            </div>
            {v.current ? (
              <span className="versions__current">Current</span>
            ) : (
              <button
                type="button"
                className="button"
                disabled={busy}
                title={busy ? `Stop ${app.name} first` : undefined}
                onClick={() => actions.onUseVersion(app, v)}
              >
                Use
              </button>
            )}
          </li>
        ))}
      </ul>
      <p className="versions__note">Every version keeps its own setup and shares the app's data.</p>
    </section>
  );
}

/** Why the last launch failed: its exit code and the end of its stderr. */
function CrashReport({
  exit,
  now,
  onOpenLog,
  rollback,
}: {
  exit: LastExit;
  now: number;
  onOpenLog?: () => void;
  rollback?: { version: string; onClick: () => void };
}) {
  const code = exit.exitCode === undefined ? "" : ` with exit code ${exit.exitCode}`;
  return (
    <section className="panel panel--crash" aria-labelledby="crash-title">
      <h2 id="crash-title">Last launch crashed</h2>
      <p>
        Exited{code} · {formatLastLaunched(exit.endedAt, now)}
      </p>
      {exit.stderrTail && <pre className="stderr">{exit.stderrTail}</pre>}
      <div className="crash__actions">
        {rollback && (
          <button type="button" className="button button--primary" onClick={rollback.onClick}>
            Roll back to {rollback.version}
          </button>
        )}
        {onOpenLog && (
          <button type="button" className="link-button" onClick={onOpenLog}>
            Open the full log
          </button>
        )}
      </div>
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

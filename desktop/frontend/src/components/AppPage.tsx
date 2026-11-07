import type { LastExit, LibraryApp } from "../library/types";
import { formatLastLaunched, formatPlayTime, networkLabels, runtimeLabels, statusLabels } from "../library/view";
import { AppArt } from "./AppArt";
import { PlayButton } from "./PlayButton";

const sourceLabels = { folder: "Local folder", github: "GitHub", file: ".cubby file" } as const;

/** One app's page: hero art, the Play bar, and its details. */
export function AppPage({
  app,
  now,
  onPlay,
  onOpenLog,
}: {
  app: LibraryApp;
  now: number;
  onPlay: (app: LibraryApp) => void;
  onOpenLog: (app: LibraryApp) => void;
}) {
  return (
    <article className="page">
      <header className="hero">
        <AppArt app={app} variant="hero" />
        <div className="hero__title">
          <h1>{app.name}</h1>
          {app.summary && <p>{app.summary}</p>}
        </div>
      </header>

      <div className="playbar">
        <PlayButton app={app} size="large" onPlay={onPlay} />
        <Stat label="Last launched" value={formatLastLaunched(app.lastLaunchedAt, now)} />
        <Stat label="Play time" value={formatPlayTime(app.playTimeMs)} />
        <Stat label="Status" value={statusLabels[app.status]} />
      </div>

      <div className="page__body">
        <div className="page__main">
          {app.status === "crashed" && app.lastExit && (
            <CrashReport exit={app.lastExit} now={now} onOpenLog={app.logPath ? () => onOpenLog(app) : undefined} />
          )}
          <section className="panel">
            <h2>About</h2>
            <p>{app.summary || "This app has no summary."}</p>
          </section>
        </div>

        <aside className="panel">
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
            <dt>Added</dt>
            <dd>{new Date(app.addedAt).toLocaleDateString()}</dd>
          </dl>
          {app.logPath && (
            <button type="button" className="link-button" onClick={() => onOpenLog(app)}>
              Open latest log
            </button>
          )}
        </aside>
      </div>
    </article>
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

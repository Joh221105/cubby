import type { LibraryApp } from "../library/types";
import { formatLastLaunched, formatPlayTime, networkLabels, runtimeLabels, statusLabels } from "../library/view";
import { AppArt } from "./AppArt";
import { PlayButton } from "./PlayButton";

const sourceLabels = { folder: "Local folder", github: "GitHub", file: ".cubby file" } as const;

/** One app's page: hero art, the Play bar, and its details. */
export function AppPage({
  app,
  now,
  onPlay,
}: {
  app: LibraryApp;
  now: number;
  onPlay: (app: LibraryApp) => void;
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
        <section className="panel">
          <h2>About</h2>
          <p>{app.summary || "This app has no summary."}</p>
        </section>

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
        </aside>
      </div>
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

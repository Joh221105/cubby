import type { LibraryApp } from "../library/types";
import { networkLabels, runtimeLabels, versionsLocked } from "../library/view";
import type { AppPageActions } from "./AppPage";
import { LockIcon } from "./badges";

const sourceLabels = { folder: "Local folder", github: "GitHub", file: ".cubby file" } as const;

/** What the app is and where it came from, and what can be done with it. */
export function AppDetails({ app, actions }: { app: LibraryApp; actions: AppPageActions }) {
  const github = app.source.github;
  const locked = versionsLocked(app);
  return (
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
        <button
          type="button"
          className="link-button link-button--danger"
          disabled={Boolean(locked)}
          aria-describedby={locked ? "uninstall-hint" : undefined}
          onClick={() => actions.onUninstall(app)}
        >
          Uninstall…
        </button>
        {locked && (
          <span id="uninstall-hint" className="details__sub">
            {locked} to uninstall it.
          </span>
        )}
      </div>
    </section>
  );
}

function RepoLink({ url, onOpen }: { url: string; onOpen: (url: string) => void }) {
  return (
    <button type="button" className="link-button link-button--inline" onClick={() => onOpen(url)}>
      {url.replace(/^https:\/\//, "")}
    </button>
  );
}

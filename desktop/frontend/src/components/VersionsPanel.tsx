import { useEffect, useState } from "react";
import { ignoreHeldKeys } from "../dialog";
import type { AppVersion, LibraryApp } from "../library/types";
import { formatLastLaunched, versionsLocked } from "../library/view";
import type { AppPageActions } from "./AppPage";

/** Every installed version; any of them can be made current again. */
export function VersionsPanel({ app, now, actions }: { app: LibraryApp; now: number; actions: AppPageActions }) {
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
  const locked = versionsLocked(app);
  return (
    <section className="panel" aria-labelledby="versions-title">
      <h2 id="versions-title">Versions</h2>
      <ul className="versions">
        {versions.map((v) => (
          <li key={v.id} className={v.current ? "is-current" : ""}>
            <div>
              <span className="versions__number">{v.version}</span>
              <span className="details__sub">
                {formatLastLaunched(v.importedAt, now)}
                {v.source.github ? ` · ${v.source.github.commit.slice(0, 7)}` : ""}
              </span>
              {v.setupStatus === "failed" && <span className="versions__failed">Setup failed</span>}
            </div>
            <VersionAction version={v} locked={locked} onUse={() => actions.onUseVersion(app, v)} />
          </li>
        ))}
      </ul>
      <p className="versions__note" id="versions-note">
        {locked ? `${locked} to switch versions. ` : ""}Every version keeps its own setup and shares the app's data.
      </p>
    </section>
  );
}

/** What can be done with a version. One whose setup failed is set up again before it's used. */
function VersionAction({ version, locked, onUse }: { version: AppVersion; locked: string | undefined; onUse: () => void }) {
  const failed = version.setupStatus === "failed";
  if (version.setupStatus === "pending" || version.setupStatus === "installing") {
    return <span className="versions__busy">Setting up…</span>;
  }
  if (version.current) {
    return <span className="versions__current">Current</span>;
  }
  return (
    <button
      type="button"
      className="button"
      aria-label={failed ? `Set up and use version ${version.version}` : `Use version ${version.version}`}
      aria-describedby={locked ? "versions-note" : undefined}
      disabled={Boolean(locked)}
      onKeyDown={ignoreHeldKeys}
      onClick={onUse}
    >
      {failed ? "Set up and use" : "Use"}
    </button>
  );
}

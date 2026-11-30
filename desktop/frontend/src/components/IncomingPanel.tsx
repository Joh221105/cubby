import type { LibraryApp } from "../library/types";
import { incomingLabel, versionsLocked } from "../library/view";
import type { AppPageActions } from "./AppPage";

/**
 * A version being set up to replace the current one, or that couldn't be.
 * The current version stays playable either way.
 */
export function IncomingPanel({ app, actions }: { app: LibraryApp; actions: AppPageActions }) {
  const { incoming } = app;
  if (!incoming) {
    return null;
  }
  const failed = incoming.status === "setup-failed";
  const locked = versionsLocked(app);
  return (
    <section className={`update incoming ${failed ? "incoming--failed" : ""}`} aria-label={failed ? "Update failed" : "Updating"}>
      <div>
        <strong>{incomingLabel(app)}</strong>
        <span>
          {failed
            ? `${app.name} is still on version ${app.version}, and its data is unchanged.`
            : `${app.name} stays on version ${app.version} until it's ready.`}
        </span>
        {failed && locked && <span id="dismiss-hint">{locked} to dismiss this.</span>}
      </div>
      <div className="incoming__actions">
        {failed && (
          <>
            <button type="button" className="button button--primary" onClick={() => actions.onRetrySetup(app)}>
              Retry setup
            </button>
            <button
              type="button"
              className="button"
              disabled={Boolean(locked)}
              aria-describedby={locked ? "dismiss-hint" : undefined}
              onClick={() => actions.onDismissIncoming(app)}
            >
              Dismiss
            </button>
          </>
        )}
        {app.setupLogPath && (
          <button type="button" className="link-button" onClick={() => actions.onOpenSetupLog(app)}>
            Open setup log
          </button>
        )}
      </div>
    </section>
  );
}

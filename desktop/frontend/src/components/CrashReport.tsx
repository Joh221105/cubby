import type { LastExit } from "../library/types";
import { formatLastLaunched } from "../library/view";

/** Why the last launch failed: its exit code and the end of its stderr. */
export function CrashReport({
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

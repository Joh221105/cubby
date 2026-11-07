import type { Diagnostic } from "../library/types";

export type Notice =
  | { kind: "info"; message: string }
  | { kind: "error"; title: string; message: string; diagnostics?: Diagnostic[] };

/** A dismissible message at the top of the main area. */
export function NoticeBanner({ notice, onDismiss }: { notice: Notice; onDismiss: () => void }) {
  return (
    <div className={`notice notice--${notice.kind}`} role={notice.kind === "error" ? "alert" : "status"}>
      <div className="notice__body">
        {notice.kind === "error" ? (
          <>
            <strong>{notice.title}</strong>
            <p>{capitalize(notice.message)}.</p>
            {notice.diagnostics && notice.diagnostics.length > 0 && (
              <ul className="notice__diagnostics">
                {notice.diagnostics.map((d, i) => (
                  <li key={i} className={`diagnostic diagnostic--${d.severity}`}>
                    <span className="diagnostic__where">
                      {d.line > 0 ? `cubby.toml line ${d.line}` : "cubby.toml"}
                    </span>
                    <span>{d.message}</span>
                    {d.fix && <span className="diagnostic__fix">Fix: {d.fix}</span>}
                  </li>
                ))}
              </ul>
            )}
          </>
        ) : (
          <p>{notice.message}</p>
        )}
      </div>
      <button type="button" className="notice__dismiss" aria-label="Dismiss" onClick={onDismiss}>
        ×
      </button>
    </div>
  );
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1).replace(/\.$/, "");
}

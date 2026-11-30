import type { Diagnostic } from "../library/types";
import { sentence } from "../library/view";
import { DiagnosticList } from "./DiagnosticList";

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
            <p>{sentence(notice.message)}</p>
            {notice.diagnostics && <DiagnosticList diagnostics={notice.diagnostics} />}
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

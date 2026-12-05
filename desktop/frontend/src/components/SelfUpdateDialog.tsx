import { useState } from "react";
import type { SelfUpdate } from "../library/types";
import { errorMessage } from "../library/useLibrary";
import { plural, sentence } from "../library/view";
import { Modal } from "./Modal";

/**
 * Offers a newer Cubby. Updating restarts Cubby, which stops running apps, so
 * the dialog says so first; once the user agrees, Cubby doesn't ask again.
 */
export function SelfUpdateDialog({
  update,
  current,
  blocked,
  running,
  install,
  onWhatsNew,
  onClose,
}: {
  update: SelfUpdate;
  current: string;
  /** Why this copy of Cubby can't update itself, or "". */
  blocked: string;
  running: number;
  install: () => Promise<void>;
  onWhatsNew: () => void;
  onClose: () => void;
}) {
  const [step, setStep] = useState<{ kind: "ready" } | { kind: "installing" } | { kind: "failed"; message: string }>({
    kind: "ready",
  });
  const installing = step.kind === "installing";

  const start = () => {
    setStep({ kind: "installing" });
    // On success Cubby quits and comes back as the new version, so the dialog
    // stays as it is until then.
    install().catch((err: unknown) => setStep({ kind: "failed", message: errorMessage(err) }));
  };

  return (
    <Modal title={`Update Cubby to ${update.version}`} busy={installing} onClose={onClose}>
      <p>
        You have Cubby {current}. Cubby downloads the update, checks that it carries Cubby's release signature, and
        restarts.
      </p>
      {blocked && (
        <div className="install__error" role="alert">
          <p>{blocked}.</p>
        </div>
      )}
      {running > 0 && !blocked && (
        <p className="self-update__running">
          {plural(running, "running app")} will stop. {running === 1 ? "Its" : "Their"} data is kept.
        </p>
      )}
      {step.kind === "failed" && (
        <div className="install__error" role="alert">
          <p>{sentence(step.message)}</p>
        </div>
      )}
      <div className="modal__actions">
        <button type="button" className="link-button self-update__notes" onClick={onWhatsNew}>
          What's new
        </button>
        <button type="button" className="button" disabled={installing} onClick={onClose}>
          Later
        </button>
        <button type="button" className="button button--primary" disabled={installing || Boolean(blocked)} onClick={start}>
          {installing ? "Updating…" : running > 0 ? "Stop apps and update" : "Restart and update"}
        </button>
      </div>
    </Modal>
  );
}

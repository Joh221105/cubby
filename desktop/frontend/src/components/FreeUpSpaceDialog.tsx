import { useEffect, useState } from "react";
import type { LibraryClient } from "../library/client";
import type { Cleanup, CleanupOutcome, ReclaimableKind } from "../library/types";
import { errorMessage } from "../library/useLibrary";
import { formatSize, plural, sentence } from "../library/view";
import { Modal } from "./Modal";

const kinds: { kind: ReclaimableKind; title: string }[] = [
  { kind: "version", title: "Old versions" },
  { kind: "toolchain", title: "Unused runtimes" },
  { kind: "log", title: "Old logs" },
  { kind: "leftover", title: "Leftovers" },
];

type Step =
  | { kind: "checking" }
  | { kind: "failed"; message: string }
  | { kind: "preview"; plan: Cleanup }
  | { kind: "freeing"; plan: Cleanup }
  | { kind: "done"; outcome: CleanupOutcome; plan: Cleanup };

/** Shows what no app needs anymore, and removes it once the user agrees. */
export function FreeUpSpaceDialog({ client, onClose }: { client: LibraryClient; onClose: () => void }) {
  const [step, setStep] = useState<Step>({ kind: "checking" });

  useEffect(() => {
    let active = true;
    client
      .reclaimable()
      .then((plan) => active && setStep({ kind: "preview", plan }))
      .catch((err: unknown) => active && setStep({ kind: "failed", message: errorMessage(err) }));
    return () => {
      active = false;
    };
  }, [client]);

  const free = (plan: Cleanup) => {
    setStep({ kind: "freeing", plan });
    client
      .freeUpSpace(plan.items.map((item) => item.id))
      .then((outcome) => setStep({ kind: "done", outcome, plan }))
      .catch((err: unknown) => setStep({ kind: "failed", message: errorMessage(err) }));
  };

  const freeing = step.kind === "freeing";
  const plan = step.kind === "preview" || step.kind === "freeing" ? step.plan : undefined;
  return (
    <Modal title="Free up space" busy={freeing} onClose={onClose}>
      {step.kind === "checking" && (
        <p className="install__busy" role="status">
          Looking for what no app needs…
        </p>
      )}

      {step.kind === "failed" && <ErrorMessage message={step.message} />}

      {plan && plan.items.length === 0 && <p role="status">There's nothing to remove. Every file Cubby keeps is in use.</p>}

      {plan && plan.items.length > 0 && (
        <>
          <p className="cleanup__intro">
            Apps' data stays, and so do each app's current version and the one before it. A version that's removed can't be
            rolled back to.
          </p>
          <div className="cleanup__list" role="region" aria-label="What will be removed" tabIndex={0}>
            {kinds.map(({ kind, title }) => (
              <CleanupGroup key={kind} title={title} plan={plan} kind={kind} />
            ))}
          </div>
          <p className="cleanup__total" role="status">
            <span>
              Total, {plural(plan.items.length, "item")}
            </span>
            <strong>{formatSize(plan.bytes)}</strong>
          </p>
        </>
      )}

      {step.kind === "done" && (
        <>
          <p role="status">
            {step.outcome.removed.items.length > 0
              ? `Removed ${plural(step.outcome.removed.items.length, "item")} and freed ${formatSize(step.outcome.removed.bytes)}.`
              : "Nothing was removed."}
          </p>
          {step.outcome.skipped.length > 0 && (
            <p className="cleanup__skipped">
              Left alone, as it's in use again or already gone:{" "}
              {step.plan.items
                .filter((item) => step.outcome.skipped.includes(item.id))
                .map((item) => item.label)
                .join(", ")}
              .
            </p>
          )}
          {step.outcome.error && <ErrorMessage message={step.outcome.error} />}
        </>
      )}

      <div className="modal__actions">
        {plan && plan.items.length > 0 ? (
          <>
            <button type="button" className="button" disabled={freeing} onClick={onClose}>
              Cancel
            </button>
            <button type="button" className="button button--primary" disabled={freeing} onClick={() => free(plan)}>
              {freeing ? "Removing…" : `Free up ${formatSize(plan.bytes)}`}
            </button>
          </>
        ) : (
          <button type="button" className="button" onClick={onClose}>
            Close
          </button>
        )}
      </div>
    </Modal>
  );
}

function CleanupGroup({ title, kind, plan }: { title: string; kind: ReclaimableKind; plan: Cleanup }) {
  const items = plan.items.filter((item) => item.kind === kind);
  if (items.length === 0) {
    return null;
  }
  return (
    <section className="cleanup__group" aria-label={title}>
      <h3>{title}</h3>
      <ul>
        {items.map((item, i) => (
          <li key={i} title={item.path || undefined}>
            <span>{item.label}</span>
            <span>{formatSize(item.bytes)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

function ErrorMessage({ message }: { message: string }) {
  return (
    <div className="install__error" role="alert">
      {message.split("\n").map((line, i) => (
        <p key={i}>{sentence(line)}</p>
      ))}
    </div>
  );
}

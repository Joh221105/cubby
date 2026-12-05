import { useCallback, useEffect, useRef, useState } from "react";
import type { LibraryClient } from "../library/client";
import type { AddAppOutcome, Diagnostic, GitHubAccount, Review } from "../library/types";
import { errorMessage } from "../library/useLibrary";
import { sentence } from "../library/view";
import { AcceptButton } from "./AcceptButton";
import { DiagnosticList } from "./DiagnosticList";
import { Modal } from "./Modal";
import { ReviewDetails } from "./ReviewDetails";
import { SignInPanel } from "./SignInPanel";

/** What the install dialog starts from: a repository to fetch, a .cubby file, or a GitHub app to update. */
export type InstallStart =
  | { kind: "ref"; ref: string }
  | { kind: "file"; path: string }
  | { kind: "update"; appId: string; name: string };

type FetchFailure = { message: string; diagnostics: Diagnostic[]; needsSignIn: boolean };

type Step =
  | { kind: "enter"; error?: FetchFailure }
  | { kind: "failed"; error: FetchFailure }
  | { kind: "fetching" }
  | { kind: "review"; review: Review }
  | { kind: "installing"; review: Review }
  | { kind: "up-to-date" }
  | { kind: "sign-in" };

/**
 * Installs or updates an app from GitHub or a .cubby file: fetch or unpack
 * it, show exactly what it will run, and install only when the user says so.
 * It can appear at any time, so no key or click meant for something else may
 * accept it (see AcceptButton).
 * Signing in happens in place when a private repository needs it, then the
 * fetch is retried.
 */
export function InstallDialog({
  client,
  start,
  onAccountChange,
  onDone,
  onClose,
}: {
  client: LibraryClient;
  start: InstallStart;
  onAccountChange: (account: GitHubAccount) => void;
  onDone: (outcome: AddAppOutcome) => void;
  onClose: () => void;
}) {
  const [ref, setRef] = useState(start.kind === "ref" ? start.ref : "");
  const [step, setStep] = useState<Step>(() =>
    start.kind === "ref" && !start.ref ? { kind: "enter" } : { kind: "fetching" },
  );
  const reviewId = useRef<string | null>(null);
  // Set once the dialog is closed: a review that arrives later is discarded.
  const closed = useRef(false);

  // request asks GitHub for a review and shows the answer. The caller sets
  // the "fetching" step first.
  const request = useCallback(
    (target: string) =>
      prepare(client, start, target).then(
        (outcome) => {
          if (closed.current) {
            if (outcome.kind === "review") {
              void client.discard(outcome.review.id);
            }
            return;
          }
          if (outcome.kind === "review") {
            reviewId.current = outcome.review.id;
          }
          setStep(outcome.kind === "failed" ? failure(start, outcome) : outcome);
        },
        (err: unknown) => !closed.current && setStep(failure(start, { message: errorMessage(err), diagnostics: [], needsSignIn: false })),
      ),
    [client, start],
  );
  const fetchReview = (target: string) => {
    setStep({ kind: "fetching" });
    void request(target);
  };

  // Links, files, and updates fetch straight away; the first step is already "fetching".
  useEffect(() => {
    if (start.kind !== "ref" || start.ref) {
      void request(start.kind === "ref" ? start.ref : "");
    }
  }, [start, request]);

  // A review the user walks away from is deleted, download and all.
  const close = () => {
    closed.current = true;
    if (reviewId.current) {
      void client.discard(reviewId.current);
    }
    void client.cancelSignIn();
    onClose();
  };

  const install = async (review: Review) => {
    setStep({ kind: "installing", review });
    reviewId.current = null;
    onDone(await client.install(review.id).catch((err: unknown) => failedOutcome(err)));
  };

  const update = start.kind === "update" || (step.kind === "review" && step.review.update);
  const from = start.kind === "file" ? "a file" : "GitHub";
  const title = start.kind === "update" ? `Update ${start.name}` : `${update ? "Update" : "Install"} from ${from}`;

  return (
    <Modal title={title} onClose={close} busy={step.kind === "installing"}>
      {step.kind === "enter" && (
        <form
          className="install__enter"
          onSubmit={(event) => {
            event.preventDefault();
            if (ref.trim()) {
              fetchReview(ref.trim());
            }
          }}
        >
          <label htmlFor="github-ref">Repository</label>
          <input
            id="github-ref"
            autoFocus
            spellCheck={false}
            placeholder="owner/repo or a github.com link"
            value={ref}
            onChange={(event) => setRef(event.target.value)}
          />
          <p className="install__hint">
            Cubby installs the latest release, or the default branch if there are none. Add <code>@tag</code> or{" "}
            <code>@branch</code> to choose.
          </p>
          {step.error && <FetchError error={step.error} onSignIn={() => setStep({ kind: "sign-in" })} />}
          <div className="modal__actions">
            <button type="button" className="button" onClick={close}>
              Cancel
            </button>
            <button type="submit" className="button button--primary" disabled={!ref.trim()}>
              Continue
            </button>
          </div>
        </form>
      )}

      {step.kind === "fetching" && (
        <p className="install__busy">{start.kind === "file" ? "Checking the file…" : "Downloading from GitHub…"}</p>
      )}

      {step.kind === "failed" && (
        <>
          <FetchError error={step.error} onSignIn={() => setStep({ kind: "sign-in" })} />
          <div className="modal__actions">
            <button type="button" className="button button--primary" onClick={close}>
              Close
            </button>
          </div>
        </>
      )}

      {step.kind === "up-to-date" && (
        <>
          <p>{start.kind === "update" ? start.name : "This app"} is up to date.</p>
          <div className="modal__actions">
            <button type="button" className="button button--primary" onClick={close}>
              OK
            </button>
          </div>
        </>
      )}

      {(step.kind === "review" || step.kind === "installing") && (
        <>
          <ReviewDetails review={step.review} />
          <div className="modal__actions">
            <span className="install__promise">Nothing runs until you click {step.review.update ? "Update" : "Install"}.</span>
            <button type="button" className="button" onClick={close} disabled={step.kind === "installing"}>
              Cancel
            </button>
            <AcceptButton
              label={step.kind === "installing" ? "Installing…" : step.review.update ? "Update" : "Install"}
              busy={step.kind === "installing"}
              onAccept={() => void install(step.review)}
            />
          </div>
        </>
      )}

      {step.kind === "sign-in" && (
        <SignInPanel
          client={client}
          onSignedIn={(account) => {
            onAccountChange(account);
            fetchReview(ref.trim());
          }}
          onCancel={() => setStep({ kind: "enter" })}
        />
      )}
    </Modal>
  );
}

function prepare(client: LibraryClient, start: InstallStart, target: string) {
  switch (start.kind) {
    case "update":
      return client.prepareUpdate(start.appId);
    case "file":
      return client.prepareFile(start.path);
    case "ref":
      return client.prepareGitHub(target);
  }
}

/** Where a failed fetch goes: back to the repository field, or, for files and updates, an error to close. */
function failure(start: InstallStart, error: FetchFailure): Step {
  return start.kind === "ref" ? { kind: "enter", error } : { kind: "failed", error };
}

function failedOutcome(err: unknown): AddAppOutcome {
  return { kind: "failed", message: errorMessage(err), diagnostics: [] };
}

function FetchError({ error, onSignIn }: { error: FetchFailure; onSignIn: () => void }) {
  return (
    <div className="install__error" role="alert">
      <p>{sentence(error.message)}</p>
      <DiagnosticList diagnostics={error.diagnostics} />
      {error.needsSignIn && (
        <button type="button" className="button button--primary" onClick={onSignIn}>
          Sign in to GitHub
        </button>
      )}
    </div>
  );
}

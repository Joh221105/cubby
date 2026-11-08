import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { LibraryClient } from "../library/client";
import type { AddAppOutcome, Diagnostic, GitHubAccount, Review, SignInCode } from "../library/types";
import { errorMessage } from "../library/useLibrary";
import { networkLabels } from "../library/view";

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

  // request asks GitHub for a review and shows the answer. The caller sets
  // the "fetching" step first.
  const request = useCallback(
    (target: string) =>
      prepare(client, start, target).then(
        (outcome) => {
          if (outcome.kind === "review") {
            reviewId.current = outcome.review.id;
          }
          setStep(outcome.kind === "failed" ? failure(start, outcome) : outcome);
        },
        (err: unknown) => setStep(failure(start, { message: errorMessage(err), diagnostics: [], needsSignIn: false })),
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
    <Modal title={title} onClose={close}>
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
            <button type="button" className="button button--primary" autoFocus onClick={close}>
              Close
            </button>
          </div>
        </>
      )}

      {step.kind === "up-to-date" && (
        <>
          <p>{start.kind === "update" ? start.name : "This app"} is up to date.</p>
          <div className="modal__actions">
            <button type="button" className="button button--primary" autoFocus onClick={close}>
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
            <button
              type="button"
              className="button button--primary"
              autoFocus
              disabled={step.kind === "installing"}
              onClick={() => void install(step.review)}
            >
              {step.kind === "installing" ? "Installing…" : step.review.update ? "Update" : "Install"}
            </button>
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
      {error.diagnostics.length > 0 && (
        <ul className="notice__diagnostics">
          {error.diagnostics.map((d, i) => (
            <li key={i} className={`diagnostic diagnostic--${d.severity}`}>
              <span className="diagnostic__where">{d.line > 0 ? `cubby.toml line ${d.line}` : "cubby.toml"}</span>
              <span>{d.message}</span>
              {d.fix && <span className="diagnostic__fix">Fix: {d.fix}</span>}
            </li>
          ))}
        </ul>
      )}
      {error.needsSignIn && (
        <button type="button" className="button button--primary" onClick={onSignIn}>
          Sign in to GitHub
        </button>
      )}
    </div>
  );
}

/** Who publishes the app and everything it will run, in order. */
function ReviewDetails({ review }: { review: Review }) {
  return (
    <div className="review">
      <header className="review__head">
        <div>
          <h3>
            {review.name} <span className="review__version">{review.version}</span>
          </h3>
          {review.summary && <p>{review.summary}</p>}
        </div>
        {review.update && review.fromVersion && <span className="review__from">from {review.fromVersion}</span>}
      </header>

      {review.changes.length > 0 && (
        <section className="review__changes" aria-label="What changes">
          <h4>What changes</h4>
          <ul>
            {review.changes.map((change) => (
              <li key={change}>{change}</li>
            ))}
          </ul>
        </section>
      )}

      <dl className="review__facts">
        {review.source === "file" ? (
          <>
            <dt>File</dt>
            <dd>{review.file}</dd>
            <dt>Publisher</dt>
            <dd>
              <span className="unsigned">Unknown</span>
              <span className="details__sub">
                .cubby files aren't signed, so Cubby can't tell who made this one. Only install files from people you trust.
              </span>
            </dd>
          </>
        ) : (
          <>
            <dt>Publisher</dt>
            <dd>
              {review.publisher} <span className="details__sub">verified by GitHub as the repository owner</span>
            </dd>
            <dt>Repository</dt>
            <dd>
              github.com/{review.repo} <VisibilityBadge isPrivate={review.private} />
              <span className="details__sub">
                {review.ref} · commit {review.commit.slice(0, 7)}
              </span>
            </dd>
          </>
        )}
        <dt>Runtime</dt>
        <dd>{review.runtime}</dd>
        <dt>Network</dt>
        <dd>{networkLabels[review.network]}</dd>
      </dl>

      <section aria-label="Commands">
        <h4>Runs on setup</h4>
        {review.setup.length > 0 ? (
          <ol className="review__commands">
            {review.setup.map((step) => (
              <li key={step}>
                <code>{step}</code>
              </li>
            ))}
          </ol>
        ) : (
          <p className="review__none">Nothing; there's no setup step.</p>
        )}
        <h4>Runs on launch</h4>
        <code className="review__command">{review.launch}</code>
        {review.env.length > 0 && (
          <>
            <h4>Environment</h4>
            <ul className="review__commands">
              {review.env.map((v) => (
                <li key={v}>
                  <code>{v}</code>
                </li>
              ))}
            </ul>
          </>
        )}
      </section>

      {review.warnings.length > 0 && (
        <ul className="notice__diagnostics">
          {review.warnings.map((d, i) => (
            <li key={i} className="diagnostic diagnostic--warning">
              <span className="diagnostic__where">cubby.toml line {d.line}</span>
              <span>{d.message}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function VisibilityBadge({ isPrivate }: { isPrivate: boolean }) {
  return (
    <span className={`visibility ${isPrivate ? "visibility--private" : ""}`}>
      {isPrivate ? (
        <>
          <LockIcon /> Private
        </>
      ) : (
        "Public"
      )}
    </span>
  );
}

export function LockIcon() {
  return (
    <svg className="lock-icon" viewBox="0 0 16 16" aria-hidden="true">
      <path d="M4.5 7V5a3.5 3.5 0 0 1 7 0v2h.5a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1zm1.5 0h4V5a2 2 0 0 0-4 0z" />
    </svg>
  );
}

/** GitHub's device sign-in: show a code, the user enters it on github.com. */
export function SignInPanel({
  client,
  onSignedIn,
  onCancel,
}: {
  client: LibraryClient;
  onSignedIn: (account: GitHubAccount) => void;
  onCancel: () => void;
}) {
  const [code, setCode] = useState<SignInCode | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let active = true;
    client
      .startSignIn()
      .then(async (c) => {
        if (!active) {
          return;
        }
        setCode(c);
        const account = await client.finishSignIn();
        if (active) {
          onSignedIn(account);
        }
      })
      .catch((err: unknown) => active && setError(errorMessage(err)));
    return () => {
      active = false;
      void client.cancelSignIn();
    };
    // Sign in once per panel; onSignedIn changing must not restart it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client]);

  const openGitHub = async () => {
    if (!code) {
      return;
    }
    await client.copyText(code.userCode).catch(() => undefined); // copying is a convenience
    setCopied(true);
    await client.openExternal(code.verificationUri);
  };

  return (
    <div className="signin">
      {error ? (
        <p className="install__error" role="alert">
          {sentence(error)}
        </p>
      ) : code ? (
        <>
          <p>Enter this code on GitHub to sign in. Cubby never sees your password.</p>
          <output className="signin__code" aria-label="Sign-in code">
            {code.userCode}
          </output>
          <button type="button" className="button button--primary" onClick={() => void openGitHub()}>
            {copied ? "Code copied, open GitHub again" : "Copy code and open GitHub"}
          </button>
          <p className="install__busy">Waiting for you to approve Cubby on GitHub…</p>
          <p className="install__hint">
            Cubby can only read repositories where its GitHub App is installed, and only while you can see them too.
          </p>
        </>
      ) : (
        <p className="install__busy">Asking GitHub for a code…</p>
      )}
      <div className="modal__actions">
        <button
          type="button"
          className="button"
          onClick={() => {
            void client.cancelSignIn();
            onCancel();
          }}
        >
          {error ? "Back" : "Cancel"}
        </button>
      </div>
    </div>
  );
}

/** A centered dialog over the window. Escape or a click outside closes it. */
export function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  return (
    <div className="modal__backdrop" onMouseDown={onClose}>
      <div className="modal" role="dialog" aria-modal="true" aria-label={title} onMouseDown={(e) => e.stopPropagation()}>
        <h2 className="modal__title">{title}</h2>
        {children}
      </div>
    </div>
  );
}

/** Go error text, as a sentence. */
function sentence(text: string): string {
  const s = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(s) ? s : `${s}.`;
}

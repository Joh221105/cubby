import { useEffect, useState } from "react";
import type { LibraryClient } from "../library/client";
import type { GitHubAccount, SignInCode } from "../library/types";
import { errorMessage } from "../library/useLibrary";
import { sentence } from "../library/view";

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

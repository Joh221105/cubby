import { useEffect, useState } from "react";
import type { ExportOutcome, LibraryApp } from "../library/types";
import { formatSize } from "../library/view";
import type { AppPageActions } from "./AppPage";
import { VisibilityBadge } from "./badges";

/**
 * Ways to share the app: links for a GitHub app, with what a private
 * repository's recipients need, and a .cubby file for anyone.
 */
export function SharePanel({ app, actions, onClose }: { app: LibraryApp; actions: AppPageActions; onClose: () => void }) {
  const github = app.source.github;
  const [copied, setCopied] = useState<string | null>(null);
  const [exported, setExported] = useState<ExportOutcome | "exporting" | null>(null);
  const copy = (text: string) =>
    void actions
      .onCopy(text)
      .then(() => setCopied(text))
      .catch(() => setCopied(null));
  const exportFile = () => {
    setExported("exporting");
    void actions.onExport(app).then(setExported);
  };

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  return (
    <div className="share__panel" role="dialog" aria-label={`Share ${app.name}`}>
      <h3>
        Share {app.name} {github && <VisibilityBadge isPrivate={github.private} />}
      </h3>
      {github && [
        { label: "Cubby link", hint: "Opens the install review in Cubby", value: github.shareLink },
        { label: "GitHub", hint: "For anyone without Cubby yet", value: github.url },
      ].map((link) => (
        <div key={link.label} className="share__link">
          <span className="share__label">
            {link.label}
            <span>{link.hint}</span>
          </span>
          <code>{link.value}</code>
          <button type="button" className="button" onClick={() => copy(link.value)}>
            {copied === link.value ? "Copied" : "Copy"}
          </button>
        </div>
      ))}
      {github?.private && (
        <p className="share__note">
          Only people you invite can install it. On GitHub, add them as collaborators on {github.repo}, and make sure the
          Cubby GitHub App is installed on the repository. They'll sign in to GitHub in Cubby to install.
        </p>
      )}
      <div className="share__file">
        <span className="share__label">
          As a file
          <span>A .cubby file anyone with Cubby can open, no GitHub needed</span>
        </span>
        <p>
          Version {app.version}, without its data. Send it any way you like; once sent, it can't be taken back.
        </p>
        <button type="button" className="button" disabled={exported === "exporting"} onClick={exportFile}>
          {exported === "exporting" ? "Exporting…" : "Export .cubby file…"}
        </button>
        {exported && exported !== "exporting" && exported.kind === "exported" && (
          <p className="share__saved">
            Saved {exported.path.split(/[\\/]/).at(-1)} ({formatSize(exported.size)}).{" "}
            <button type="button" className="link-button link-button--inline" onClick={() => actions.onShowFile(exported.path)}>
              Show in folder
            </button>
            {exported.large && (
              <span className="share__warning">
                That's large for an app: it may include build output or dependencies. List them under [package].exclude
                in cubby.toml.
              </span>
            )}
          </p>
        )}
        {exported && exported !== "exporting" && exported.kind === "failed" && (
          <p className="share__warning">{exported.message}</p>
        )}
      </div>
    </div>
  );
}

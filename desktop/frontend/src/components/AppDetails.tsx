import { useState } from "react";
import type { LibraryApp, Network } from "../library/types";
import { networkLabels, runtimeLabels } from "../library/view";
import type { AppPageActions } from "./AppPage";
import { LockIcon } from "./badges";
import { CheckIcon, CopyIcon, ExternalIcon } from "./icons";

export const sourceLabels = { folder: "Local folder", github: "GitHub", file: ".cubby file" } as const;

/** How the app uses the network, in a word or two next to its runtime. */
const networkShort: Record<Network, string> = {
  "": "",
  none: "Offline",
  optional: "Works offline",
  required: "Needs internet",
};

/** The few facts most people want: version, where it's from, what it runs on, and when it was added. */
export function AtAGlance({ app, actions }: { app: LibraryApp; actions: AppPageActions }) {
  const github = app.source.github;
  const network = networkShort[app.network];
  return (
    <section className="card" aria-labelledby="glance-title">
      <h2 id="glance-title">At a glance</h2>
      <dl className="glance">
        <div>
          <dt>Version</dt>
          <dd className="mono">
            {app.version}
            {github && <span className="mono-badge">{github.commit.slice(0, 7)}</span>}
          </dd>
        </div>
        <div>
          <dt>Source</dt>
          <dd>
            {github ? (
              <button type="button" className="link-button link-button--inline" onClick={() => actions.onOpenExternal(github.url)}>
                GitHub {github.private && <LockIcon />} <ExternalIcon />
              </button>
            ) : (
              sourceLabels[app.source.kind]
            )}
          </dd>
        </div>
        <div>
          <dt>Runtime</dt>
          <dd>
            {runtimeLabels[app.runtime]}
            {network && ` · ${network}`}
          </dd>
        </div>
        <div>
          <dt>Added</dt>
          <dd>{new Date(app.addedAt).toLocaleDateString(undefined, { dateStyle: "medium" })}</dd>
        </div>
      </dl>
    </section>
  );
}

/** Where the app came from, in full, for the Developer & Setup tab. */
export function SourcePanel({ app, actions }: { app: LibraryApp; actions: AppPageActions }) {
  const github = app.source.github;
  return (
    <section className="card" aria-labelledby="source-title">
      <h2 id="source-title">Source</h2>
      <dl className="details">
        <dt>App ID</dt>
        <dd className="mono">{app.id}</dd>
        <dt>From</dt>
        <dd>
          {sourceLabels[app.source.kind]}
          {github?.private && " (private)"}
        </dd>
        {github ? (
          <>
            <dt>Repository</dt>
            <dd>
              <button type="button" className="link-button link-button--inline" onClick={() => actions.onOpenExternal(github.url)}>
                {github.repo}
              </button>
            </dd>
            <dt>Follows</dt>
            <dd>{github.ref || "The latest release"}</dd>
            <dt>Commit</dt>
            <dd className="mono">{github.commit.slice(0, 12)}</dd>
          </>
        ) : (
          <>
            <dt>{app.source.kind === "folder" ? "Folder" : "File"}</dt>
            <dd className="mono">{app.source.label}</dd>
          </>
        )}
        {app.repo && !github && (
          <>
            <dt>Project page</dt>
            <dd>
              <button type="button" className="link-button link-button--inline" onClick={() => actions.onOpenExternal(app.repo ?? "")}>
                {app.repo.replace(/^https:\/\//, "")}
              </button>
            </dd>
          </>
        )}
        <dt>Network</dt>
        <dd>{networkLabels[app.network]}</dd>
      </dl>
    </section>
  );
}

/** The cubby commands for this app, ready to copy into a terminal. */
export function TerminalPanel({ app, actions }: { app: LibraryApp; actions: AppPageActions }) {
  const [copied, setCopied] = useState(false);
  const lines: [string, string][] = [
    [`cubby versions ${app.id}`, "list installed versions"],
    [`cubby update ${app.id}`, app.source.kind === "folder" ? "update from its folder" : "update, after a review"],
    [`cubby rollback ${app.id}`, "go back a version"],
    [`cubby export ${app.id}`, "write a .cubby file to share"],
    [`cubby uninstall ${app.id}`, "keeps its data"],
  ];
  const width = Math.max(...lines.map(([command]) => command.length)) + 2;
  const copy = () =>
    void actions
      .onCopy(lines.map(([command]) => command).join("\n"))
      .then(() => setCopied(true))
      .catch(() => setCopied(false));
  return (
    <section className="card" aria-labelledby="terminal-title">
      <div className="card__head">
        <div>
          <h2 id="terminal-title">From a terminal</h2>
          <p className="card__note">Everything here can also be done with the cubby command.</p>
        </div>
        <button type="button" className="chip-button" onClick={copy}>
          {copied ? <CheckIcon /> : <CopyIcon />}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <pre className="terminal">
        <code>
          {lines.map(([command, note]) => (
            <span key={command}>
              {command.padEnd(width)}
              <span className="terminal__note"># {note}</span>
              {"\n"}
            </span>
          ))}
        </code>
      </pre>
    </section>
  );
}

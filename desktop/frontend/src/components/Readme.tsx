import { useEffect, useState } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { folderOf, isWebLink, localImage } from "../library/links";
import type { LibraryApp } from "../library/types";

type ReadmeState = { kind: "loading" } | { kind: "ready"; text: string } | { kind: "failed"; message: string };

/**
 * An app's README, rendered as Markdown. A shared app's README is untrusted,
 * so raw HTML in it isn't rendered (react-markdown's default), only images
 * shipped inside the app load, and web links open in the browser instead of
 * replacing Cubby's window.
 */
export function Readme({
  app,
  load,
  onOpenExternal,
}: {
  app: LibraryApp;
  load: (id: string) => Promise<string>;
  onOpenExternal: (url: string) => void;
}) {
  const [state, setState] = useState<ReadmeState>({ kind: "loading" });

  useEffect(() => {
    let active = true;
    load(app.id)
      .then((text) => active && setState({ kind: "ready", text }))
      .catch((err: unknown) => active && setState({ kind: "failed", message: String(err) }));
    return () => {
      active = false;
    };
  }, [app.id, app.version, load]);

  if (state.kind === "loading") {
    return <p className="readme__note">Loading the README…</p>;
  }
  if (state.kind === "failed") {
    return <p className="readme__note">Couldn't read the README: {state.message}</p>;
  }
  const base = folderOf(app.readmePath ?? "");
  return (
    <div className="readme">
      <Markdown
        remarkPlugins={[remarkGfm]}
        components={{
          a: ({ href, children }) => (
            <a
              href={href}
              onClick={(event) => {
                event.preventDefault();
                if (href && isWebLink(href)) {
                  onOpenExternal(href);
                }
              }}
            >
              {children}
            </a>
          ),
          img: ({ src, alt }) => {
            const local = typeof src === "string" ? localImage(app.id, base, src) : undefined;
            return local ? (
              <img src={local} alt={alt ?? ""} loading="lazy" />
            ) : (
              <span className="readme__blocked" title="Images from the web aren't loaded">
                [image{alt ? `: ${alt}` : ""}]
              </span>
            );
          },
        }}
      >
        {state.text}
      </Markdown>
    </div>
  );
}

import { useEffect, useMemo, useRef, useState } from "react";
import { AppPage } from "./components/AppPage";
import { Home } from "./components/Home";
import { Sidebar } from "./components/Sidebar";
import { loadLibrary } from "./library/load";
import type { Library, LibraryApp } from "./library/types";
import { pressPlay, sidebarGroups } from "./library/view";
import { useNow } from "./useNow";

type LoadState =
  | { kind: "loading" }
  | { kind: "ready"; library: Library }
  | { kind: "failed"; message: string };

/**
 * The library window, laid out like a game launcher: apps grouped in a
 * sidebar on the left, and the library home or one app's page on the right.
 */
export default function App() {
  const [state, setState] = useState<LoadState>({ kind: "loading" });
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const now = useNow();
  const main = useRef<HTMLElement>(null);

  // Each view starts at the top, like switching pages.
  useEffect(() => {
    main.current?.scrollTo({ top: 0 });
  }, [selectedId]);

  useEffect(() => {
    let active = true;
    loadLibrary()
      .then((library) => active && setState({ kind: "ready", library }))
      .catch((err: unknown) => active && setState({ kind: "failed", message: String(err) }));
    return () => {
      active = false;
    };
  }, []);

  const apps = useMemo(() => (state.kind === "ready" ? state.library.apps : []), [state]);
  const groups = useMemo(() => sidebarGroups(apps, query), [apps, query]);
  const selected = apps.find((app) => app.id === selectedId);

  const play = (target: LibraryApp) =>
    setState((current) => {
      if (current.kind !== "ready") {
        return current;
      }
      const now = Date.now();
      const updated = current.library.apps.map((app) => (app.id === target.id ? pressPlay(app, now) : app));
      return { kind: "ready", library: { ...current.library, apps: updated } };
    });

  const open = (app: LibraryApp) => setSelectedId(app.id);

  return (
    <div className="app">
      <Sidebar
        groups={groups}
        total={apps.length}
        selectedId={selected ? selected.id : null}
        query={query}
        onQueryChange={setQuery}
        onSelect={setSelectedId}
        onHome={() => setSelectedId(null)}
      />

      <main className="main" ref={main}>
        <div className="main__drag" aria-hidden="true" />
        {state.kind === "ready" &&
          (selected ? (
            <AppPage key={selected.id} app={selected} now={now} onPlay={play} />
          ) : (
            <Home apps={apps} onOpen={open} onPlay={play} />
          ))}
      </main>

      <footer className="statusbar">
        <StatusLine state={state} />
      </footer>
    </div>
  );
}

function StatusLine({ state }: { state: LoadState }) {
  switch (state.kind) {
    case "loading":
      return <span>Opening library…</span>;
    case "failed":
      return <span className="statusbar__error">Couldn't open the library: {state.message}</span>;
    case "ready": {
      const { library } = state;
      const running = library.apps.filter((app) => app.status === "running").length;
      return (
        <>
          <span title={library.location}>
            {library.sample ? "Sample library (browser preview)" : `Library at ${library.location}`}
          </span>
          <span>{running > 0 ? `${running} running` : `${library.apps.length} apps`}</span>
        </>
      );
    }
  }
}

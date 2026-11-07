import { useEffect, useMemo, useRef, useState } from "react";
import { AppPage } from "./components/AppPage";
import { Home } from "./components/Home";
import { NoticeBanner, type Notice } from "./components/NoticeBanner";
import { Sidebar } from "./components/Sidebar";
import type { LibraryApp } from "./library/types";
import { errorMessage, useLibrary, type LoadState } from "./library/useLibrary";
import { sidebarGroups } from "./library/view";
import { useNow } from "./useNow";

/**
 * The library window, laid out like a game launcher: apps grouped in a
 * sidebar on the left, and the library home or one app's page on the right.
 */
export default function App() {
  const { client, state } = useLibrary();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [notice, setNotice] = useState<Notice | null>(null);
  const now = useNow();
  const main = useRef<HTMLElement>(null);

  // Each view starts at the top, like switching pages.
  useEffect(() => {
    main.current?.scrollTo({ top: 0 });
  }, [selectedId]);

  const apps = useMemo(() => (state.kind === "ready" ? state.library.apps : []), [state]);
  const groups = useMemo(() => sidebarGroups(apps, query), [apps, query]);
  const selected = apps.find((app) => app.id === selectedId);

  const play = async (app: LibraryApp) => {
    if (!client) {
      return;
    }
    const [action, run] =
      app.status === "running"
        ? ["stop", () => client.stop(app.id)]
        : app.status === "setup-failed"
          ? ["set up", () => client.retrySetup(app.id)]
          : ["launch", () => client.launch(app.id)];
    try {
      await run();
    } catch (err) {
      setNotice({ kind: "error", title: `Couldn't ${action} ${app.name}`, message: errorMessage(err) });
    }
  };

  const openLog = async (app: LibraryApp) => {
    try {
      await client?.openLog(app.id);
    } catch (err) {
      setNotice({ kind: "error", title: `Couldn't open ${app.name}'s log`, message: errorMessage(err) });
    }
  };

  const addApp = async () => {
    if (!client) {
      return;
    }
    try {
      const outcome = await client.addApp();
      switch (outcome.kind) {
        case "canceled":
          return;
        case "failed":
          setNotice({ kind: "error", title: "Couldn't add the app", message: outcome.message, diagnostics: outcome.diagnostics });
          return;
        case "added":
          setSelectedId(outcome.app.id);
          setNotice(
            outcome.unchanged
              ? { kind: "info", message: `${outcome.app.name} ${outcome.app.version} is already in your library.` }
              : null,
          );
      }
    } catch (err) {
      setNotice({ kind: "error", title: "Couldn't add the app", message: errorMessage(err) });
    }
  };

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
        onAddApp={addApp}
      />

      <main className="main" ref={main}>
        <div className="main__drag" aria-hidden="true" />
        {notice && <NoticeBanner notice={notice} onDismiss={() => setNotice(null)} />}
        {state.kind === "ready" &&
          (selected ? (
            <AppPage key={selected.id} app={selected} now={now} onPlay={play} onOpenLog={openLog} />
          ) : (
            <Home apps={apps} onOpen={(app) => setSelectedId(app.id)} onPlay={play} onAddApp={addApp} />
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
          <span>{running > 0 ? `${running} running` : plural(library.apps.length, "app")}</span>
        </>
      );
    }
  }
}

function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

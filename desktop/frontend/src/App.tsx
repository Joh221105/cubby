import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppPage, type AppPageActions } from "./components/AppPage";
import { CommandPalette } from "./components/CommandPalette";
import { Home } from "./components/Home";
import { NoticeBanner, type Notice } from "./components/NoticeBanner";
import { Sidebar } from "./components/Sidebar";
import type { AddAppOutcome, LibraryApp } from "./library/types";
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
  const [paletteOpen, setPaletteOpen] = useState(false);
  const now = useNow();
  const main = useRef<HTMLElement>(null);

  // Each view starts at the top, like switching pages.
  useEffect(() => {
    main.current?.scrollTo({ top: 0 });
  }, [selectedId]);

  // ⌘K on macOS, Ctrl+K on Windows.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setPaletteOpen((open) => !open);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  const library = state.kind === "ready" ? state.library : undefined;
  const apps = useMemo(() => library?.apps ?? [], [library]);
  const collections = useMemo(() => library?.collections ?? [], [library]);
  const groups = useMemo(() => sidebarGroups(apps, collections, query, now), [apps, collections, query, now]);
  const selected = apps.find((app) => app.id === selectedId);

  /** Runs a library action, showing a notice if it fails. */
  const attempt = useCallback(async (failure: string, action: () => Promise<void>) => {
    try {
      await action();
    } catch (err) {
      setNotice({ kind: "error", title: failure, message: errorMessage(err) });
    }
  }, []);

  const showOutcome = useCallback((outcome: AddAppOutcome) => {
    switch (outcome.kind) {
      case "canceled":
        return;
      case "failed":
        setNotice({ kind: "error", title: "Couldn't add the app", message: outcome.message, diagnostics: outcome.diagnostics });
        return;
      case "added":
        setSelectedId(outcome.app.id);
        setNotice(
          outcome.unchanged ? { kind: "info", message: `${outcome.app.name} ${outcome.app.version} is already in your library.` } : null,
        );
    }
  }, []);

  // Folders dropped on the window are imported by the Go side.
  useEffect(() => client?.onDropImport(showOutcome), [client, showOutcome]);

  const play = (app: LibraryApp) => {
    if (!client) {
      return;
    }
    if (app.status === "running") {
      void attempt(`Couldn't stop ${app.name}`, () => client.stop(app.id));
    } else if (app.status === "setup-failed") {
      void attempt(`Couldn't set up ${app.name}`, () => client.retrySetup(app.id));
    } else {
      void attempt(`Couldn't launch ${app.name}`, () => client.launch(app.id));
    }
  };

  const addApp = async () => {
    if (!client) {
      return;
    }
    try {
      showOutcome(await client.addApp());
    } catch (err) {
      setNotice({ kind: "error", title: "Couldn't add the app", message: errorMessage(err) });
    }
  };

  const pageActions: AppPageActions | undefined = client ? {
    onPlay: play,
    onOpenLog: (app) => void attempt(`Couldn't open ${app.name}'s log`, () => client.openLog(app.id)),
    onOpenSetupLog: (app) => void attempt(`Couldn't open ${app.name}'s setup log`, () => client.openSetupLog(app.id)),
    onToggleFavorite: (app) => void attempt("Couldn't change favorites", () => client.setFavorite(app.id, !app.favorite)),
    onAddToCollection: (app, name) => void attempt(`Couldn't add ${app.name} to ${name}`, () => client.addToCollection(app.id, name)),
    onRemoveFromCollection: (app, id) =>
      void attempt(`Couldn't change ${app.name}'s collections`, () => client.removeFromCollection(app.id, id)),
    onOpenExternal: (url) => void attempt("Couldn't open the link", () => client.openExternal(url)),
    loadReadme: client.readme,
  } : undefined;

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
        onRenameCollection={(id, name) => client && void attempt("Couldn't rename the collection", () => client.renameCollection(id, name))}
        onDeleteCollection={(id) => client && void attempt("Couldn't delete the collection", () => client.deleteCollection(id))}
      />

      {/* Wails delivers folders dropped on this element to the Go side. */}
      <main className="main" ref={main} data-file-drop-target>
        <div className="main__drag" aria-hidden="true" />
        {notice && <NoticeBanner notice={notice} onDismiss={() => setNotice(null)} />}
        {library &&
          (selected && pageActions ? (
            <AppPage key={selected.id} app={selected} collections={collections} now={now} actions={pageActions} />
          ) : (
            <Home apps={apps} onOpen={(app) => setSelectedId(app.id)} onPlay={play} onAddApp={addApp} />
          ))}
        <div className="drop-hint" aria-hidden="true">
          Drop an app folder to add it
        </div>
      </main>

      <footer className="statusbar">
        <StatusLine state={state} />
        <span className="statusbar__hint">
          <kbd>⌘K</kbd> find an app
        </span>
      </footer>

      {paletteOpen && (
        <CommandPalette
          apps={apps}
          onLaunch={play}
          onOpen={(app) => setSelectedId(app.id)}
          onClose={() => setPaletteOpen(false)}
        />
      )}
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
        <span title={library.location}>
          {library.sample ? "Sample library (browser preview)" : `Library at ${library.location}`} ·{" "}
          {running > 0 ? `${running} running` : plural(library.apps.length, "app")}
        </span>
      );
    }
  }
}

function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

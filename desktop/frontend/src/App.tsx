import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppPage, type AppPageActions } from "./components/AppPage";
import { CommandPalette } from "./components/CommandPalette";
import { FreeUpSpaceDialog } from "./components/FreeUpSpaceDialog";
import { Home } from "./components/Home";
import { InstallDialog, type InstallStart } from "./components/InstallDialog";
import { Modal } from "./components/Modal";
import { Lightbox } from "./components/Lightbox";
import { NoticeBanner, type Notice } from "./components/NoticeBanner";
import { SelfUpdateDialog } from "./components/SelfUpdateDialog";
import { Sidebar } from "./components/Sidebar";
import { SignInPanel } from "./components/SignInPanel";
import { UninstallDialog } from "./components/UninstallDialog";
import type { AddAppOutcome, GitHubAccount, LibraryApp, SelfUpdateStatus, Uninstalled } from "./library/types";
import { errorMessage, useLibrary, type LoadState } from "./library/useLibrary";
import { addedMessage, plural, sidebarGroups, uninstalledMessage, uninstallWarning, usedMessage } from "./library/view";
import { useNow } from "./useNow";

/**
 * The library window, laid out like a game launcher: apps grouped in a
 * sidebar on the left, and the library home or one app's page on the right.
 */
export default function App() {
  const { client, state } = useLibrary();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [account, setAccount] = useState<GitHubAccount | null>(null);
  // Installs to review, oldest first. A link can be opened at any time, so
  // one waits for whatever dialog is open to close.
  const [installs, setInstalls] = useState<{ key: string; start: InstallStart }[]>([]);
  const [signingIn, setSigningIn] = useState(false);
  const [uninstalling, setUninstalling] = useState<LibraryApp | null>(null);
  const [freeingSpace, setFreeingSpace] = useState(false);
  const [selfUpdate, setSelfUpdate] = useState<SelfUpdateStatus | null>(null);
  // The collection the sidebar's list is narrowed to.
  const [collectionFilter, setCollectionFilter] = useState<string | null>(null);
  const [updatingSelf, setUpdatingSelf] = useState(false);
  const [viewing, setViewing] = useState<{ urls: string[]; index: number } | null>(null);
  const otherDialog = Boolean(uninstalling ?? viewing) || signingIn || freeingSpace || updatingSelf || paletteOpen;
  const install = otherDialog ? undefined : installs[0];
  const dialogOpen = otherDialog || Boolean(install);
  const now = useNow();
  const main = useRef<HTMLElement>(null);

  // Each view starts at the top, like switching pages.
  useEffect(() => {
    main.current?.scrollTo({ top: 0 });
  }, [selectedId]);

  // ⌘K on macOS, Ctrl+K on Windows. A dialog comes first.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setPaletteOpen((open) => !open && !dialogOpen); // closes it if it's the one that's open
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [dialogOpen]);

  const library = state.kind === "ready" ? state.library : undefined;
  const apps = useMemo(() => library?.apps ?? [], [library]);
  const collections = useMemo(() => library?.collections ?? [], [library]);
  const sidebarCollections = useMemo(() => {
    const counts = new Map<string, number>();
    for (const app of apps) {
      for (const name of app.collections) {
        counts.set(name, (counts.get(name) ?? 0) + 1);
      }
    }
    return collections.filter((c) => counts.has(c.name)).map((c) => ({ name: c.name, count: counts.get(c.name) ?? 0 }));
  }, [apps, collections]);
  // A collection that empties stops narrowing the list.
  const filter = collectionFilter && sidebarCollections.some((c) => c.name === collectionFilter) ? collectionFilter : null;
  const groups = useMemo(
    () => sidebarGroups(filter ? apps.filter((app) => app.collections.includes(filter)) : apps),
    [apps, filter],
  );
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
      case "added": {
        const message = addedMessage(outcome.app, outcome.unchanged);
        setSelectedId(outcome.app.id);
        setNotice(message ? { kind: "info", message } : null);
      }
    }
  }, []);

  // Folders dropped on the window are imported by the Go side.
  useEffect(() => client?.onDropImport(showOutcome), [client, showOutcome]);

  useEffect(() => {
    void client?.account().then(setAccount).catch(() => undefined); // the sidebar just won't show the account
  }, [client]);

  // A newer Cubby, found at startup or by a later check. An event can beat
  // the first status back, so the status never undoes what an event said.
  useEffect(() => {
    let heard = false;
    void client
      ?.selfUpdate()
      .then((status) => setSelfUpdate((current) => (heard && current ? { ...status, available: current.available } : status)))
      .catch(() => undefined); // there's just no update offer
    return client?.onSelfUpdate((available) => {
      heard = true;
      setSelfUpdate((status) => ({ enabled: true, version: status?.version ?? "", blocked: status?.blocked ?? "", available }));
      if (!available) {
        setUpdatingSelf(false);
      }
    });
  }, [client]);

  const queueInstall = useCallback((start: InstallStart) => {
    setInstalls((queue) => [...queue, { key: crypto.randomUUID(), start }]);
  }, []);

  // cubby:// links and .cubby files, including one Cubby was opened with.
  useEffect(
    () =>
      client?.onOpen((r) => queueInstall(r.kind === "file" ? { kind: "file", path: r.target } : { kind: "ref", ref: r.target })),
    [client, queueInstall],
  );

  const closeInstall = (key: string) => setInstalls((queue) => queue.filter((i) => i.key !== key));

  const openAppFile = () =>
    client &&
    void attempt("Couldn't open the file", async () => {
      const path = await client.chooseAppFile();
      if (path) {
        queueInstall({ kind: "file", path });
      }
    });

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

  const signOut = () =>
    client &&
    void attempt("Couldn't sign out", async () => {
      await client.signOut();
      setAccount(await client.account());
    });

  const uninstalled = (id: string, result: Uninstalled) => {
    setUninstalling(null);
    setSelectedId((selected) => (selected === id ? null : selected));
    setNotice(
      result.warning
        ? { kind: "error", title: `Uninstalled ${result.name}`, message: uninstallWarning(result) }
        : { kind: "info", message: uninstalledMessage(result) },
    );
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
    onViewScreenshot: (app, index) => setViewing({ urls: app.screenshotUrls, index }),
    onReviewUpdate: (app) => queueInstall({ kind: "update", appId: app.id, name: app.name }),
    onCheckForUpdates: () => void attempt("Couldn't check for updates", () => client.checkForUpdates()),
    onCopy: client.copyText,
    onUseVersion: (app, version) =>
      void attempt(`Couldn't switch ${app.name} to ${version.version}`, async () => {
        await client.useVersion(app.id, version.id);
        const message = usedMessage(app, version);
        setNotice(message ? { kind: "info", message } : null);
      }),
    onRetrySetup: (app) => void attempt(`Couldn't set up ${app.name}`, () => client.retrySetup(app.id)),
    onDismissIncoming: (app) => void attempt("Couldn't dismiss the update", () => client.dismissIncoming(app.id)),
    onUninstall: setUninstalling,
    onUpdateFromSource: (app) =>
      void attempt(`Couldn't update ${app.name}`, async () => {
        const outcome = await client.updateFromSource(app.id);
        if (outcome.kind === "added" && outcome.unchanged && !outcome.app.incoming) {
          setNotice({ kind: "info", message: `${app.name} already matches its folder.` });
        } else {
          showOutcome(outcome);
        }
      }),
    onExport: (app) =>
      client.exportApp(app.id).catch((err: unknown) => ({ kind: "failed" as const, message: errorMessage(err) })),
    onShowFile: (path) => void attempt("Couldn't open the folder", () => client.showFile(path)),
    loadReadme: client.readme,
    loadVersions: client.versions,
  } : undefined;

  return (
    <>
      <div className="app" inert={dialogOpen}>
        <Sidebar
          groups={groups}
          appCount={apps.length}
          collections={sidebarCollections}
          filter={filter}
          onFilter={setCollectionFilter}
          onFind={() => setPaletteOpen(true)}
          selectedId={selected ? selected.id : null}
          onSelect={setSelectedId}
          onHome={() => setSelectedId(null)}
          onAddFolder={addApp}
          onAddFromGitHub={() => queueInstall({ kind: "ref", ref: "" })}
          onOpenAppFile={openAppFile}
          account={account}
          onSignIn={() => setSigningIn(true)}
          onSignOut={signOut}
        />

        {/* Wails delivers folders dropped on this element to the Go side. */}
        <main className="main" ref={main} tabIndex={-1} data-file-drop-target>
          <div className="main__drag" aria-hidden="true" />
          {notice && <NoticeBanner notice={notice} onDismiss={() => setNotice(null)} />}
          {library &&
            (selected && pageActions ? (
              <AppPage key={selected.id} app={selected} collections={collections} now={now} actions={pageActions} />
            ) : (
              <Home apps={apps} onOpen={(app) => setSelectedId(app.id)} onPlay={play} onAddApp={addApp}
                onAddFromGitHub={() => queueInstall({ kind: "ref", ref: "" })} />
            ))}
          <div className="drop-hint" aria-hidden="true">
            Drop an app folder to add it
          </div>
        </main>

        <footer className="statusbar">
          <StatusLine state={state} />
          {client && library && (
            <button type="button" className="statusbar__button" onClick={() => setFreeingSpace(true)}>
              Free up space…
            </button>
          )}
          {selfUpdate?.available && (
            <button type="button" className="statusbar__button statusbar__update" onClick={() => setUpdatingSelf(true)}>
              Update to Cubby {selfUpdate.available.version}…
            </button>
          )}
        </footer>
      </div>

      {client && install && (
        <InstallDialog
          key={install.key}
          client={client}
          start={install.start}
          onAccountChange={setAccount}
          onDone={(outcome) => {
            closeInstall(install.key);
            showOutcome(outcome);
          }}
          onClose={() => closeInstall(install.key)}
        />
      )}

      {viewing && <Lightbox urls={viewing.urls} start={viewing.index} onClose={() => setViewing(null)} />}

      {client && signingIn && (
        <Modal title="Sign in to GitHub" onClose={() => setSigningIn(false)}>
          <SignInPanel
            client={client}
            onSignedIn={(a) => {
              setAccount(a);
              setSigningIn(false);
            }}
            onCancel={() => setSigningIn(false)}
          />
        </Modal>
      )}

      {client && uninstalling && (
        <UninstallDialog
          app={uninstalling}
          uninstall={client.uninstall}
          onDone={(result) => uninstalled(uninstalling.id, result)}
          onClose={() => setUninstalling(null)}
        />
      )}

      {client && freeingSpace && <FreeUpSpaceDialog client={client} onClose={() => setFreeingSpace(false)} />}

      {client && updatingSelf && selfUpdate?.available && (
        <SelfUpdateDialog
          update={selfUpdate.available}
          current={selfUpdate.version}
          blocked={selfUpdate.blocked}
          running={apps.filter((app) => app.status === "running").length}
          install={client.installSelfUpdate}
          onWhatsNew={() =>
            void client.openExternal(`https://github.com/Joh221105/cubby/releases/tag/v${selfUpdate.available?.version ?? ""}`)
          }
          onClose={() => setUpdatingSelf(false)}
        />
      )}

      {paletteOpen && (
        <CommandPalette
          apps={apps}
          onLaunch={play}
          onOpen={(app) => setSelectedId(app.id)}
          onClose={() => setPaletteOpen(false)}
        />
      )}
    </>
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
      // The full path only on hover: it's long, and rarely what you're after.
      return (
        <span className="statusbar__library" title={library.location}>
          {library.sample ? "Sample library (browser preview) · " : ""}
          {plural(library.apps.length, "app")} installed
          {running > 0 && ` · ${running} running`}
        </span>
      );
    }
  }
}

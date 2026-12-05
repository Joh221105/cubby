import { Browser, Clipboard, Events } from "@wailsio/runtime";
import { GitHubService, LibraryService, SelfUpdateService } from "../../bindings/github.com/Joh221105/cubby/desktop";
import type * as goDesktop from "../../bindings/github.com/Joh221105/cubby/desktop/models";
import type * as goLibrary from "../../bindings/github.com/Joh221105/cubby/internal/library/models";
import type * as goManifest from "../../bindings/github.com/Joh221105/cubby/internal/manifest/models";
import type {
  AddAppOutcome,
  AppSource,
  AppStatus,
  Cleanup,
  CleanupOutcome,
  Diagnostic,
  GitHubAccount,
  SelfUpdate,
  SelfUpdateStatus,
  LastExit,
  Library,
  LibraryApp,
  Network,
  ReviewOutcome,
  AppVersion,
  ExportOutcome,
  OpenRequest,
  ReclaimableKind,
  RuntimeKind,
  SignInCode,
  SourceKind,
  Uninstalled,
} from "./types";

/** Everything the UI can ask of the library. */
export interface LibraryClient {
  load(): Promise<Library>;
  /** Asks for an app folder and imports it. */
  addApp(): Promise<AddAppOutcome>;
  launch(id: string): Promise<void>;
  stop(id: string): Promise<void>;
  /** Runs an app's setup again after it failed: its incoming version's, if it has one. */
  retrySetup(id: string): Promise<void>;
  /** Opens the app's latest launch log in the default viewer. */
  openLog(id: string): Promise<void>;
  openSetupLog(id: string): Promise<void>;
  readme(id: string): Promise<string>;
  /** An app's installed versions, newest first. */
  versions(id: string): Promise<AppVersion[]>;
  /**
   * Switches an app to another installed version; it must not be running or
   * setting up. One whose setup failed is set up in the background first.
   */
  useVersion(id: string, versionId: number): Promise<void>;
  /** Gives up on an incoming version whose setup failed; the app may be running. */
  dismissIncoming(id: string): Promise<void>;
  /** Removes an app, and what it saved too if deleteData is set. */
  uninstall(id: string, deleteData: boolean): Promise<Uninstalled>;
  /** What no app needs. */
  reclaimable(): Promise<Cleanup>;
  /** Removes what the user was shown, by ID, if no app needs it still. */
  freeUpSpace(previewed: string[]): Promise<CleanupOutcome>;
  /** Imports a folder app again from where it came from. */
  updateFromSource(id: string): Promise<AddAppOutcome>;
  setFavorite(id: string, favorite: boolean): Promise<void>;
  addToCollection(appId: string, name: string): Promise<void>;
  removeFromCollection(appId: string, collectionId: number): Promise<void>;
  renameCollection(id: number, name: string): Promise<void>;
  deleteCollection(id: number): Promise<void>;
  /** Opens a web link in the default browser rather than in Cubby's window. */
  openExternal(url: string): Promise<void>;
  /** Calls listener whenever the library changes; returns an unsubscribe function. */
  subscribe(listener: () => void): () => void;
  /** Calls listener with the result of each folder dropped on the window. */
  onDropImport(listener: (outcome: AddAppOutcome) => void): () => void;
  copyText(text: string): Promise<void>;

  // GitHub. Every install and update is prepared first: downloaded and
  // reviewed, and only installed once the user accepts.
  account(): Promise<GitHubAccount>;
  /** Gets a code for the user to enter on GitHub; finishSignIn waits for them. */
  startSignIn(): Promise<SignInCode>;
  finishSignIn(): Promise<GitHubAccount>;
  cancelSignIn(): Promise<void>;
  signOut(): Promise<void>;
  /** Downloads an app from owner/repo, a github.com URL, or a cubby:// link. */
  prepareGitHub(ref: string): Promise<ReviewOutcome>;
  prepareUpdate(appId: string): Promise<ReviewOutcome>;
  install(reviewId: string): Promise<AddAppOutcome>;
  discard(reviewId: string): Promise<void>;
  checkForUpdates(): Promise<void>;

  /** This build's version, and a newer Cubby if one was found. */
  selfUpdate(): Promise<SelfUpdateStatus>;
  /**
   * Downloads the newer Cubby, checks its signature, and restarts into it.
   * cancel stops the download; done then rejects.
   */
  installSelfUpdate(): { done: Promise<void>; cancel: () => void };
  /** Calls listener when a newer Cubby is found, or with null when the update offered is withdrawn. */
  onSelfUpdate(listener: (update: SelfUpdate | null) => void): () => void;

  // .cubby files
  /** Asks for a .cubby file; "" if the user canceled. */
  chooseAppFile(): Promise<string>;
  /** Unpacks a .cubby file for review, like prepareGitHub. */
  prepareFile(path: string): Promise<ReviewOutcome>;
  /** Asks where to save, then writes the app to a .cubby file. */
  exportApp(id: string): Promise<ExportOutcome>;
  /** Opens the folder holding a file. */
  showFile(path: string): Promise<void>;

  /**
   * Calls listener for each cubby:// link or .cubby file Cubby is asked to
   * open, including before the UI loaded. Each is passed on exactly once.
   */
  onOpen(listener: (request: OpenRequest) => void): () => void;
}

let client: Promise<LibraryClient> | undefined;

/**
 * The library client: the Go side in the desktop app. In `npm run dev`
 * outside the desktop app, where there is no Go side, it's a sample library
 * instead so the layout can be designed in a browser. Production builds drop
 * that branch.
 */
export function getClient(): Promise<LibraryClient> {
  client ??= createClient();
  return client;
}

async function createClient(): Promise<LibraryClient> {
  if (import.meta.env.DEV && !hasDesktopHost()) {
    const { sampleClient } = await import("./sample");
    return sampleClient(Date.now());
  }
  return desktopClient;
}

const desktopClient: LibraryClient = {
  async load() {
    const [status, apps, collections] = await Promise.all([
      LibraryService.Status(),
      LibraryService.Apps(),
      LibraryService.Collections(),
    ]);
    return {
      apps: (apps ?? []).map(appFromGo),
      collections: collections ?? [],
      location: status.dataDir,
      schemaVersion: status.schemaVersion,
      sample: false,
    };
  },

  async addApp() {
    return outcomeFromGo(await LibraryService.AddApp());
  },

  launch: (id) => LibraryService.Launch(id),
  stop: (id) => LibraryService.Stop(id),
  retrySetup: (id) => LibraryService.RetrySetup(id),
  openLog: (id) => LibraryService.OpenLog(id),
  openSetupLog: (id) => LibraryService.OpenSetupLog(id),
  readme: (id) => LibraryService.Readme(id),
  versions: async (id) =>
    (await LibraryService.Versions(id) ?? []).map((v) => ({
      ...v,
      source: sourceFromGo(v.source),
      setupStatus: v.setupStatus as AppVersion["setupStatus"],
    })),
  useVersion: (id, versionId) => LibraryService.UseVersion(id, versionId),
  dismissIncoming: (id) => LibraryService.DismissIncoming(id),
  uninstall: async (id, deleteData) => {
    const { app, warning } = await LibraryService.Uninstall(id, deleteData);
    return { name: app.name, bytes: app.bytes, dataDir: app.dataDir, warning };
  },
  reclaimable: async () => cleanupFromGo(await LibraryService.Reclaimable()),
  freeUpSpace: async (previewed) => {
    const { cleanup, error } = await LibraryService.FreeUpSpace(previewed);
    return { removed: cleanupFromGo(cleanup.removed), skipped: cleanup.skipped ?? [], error };
  },
  updateFromSource: async (id) => outcomeFromGo(await LibraryService.UpdateFromSource(id)),
  setFavorite: (id, favorite) => LibraryService.SetFavorite(id, favorite),
  addToCollection: (appId, name) => LibraryService.AddToCollection(appId, name),
  removeFromCollection: (appId, collectionId) => LibraryService.RemoveFromCollection(appId, collectionId),
  renameCollection: (id, name) => LibraryService.RenameCollection(id, name),
  deleteCollection: (id) => LibraryService.DeleteCollection(id),
  openExternal: (url) => Browser.OpenURL(url),
  subscribe: (listener) => Events.On("library:changed", () => listener()),
  onDropImport: (listener) => Events.On("library:imported", (event) => listener(outcomeFromGo(event.data))),
  copyText: async (text) => void (await Clipboard.SetText(text)),

  account: () => GitHubService.Account(),
  startSignIn: () => GitHubService.StartSignIn(),
  finishSignIn: () => GitHubService.FinishSignIn(),
  cancelSignIn: () => GitHubService.CancelSignIn(),
  signOut: () => GitHubService.SignOut(),
  prepareGitHub: async (ref) => reviewFromGo(await GitHubService.Prepare(ref)),
  prepareUpdate: async (appId) => reviewFromGo(await GitHubService.PrepareUpdate(appId)),
  install: async (reviewId) => outcomeFromGo(await LibraryService.Install(reviewId)),
  discard: (reviewId) => LibraryService.Discard(reviewId),
  checkForUpdates: () => GitHubService.CheckForUpdates(),

  selfUpdate: async () => {
    const status = await SelfUpdateService.Status();
    return { enabled: status.enabled, version: status.version, available: status.available ?? null, blocked: status.blocked };
  },
  installSelfUpdate: () => {
    const call = SelfUpdateService.Install();
    return { done: call, cancel: () => call.cancel() };
  },
  onSelfUpdate: (listener) => Events.On("cubby:update", (event) => listener(event.data.version ? event.data : null)),

  chooseAppFile: () => LibraryService.ChooseAppFile(),
  prepareFile: async (path) => reviewFromGo(await LibraryService.PrepareFile(path)),
  async exportApp(id) {
    const result = await LibraryService.Export(id);
    if (result.canceled) {
      return { kind: "canceled" };
    }
    if (result.error) {
      return { kind: "failed", message: result.error };
    }
    return { kind: "exported", ...result.file };
  },
  showFile: (path) => LibraryService.ShowFile(path),

  onOpen(listener) {
    // One drain at a time, so requests reach the listener in the order Go
    // queued them; an event during a drain asks for one more pass.
    let draining = false;
    let again = false;
    const takeAll = async () => {
      if (draining) {
        again = true;
        return;
      }
      draining = true;
      try {
        do {
          again = false;
          for (let r = await LibraryService.TakeOpenRequest(); r; r = await LibraryService.TakeOpenRequest()) {
            listener(openFromGo(r));
          }
        } while (again);
      } finally {
        draining = false;
      }
    };
    const unsubscribe = Events.On("library:open", () => void takeAll());
    void takeAll();
    return unsubscribe;
  },
};

function openFromGo(r: goDesktop.OpenRequest): OpenRequest {
  return { kind: r.kind === "file" ? "file" : "github", target: r.target };
}

/** The URL the UI loads one of an app's own files from (see desktop/files.go). */
export function appFileUrl(appId: string, path: string): string {
  return `/app-files/${encodeURIComponent(appId)}/${path.split("/").map(encodeURIComponent).join("/")}`;
}

// Go's string enums arrive as TypeScript enums and its nil slices as null;
// these turn them into the UI's plain types. The Go side only ever sends the
// values the UI's types list.
function appFromGo(app: goLibrary.App): LibraryApp {
  const screenshotUrls = (app.screenshots ?? []).map((path) => appFileUrl(app.id, path));
  return {
    id: app.id,
    name: app.name,
    version: app.version,
    summary: app.summary,
    runtime: app.runtime as RuntimeKind,
    status: app.status as string as AppStatus,
    favorite: app.favorite,
    collections: app.collections ?? [],
    network: app.network as Network,
    source: sourceFromGo(app.source),
    addedAt: app.addedAt,
    lastLaunchedAt: app.lastLaunchedAt ?? undefined,
    lastExit: app.lastExit
      ? {
          reason: app.lastExit.reason as string as LastExit["reason"],
          exitCode: app.lastExit.exitCode ?? undefined,
          endedAt: app.lastExit.endedAt,
          stderrTail: app.lastExit.stderrTail,
        }
      : undefined,
    logPath: app.logPath || undefined,
    setupLogPath: app.setupLogPath || undefined,
    iconUrl: app.icon ? appFileUrl(app.id, app.icon) : undefined,
    screenshotUrls,
    artUrl: screenshotUrls[0],
    readmePath: app.readme || undefined,
    repo: app.repo || undefined,
    update: app.update ?? undefined,
    accessLost: app.accessLost,
    previous: app.previous ?? undefined,
    incoming: app.incoming
      ? {
          id: app.incoming.id,
          version: app.incoming.version,
          status: (app.incoming.status as string) === "setup-failed" ? "setup-failed" : "installing",
        }
      : undefined,
  };
}

function cleanupFromGo(cleanup: goLibrary.Cleanup): Cleanup {
  return {
    bytes: cleanup.bytes,
    items: (cleanup.items ?? []).map((item) => ({ ...item, kind: item.kind as ReclaimableKind })),
  };
}

function sourceFromGo(source: goLibrary.Source): AppSource {
  return {
    kind: source.kind as SourceKind,
    label: source.label,
    github: source.repo
      ? {
          repo: source.repo,
          ref: source.ref ?? "",
          commit: source.commit ?? "",
          private: source.private,
          shareLink: source.shareLink ?? "",
          url: source.url ?? "",
        }
      : undefined,
  };
}

function reviewFromGo(result: goDesktop.ReviewResult): ReviewOutcome {
  const diagnostics = (result.import.diagnostics ?? []).map(diagnosticFromGo);
  if (result.upToDate) {
    return { kind: "up-to-date" };
  }
  if (!result.review) {
    return { kind: "failed", message: result.error, diagnostics, needsSignIn: result.needsSignIn };
  }
  const r = result.review;
  return {
    kind: "review",
    review: {
      ...r,
      source: r.source === "file" ? "file" : "github",
      file: r.file || undefined,
      network: r.network as Network,
      setup: r.setup ?? [],
      env: r.env ?? [],
      changes: r.changes ?? [],
      fromVersion: r.fromVersion || undefined,
      warnings: (r.diagnostics ?? []).map(diagnosticFromGo),
    },
  };
}

function outcomeFromGo(result: goDesktop.AddAppResult): AddAppOutcome {
  const diagnostics = (result.import.diagnostics ?? []).map(diagnosticFromGo);
  if (result.canceled) {
    return { kind: "canceled" };
  }
  if (result.error || !result.import.app) {
    return { kind: "failed", message: result.error, diagnostics };
  }
  return { kind: "added", app: appFromGo(result.import.app), unchanged: result.import.unchanged, warnings: diagnostics };
}

function diagnosticFromGo(d: goManifest.Diagnostic): Diagnostic {
  return { ...d, severity: d.severity as string as Diagnostic["severity"] };
}

/** Reports whether the page runs inside Cubby's native window. */
function hasDesktopHost(): boolean {
  const w = window as Window & {
    chrome?: { webview?: unknown }; // WebView2 on Windows
    webkit?: { messageHandlers?: { external?: unknown } }; // WKWebView on macOS
  };
  return Boolean(w.chrome?.webview ?? w.webkit?.messageHandlers?.external);
}

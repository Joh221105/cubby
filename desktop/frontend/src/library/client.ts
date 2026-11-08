import { Browser, Clipboard, Events } from "@wailsio/runtime";
import { GitHubService, LibraryService } from "../../bindings/github.com/Joh221105/cubby/desktop";
import type * as goDesktop from "../../bindings/github.com/Joh221105/cubby/desktop/models";
import type * as goLibrary from "../../bindings/github.com/Joh221105/cubby/internal/library/models";
import type * as goManifest from "../../bindings/github.com/Joh221105/cubby/internal/manifest/models";
import type {
  AddAppOutcome,
  AppStatus,
  Diagnostic,
  GitHubAccount,
  LastExit,
  Library,
  LibraryApp,
  Network,
  ReviewOutcome,
  RuntimeKind,
  SignInCode,
  SourceKind,
} from "./types";

/** Everything the UI can ask of the library. */
export interface LibraryClient {
  load(): Promise<Library>;
  /** Asks for an app folder and imports it. */
  addApp(): Promise<AddAppOutcome>;
  launch(id: string): Promise<void>;
  stop(id: string): Promise<void>;
  /** Runs an app's setup again after it failed. */
  retrySetup(id: string): Promise<void>;
  /** Opens the app's latest launch log in the default viewer. */
  openLog(id: string): Promise<void>;
  openSetupLog(id: string): Promise<void>;
  readme(id: string): Promise<string>;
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
  /** Calls listener with the repository of each cubby://install link opened. */
  onInstallLink(listener: (ref: string) => void): () => void;
  /** The install link Cubby was opened with, if the UI hasn't handled it yet. */
  takeInstallLink(): Promise<string>;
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
  install: async (reviewId) => outcomeFromGo(await GitHubService.Install(reviewId)),
  discard: (reviewId) => GitHubService.Discard(reviewId),
  checkForUpdates: () => GitHubService.CheckForUpdates(),
  // The event says a link arrived; taking it makes sure it's handled once.
  onInstallLink: (listener) =>
    Events.On("github:install-link", () => {
      void GitHubService.TakeInstallLink().then((ref) => ref && listener(ref));
    }),
  takeInstallLink: () => GitHubService.TakeInstallLink(),
};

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
    source: {
      kind: app.source.kind as SourceKind,
      label: app.source.label,
      github: app.source.repo
        ? {
            repo: app.source.repo,
            ref: app.source.ref ?? "",
            commit: app.source.commit ?? "",
            private: app.source.private,
            shareLink: app.source.shareLink ?? "",
            url: app.source.url ?? "",
          }
        : undefined,
    },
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

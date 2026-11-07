import { Events } from "@wailsio/runtime";
import { LibraryService } from "../../bindings/github.com/Joh221105/cubby/desktop";
import type * as goLibrary from "../../bindings/github.com/Joh221105/cubby/internal/library/models";
import type * as goManifest from "../../bindings/github.com/Joh221105/cubby/internal/manifest/models";
import type { AddAppOutcome, AppStatus, Diagnostic, LastExit, Library, LibraryApp, Network, RuntimeKind, SourceKind } from "./types";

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
  /** Calls listener whenever the library changes; returns an unsubscribe function. */
  subscribe(listener: () => void): () => void;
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
    const [status, apps] = await Promise.all([LibraryService.Status(), LibraryService.Apps()]);
    return {
      apps: (apps ?? []).map(appFromGo),
      location: status.dataDir,
      schemaVersion: status.schemaVersion,
      sample: false,
    };
  },

  async addApp() {
    const result = await LibraryService.AddApp();
    const diagnostics = (result.import.diagnostics ?? []).map(diagnosticFromGo);
    if (result.canceled) {
      return { kind: "canceled" };
    }
    if (result.error || !result.import.app) {
      return { kind: "failed", message: result.error, diagnostics };
    }
    return { kind: "added", app: appFromGo(result.import.app), unchanged: result.import.unchanged, warnings: diagnostics };
  },

  launch: (id) => LibraryService.Launch(id),
  stop: (id) => LibraryService.Stop(id),
  retrySetup: (id) => LibraryService.RetrySetup(id),
  openLog: (id) => LibraryService.OpenLog(id),
  subscribe: (listener) => Events.On("library:changed", () => listener()),
};

// Go's string enums arrive as TypeScript enums and its nil slices as null;
// these turn them into the UI's plain types. The Go side only ever sends the
// values the UI's types list.
function appFromGo(app: goLibrary.App): LibraryApp {
  return {
    ...app,
    runtime: app.runtime as RuntimeKind,
    status: app.status as string as AppStatus,
    network: app.network as Network,
    source: { kind: app.source.kind as SourceKind, label: app.source.label },
    collections: app.collections ?? [],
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
  };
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

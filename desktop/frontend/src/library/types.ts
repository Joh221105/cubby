// The UI's view of the library. The desktop app gets these from Go (see
// client.ts); the browser preview gets them from sample.ts.

export type RuntimeKind = "native" | "static" | "python" | "node";

export type AppStatus = "ready" | "installing" | "starting" | "running" | "stopping" | "crashed" | "setup-failed";

/** How an app's last launch ended. */
export interface LastExit {
  reason: "exited" | "stopped" | "crashed" | "lost";
  exitCode?: number;
  /** Unix milliseconds. */
  endedAt: number;
  /** The last lines the app wrote to stderr, kept for crashes. */
  stderrTail: string;
}

/** "" means the manifest didn't declare network use. */
export type Network = "" | "none" | "optional" | "required";

export type SourceKind = "folder" | "github" | "file";

export interface LibraryApp {
  id: string;
  name: string;
  version: string;
  summary: string;
  runtime: RuntimeKind;
  status: AppStatus;
  favorite: boolean;
  /** Names of the collections the app is in. */
  collections: string[];
  network: Network;
  source: { kind: SourceKind; label: string };
  /** Unix milliseconds. */
  addedAt: number;
  lastLaunchedAt?: number;
  playTimeMs: number;
  lastExit?: LastExit;
  /** The last launch's log file. */
  logPath?: string;
  /** The latest setup log, for apps with a setup step. */
  setupLogPath?: string;
  /** URLs of the app's own images. */
  iconUrl?: string;
  screenshotUrls: string[];
  /** Cover art: the first screenshot, if any. */
  artUrl?: string;
  /** The README's path in the app, if it has one; its links and images are relative to it. */
  readmePath?: string;
  repo?: string;
}

export interface Collection {
  id: number;
  name: string;
}

export interface Library {
  apps: LibraryApp[];
  /** Every collection, including empty ones, in sidebar order. */
  collections: Collection[];
  /** Where the library lives on disk. */
  location: string;
  schemaVersion: number;
  /** True when showing the browser-only sample library. */
  sample: boolean;
}

/** One problem in an app's cubby.toml. */
export interface Diagnostic {
  line: number;
  column: number;
  severity: "error" | "warning";
  message: string;
  fix?: string;
}

export type AddAppOutcome =
  | { kind: "canceled" }
  | { kind: "added"; app: LibraryApp; unchanged: boolean; warnings: Diagnostic[] }
  | { kind: "failed"; message: string; diagnostics: Diagnostic[] };

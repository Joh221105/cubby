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
  source: AppSource;
  /** Unix milliseconds. */
  addedAt: number;
  lastLaunchedAt?: number;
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
  /** A newer commit on GitHub, from the last update check. */
  update?: { ref: string; commit: string };
  /** The user can no longer reach the app's GitHub repository. */
  accessLost: boolean;
  /** The version installed before the current one, which a rollback returns to. */
  previous?: { id: number; version: string };
  /**
   * The version being set up to replace the current one, or whose setup
   * failed. Until it's ready, everything else here describes the current
   * version, which stays playable.
   */
  incoming?: { id: number; version: string; status: "installing" | "setup-failed" };
}

/** What an uninstall removed. */
export interface Uninstalled {
  name: string;
  bytes: number;
  /** Where its data still is; "" if it was deleted or there was none. */
  dataDir: string;
  /** Which of its files couldn't be removed yet; "" if all of them were. */
  warning: string;
}

export type ReclaimableKind = "version" | "toolchain" | "log" | "leftover";

/** What freeing up space would remove, or has removed. */
export interface Cleanup {
  /** Each has an ID for freeUpSpace, which means nothing else. */
  items: { id: string; kind: ReclaimableKind; label: string; path: string; bytes: number }[];
  bytes: number;
}

/** What freeing up space removed, and what it didn't. */
export interface CleanupOutcome {
  removed: Cleanup;
  /** IDs of what's in use again, or already gone, since it was previewed. */
  skipped: string[];
  /** "" if everything was removed. */
  error: string;
}

/** One installed version of an app. */
export interface AppVersion {
  id: number;
  version: string;
  /** Unix milliseconds. */
  importedAt: number;
  source: AppSource;
  setupStatus: "pending" | "installing" | "ready" | "failed";
  current: boolean;
}

/** Where an app's current version came from. */
export interface AppSource {
  kind: SourceKind;
  /** A folder path or owner/repo. */
  label: string;
  /** For GitHub apps. */
  github?: {
    repo: string;
    /** The ref it follows; "" for the latest release or default branch. */
    ref: string;
    commit: string;
    private: boolean;
    /** A cubby:// link that installs the app. */
    shareLink: string;
    url: string;
  };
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

/** What installing or updating an app from GitHub will do. Nothing runs until the user accepts. */
export interface Review {
  id: string;
  /** For files, `file` is the file's name; files are unsigned, so there's no publisher. */
  source: "github" | "file";
  file?: string;
  appId: string;
  name: string;
  version: string;
  summary: string;
  /** The repository owner, as GitHub reports it. */
  publisher: string;
  /** owner/repo */
  repo: string;
  url: string;
  /** The tag or branch it resolved to. */
  ref: string;
  commit: string;
  private: boolean;
  runtime: string;
  network: Network;
  setup: string[];
  launch: string;
  /** NAME=value */
  env: string[];
  update: boolean;
  fromVersion?: string;
  /** For updates and replacements: what changes. */
  changes: string[];
  warnings: Diagnostic[];
}

export type ReviewOutcome =
  | { kind: "review"; review: Review }
  | { kind: "failed"; message: string; diagnostics: Diagnostic[]; needsSignIn: boolean }
  | { kind: "up-to-date" };

/** A newer release of Cubby itself. */
export interface SelfUpdate {
  version: string;
  notes: string;
}

/** This build of Cubby, and any newer release found so far. */
export interface SelfUpdateStatus {
  /** False in builds without a version, such as local builds, which never update. */
  enabled: boolean;
  version: string;
  available: SelfUpdate | null;
  /** Why the available update can't install here, or "". */
  blocked: string;
}

export interface GitHubAccount {
  /** False in builds without GitHub sign-in; public apps still install. */
  available: boolean;
  signedIn: boolean;
  login: string;
}

/** What the user enters on GitHub to sign in. */
export interface SignInCode {
  userCode: string;
  verificationUri: string;
  /** Seconds. */
  expiresIn: number;
}

/** Something asked Cubby to install an app: a cubby:// link or a .cubby file. */
export type OpenRequest = { kind: "github"; target: string } | { kind: "file"; target: string };

export type ExportOutcome =
  | { kind: "canceled" }
  | { kind: "exported"; path: string; size: number; large: boolean }
  | { kind: "failed"; message: string };

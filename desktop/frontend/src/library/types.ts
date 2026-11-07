// The UI's view of the library. The Go side will produce these once apps can
// be imported (milestone M1); until then the desktop library is always empty.

export type RuntimeKind = "native" | "static" | "python" | "node";

export type AppStatus = "ready" | "installing" | "running" | "setup-failed";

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
  collections: string[];
  network: Network;
  source: { kind: SourceKind; label: string };
  /** Unix milliseconds. */
  addedAt: number;
  lastLaunchedAt?: number;
  playTimeMs: number;
  /** Optional cover art, such as the manifest's first screenshot. */
  artUrl?: string;
}

export interface Library {
  apps: LibraryApp[];
  /** Where the library lives on disk. */
  location: string;
  schemaVersion: number;
  /** True when showing the browser-only sample library. */
  sample: boolean;
}

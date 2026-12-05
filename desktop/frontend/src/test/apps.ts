import type { LibraryApp } from "../library/types";

/** A ready app called Serve, version 1.0.0, with what a test needs changed. */
export function sampleApp(changes: Partial<LibraryApp> = {}): LibraryApp {
  return {
    id: "dev.john.serve",
    name: "Serve",
    version: "1.0.0",
    summary: "",
    runtime: "node",
    status: "ready",
    favorite: false,
    collections: [],
    network: "",
    source: { kind: "folder", label: "~/dev/serve" },
    accessLost: false,
    addedAt: 0,
    screenshotUrls: [],
    ...changes,
  };
}

export const installing: LibraryApp["incoming"] = { id: 2, version: "1.1.0", status: "installing" };
export const setupFailed: LibraryApp["incoming"] = { id: 2, version: "1.1.0", status: "setup-failed" };

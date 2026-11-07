import { useEffect, useState } from "react";
import { getClient, type LibraryClient } from "./client";
import type { Library } from "./types";

export type LoadState =
  | { kind: "loading" }
  | { kind: "ready"; library: Library }
  | { kind: "failed"; message: string };

/**
 * Loads the library and keeps it current: it reloads whenever the library
 * reports a change (an app was added, started, or stopped) and whenever the
 * window regains focus, which catches `cubby import` run from a terminal.
 */
export function useLibrary(): { client: LibraryClient | null; state: LoadState } {
  const [client, setClient] = useState<LibraryClient | null>(null);
  const [state, setState] = useState<LoadState>({ kind: "loading" });

  useEffect(() => {
    let active = true;
    let current: LibraryClient | undefined;
    let unsubscribe: (() => void) | undefined;

    const reload = (c: LibraryClient) =>
      c
        .load()
        .then((library) => active && setState({ kind: "ready", library }))
        .catch((err: unknown) => active && setState({ kind: "failed", message: errorMessage(err) }));

    getClient()
      .then((c) => {
        if (!active) {
          return;
        }
        current = c;
        setClient(c);
        unsubscribe = c.subscribe(() => void reload(c));
        return reload(c);
      })
      .catch((err: unknown) => active && setState({ kind: "failed", message: errorMessage(err) }));

    const onFocus = () => current && void reload(current);
    window.addEventListener("focus", onFocus);
    return () => {
      active = false;
      unsubscribe?.();
      window.removeEventListener("focus", onFocus);
    };
  }, []);

  return { client, state };
}

/** The message of an error thrown by the library client. */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

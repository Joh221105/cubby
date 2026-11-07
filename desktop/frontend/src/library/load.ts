import { LibraryService } from "../../bindings/github.com/Joh221105/cubby/desktop";
import type { Library } from "./types";

/**
 * Loads the library from the Go side. In `npm run dev` outside the desktop
 * app, where there is no Go side, it loads a sample library instead so the
 * layout can be designed in a browser. Production builds drop that branch.
 */
export async function loadLibrary(): Promise<Library> {
  if (import.meta.env.DEV && !hasDesktopHost()) {
    const { sampleLibrary } = await import("./sample");
    return sampleLibrary(Date.now());
  }
  const status = await LibraryService.Status();
  return {
    apps: [], // filled from the database once import exists (M1)
    location: status.dataDir,
    schemaVersion: status.schemaVersion,
    sample: false,
  };
}

/** Reports whether the page runs inside Cubby's native window. */
function hasDesktopHost(): boolean {
  const w = window as Window & {
    chrome?: { webview?: unknown }; // WebView2 on Windows
    webkit?: { messageHandlers?: { external?: unknown } }; // WKWebView on macOS
  };
  return Boolean(w.chrome?.webview ?? w.webkit?.messageHandlers?.external);
}

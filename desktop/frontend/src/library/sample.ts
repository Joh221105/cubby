// A made-up library for designing the UI in a browser (`npm run dev`).
// It is only loaded in development, never in the desktop app.
import type { LibraryClient } from "./client";
import type { AppVersion, Cleanup, GitHubAccount, Library, LibraryApp, Review, ReviewOutcome } from "./types";
import { pressPlay } from "./view";

/**
 * A client backed by the sample library. Play, Stop, favorites, and
 * collections change it in memory; Add app always fails with sample errors,
 * so the error panel can be designed. GitHub installs work for any
 * repository; ones named "private" need a sign-in, and ones named "secret"
 * say the account has no access.
 *
 * Incoming versions: Serve is being updated and never finishes; Dashboard's
 * and Recipe Box's updates failed. Retrying one, or using its version, fails
 * again for Recipe Box and works otherwise. Notes' Update from folder starts
 * an update. Uninstalling Pixel Paint leaves a file behind, and Desktop Pet
 * can't be uninstalled. The first time space is freed up, two things
 * stay: one that's open, and one that's in use again.
 */
export function sampleClient(now: number): LibraryClient {
  let library = sampleLibrary(now);
  const listeners = new Set<() => void>();
  const changed = () => listeners.forEach((listener) => listener());
  const updateApp = (id: string, update: (app: LibraryApp) => LibraryApp) => {
    library = { ...library, apps: library.apps.map((app) => (app.id === id ? update(app) : app)) };
    changed();
  };
  const press = async (id: string) => updateApp(id, (app) => pressPlay(app, Date.now()));
  const collectionName = (id: number) => library.collections.find((c) => c.id === id)?.name ?? "";
  let account: GitHubAccount = { available: true, signedIn: false, login: "" };
  // Each app's versions, newest first, made up on first look.
  const histories = new Map<string, AppVersion[]>();
  const historyOf = (app: LibraryApp): AppVersion[] => {
    let history = histories.get(app.id);
    if (!history) {
      const version = (id: number, v: string, daysAgo: number, current: boolean): AppVersion => ({
        id,
        version: v,
        importedAt: now - daysAgo * DAY,
        source: app.source,
        setupStatus: "ready",
        current,
      });
      history = [version(3, app.version, 2, true)];
      if (app.previous) {
        history.push(version(app.previous.id, app.previous.version, 20, false));
      }
    }
    const { incoming } = app;
    if (incoming && !history.some((v) => v.id === incoming.id)) {
      history = [{ id: incoming.id, version: incoming.version, importedAt: now, source: app.source, setupStatus: "ready", current: false }, ...history];
    }
    // Whether a version is being set up, or couldn't be, is the app's to say.
    history = history.map((v) =>
      v.id === incoming?.id ? { ...v, setupStatus: incoming.status === "installing" ? "installing" : "failed" } : v,
    );
    histories.set(app.id, history);
    return history;
  };
  const find = (id: string) => library.apps.find((a) => a.id === id);
  /** Makes an installed version current, dropping any incoming one. */
  const makeCurrent = (id: string, versionId: number) => {
    const app = find(id);
    if (!app) {
      return;
    }
    const history = historyOf(app).map((v) => ({ ...v, current: v.id === versionId }));
    histories.set(id, history);
    const at = history.findIndex((v) => v.current);
    const target = history[at];
    const older = history.slice(at + 1).find((v) => v.setupStatus === "ready");
    if (target) {
      updateApp(id, (a) => ({
        ...a,
        version: target.version,
        previous: older && { id: older.id, version: older.version },
        incoming: undefined,
        status: a.status === "crashed" && target.version !== a.version ? "ready" : a.status,
      }));
    }
  };
  /** Sets up an incoming version in the background, as Go does. */
  const setUp = (id: string, version: { id: number; version: string }) => {
    updateApp(id, (a) => ({ ...a, incoming: { id: version.id, version: version.version, status: "installing" } }));
    void delay(SETUP_TIME).then(() => {
      const app = find(id);
      if (!app?.incoming || app.incoming.id !== version.id) {
        return;
      }
      if (id === "dev.john.recipes") {
        updateApp(id, (a) => ({ ...a, incoming: { id: version.id, version: version.version, status: "setup-failed" } }));
        return;
      }
      const ready = historyOf(app).map((v): AppVersion => (v.id === version.id ? { ...v, setupStatus: "ready" } : v));
      updateApp(id, (a) => ({ ...a, incoming: undefined }));
      histories.set(id, ready);
      makeCurrent(id, version.id);
    });
  };
  const checkNotBusy = (app: LibraryApp) => {
    if (!["ready", "crashed", "setup-failed"].includes(app.status) || app.incoming?.status === "installing") {
      throw new Error(`the app is running or being set up; stop it, or wait for its setup, first (${app.name})`);
    }
  };
  let reclaimable = sampleCleanup();
  let stuck = true; // the first cleanup leaves one thing that's open, and one that's in use again
  const reviews = new Map<string, Review>();
  const prepare = async (ref: string, update?: LibraryApp): Promise<ReviewOutcome> => {
    await delay(700);
    const repo = ref.replace(/^(github:|https?:\/\/)?(github\.com\/)?/, "").replace(/@.*$/, "");
    if (repo.includes("secret")) {
      return failed(account.signedIn ? noAccess : needsSignIn, !account.signedIn);
    }
    if (repo.includes("private") && !account.signedIn) {
      return failed(needsSignIn, true);
    }
    const review = sampleReview(repo, update);
    reviews.set(review.id, review);
    return { kind: "review", review };
  };

  return {
    load: async () => library,
    addApp: async () => ({
      kind: "failed",
      message: "the app's cubby.toml has errors",
      diagnostics: [
        {
          line: 4,
          column: 1,
          severity: "error",
          message: '`app.id` must be a reverse-DNS id, got "Serve"',
          fix: 'use lowercase dot-separated names that stay the same forever, e.g. "dev.yourname.appname"',
        },
        { line: 12, column: 1, severity: "error", message: "unknown key `launch.cmd`", fix: "did you mean `run`?" },
      ],
    }),
    launch: press,
    stop: press,
    retrySetup: async (id) => {
      const incoming = find(id)?.incoming;
      if (incoming) {
        setUp(id, incoming);
      } else {
        await press(id);
      }
    },
    openLog: async () => undefined,
    openSetupLog: async () => undefined,
    readme: async (id) => sampleReadme(library.apps.find((app) => app.id === id)?.name ?? "App"),
    async versions(id) {
      const app = find(id);
      return app ? historyOf(app) : [];
    },
    async useVersion(id, versionId) {
      const app = find(id);
      const target = app && historyOf(app).find((v) => v.id === versionId);
      if (!app || !target) {
        return;
      }
      checkNotBusy(app);
      if (target.setupStatus === "failed") {
        setUp(id, target);
      } else {
        makeCurrent(id, versionId);
      }
    },
    async dismissIncoming(id) {
      const app = find(id);
      if (!app) {
        return;
      }
      historyOf(app); // remembers the version that failed
      updateApp(id, (a) => ({ ...a, incoming: undefined }));
    },
    async uninstall(id, deleteData) {
      await delay(SHORT);
      const app = find(id);
      if (!app) {
        throw new Error(`app ${id}: not found`);
      }
      checkNotBusy(app);
      if (id === "dev.john.desktop-pet") {
        throw new Error("the library's apps folder links to a folder that can't be found; if it's on another disk, connect it");
      }
      library = { ...library, apps: library.apps.filter((a) => a.id !== id) };
      histories.delete(id);
      changed();
      return {
        name: app.name,
        bytes: 48_300_000,
        dataDir: deleteData ? "" : `${library.location}/data/${id}`,
        warning:
          id === "dev.john.pixel"
            ? "Pixel Paint is uninstalled, but some of its files couldn't be removed; Cubby will try again the next time it starts: paint.log is in use"
            : "",
      };
    },
    async reclaimable() {
      await delay(SHORT);
      return reclaimable;
    },
    async freeUpSpace(previewed) {
      await delay(SHORT);
      const [first, second] = stuck ? reclaimable.items : [];
      const removed = reclaimable.items.filter((item) => previewed.includes(item.id) && item !== first && item !== second);
      reclaimable = cleanupOf(reclaimable.items.filter((item) => item !== second && !removed.includes(item)));
      stuck = false;
      return {
        removed: cleanupOf(removed),
        skipped: second ? [second.id] : [],
        error: first ? `removing ${first.label}: another program has it open` : "",
      };
    },
    updateFromSource: async (id) => {
      const app = find(id);
      if (!app) {
        return { kind: "failed", message: "not found", diagnostics: [] };
      }
      if (id !== "dev.john.notes" || app.version === "2.1.0") {
        return { kind: "added", app, unchanged: true, warnings: [] };
      }
      const unchanged = app.incoming?.status === "installing";
      if (!unchanged) {
        setUp(id, { id: 4, version: "2.1.0" });
      }
      return { kind: "added", app: find(id) ?? app, unchanged, warnings: [] };
    },
    setFavorite: async (id, favorite) => updateApp(id, (app) => ({ ...app, favorite })),
    async addToCollection(appId, name) {
      const existing = library.collections.find((c) => c.name.toLowerCase() === name.trim().toLowerCase());
      if (!existing) {
        const id = Math.max(0, ...library.collections.map((c) => c.id)) + 1;
        library = { ...library, collections: [...library.collections, { id, name: name.trim() }] };
      }
      const canonical = existing?.name ?? name.trim();
      updateApp(appId, (app) =>
        app.collections.includes(canonical) ? app : { ...app, collections: [...app.collections, canonical] },
      );
    },
    removeFromCollection: async (appId, collectionId) =>
      updateApp(appId, (app) => ({ ...app, collections: app.collections.filter((c) => c !== collectionName(collectionId)) })),
    async renameCollection(id, name) {
      const old = collectionName(id);
      library = {
        ...library,
        collections: library.collections.map((c) => (c.id === id ? { ...c, name } : c)),
        apps: library.apps.map((app) => ({ ...app, collections: app.collections.map((c) => (c === old ? name : c)) })),
      };
      changed();
    },
    async deleteCollection(id) {
      const old = collectionName(id);
      library = {
        ...library,
        collections: library.collections.filter((c) => c.id !== id),
        apps: library.apps.map((app) => ({ ...app, collections: app.collections.filter((c) => c !== old) })),
      };
      changed();
    },
    openExternal: async (url) => void window.open(url, "_blank", "noopener"),
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    onDropImport: () => () => undefined,
    copyText: (text) => navigator.clipboard.writeText(text),

    account: async () => account,
    startSignIn: async () => ({ userCode: "WDJB-MJHT", verificationUri: "https://github.com/login/device", expiresIn: 900 }),
    async finishSignIn() {
      await delay(4000);
      account = { available: true, signedIn: true, login: "john" };
      return account;
    },
    cancelSignIn: async () => undefined,
    async signOut() {
      account = { available: true, signedIn: false, login: "" };
    },
    prepareGitHub: (ref) => prepare(ref),
    async prepareUpdate(appId) {
      const app = library.apps.find((a) => a.id === appId);
      return app?.update && app.source.github ? prepare(app.source.github.repo, app) : { kind: "up-to-date" };
    },
    async install(reviewId) {
      const review = reviews.get(reviewId);
      reviews.delete(reviewId);
      if (!review) {
        return { kind: "failed", message: "that install was canceled or already done; start again", diagnostics: [] };
      }
      await delay(500);
      const existing = library.apps.find((a) => a.id === review.appId);
      const installed: LibraryApp = {
        runtime: "python",
        favorite: false,
        collections: [],
        addedAt: Date.now(),
        screenshotUrls: [],
        ...existing,
        id: review.appId,
        name: review.name,
        version: review.version,
        summary: review.summary,
        network: review.network,
        status: "ready",
        update: undefined,
        accessLost: false,
        source: { kind: "github", label: review.repo, github: githubSource(review.repo, review.private, review.commit) },
      };
      library = { ...library, apps: existing ? library.apps.map((a) => (a.id === review.appId ? installed : a)) : [...library.apps, installed] };
      changed();
      return { kind: "added", app: installed, unchanged: false, warnings: [] };
    },
    discard: async (reviewId) => void reviews.delete(reviewId),
    checkForUpdates: () => delay(600),
    // The browser preview shows an update, so its dialog can be tried.
    selfUpdate: async () => ({ enabled: true, version: "0.1.0", available: { version: "0.2.0", notes: "" }, blocked: "" }),
    installSelfUpdate: () => {
      let cancel = () => {};
      const done = new Promise<void>((resolve, reject) => {
        const timer = setTimeout(resolve, 1500);
        cancel = () => {
          clearTimeout(timer);
          reject(new Error("canceled"));
        };
      });
      return { done, cancel };
    },
    onSelfUpdate: () => () => undefined,
    chooseAppFile: async () => "/Users/friend/Downloads/Interactive-Textbook-1.1.0.cubby",
    async prepareFile(path) {
      await delay(400);
      const review: Review = {
        ...sampleReview("john/textbook", library.apps.find((a) => a.id === "dev.john.textbook")),
        source: "file",
        file: path.split("/").at(-1),
        publisher: "",
        repo: "",
        url: "",
        ref: "",
        commit: "",
        private: false,
      };
      reviews.set(review.id, review);
      return { kind: "review", review };
    },
    async exportApp(id) {
      await delay(300);
      const app = library.apps.find((a) => a.id === id);
      const name = `${app?.name.replaceAll(" ", "-") ?? id}-${app?.version ?? "1.0.0"}.cubby`;
      return { kind: "exported", path: `/Users/john/Downloads/${name}`, size: 182_000, large: false };
    },
    showFile: async () => undefined,
    // `cubbyOpen("john/app")` in the browser's console stands in for a cubby:// link.
    onOpen(listener) {
      const w = window as Window & { cubbyOpen?: (target: string) => void };
      w.cubbyOpen = (target) => listener({ kind: "github", target });
      return () => delete w.cubbyOpen;
    },
  };
}

const needsSignIn = "this repository isn't public. If it's private, sign in to GitHub to install it";
const noAccess =
  "your GitHub account can't see this repository. If it's private, ask the owner to invite you as a collaborator and to install the Cubby GitHub App on it";

function failed(message: string, needsSignIn: boolean): ReviewOutcome {
  return { kind: "failed", message, diagnostics: [], needsSignIn };
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function githubSource(repo: string, isPrivate: boolean, commit: string): NonNullable<LibraryApp["source"]["github"]> {
  return {
    repo,
    ref: "",
    commit,
    private: isPrivate,
    shareLink: `cubby://install?repo=${encodeURIComponent(repo)}`,
    url: `https://github.com/${repo}`,
  };
}

function sampleReview(repo: string, update?: LibraryApp): Review {
  const [owner = "someone", name = "app"] = repo.split("/");
  const title = name.replace(/[-_]/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
  return {
    id: Math.random().toString(36).slice(2),
    source: "github",
    appId: update?.id ?? `dev.${owner}.${name}`,
    name: update?.name ?? title,
    version: update ? "0.5.0" : "1.0.0",
    summary: update?.summary ?? "An app from GitHub",
    publisher: owner,
    repo,
    url: `https://github.com/${repo}`,
    ref: update ? "v0.5.0" : "v1.0.0",
    commit: "4f2a9c1e8b7d6a5f4e3d2c1b0a9f8e7d6c5b4a39",
    private: repo.includes("private"),
    runtime: "Python 3.12 with Node 24",
    network: "none",
    setup: ["Create a Python 3.12 environment and install requirements.txt", "cd frontend && npm ci && npm run build"],
    launch: "python -m uvicorn app.main:app --port $CUBBY_PORT",
    env: ["COURSE_DB=$CUBBY_DATA_DIR/course.db"],
    update: Boolean(update),
    fromVersion: update?.version,
    changes: update ? ["Network use changes from none to optional", "New environment variable API_URL: https://example.com"] : [],
    warnings: [],
  };
}

function sampleReadme(name: string): string {
  return [
    `# ${name}`,
    "",
    "A small app from the **sample library**, so the README panel can be designed in a browser.",
    "",
    "## Running it",
    "",
    "Press **Play**. Cubby sets up its runtime the first time and keeps your data between versions.",
    "",
    "- Works offline",
    "- Saves to `$CUBBY_DATA_DIR`",
    "- [Project page](https://example.com)",
    "",
    "```sh",
    "cubby import ~/dev/" + name.toLowerCase().replaceAll(" ", "-"),
    "```",
  ].join("\n");
}

const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;

/** How long the sample library takes to do something, and to set up a version. */
const SHORT = 500;
const SETUP_TIME = 4000;

function cleanupOf(items: Cleanup["items"]): Cleanup {
  return { items, bytes: items.reduce((total, item) => total + item.bytes, 0) };
}

function sampleCleanup(): Cleanup {
  return cleanupOf([
    { id: "1", kind: "version", label: "Serve 0.2.0", path: "", bytes: 412_000_000 },
    { id: "2", kind: "version", label: "Serve 0.3.0", path: "", bytes: 418_000_000 },
    { id: "3", kind: "version", label: "Dashboard 1.0.0", path: "", bytes: 936_000_000 },
    { id: "4", kind: "toolchain", label: "Node 20.18.1", path: "", bytes: 182_000_000 },
    { id: "5", kind: "toolchain", label: "Python cpython-3.11.9-macos-aarch64-none", path: "", bytes: 74_000_000 },
    { id: "6", kind: "log", label: "Recipe Box's launch log from 2026-09-14", path: "", bytes: 18_400 },
    { id: "7", kind: "leftover", label: "leftovers of Notes", path: "", bytes: 3_200_000 },
  ]);
}

export function sampleLibrary(now: number): Library {
  const app = (a: Partial<LibraryApp> & Pick<LibraryApp, "id" | "name" | "runtime">): LibraryApp => ({
    version: "1.0.0",
    summary: "",
    status: "ready",
    favorite: false,
    collections: [],
    network: "",
    source: { kind: "folder", label: `~/dev/${a.id.split(".").at(-1) ?? a.id}` },
    addedAt: now - 30 * DAY,
    screenshotUrls: [],
    readmePath: "README.md",
    accessLost: false,
    ...a,
  });

  const apps: LibraryApp[] = [
      app({
        id: "dev.john.serve",
        name: "Serve",
        version: "0.4.0",
        summary: "Cooking roguelike with a match-3 core",
        runtime: "node",
        favorite: true,
        collections: ["Games"],
        source: { kind: "github", label: "john/serve", github: githubSource("john/serve", false, "9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c") },
        update: { ref: "v0.5.0", commit: "4f2a9c1e8b7d6a5f4e3d2c1b0a9f8e7d6c5b4a39" },
        previous: { id: 2, version: "0.3.1" },
        incoming: { id: 4, version: "0.5.0", status: "installing" },
        setupLogPath: "~/Library/Application Support/Cubby/logs/dev.john.serve/setup.log",
        lastLaunchedAt: now - 2 * HOUR,
      }),
      app({
        id: "dev.john.textbook",
        name: "Interactive Textbook",
        summary: "Chapters with live, editable examples",
        runtime: "static",
        favorite: true,
        collections: ["Learning"],
        network: "none",
        update: { ref: "v1.1.0", commit: "7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e0d9c8b" },
        lastLaunchedAt: now - 1 * DAY,
        source: {
          kind: "github",
          label: "john/textbook",
          github: githubSource("john/textbook", true, "0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b"),
        },
      }),
      app({
        id: "dev.john.dashboard",
        name: "Dashboard",
        version: "1.2.0",
        summary: "Personal finance charts built on Streamlit",
        runtime: "python",
        collections: ["Tools"],
        network: "optional",
        source: {
          kind: "github",
          label: "john/dashboard",
          github: githubSource("john/dashboard", true, "5e4d3c2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d"),
        },
        incoming: { id: 4, version: "1.3.0", status: "setup-failed" },
        setupLogPath: "~/Library/Application Support/Cubby/logs/dev.john.dashboard/setup.log",
        lastLaunchedAt: now - 3 * DAY,
      }),
      app({
        id: "dev.john.desktop-pet",
        name: "Desktop Pet",
        summary: "A small creature that wanders across your screen",
        runtime: "native",
        collections: ["Games"],
        lastLaunchedAt: now - 9 * DAY,
      }),
      app({
        id: "dev.john.wand",
        name: "Wand Trainer",
        version: "0.2.1",
        summary: "Record gestures and train a tiny motion model",
        runtime: "python",
        status: "installing",
        collections: ["Tools", "Learning"],
      }),
      app({
        id: "dev.john.notes",
        name: "Notes",
        version: "2.0.0",
        summary: "Plain-text notes from the terminal",
        runtime: "python",
        collections: ["Tools"],
        lastLaunchedAt: now - 20 * DAY,
      }),
      app({
        id: "dev.john.pixel",
        name: "Pixel Paint",
        summary: "A 32×32 sprite editor",
        runtime: "static",
        collections: ["Games", "Tools"],
        source: { kind: "file", label: "pixel-paint-1.0.0.cubby" },
        screenshotUrls: ["/cubby.svg", "/cubby.svg?2"],
      }),
      app({
        id: "dev.john.habits",
        name: "Habit Tracker",
        version: "0.9.0",
        summary: "Streaks and gentle reminders",
        runtime: "node",
        status: "setup-failed",
      }),
      app({
        id: "dev.john.recipes",
        name: "Recipe Box",
        summary: "Family recipes, scaled to any serving size",
        runtime: "node",
        status: "crashed",
        version: "1.1.0",
        previous: { id: 2, version: "1.0.0" },
        incoming: { id: 4, version: "1.2.0", status: "setup-failed" },
        setupLogPath: "~/Library/Application Support/Cubby/logs/dev.john.recipes/setup.log",
        lastLaunchedAt: now - 45 * DAY,
        logPath: "~/Library/Application Support/Cubby/logs/dev.john.recipes/launch.log",
        lastExit: {
          reason: "crashed",
          exitCode: 1,
          endedAt: now - 45 * DAY + 2 * HOUR,
          stderrTail: [
            "node:internal/modules/cjs/loader:1228",
            "  throw err;",
            "  ^",
            "",
            "Error: Cannot find module 'express'",
            "Require stack:",
            "- /Users/john/Library/Application Support/Cubby/apps/dev.john.recipes/1.0.0+3f2a9c1/server.js",
          ].join("\n"),
        },
      }),
  ];
  const names = [...new Set(apps.flatMap((app) => app.collections))].sort();
  return {
    location: "~/Library/Application Support/Cubby",
    schemaVersion: 2,
    sample: true,
    apps,
    collections: names.map((name, i) => ({ id: i + 1, name })),
  };
}

// Pure helpers that turn the library into what each part of the UI shows.
import type { AppStatus, AppVersion, LibraryApp, Network, RuntimeKind, Uninstalled } from "./types";

export interface SidebarGroup {
  id: string;
  title: string;
  apps: LibraryApp[];
}

/** The sidebar's lists: Favorites, if any, then every app, by name. */
export function sidebarGroups(apps: LibraryApp[]): SidebarGroup[] {
  const byName = sortApps(apps, "name");
  const groups: SidebarGroup[] = [
    { id: "favorites", title: "Favorites", apps: byName.filter((app) => app.favorite) },
    { id: "apps", title: "Apps", apps: byName },
  ];
  return groups.filter((group) => group.apps.length > 0);
}

export type SortOrder = "name" | "recent";

export function sortApps(apps: LibraryApp[], order: SortOrder): LibraryApp[] {
  const sorted = [...apps];
  switch (order) {
    case "name":
      return sorted.sort((a, b) => byText(a.name, b.name));
    case "recent":
      return sorted.sort((a, b) => (b.lastLaunchedAt ?? 0) - (a.lastLaunchedAt ?? 0) || byText(a.name, b.name));
  }
}

/**
 * How well query matches text, or null if it doesn't: every letter of the
 * query must appear in order. Consecutive letters and letters at the start
 * of a word score more, so "txb" ranks "Textbook" above "Next Build".
 */
export function fuzzyScore(query: string, text: string): number | null {
  const q = query.toLowerCase().replace(/\s+/g, "");
  const t = text.toLowerCase();
  if (q === "") {
    return 0;
  }
  let score = 0;
  let from = 0;
  let previous = -2;
  for (const ch of q) {
    const at = t.indexOf(ch, from);
    if (at < 0) {
      return null;
    }
    score += 1;
    if (at === previous + 1) {
      score += 2;
    }
    if (at === 0 || /[\s\-_./]/.test(t.charAt(at - 1))) {
      score += 3;
    }
    previous = at;
    from = at + 1;
  }
  return score - t.length * 0.01; // between equals, prefer the shorter text
}

/**
 * Apps matching query, best first, for the command palette. Names count
 * double, so an app named like the query beats one that only mentions it.
 */
export function searchApps(apps: LibraryApp[], query: string): LibraryApp[] {
  const scored: { app: LibraryApp; score: number }[] = [];
  for (const app of apps) {
    const scores = [
      2 * (fuzzyScore(query, app.name) ?? -Infinity),
      fuzzyScore(query, app.summary) ?? -Infinity,
      ...app.collections.map((c) => fuzzyScore(query, c) ?? -Infinity),
    ];
    const score = Math.max(...scores);
    if (score > -Infinity) {
      scored.push({ app, score });
    }
  }
  return scored.sort((a, b) => b.score - a.score || byText(a.app.name, b.app.name)).map(({ app }) => app);
}

/** The most recently launched apps, newest first. */
export function recentApps(apps: LibraryApp[], limit: number): LibraryApp[] {
  return sortApps(
    apps.filter((app) => app.lastLaunchedAt !== undefined),
    "recent",
  ).slice(0, limit);
}

/**
 * The app after its Play or Stop button is pressed at time now, as the
 * browser preview's sample library simulates it.
 */
export function pressPlay(app: LibraryApp, now: number): LibraryApp {
  switch (app.status) {
    case "ready":
    case "crashed":
      return { ...app, status: "running", lastLaunchedAt: now };
    case "running":
      return { ...app, status: "ready" };
    case "setup-failed":
      return { ...app, status: "installing" };
    case "installing":
    case "starting":
    case "stopping":
      return app;
  }
}

export function formatLastLaunched(at: number | undefined, now: number): string {
  if (at === undefined) {
    return "Never";
  }
  const days = calendarDaysBetween(at, now);
  if (days <= 0) {
    return "Today";
  }
  if (days === 1) {
    return "Yesterday";
  }
  if (days < 7) {
    return `${days} days ago`;
  }
  return new Date(at).toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

function calendarDaysBetween(from: number, to: number): number {
  const start = new Date(from).setHours(0, 0, 0, 0);
  const end = new Date(to).setHours(0, 0, 0, 0);
  return Math.round((end - start) / 86_400_000);
}

export const runtimeLabels: Record<RuntimeKind, string> = {
  native: "Native",
  static: "Web",
  python: "Python",
  node: "Node",
};

export const statusLabels: Record<AppStatus, string> = {
  ready: "Ready",
  installing: "Installing",
  starting: "Starting",
  running: "Running",
  stopping: "Stopping",
  crashed: "Crashed",
  "setup-failed": "Setup failed",
};

export const networkLabels: Record<Network, string> = {
  "": "Not declared",
  none: "None",
  optional: "Optional",
  required: "Required",
};

/** How the library shows an incoming version. */
export const incomingBadges = {
  installing: { kind: "installing", label: "Updating" },
  "setup-failed": { kind: "setup-failed", label: "Update failed" },
} as const;

export interface Badge {
  kind: string;
  label: string;
}

/**
 * The badges on an app's tile: its own state, or what's new for it. An update
 * that failed always gets one, since nothing else offers it again.
 */
export function appBadges(app: LibraryApp): Badge[] {
  const failed = app.incoming?.status === "setup-failed" ? [incomingBadges["setup-failed"]] : [];
  if (app.status !== "ready") {
    return [{ kind: app.status, label: statusLabels[app.status] }, ...failed];
  }
  if (app.incoming) {
    return [incomingBadges[app.incoming.status]];
  }
  return app.update ? [{ kind: "update", label: "Update" }] : [];
}

/** What's happening with an app's incoming version, if it has one. */
export function incomingLabel(app: LibraryApp): string {
  switch (app.incoming?.status) {
    case "installing":
      return `Setting up version ${app.incoming.version}…`;
    case "setup-failed":
      return `Version ${app.incoming.version} couldn't be set up`;
    case undefined:
      return "";
  }
}

/**
 * What to do before an app's versions can be switched or removed, such as
 * "Stop Serve first"; undefined if they can be now.
 */
export function versionsLocked(app: LibraryApp): string | undefined {
  switch (app.status) {
    case "starting":
    case "running":
    case "stopping":
      return `Stop ${app.name} first`;
    case "installing":
      return `Wait for ${app.name}'s setup to finish`;
    case "ready":
    case "crashed":
    case "setup-failed":
      return app.incoming?.status === "installing" ? `Wait for ${app.name}'s setup to finish` : undefined;
  }
}

/**
 * What to say after adding or updating an app; undefined if its page, which
 * shows it being set up, says it all.
 */
export function addedMessage(app: LibraryApp, unchanged: boolean): string | undefined {
  if (!unchanged) {
    return undefined;
  }
  return app.incoming?.status === "installing"
    ? `${app.name} ${app.incoming.version} is already being set up.`
    : `${app.name} ${app.version} is already in your library.`;
}

/** A version to switch to. Without a setup status, it's known to work. */
export type VersionChoice = Pick<AppVersion, "id" | "version"> & Partial<Pick<AppVersion, "setupStatus">>;

/**
 * What to say after choosing a version. One whose setup had failed is being
 * set up again first, which the app's page shows.
 */
export function usedMessage(app: LibraryApp, version: VersionChoice): string | undefined {
  return version.setupStatus === "failed"
    ? undefined
    : `${app.name} is on version ${version.version}. Its data is unchanged.`;
}

/** What to say after uninstalling an app, beyond any warning. */
export function uninstalledMessage(result: Uninstalled): string {
  const kept = result.dataDir ? ` Its data is still in ${result.dataDir}.` : "";
  return `Uninstalled ${result.name} and freed ${formatSize(result.bytes)}.${kept}`;
}

/** What to say about an uninstall that left files behind. */
export function uninstallWarning(result: Uninstalled): string {
  const kept = result.dataDir ? ` Its data was kept, in ${result.dataDir}.` : "";
  return sentence(result.warning) + kept;
}

export function formatSize(bytes: number): string {
  if (bytes >= 1 << 30) {
    return `${(bytes / (1 << 30)).toFixed(1)} GB`;
  }
  if (bytes >= 1 << 20) {
    return `${(bytes / (1 << 20)).toFixed(1)} MB`;
  }
  return bytes === 0 ? "0 KB" : `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

export function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

/** Go error text, as a sentence. */
export function sentence(text: string): string {
  const s = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(s) ? s : `${s}.`;
}

function byText(a: string, b: string): number {
  return a.localeCompare(b, undefined, { sensitivity: "base" });
}

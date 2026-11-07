// Pure helpers that turn the library into what each part of the UI shows.
import type { AppStatus, LibraryApp, Network, RuntimeKind } from "./types";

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

export type SortOrder = "name" | "recent" | "playtime";

export function sortApps(apps: LibraryApp[], order: SortOrder): LibraryApp[] {
  const sorted = [...apps];
  switch (order) {
    case "name":
      return sorted.sort((a, b) => byText(a.name, b.name));
    case "recent":
      return sorted.sort((a, b) => (b.lastLaunchedAt ?? 0) - (a.lastLaunchedAt ?? 0) || byText(a.name, b.name));
    case "playtime":
      return sorted.sort((a, b) => b.playTimeMs - a.playTimeMs || byText(a.name, b.name));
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
      return { ...app, status: "ready", playTimeMs: app.playTimeMs + now - (app.lastLaunchedAt ?? now) };
    case "setup-failed":
      return { ...app, status: "installing" };
    case "installing":
    case "starting":
    case "stopping":
      return app;
  }
}

export function formatPlayTime(ms: number): string {
  const minutes = Math.round(ms / 60_000);
  if (minutes === 0) {
    return "Not played yet";
  }
  if (minutes < 60) {
    return minutes === 1 ? "1 minute" : `${minutes} minutes`;
  }
  const hours = Math.round((ms / 3_600_000) * 10) / 10;
  return hours === 1 ? "1 hour" : `${hours} hours`;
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

function byText(a: string, b: string): number {
  return a.localeCompare(b, undefined, { sensitivity: "base" });
}

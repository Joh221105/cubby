// Pure helpers that turn the library into what each part of the UI shows.
import type { AppStatus, LibraryApp, Network, RuntimeKind } from "./types";

export interface SidebarGroup {
  id: string;
  title: string;
  apps: LibraryApp[];
}

/**
 * Groups apps for the sidebar: Running and Favorites first, then one group per
 * collection, then apps in no collection. An app can appear in several groups.
 */
export function sidebarGroups(apps: LibraryApp[], query: string): SidebarGroup[] {
  const matching = sortApps(
    apps.filter((app) => matchesQuery(app, query)),
    "name",
  );
  const collections = [...new Set(matching.flatMap((app) => app.collections))].sort(byText);

  const groups: SidebarGroup[] = [
    { id: "running", title: "Running", apps: matching.filter((app) => app.status === "running") },
    { id: "favorites", title: "Favorites", apps: matching.filter((app) => app.favorite) },
    ...collections.map((name) => ({
      id: `collection:${name}`,
      title: name,
      apps: matching.filter((app) => app.collections.includes(name)),
    })),
    { id: "uncategorized", title: "Uncategorized", apps: matching.filter((app) => app.collections.length === 0) },
  ];
  return groups.filter((group) => group.apps.length > 0);
}

/** Case-insensitive search over name, summary, and collections. */
export function matchesQuery(app: LibraryApp, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (q === "") {
    return true;
  }
  return [app.name, app.summary, ...app.collections].some((text) => text.toLowerCase().includes(q));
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

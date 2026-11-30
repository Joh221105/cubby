import { describe, expect, it } from "vitest";
import { installing, setupFailed } from "../test/apps";
import type { LibraryApp } from "./types";
import {
  addedMessage,
  appBadges,
  formatLastLaunched,
  formatSize,
  fuzzyScore,
  pressPlay,
  recentApps,
  searchApps,
  sidebarGroups,
  sortApps,
  statusLabels,
  uninstalledMessage,
  uninstallWarning,
  usedMessage,
  versionsLocked,
} from "./view";

function app(overrides: Partial<LibraryApp> & Pick<LibraryApp, "id" | "name">): LibraryApp {
  return {
    version: "1.0.0",
    summary: "",
    runtime: "static",
    status: "ready",
    favorite: false,
    collections: [],
    network: "",
    source: { kind: "folder", label: "" },
    accessLost: false,
    addedAt: 0,
    screenshotUrls: [],
    readmePath: undefined,
    ...overrides,
  };
}

const serve = app({ id: "serve", name: "Serve", collections: ["Games"], favorite: true, status: "running", lastLaunchedAt: 300 });
const book = app({ id: "book", name: "textbook", summary: "Live examples", collections: ["Learning", "Games"], lastLaunchedAt: 200 });
const notes = app({ id: "notes", name: "Notes" });
const apps = [serve, book, notes];

describe("sidebarGroups", () => {
  it("lists favorites, then every app by name", () => {
    expect(sidebarGroups(apps).map((g) => [g.title, g.apps.map((a) => a.id)])).toEqual([
      ["Favorites", ["serve"]],
      ["Apps", ["notes", "serve", "book"]],
    ]);
  });

  it("leaves out Favorites when there are none, and everything when the library is empty", () => {
    expect(sidebarGroups([notes]).map((g) => g.title)).toEqual(["Apps"]);
    expect(sidebarGroups([])).toEqual([]);
  });
});

describe("fuzzyScore and searchApps", () => {
  it("matches letters in order", () => {
    expect(fuzzyScore("bo", "BigO")).not.toBeNull();
    expect(fuzzyScore("txb", "Interactive Textbook")).not.toBeNull();
    expect(fuzzyScore("ob", "BigO")).toBeNull();
    expect(fuzzyScore("", "anything")).toBe(0);
  });

  it("prefers word starts and runs of letters", () => {
    const score = (q: string, text: string) => fuzzyScore(q, text) ?? -Infinity;
    expect(score("tex", "Textbook")).toBeGreaterThan(score("tex", "The extra"));
    expect(score("serv", "Serve")).toBeGreaterThan(score("serv", "Desktop observer"));
  });

  it("ranks name matches above summary matches", () => {
    const tools = app({ id: "t", name: "Toolbox", summary: "" });
    const mention = app({ id: "m", name: "Notes", summary: "toolbox notes" });
    expect(searchApps([mention, tools], "toolbox").map((a) => a.id)).toEqual(["t", "m"]);
    expect(searchApps([mention, tools], "zzz")).toEqual([]);
  });
});

describe("sortApps", () => {
  it("sorts by name or recency, breaking ties by name", () => {
    expect(sortApps(apps, "name").map((a) => a.id)).toEqual(["notes", "serve", "book"]);
    expect(sortApps(apps, "recent").map((a) => a.id)).toEqual(["serve", "book", "notes"]);
  });

  it("doesn't modify its input", () => {
    const input = [...apps];
    sortApps(input, "recent");
    expect(input).toEqual(apps);
  });
});

describe("recentApps", () => {
  it("lists launched apps, newest first, up to the limit", () => {
    expect(recentApps(apps, 5).map((a) => a.id)).toEqual(["serve", "book"]);
    expect(recentApps(apps, 1).map((a) => a.id)).toEqual(["serve"]);
  });
});

describe("pressPlay", () => {
  it("starts a ready app and stops a running one", () => {
    const started = pressPlay(notes, 1_000);
    expect(started).toMatchObject({ status: "running", lastLaunchedAt: 1_000 });
    expect(pressPlay(started, 61_000)).toMatchObject({ status: "ready", lastLaunchedAt: 1_000 });
  });

  it("launches a crashed app again", () => {
    expect(pressPlay(app({ id: "c", name: "C", status: "crashed" }), 5)).toMatchObject({ status: "running", lastLaunchedAt: 5 });
  });

  it("retries a failed setup and ignores presses while installing", () => {
    const failed = app({ id: "f", name: "F", status: "setup-failed" });
    expect(pressPlay(failed, 1)).toMatchObject({ status: "installing" });
    const installing = app({ id: "i", name: "I", status: "installing" });
    expect(pressPlay(installing, 1)).toBe(installing);
  });
});

describe("formatLastLaunched", () => {
  const now = new Date(2026, 10, 7, 15, 0).getTime();
  it.each([
    [undefined, "Never"],
    [new Date(2026, 10, 7, 9, 0).getTime(), "Today"],
    [new Date(2026, 10, 6, 23, 0).getTime(), "Yesterday"],
    [new Date(2026, 10, 3, 12, 0).getTime(), "4 days ago"],
  ])("formats %s as %s", (at, want) => {
    expect(formatLastLaunched(at, now)).toBe(want);
  });

  it("shows a date for older launches", () => {
    expect(formatLastLaunched(new Date(2026, 8, 20).getTime(), now)).toMatch(/20/);
  });
});

describe("incoming versions", () => {
  const updating = app({ id: "u", name: "U", incoming: installing });
  const failed = app({ id: "u", name: "U", incoming: setupFailed });

  it("are badged after the app's own state, and before available updates", () => {
    const update = { ref: "v2", commit: "abc" };
    const labels = (a: LibraryApp) => appBadges(a).map((badge) => badge.label);
    expect(labels({ ...updating, update })).toEqual(["Updating"]);
    expect(labels({ ...updating, status: "running" })).toEqual(["Running"]);
    expect(labels({ ...notes, update })).toEqual(["Update"]);
    expect(labels(notes)).toEqual([]);
  });

  it("always have a badge if they failed, whatever the app is doing", () => {
    for (const status of Object.keys(statusLabels) as LibraryApp["status"][]) {
      const labels = appBadges({ ...failed, status }).map((badge) => badge.label);
      expect(labels).toEqual(status === "ready" ? ["Update failed"] : [statusLabels[status], "Update failed"]);
    }
  });

  it("lock the app's versions only while they're being set up", () => {
    expect(versionsLocked(updating)).toBe("Wait for U's setup to finish");
    expect(versionsLocked(failed)).toBeUndefined();
    expect(versionsLocked({ ...failed, status: "stopping" })).toBe("Stop U first");
    expect(versionsLocked({ ...notes, status: "installing" })).toBe("Wait for Notes's setup to finish");
    expect(versionsLocked({ ...notes, status: "setup-failed" })).toBeUndefined();
  });

  it("are what adding an app again is about", () => {
    expect(addedMessage(updating, true)).toBe("U 1.1.0 is already being set up.");
    expect(addedMessage(updating, false)).toBeUndefined(); // its page says it all
    expect(addedMessage(failed, true)).toBe("U 1.0.0 is already in your library.");
    expect(addedMessage(notes, false)).toBeUndefined();
  });

  it("aren't reported as used until they're set up", () => {
    expect(usedMessage(notes, { id: 2, version: "1.1.0", setupStatus: "failed" })).toBeUndefined();
    expect(usedMessage(notes, { id: 2, version: "1.1.0" })).toBe("Notes is on version 1.1.0. Its data is unchanged.");
  });
});

describe("sizes", () => {
  it.each([
    [0, "0 KB"],
    [1, "1 KB"],
    [2048, "2 KB"],
    [5.5 * 1024 * 1024, "5.5 MB"],
    [2.25 * 1024 ** 3, "2.3 GB"],
    [2048 * 1024 ** 3, "2048.0 GB"],
  ])("formats %d as %s", (bytes, want) => {
    expect(formatSize(bytes)).toBe(want);
  });

  it("are in what's said after uninstalling", () => {
    expect(uninstalledMessage({ name: "U", bytes: 2048, dataDir: "", warning: "" })).toBe("Uninstalled U and freed 2 KB.");
    expect(uninstalledMessage({ name: "U", bytes: 2048, dataDir: "/data/u", warning: "" })).toContain("still in /data/u.");
    const partial = { name: "U", bytes: 2048, warning: "u is uninstalled, but a file is in use" };
    expect(uninstallWarning({ ...partial, dataDir: "/data/u" })).toBe(
      "U is uninstalled, but a file is in use. Its data was kept, in /data/u.",
    );
    expect(uninstallWarning({ ...partial, dataDir: "" })).toBe("U is uninstalled, but a file is in use.");
  });
});

import { describe, expect, it } from "vitest";
import type { LibraryApp } from "./types";
import {
  formatLastLaunched,
  formatPlayTime,
  fuzzyScore,
  matchesQuery,
  pressPlay,
  recentApps,
  searchApps,
  sidebarGroups,
  sortApps,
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
    addedAt: 0,
    playTimeMs: 0,
    screenshotUrls: [],
    readmePath: undefined,
    ...overrides,
  };
}

const serve = app({ id: "serve", name: "Serve", collections: ["Games"], favorite: true, status: "running", lastLaunchedAt: 300, playTimeMs: 10 });
const book = app({ id: "book", name: "textbook", summary: "Live examples", collections: ["Learning", "Games"], lastLaunchedAt: 200, playTimeMs: 50 });
const notes = app({ id: "notes", name: "Notes", playTimeMs: 50 });
const apps = [serve, book, notes];

describe("sidebarGroups", () => {
  const collections = [
    { id: 1, name: "Games" },
    { id: 2, name: "Learning" },
    { id: 3, name: "Empty" },
  ];
  const now = 1_000;

  it("orders Running, Favorites, Recents, collections, then All apps", () => {
    const groups = sidebarGroups(apps, collections, "", now);
    expect(groups.map((g) => [g.title, g.apps.map((a) => a.id)])).toEqual([
      ["Running", ["serve"]],
      ["Favorites", ["serve"]],
      ["Recents", ["serve", "book"]],
      ["Games", ["serve", "book"]],
      ["Learning", ["book"]],
      ["Empty", []],
      ["All apps", ["notes", "serve", "book"]],
    ]);
    expect(groups.find((g) => g.title === "Games")?.collectionId).toBe(1);
  });

  it("leaves out apps launched more than 30 days ago from Recents", () => {
    const later = 31 * 86_400_000 + 300;
    expect(sidebarGroups(apps, [], "", later).map((g) => g.title)).not.toContain("Recents");
  });

  it("drops groups that the search leaves empty, including collections", () => {
    expect(sidebarGroups(apps, collections, "examples", now).map((g) => g.title)).toEqual([
      "Recents",
      "Games",
      "Learning",
      "All apps",
    ]);
    expect(sidebarGroups(apps, collections, "nothing matches", now)).toEqual([]);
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

describe("matchesQuery", () => {
  it("searches names, summaries, and collections without case", () => {
    expect(matchesQuery(book, "TEXT")).toBe(true);
    expect(matchesQuery(book, "live")).toBe(true);
    expect(matchesQuery(book, "learn")).toBe(true);
    expect(matchesQuery(book, "  ")).toBe(true);
    expect(matchesQuery(book, "serve")).toBe(false);
  });
});

describe("sortApps", () => {
  it("sorts by name, recency, or play time, breaking ties by name", () => {
    expect(sortApps(apps, "name").map((a) => a.id)).toEqual(["notes", "serve", "book"]);
    expect(sortApps(apps, "recent").map((a) => a.id)).toEqual(["serve", "book", "notes"]);
    expect(sortApps(apps, "playtime").map((a) => a.id)).toEqual(["notes", "book", "serve"]);
  });

  it("doesn't modify its input", () => {
    const input = [...apps];
    sortApps(input, "playtime");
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
  it("starts a ready app and stops a running one, adding the session to play time", () => {
    const started = pressPlay(notes, 1_000);
    expect(started).toMatchObject({ status: "running", lastLaunchedAt: 1_000 });
    expect(pressPlay(started, 61_000)).toMatchObject({ status: "ready", playTimeMs: 50 + 60_000 });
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

describe("formatPlayTime", () => {
  it.each([
    [0, "Not played yet"],
    [60_000, "1 minute"],
    [42 * 60_000, "42 minutes"],
    [3_600_000, "1 hour"],
    [12.44 * 3_600_000, "12.4 hours"],
  ])("formats %d ms as %s", (ms, want) => {
    expect(formatPlayTime(ms)).toBe(want);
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

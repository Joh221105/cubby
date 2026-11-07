// A made-up library for designing the UI in a browser (`npm run dev`).
// It is only loaded in development, never in the desktop app.
import type { LibraryClient } from "./client";
import type { Library, LibraryApp } from "./types";
import { pressPlay } from "./view";

/**
 * A client backed by the sample library. Play and Stop are simulated, and
 * Add app always fails with sample errors, so the error panel can be designed.
 */
export function sampleClient(now: number): LibraryClient {
  let library = sampleLibrary(now);
  const listeners = new Set<() => void>();
  const press = async (id: string) => {
    library = { ...library, apps: library.apps.map((app) => (app.id === id ? pressPlay(app, Date.now()) : app)) };
    listeners.forEach((listener) => listener());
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
    retrySetup: press,
    openLog: async () => undefined,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;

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
    playTimeMs: 0,
    ...a,
  });

  return {
    location: "~/Library/Application Support/Cubby",
    schemaVersion: 1,
    sample: true,
    apps: [
      app({
        id: "dev.john.serve",
        name: "Serve",
        version: "0.4.0",
        summary: "Cooking roguelike with a match-3 core",
        runtime: "node",
        favorite: true,
        collections: ["Games"],
        source: { kind: "github", label: "john/serve" },
        lastLaunchedAt: now - 2 * HOUR,
        playTimeMs: 41.5 * HOUR,
      }),
      app({
        id: "dev.john.textbook",
        name: "Interactive Textbook",
        summary: "Chapters with live, editable examples",
        runtime: "static",
        favorite: true,
        collections: ["Learning"],
        network: "none",
        lastLaunchedAt: now - 1 * DAY,
        playTimeMs: 12.2 * HOUR,
      }),
      app({
        id: "dev.john.dashboard",
        name: "Dashboard",
        version: "1.2.0",
        summary: "Personal finance charts built on Streamlit",
        runtime: "python",
        collections: ["Tools"],
        network: "optional",
        lastLaunchedAt: now - 3 * DAY,
        playTimeMs: 5 * HOUR,
      }),
      app({
        id: "dev.john.desktop-pet",
        name: "Desktop Pet",
        summary: "A small creature that wanders across your screen",
        runtime: "native",
        collections: ["Games"],
        lastLaunchedAt: now - 9 * DAY,
        playTimeMs: 2.3 * HOUR,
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
        playTimeMs: 40 * 60 * 1000,
      }),
      app({
        id: "dev.john.pixel",
        name: "Pixel Paint",
        summary: "A 32×32 sprite editor",
        runtime: "static",
        collections: ["Games", "Tools"],
        source: { kind: "file", label: "pixel-paint-1.0.0.cubby" },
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
        lastLaunchedAt: now - 45 * DAY,
        playTimeMs: 3 * HOUR,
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
    ],
  };
}

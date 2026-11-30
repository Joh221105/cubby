// @vitest-environment happy-dom
// Whole flows, against the sample library `npm run dev` shows.
import { act } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { button, click, describedBy, find, findAll, press, render, text, wait } from "./test/dom";

const SETUP_TIME = 4000;

beforeEach(() => {
  vi.resetModules();
});

async function open(app?: string) {
  const { default: App } = await import("./App"); // with a sample library of its own
  await render(<App />);
  await act(() => vi.dynamicImportSettled()); // the sample library's
  await wait(0);
  if (app) {
    const row = [...document.querySelectorAll<HTMLElement>(".sidebar .row")].find((r) => r.querySelector(".row__name")?.textContent === app);
    if (!row) {
      throw new Error(`no ${app} in the sidebar`);
    }
    await click(row);
    await wait(0);
  }
}

const names = () => [...document.querySelectorAll(".sidebar [aria-expanded] + .group__apps .row__name")].map((el) => el.textContent);
const notice = () => document.querySelector(".notice")?.textContent ?? "";
const stat = (label: string) => [...document.querySelectorAll(".stat")].find((s) => s.textContent?.startsWith(label))?.textContent;

describe("the library", () => {
  it("marks apps being updated, and updates that failed", async () => {
    await open();
    const states = Object.fromEntries(
      [...document.querySelectorAll(".sidebar .row")].map((row) => [
        row.querySelector(".row__name")?.textContent,
        row.querySelector(".row__state")?.textContent ?? row.querySelector(".row__update")?.getAttribute("aria-label"),
      ]),
    );
    expect(states).toMatchObject({
      Serve: "Updating",
      Dashboard: "Update failed",
      "Recipe Box": "Update failed",
      "Interactive Textbook": "Update available",
    });
    const badges = (name: string) =>
      [...(find(".grid .capsule__open", `Open ${name}`).parentElement?.querySelectorAll(".badge") ?? [])].map((b) => b.textContent);
    expect(badges("Serve")).toEqual(["Updating"]);
    expect(badges("Dashboard")).toEqual(["Update failed"]);
    expect(badges("Recipe Box")).toEqual(["Crashed", "Update failed"]);
    expect(describedBy(find(".grid .capsule__open", "Open Dashboard"))).toBe("Update failed");
  });

  it("marks a failed update even while its app runs", async () => {
    await open("Dashboard");
    await click(button("Play"));
    const row = document.querySelector(".sidebar .row.is-selected");
    expect(row?.querySelector(".row__state")?.textContent).toBe("Running");
    expect(row?.querySelector("[role=img]")?.getAttribute("aria-label")).toBe("Update failed");
    await click(button("Home"));
    expect(describedBy(find(".grid .capsule__open", "Open Dashboard"))).toBe("Running Update failed");
  });
});

describe("incoming versions", () => {
  it("retries a failed one from GitHub, which takes over when it's ready", async () => {
    await open("Dashboard");
    await click(button("Retry setup"));
    expect(text()).toContain("Setting up version 1.3.0…");
    await click(button("Play"));
    expect(stat("Status")).toBe("StatusRunning");
    await click(button("Stop"));

    await wait(SETUP_TIME);
    expect(text()).not.toContain("version 1.3.0…");
    expect(find("section", "Versions").textContent).toMatch(/^Versions1\.3\.0.*Current1\.2\.0/);
  });

  it("dismisses a failed one, which can still be used later", async () => {
    await open("Dashboard");
    await click(button("Dismiss"));
    expect(findAll("section", "Update failed")).toEqual([]);
    expect(find("section", "Versions").textContent).toContain("Setup failed");

    await click(button("Set up and use version 1.3.0"));
    expect(text()).toContain("Dashboard stays on version 1.2.0 until it's ready.");
    expect(notice()).toBe("");
    await wait(SETUP_TIME);
    expect(find("section", "Versions").textContent).toMatch(/^Versions1\.3\.0.*Current1\.2\.0/);
  });

  it("shows an update from a folder by its own version", async () => {
    await open("Notes");
    await click(button("Update from folder"));
    expect(text()).toContain("Setting up version 2.1.0…");
    await click(button("Update from folder"));
    expect(notice()).toContain("Notes 2.1.0 is already being set up.");
    await wait(SETUP_TIME);
    await click(button("Update from folder"));
    expect(notice()).toContain("Notes already matches its folder.");
  });
});

describe("uninstalling", () => {
  it("leaves the app's page and says where its data is", async () => {
    await open("Notes");
    await click(button("Uninstall…"));
    await click(button("Uninstall, keep data"));
    await wait(1000);
    expect(names()).not.toContain("Notes");
    expect(notice()).toContain("Uninstalled Notes and freed 46.1 MB. Its data is still in ~/Library/Application Support/Cubby/data/dev.john.notes.");
    expect(findAll("[role=dialog]", "Uninstall Notes?")).toEqual([]);
    expect(document.activeElement?.tagName).toBe("MAIN"); // the button that had focus is gone
  });

  it("warns about files that stayed", async () => {
    await open("Pixel Paint");
    await click(button("Uninstall…"));
    await click(find("input", "Delete its data too"));
    await click(button("Uninstall and delete data"));
    await wait(1000);
    expect(names()).not.toContain("Pixel Paint");
    expect(document.querySelector(".notice[role=alert]")?.textContent).toContain("some of its files couldn't be removed");
  });

  it("keeps an app it can't uninstall", async () => {
    await open("Desktop Pet");
    await click(button("Uninstall…"));
    await click(button("Uninstall, keep data"));
    await wait(1000);
    expect(document.querySelector("[role=dialog] [role=alert]")?.textContent).toContain("connect it.");
    await press("Escape");
    expect(names()).toContain("Desktop Pet");
    expect(document.activeElement).toBe(button("Uninstall…"));
  });

  it("isn't offered while the app runs or is being set up", async () => {
    await open("Serve");
    expect(button("Uninstall…").disabled).toBe(true);
    await open("Notes");
    await click(button("Play"));
    expect(describedBy(button("Uninstall…"))).toBe("Stop Notes first to uninstall it.");
  });
});

describe("freeing up space", () => {
  it("previews, removes, and reports, with the palette out of the way", async () => {
    await open();
    await click(button("Free up space…"));
    await press("k", { metaKey: true });
    expect(findAll("[role=dialog]", "Find an app")).toEqual([]);
    await wait(1000);
    await click(button("Free up 1.9 GB"));
    await wait(1000);
    expect(text()).toContain("Removed 6 items and freed 1.5 GB.");
    expect(document.querySelector("[role=alert]")?.textContent).toBe("Removing Serve 0.2.0: another program has it open.");
    await click(button("Close"));
    expect(document.activeElement).toBe(button("Free up space…"));
  });
});

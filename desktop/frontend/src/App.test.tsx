// @vitest-environment happy-dom
// Whole flows, against the sample library `npm run dev` shows.
import { act } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { button, click, describedBy, find, findAll, press, pressEnter, render, text, wait } from "./test/dom";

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
    await select(app);
  }
}

async function select(app: string) {
  const row = [...document.querySelectorAll<HTMLElement>(".sidebar .row")].find((r) => r.querySelector(".row__name")?.textContent === app);
  if (!row) {
    throw new Error(`no ${app} in the sidebar`);
  }
  await click(row);
  await wait(0);
}

/** Opens a cubby:// link to a repository. */
const openLink = (repo: string) => act(async () => (window as Window & { cubbyOpen?: (target: string) => void }).cubbyOpen?.(repo));
const dialogs = () =>
  [...document.querySelectorAll("[role=dialog]")].map((d) => d.querySelector("h2, h3")?.textContent?.trim() ?? d.getAttribute("aria-label"));

const names = () => [...document.querySelectorAll(".sidebar [aria-expanded] + .group__apps .row__name")].map((el) => el.textContent);
const notice = () => document.querySelector(".notice")?.textContent ?? "";
const status = () => document.querySelector(".status-pill")?.textContent ?? "";
/** Chooses from the app page's "•••" menu. */
const choose = async (item: string) => {
  await click(button("More actions"));
  await click(button(item));
};
/** The app page's Versions panel, on its Developer & Setup tab. */
const versions = async () => {
  if (!document.getElementById("panel-developer")) {
    await click(button("Developer & Setup"));
  }
  return find("section", "Versions");
};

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
    await click(button("Library Home"));
    expect(describedBy(find(".grid .capsule__open", "Open Dashboard"))).toBe("Running Update failed");
  });
});

describe("incoming versions", () => {
  it("retries a failed one from GitHub, which takes over when it's ready", async () => {
    await open("Dashboard");
    await click(button("Retry setup"));
    expect(text()).toContain("Setting up version 1.3.0…");
    await click(button("Play"));
    expect(status()).toContain("Running");
    await click(button("Stop"));

    await wait(SETUP_TIME);
    expect(text()).not.toContain("version 1.3.0…");
    expect((await versions()).textContent).toMatch(/^Versions1\.3\.0.*Current1\.2\.0/);
  });

  it("dismisses a failed one, which can still be used later", async () => {
    await open("Dashboard");
    await click(button("Dismiss"));
    expect(findAll("section", "Update failed")).toEqual([]);
    expect((await versions()).textContent).toContain("Setup failed");

    await click(button("Set up and use version 1.3.0"));
    expect(text()).toContain("Dashboard stays on version 1.2.0 until it's ready.");
    expect(notice()).toBe("");
    await wait(SETUP_TIME);
    expect((await versions()).textContent).toMatch(/^Versions1\.3\.0.*Current1\.2\.0/);
  });

  it("shows an update from a folder by its own version", async () => {
    await open("Notes");
    await choose("Update from folder");
    expect(text()).toContain("Setting up version 2.1.0…");
    await choose("Update from folder");
    expect(notice()).toContain("Notes 2.1.0 is already being set up.");
    await wait(SETUP_TIME);
    await choose("Update from folder");
    expect(notice()).toContain("Notes already matches its folder.");
  });
});

describe("uninstalling", () => {
  it("leaves the app's page and says where its data is", async () => {
    await open("Notes");
    await choose("Uninstall…");
    await click(button("Uninstall, keep data"));
    await wait(1000);
    expect(names()).not.toContain("Notes");
    expect(notice()).toContain("Uninstalled Notes and freed 46.1 MB. Its data is still in ~/Library/Application Support/Cubby/data/dev.john.notes.");
    expect(findAll("[role=dialog]", "Uninstall Notes?")).toEqual([]);
    expect(document.activeElement?.tagName).toBe("MAIN"); // the button that had focus is gone
  });

  it("scrolls back to the top, as when leaving a page any other way", async () => {
    await open("Notes");
    await choose("Uninstall…");
    const scrollTo = vi.spyOn(Element.prototype, "scrollTo");
    await click(button("Uninstall, keep data"));
    await wait(1000);
    expect(scrollTo).toHaveBeenCalledWith({ top: 0 });
    scrollTo.mockRestore();
  });

  it("stays on another app's page that's been opened meanwhile", async () => {
    await open("Notes");
    await choose("Uninstall…");
    await click(button("Uninstall, keep data"));
    await select("Pixel Paint");
    await wait(1000);
    expect(names()).not.toContain("Notes");
    expect(find(".hero h1", "Pixel Paint")).toBeTruthy();
  });

  it("warns about files that stayed", async () => {
    await open("Pixel Paint");
    await choose("Uninstall…");
    await click(find("input", "Delete its data too"));
    await click(button("Uninstall and delete data"));
    await wait(1000);
    expect(names()).not.toContain("Pixel Paint");
    expect(document.querySelector(".notice[role=alert]")?.textContent).toContain("some of its files couldn't be removed");
    expect(document.querySelector(".notice[role=alert]")?.textContent).not.toContain("data was kept");
  });

  it("says the data was kept, and where, even if files stayed", async () => {
    await open("Pixel Paint");
    await choose("Uninstall…");
    await click(button("Uninstall, keep data"));
    await wait(1000);
    expect(document.querySelector(".notice[role=alert]")?.textContent).toContain(
      "paint.log is in use. Its data was kept, in ~/Library/Application Support/Cubby/data/dev.john.pixel.",
    );
  });

  it("keeps an app it can't uninstall", async () => {
    await open("Desktop Pet");
    await choose("Uninstall…");
    await click(button("Uninstall, keep data"));
    await wait(1000);
    expect(document.querySelector("[role=dialog] [role=alert]")?.textContent).toContain("connect it.");
    await press("Escape");
    expect(names()).toContain("Desktop Pet");
    expect(document.activeElement).toBe(button("More actions"));
  });

  it("isn't offered while the app runs or is being set up", async () => {
    await open("Serve");
    await click(button("More actions"));
    expect(button("Uninstall…").disabled).toBe(true);
    await open("Notes");
    await click(button("Play"));
    await click(button("More actions"));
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
    expect(text()).toContain("Removed 5 items and freed 1.1 GB.");
    expect(text()).toContain("Left alone, as it's in use again or already gone: Serve 0.3.0.");
    expect(document.querySelector("[role=alert]")?.textContent).toBe("Removing Serve 0.2.0: another program has it open.");
    await click(button("Close"));
    expect(document.activeElement).toBe(button("Free up space…"));
  });
});

describe("a link opened while something else is open", () => {
  it("waits for a dialog to close, and is then shown", async () => {
    await open("Notes");
    await choose("Uninstall…");
    await openLink("john/one");
    await openLink("john/two");
    await wait(1000);
    expect(dialogs()).toEqual(["Uninstall Notes?"]);
    expect(document.querySelector("[role=dialog]")?.contains(document.activeElement)).toBe(true);

    await press("Escape");
    expect(dialogs()).toEqual(["Install from GitHub"]);
    await wait(1000);
    expect(text()).toContain("github.com/john/one");
    expect(document.querySelector("[role=dialog]")?.contains(document.activeElement)).toBe(true);
    await press("Escape");
    expect(dialogs()).toEqual(["Install from GitHub"]);
    await wait(1000);
    expect(text()).toContain("github.com/john/two");
    expect(text()).not.toContain("github.com/john/one");
    await press("Escape");
    expect(dialogs()).toEqual([]);
    expect(names()).toContain("Notes");
  });

  it("is shown once what was being done is done", async () => {
    await open("Notes");
    await choose("Uninstall…");
    await click(button("Uninstall, keep data"));
    await openLink("john/one");
    expect(dialogs()).toEqual(["Uninstall Notes?"]);
    await wait(2000);
    expect(dialogs()).toEqual(["Install from GitHub"]);
    expect(names()).not.toContain("Notes");
  });

  it("isn't accepted or dropped by keys and clicks meant for the dialog before it", async () => {
    await open("Notes");
    const before = names();
    await choose("Uninstall…");
    await openLink("john/one");
    act(() => button("Cancel").focus());
    await pressEnter();
    expect(dialogs()).toEqual(["Install from GitHub"]);
    // Enter is still held, and Escape, and the second click of a double click.
    const keepAtIt = async () => {
      await pressEnter({ repeat: true });
      await press("Escape", { repeat: true });
      await act(async () => document.querySelector(".modal__backdrop")?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true })));
    };
    await keepAtIt();
    for (let i = 0; i < 30; i++) {
      await pressEnter({ repeat: true });
      await press("Escape", { repeat: true });
      await wait(100);
    }
    expect(text()).toContain("github.com/john/one");
    expect(dialogs()).toEqual(["Install from GitHub"]);
    expect(names()).toEqual(before);

    await click(button("Install")); // which does it when it's meant
    await wait(1000);
    expect(names()).toContain("One");
    expect(names()).toHaveLength(before.length + 1);
  });

  it("isn't accepted by Enter from the palette either", async () => {
    await open();
    const before = names();
    await press("k", { metaKey: true });
    await openLink("john/one");
    await press("Enter");
    expect(dialogs()).toEqual(["Install from GitHub"]);
    for (let i = 0; i < 30; i++) {
      await pressEnter({ repeat: i % 2 === 0 });
      await wait(100);
    }
    expect(text()).toContain("github.com/john/one");
    expect(names()).toEqual(before);
  });

  it("waits for a screenshot, the palette, and freeing up space", async () => {
    await open("Pixel Paint");
    await click(document.querySelector<HTMLElement>(".shots__thumb") ?? document.body);
    await openLink("john/one");
    expect(dialogs()).toEqual(["Screenshot"]);
    await press("ArrowRight");
    expect(document.querySelector<HTMLImageElement>(".lightbox img")?.alt).toBe("Screenshot 2 of 2");
    await press("k", { metaKey: true });
    expect(dialogs()).toEqual(["Screenshot"]);
    await press("Escape");
    expect(dialogs()).toEqual(["Install from GitHub"]);
    await press("k", { metaKey: true });
    expect(dialogs()).toEqual(["Install from GitHub"]);
    await press("Escape");

    await press("k", { metaKey: true });
    await openLink("john/two");
    expect(dialogs()).toEqual(["Find an app"]);
    await press("Escape");
    expect(dialogs()).toEqual(["Install from GitHub"]);
    await press("Escape");

    await click(button("Free up space…"));
    await openLink("john/three");
    expect(dialogs()).toEqual(["Free up space"]);
    await press("Escape");
    expect(dialogs()).toEqual(["Install from GitHub"]);
  });

  it("is shown over a menu, which keeps its keys until it's done", async () => {
    await open("Notes");
    await click(button("Share"));
    await openLink("john/one");
    expect(dialogs()).toEqual(["Share Notes", "Install from GitHub"]);
    await press("Escape");
    expect(dialogs()).toEqual(["Share Notes"]);
    await press("Escape");
    expect(dialogs()).toEqual([]);
  });
});

it("leaves the rest of the window out of reach while a dialog is open", async () => {
  await open("Notes");
  const app = document.querySelector(".app");
  expect(app?.hasAttribute("inert")).toBe(false);
  await choose("Uninstall…");
  expect(app?.hasAttribute("inert")).toBe(true);
  expect(app?.querySelector("[aria-modal]")).toBeNull();
  await press("Escape");
  expect(app?.hasAttribute("inert")).toBe(false);
});

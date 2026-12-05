// @vitest-environment happy-dom
import { act } from "react";
import { describe, expect, it, vi } from "vitest";
import type { AppVersion, LibraryApp } from "../library/types";
import { installing, sampleApp, setupFailed } from "../test/apps";
import { button, click, describedBy, find, findAll, pressEnter, render, text } from "../test/dom";
import { AppPage, type AppPageActions } from "./AppPage";

function version(id: number, changes: Partial<AppVersion>): AppVersion {
  return {
    id,
    version: "1.0.0",
    importedAt: 0,
    source: { kind: "folder", label: "" },
    setupStatus: "ready",
    current: false,
    ...changes,
  };
}

async function show(app: LibraryApp, versions: AppVersion[] = []) {
  const actions = {
    onPlay: vi.fn(),
    onOpenLog: vi.fn(),
    onOpenSetupLog: vi.fn(),
    onToggleFavorite: vi.fn(),
    onAddToCollection: vi.fn(),
    onRemoveFromCollection: vi.fn(),
    onOpenExternal: vi.fn(),
    onViewScreenshot: vi.fn(),
    onReviewUpdate: vi.fn(),
    onCheckForUpdates: vi.fn(),
    onCopy: vi.fn(),
    onUseVersion: vi.fn(),
    onRetrySetup: vi.fn(),
    onDismissIncoming: vi.fn(),
    onUninstall: vi.fn(),
    onUpdateFromSource: vi.fn(),
    onExport: vi.fn(),
    onShowFile: vi.fn(),
    loadReadme: vi.fn(async () => ""),
    loadVersions: vi.fn(async () => versions),
  } satisfies AppPageActions;
  await render(<AppPage app={app} collections={[]} now={0} actions={actions} />);
  return actions;
}

const announced = () => document.querySelector("[role=status]")?.textContent;

describe("an app with an incoming version", () => {
  const update = { ref: "v1.1.0", commit: "4f2a9c1e8b7d" };

  it("says it's being set up, and stays playable", async () => {
    const actions = await show(sampleApp({ incoming: installing, update, setupLogPath: "setup.log" }));
    expect(announced()).toBe("Setting up version 1.1.0…");
    expect(text()).toContain("Serve stays on version 1.0.0 until it's ready.");
    expect(findAll("section", "Update available")).toEqual([]); // it's this one

    await click(button("Play"));
    expect(actions.onPlay).toHaveBeenCalled();
    await click(button("Open setup log"));
    expect(actions.onOpenSetupLog).toHaveBeenCalledTimes(1);
    await click(button("More actions"));
    expect(findAll("button", "Open setup log")).toHaveLength(2); // here, and in the menu
    expect(findAll("button", "Retry setup")).toEqual([]);
    expect(findAll("button", "Dismiss")).toEqual([]);
  });

  it("can't be uninstalled or rolled back meanwhile, and says why", async () => {
    await show(
      sampleApp({
        incoming: installing,
        status: "crashed",
        lastExit: { reason: "crashed", endedAt: 0, stderrTail: "" },
        previous: { id: 3, version: "0.9.0" },
      }),
    );
    await click(button("More actions"));
    expect(button("Uninstall…").disabled).toBe(true);
    expect(describedBy(button("Uninstall…"))).toBe("Wait for Serve's setup to finish to uninstall it.");
    expect(text()).toContain("Last launch crashed");
    expect(findAll("button", "Roll back to 0.9.0")).toEqual([]);
  });

  it("offers to retry or dismiss one that failed", async () => {
    const app = sampleApp({ incoming: setupFailed, update, setupLogPath: "setup.log" });
    const actions = await show(app);
    expect(announced()).toBe("Version 1.1.0 couldn't be set up");
    expect(text()).toContain("Serve is still on version 1.0.0, and its data is unchanged.");
    expect(button("Play").disabled).toBe(false);
    expect(findAll("section", "Update available")).toHaveLength(1); // maybe a newer one

    await click(button("Retry setup"));
    expect(actions.onRetrySetup).toHaveBeenCalledWith(app);
    await click(button("Dismiss"));
    expect(actions.onDismissIncoming).toHaveBeenCalledWith(app);
    expect(actions.onPlay).not.toHaveBeenCalled();
  });

  it("offers to retry a GitHub update that failed, which isn't offered as an update again", async () => {
    const app = sampleApp({
      incoming: setupFailed,
      update: undefined,
      source: {
        kind: "github",
        label: "john/serve",
        github: { repo: "john/serve", ref: "", commit: "9b8c7d6", private: true, shareLink: "", url: "" },
      },
    });
    const actions = await show(app);
    expect(findAll("section", "Update available")).toEqual([]);
    await click(button("Retry setup"));
    expect(actions.onRetrySetup).toHaveBeenCalledWith(app);
    expect(actions.onReviewUpdate).not.toHaveBeenCalled();

    await show({ ...app, accessLost: true }); // the copy is already here, so it still works
    expect(button("Retry setup").disabled).toBe(false);
  });

  it("isn't retried, and the app isn't started, by a key held since before", async () => {
    // Such as Enter in the palette, which gives focus back as it closes.
    const failed = version(2, { version: "1.1.0", setupStatus: "failed" });
    const actions = await show(sampleApp({ incoming: setupFailed }), [failed, version(1, { current: true })]);
    await click(button("Developer & Setup")); // the versions are there; the notice and Play are on every tab
    for (const [name, action] of [
      ["Retry setup", actions.onRetrySetup],
      ["Set up and use version 1.1.0", actions.onUseVersion],
      ["Play", actions.onPlay],
    ] as const) {
      act(() => button(name).focus());
      await pressEnter({ repeat: true });
      expect(action).not.toHaveBeenCalled();
      await pressEnter();
      expect(action).toHaveBeenCalledTimes(1);
    }
  });

  it("can be retried or dismissed while the app runs", async () => {
    const actions = await show(sampleApp({ incoming: setupFailed, status: "running" }));
    expect(button("Stop").disabled).toBe(false);
    expect(button("Retry setup").disabled).toBe(false);
    await click(button("Dismiss"));
    expect(actions.onDismissIncoming).toHaveBeenCalled();
  });

  it("doesn't offer to retry a version that never worked while another is being set up", async () => {
    await show(sampleApp({ status: "setup-failed", incoming: installing }));
    expect(button("Installing…").disabled).toBe(true);
    expect(findAll("button", "Retry setup")).toEqual([]);
  });

  it("says nothing without one", async () => {
    await show(sampleApp({ update }));
    expect(announced()).toBe("");
    expect(findAll("section", "Update available")).toHaveLength(1);
    await click(button("More actions"));
    expect(button("Uninstall…").disabled).toBe(false);
  });
});

describe("the versions panel", () => {
  const current = version(1, { current: true });
  const older = version(3, { version: "0.9.0" });

  it("shows each version's setup, and sets up a failed one before using it", async () => {
    const app = sampleApp({ incoming: setupFailed });
    const failed = version(2, { version: "1.1.0", setupStatus: "failed" });
    const actions = await show(app, [failed, current, older]);
    await click(button("Developer & Setup"));
    expect(text()).toContain("Setup failed");
    expect(text()).toContain("Current");
    await click(button("Set up and use version 1.1.0"));
    expect(actions.onUseVersion).toHaveBeenLastCalledWith(app, failed);
    await click(button("Use version 0.9.0"));
    expect(actions.onUseVersion).toHaveBeenLastCalledWith(app, older);
  });

  it("doesn't switch versions while one is being set up", async () => {
    const pending = version(2, { version: "1.1.0", setupStatus: "installing" });
    await show(sampleApp({ incoming: installing }), [pending, current, older]);
    await click(button("Developer & Setup"));
    expect(text()).toContain("Setting up…");
    expect(findAll("button", "Use version 1.1.0")).toEqual([]);
    expect(button("Use version 0.9.0").disabled).toBe(true);
    expect(describedBy(button("Use version 0.9.0"))).toContain("Wait for Serve's setup to finish to switch versions.");
  });

  it("doesn't switch versions while the app runs", async () => {
    await show(sampleApp({ status: "running" }), [current, older]);
    await click(button("Developer & Setup"));
    expect(button("Use version 0.9.0").disabled).toBe(true);
    expect(find("section", "Versions").textContent).toContain("Stop Serve first to switch versions.");
  });
});

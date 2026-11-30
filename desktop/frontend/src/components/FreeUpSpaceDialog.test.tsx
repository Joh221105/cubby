// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import type { LibraryClient } from "../library/client";
import type { Cleanup, CleanupOutcome } from "../library/types";
import { button, click, find, findAll, press, render, text, wait } from "../test/dom";
import { FreeUpSpaceDialog } from "./FreeUpSpaceDialog";

const MB = 1024 * 1024;
const plan: Cleanup = {
  items: [
    { id: "1", kind: "version", label: "Serve 0.3.0", path: "/apps/serve", bytes: 400 * MB },
    { id: "2", kind: "version", label: "Serve 0.2.0", path: "", bytes: 0 },
    { id: "3", kind: "toolchain", label: "Node 20.18.1", path: "/toolchains/node", bytes: 180 * MB },
    { id: "4", kind: "log", label: "Serve's launch log from 2026-09-14", path: "/logs/x.log", bytes: 2048 },
  ],
  bytes: 580 * MB + 2048,
};

async function show(answers: { plan: Promise<Cleanup>; outcome?: Promise<CleanupOutcome> }) {
  const client = {
    reclaimable: vi.fn(() => answers.plan),
    freeUpSpace: vi.fn<LibraryClient["freeUpSpace"]>(() => answers.outcome ?? new Promise<CleanupOutcome>(() => undefined)),
  };
  const onClose = vi.fn();
  await render(<FreeUpSpaceDialog client={client as Partial<LibraryClient> as LibraryClient} onClose={onClose} />);
  return { ...client, onClose };
}

describe("FreeUpSpaceDialog", () => {
  it("lists what it would remove, with the total, before removing anything", async () => {
    const { freeUpSpace } = await show({ plan: Promise.resolve(plan) });
    const list = find("[role=region]", "What will be removed");
    expect(list.tabIndex).toBe(0); // so it can be scrolled from the keyboard
    expect(find("section", "Old versions").textContent).toBe("Old versionsServe 0.3.0400.0 MBServe 0.2.00 KB");
    expect(find("section", "Unused runtimes").textContent).toContain("Node 20.18.1");
    expect(find("section", "Old logs").textContent).toContain("2 KB");
    expect(findAll("section", "Leftovers")).toEqual([]);
    expect(document.querySelector("[role=status]")?.textContent).toBe("Total, 4 items580.0 MB");
    expect(text()).toContain("A version that's removed can't be rolled back to.");
    expect(freeUpSpace).not.toHaveBeenCalled();
  });

  it("removes it, and says how much that freed", async () => {
    const { freeUpSpace, onClose } = await show({
      plan: Promise.resolve(plan),
      outcome: new Promise((resolve) => setTimeout(() => resolve({ removed: plan, skipped: [], error: "" }), 100)),
    });
    await click(button("Free up 580.0 MB"));
    expect(freeUpSpace.mock.calls).toEqual([[["1", "2", "3", "4"]]]); // what was shown, and nothing else
    expect(button("Removing…").disabled).toBe(true);
    await press("Escape"); // closing wouldn't stop it
    expect(onClose).not.toHaveBeenCalled();

    await wait(100);
    expect(document.querySelector("[role=status]")?.textContent).toBe("Removed 4 items and freed 580.0 MB.");
    expect(findAll("[role=alert]", "")).toEqual([]);
    await click(button("Close"));
    expect(onClose).toHaveBeenCalled();
  });

  it("says what stayed, and why", async () => {
    const one: Cleanup = { items: plan.items.slice(2, 3), bytes: 180 * MB };
    await show({
      plan: Promise.resolve(plan),
      outcome: Promise.resolve({ removed: one, skipped: [], error: "removing Serve 0.3.0: in use\nremoving Serve 0.2.0: in use" }),
    });
    await click(button("Free up 580.0 MB"));
    expect(text()).toContain("Removed 1 item and freed 180.0 MB.");
    expect([...document.querySelectorAll("[role=alert] p")].map((p) => p.textContent)).toEqual([
      "Removing Serve 0.3.0: in use.",
      "Removing Serve 0.2.0: in use.",
    ]);
  });

  it("says what was left because it's needed again", async () => {
    await show({
      plan: Promise.resolve(plan),
      outcome: Promise.resolve({ removed: { items: [], bytes: 0 }, skipped: ["3", "1"], error: "" }),
    });
    await click(button("Free up 580.0 MB"));
    expect(text()).toContain("Nothing was removed.");
    expect(text()).toContain("Left alone, as it's in use again or already gone: Serve 0.3.0, Node 20.18.1.");
    expect(document.querySelector("[role=alert]")).toBeNull();
  });

  it("says when there's nothing to remove, or it can't tell", async () => {
    await show({ plan: Promise.resolve({ items: [], bytes: 0 }) });
    expect(text()).toContain("There's nothing to remove.");
    expect(button("Close")).toBeTruthy();

    await render(null);
    await show({ plan: Promise.reject(new Error("the disk is gone")) });
    expect(document.querySelector("[role=alert]")?.textContent).toBe("The disk is gone.");
    expect(button("Close")).toBeTruthy();
  });
});

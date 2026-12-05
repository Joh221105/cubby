// @vitest-environment happy-dom
import { act } from "react";
import { describe, expect, it, vi } from "vitest";
import { button, click, press, render, text } from "../test/dom";
import { SelfUpdateDialog } from "./SelfUpdateDialog";

async function show(running: number, install: () => Promise<void>, blocked = "") {
  const onClose = vi.fn();
  const onWhatsNew = vi.fn();
  const cancel = vi.fn();
  await render(
    <SelfUpdateDialog
      update={{ version: "0.2.0", notes: "" }}
      current="0.1.0"
      blocked={blocked}
      running={running}
      install={() => ({ done: install(), cancel })}
      onWhatsNew={onWhatsNew}
      onClose={onClose}
    />,
  );
  return { onClose, onWhatsNew, cancel };
}

describe("updating Cubby", () => {
  it("says which versions, and restarts when nothing is running", async () => {
    const install = vi.fn(() => new Promise<void>(() => {})); // Cubby quits before it settles
    await show(0, install);
    expect(text()).toContain("Update Cubby to 0.2.0");
    expect(text()).toContain("You have Cubby 0.1.0");
    expect(text()).not.toContain("will stop");
    await click(button("Restart and update"));
    expect(install).toHaveBeenCalledTimes(1);
  });

  it("says running apps will stop before it stops them", async () => {
    const install = vi.fn(() => new Promise<void>(() => {}));
    await show(2, install);
    expect(text()).toContain("2 running apps will stop. Their data is kept.");
    await click(button("Stop apps and update"));
    expect(install).toHaveBeenCalledTimes(1);
  });

  it("can't be closed or started twice while it updates", async () => {
    const install = vi.fn(() => new Promise<void>(() => {}));
    const { onClose } = await show(0, install);
    await click(button("Restart and update"));
    expect(button("Updating…").disabled).toBe(true);
    await press("Escape");
    expect(onClose).not.toHaveBeenCalled();
    await click(button("Updating…"));
    expect(install).toHaveBeenCalledTimes(1);
  });

  it("says why an update failed, and can be tried again", async () => {
    let fail: (err: Error) => void = () => {};
    const install = vi.fn(() => new Promise<void>((_, reject) => (fail = reject)));
    await show(0, install);
    await click(button("Restart and update"));
    await act(async () => fail(new Error("the signature doesn't match")));
    expect(text()).toContain("The signature doesn't match");
    await click(button("Restart and update"));
    expect(install).toHaveBeenCalledTimes(2);
  });

  it("can cancel the download, and start again", async () => {
    let stop: (err: Error) => void = () => {};
    const install = vi.fn(() => new Promise<void>((_, reject) => (stop = reject)));
    const { cancel, onClose } = await show(0, install);
    await click(button("Restart and update"));
    await click(button("Cancel"));
    expect(cancel).toHaveBeenCalledTimes(1);
    await act(async () => stop(new Error("canceled")));
    expect(text()).not.toContain("Canceled"); // a cancel isn't a failure
    expect(button("Restart and update").disabled).toBe(false);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("says why it can't update this copy, and doesn't try", async () => {
    const install = vi.fn(() => new Promise<void>(() => {}));
    await show(1, install, "macOS is running Cubby from a temporary copy, so it can't update itself");
    expect(text()).toContain("macOS is running Cubby from a temporary copy, so it can't update itself.");
    expect(text()).not.toContain("will stop");
    expect(button("Stop apps and update").disabled).toBe(true);
    await click(button("Stop apps and update"));
    expect(install).not.toHaveBeenCalled();
  });

  it("links to what's new", async () => {
    const { onWhatsNew } = await show(0, () => new Promise<void>(() => {}));
    await click(button("What's new"));
    expect(onWhatsNew).toHaveBeenCalledTimes(1);
  });
});

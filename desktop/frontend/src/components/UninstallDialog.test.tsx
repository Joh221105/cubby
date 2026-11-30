// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import type { Uninstalled } from "../library/types";
import { sampleApp } from "../test/apps";
import { button, click, describedBy, find, press, render, text, wait } from "../test/dom";
import { UninstallDialog } from "./UninstallDialog";

const done: Uninstalled = { name: "Serve", bytes: 1, dataDir: "/data/dev.john.serve", warning: "" };

async function show(uninstall: (id: string, deleteData: boolean) => Promise<Uninstalled>) {
  const onDone = vi.fn();
  const onClose = vi.fn();
  await render(<UninstallDialog app={sampleApp()} uninstall={uninstall} onDone={onDone} onClose={onClose} />);
  return { onDone, onClose };
}

const keep = () => find<HTMLInputElement>("input", "Keep its data");
const remove = () => find<HTMLInputElement>("input", "Delete its data too");

describe("UninstallDialog", () => {
  it("keeps the app's data by default", async () => {
    const uninstall = vi.fn(async () => done);
    const { onDone } = await show(uninstall);
    expect(find("[role=dialog]", "Uninstall Serve?")).toBeTruthy();
    expect(text()).toContain("The original in ~/dev/serve isn't touched.");
    expect(document.activeElement).toBe(keep());
    expect(keep().checked).toBe(true);
    expect(remove().checked).toBe(false);
    expect(describedBy(keep())).toBe("Installing Serve again picks up where you left off.");

    await click(button("Uninstall, keep data"));
    expect(uninstall).toHaveBeenCalledWith("dev.john.serve", false);
    expect(onDone).toHaveBeenCalledWith(done);
  });

  it("deletes the data only once that's chosen, and says so on the button", async () => {
    const uninstall = vi.fn(async () => done);
    await show(uninstall);
    expect(describedBy(remove())).toContain("This can't be undone.");
    await click(remove());
    expect(keep().checked).toBe(false);
    await click(button("Uninstall and delete data"));
    expect(uninstall).toHaveBeenCalledWith("dev.john.serve", true);
  });

  it("removes nothing when it's canceled", async () => {
    const uninstall = vi.fn(async () => done);
    const { onClose } = await show(uninstall);
    await press("Enter"); // on the radio button, which does nothing
    await press("Escape");
    await click(button("Cancel"));
    expect(onClose).toHaveBeenCalledTimes(2);
    expect(uninstall).not.toHaveBeenCalled();
  });

  it("stays open until it's done, then says what went wrong", async () => {
    const { onDone, onClose } = await show(
      () => new Promise((_resolve, reject) => setTimeout(() => reject(new Error("the app is running")), 100)),
    );
    await click(button("Uninstall, keep data"));
    expect(button("Uninstalling…").disabled).toBe(true);
    expect(button("Cancel").disabled).toBe(true);
    await press("Escape");
    expect(onClose).not.toHaveBeenCalled();

    await wait(100);
    expect(document.querySelector("[role=alert]")?.textContent).toBe("The app is running.");
    expect(button("Uninstall, keep data").disabled).toBe(false);
    expect(onDone).not.toHaveBeenCalled();
  });
});

// @vitest-environment happy-dom
import { act } from "react";
import { describe, expect, it, vi } from "vitest";
import { button, click, find, press, render, wait } from "../test/dom";
import { Modal } from "./Modal";

function Page({ open, busy, onClose, gone }: { open: boolean; busy?: boolean; onClose: () => void; gone?: boolean }) {
  return (
    <main tabIndex={-1}>
      {!gone && <button type="button">Opener</button>}
      {open && (
        <Modal title="Remove it?" busy={busy} onClose={onClose}>
          <button type="button">First</button>
          <button type="button" data-autofocus>
            Safe
          </button>
          <button type="button" disabled>
            Off
          </button>
          <button type="button">Last</button>
        </Modal>
      )}
    </main>
  );
}

const focused = () => document.activeElement;

describe("Modal", () => {
  it("is a labeled modal dialog that takes focus and gives it back", async () => {
    const onClose = vi.fn();
    await render(<Page open={false} onClose={onClose} />);
    act(() => button("Opener").focus());
    await render(<Page open onClose={onClose} />);
    expect(find("[role=dialog]", "Remove it?").getAttribute("aria-modal")).toBe("true");
    expect(focused()).toBe(button("Safe"));

    await render(<Page open={false} onClose={onClose} />);
    expect(focused()).toBe(button("Opener"));
  });

  it("gives focus to the page if what opened it is gone", async () => {
    const onClose = vi.fn();
    await render(<Page open={false} onClose={onClose} />);
    act(() => button("Opener").focus());
    await render(<Page open onClose={onClose} />);
    await render(<Page open={false} gone onClose={onClose} />);
    expect(focused()?.tagName).toBe("MAIN");
  });

  it("keeps Tab inside, past buttons that are off", async () => {
    await render(<Page open onClose={vi.fn()} />);
    act(() => button("Last").focus());
    expect(await press("Tab")).toBe(true);
    expect(focused()).toBe(button("First"));
    expect(await press("Tab", { shiftKey: true })).toBe(true);
    expect(focused()).toBe(button("Last"));

    act(() => button("Safe").focus());
    expect(await press("Tab")).toBe(false); // the browser moves on as usual
    act(() => button("Opener").focus());
    await press("Tab");
    expect(focused()).toBe(button("First"));
  });

  it("isn't closed by a click too soon, or a key held since before", async () => {
    const onClose = vi.fn();
    const clickOutside = () =>
      act(async () => document.querySelector(".modal__backdrop")?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true })));
    await render(<Page open onClose={onClose} />);
    await clickOutside();
    await wait(499);
    await clickOutside();
    await press("Escape", { repeat: true });
    expect(onClose).not.toHaveBeenCalled();
    await wait(1);
    await clickOutside();
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("leaves the keys to one opened on top of it", async () => {
    const under = vi.fn();
    const over = vi.fn();
    const pages = (
      <main tabIndex={-1}>
        <Modal title="Under" onClose={under}>
          <button type="button">Below</button>
        </Modal>
        <Modal title="Over" onClose={over}>
          <button type="button">Above</button>
          <button type="button">Beside</button>
        </Modal>
      </main>
    );
    await render(pages);
    act(() => button("Beside").focus());
    await press("Tab");
    expect(focused()).toBe(button("Above"));
    await press("Escape");
    expect([over.mock.calls.length, under.mock.calls.length]).toEqual([1, 0]);

    await render(
      <main tabIndex={-1}>
        <Modal title="Under" onClose={under}>
          <button type="button">Below</button>
        </Modal>
      </main>,
    );
    await press("Escape");
    expect([over.mock.calls.length, under.mock.calls.length]).toEqual([1, 1]);
  });

  it("closes with Escape or a click outside, unless it's busy", async () => {
    const onClose = vi.fn();
    const clickOutside = () =>
      act(async () => document.querySelector(".modal__backdrop")?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true })));
    await render(<Page open busy onClose={onClose} />);
    await wait(500);
    await press("Escape");
    await clickOutside();
    expect(onClose).not.toHaveBeenCalled();

    await render(<Page open onClose={onClose} />);
    await press("Escape");
    await clickOutside();
    expect(onClose).toHaveBeenCalledTimes(2);
    await click(button("Safe"));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});

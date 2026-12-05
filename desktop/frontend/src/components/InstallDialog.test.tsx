// @vitest-environment happy-dom
import { act } from "react";
import { describe, expect, it, vi } from "vitest";
import type { LibraryClient } from "../library/client";
import type { Review } from "../library/types";
import { button, click, findAll, press, pressEnter, render, text, wait } from "../test/dom";
import { InstallDialog, type InstallStart } from "./InstallDialog";

/** How long a review has to be up before it can be accepted. */
const MOMENT = 500;

const review: Review = {
  id: "r1",
  source: "github",
  appId: "dev.john.one",
  name: "One",
  version: "1.0.0",
  summary: "",
  publisher: "john",
  repo: "john/one",
  url: "",
  ref: "v1.0.0",
  commit: "4f2a9c1e8b7d",
  private: false,
  runtime: "Node 24",
  network: "none",
  setup: ["npm ci"],
  launch: "npm start",
  env: [],
  update: false,
  changes: [],
  warnings: [],
};

async function show(start: InstallStart, changes: Partial<Review> = {}) {
  const outcome = async () => ({ kind: "review" as const, review: { ...review, ...changes } });
  const client = {
    prepareGitHub: vi.fn(outcome),
    prepareFile: vi.fn(outcome),
    prepareUpdate: vi.fn(outcome),
    install: vi.fn(async () => ({ kind: "canceled" as const })),
    discard: vi.fn(async () => undefined),
    cancelSignIn: vi.fn(async () => undefined),
  };
  const onClose = vi.fn();
  await render(
    <InstallDialog
      client={client as Partial<LibraryClient> as LibraryClient}
      start={start}
      onAccountChange={vi.fn()}
      onDone={vi.fn()}
      onClose={onClose}
    />,
  );
  return { ...client, onClose };
}

const link: InstallStart = { kind: "ref", ref: "john/one" };
const waysIn: [string, InstallStart, Partial<Review>, string][] = [
  ["a link", link, {}, "Install"],
  ["a file", { kind: "file", path: "/a/one.cubby" }, { source: "file", file: "one.cubby" }, "Install"],
  ["an update", { kind: "update", appId: "dev.john.one", name: "One" }, { update: true, fromVersion: "0.9.0" }, "Update"],
];

describe.each(waysIn)("the review of %s", (_name, start, changes, accept) => {
  it("starts at its heading, where Enter does nothing", async () => {
    const { install, onClose } = await show(start, changes);
    expect(document.activeElement?.tagName).toBe("H3");
    expect(document.activeElement?.textContent).toBe("One 1.0.0");
    await wait(MOMENT);
    await pressEnter();
    await press(" ");
    expect(document.activeElement?.tagName).toBe("H3");
    act(() => document.querySelector<HTMLElement>("[role=dialog]")?.focus());
    await pressEnter();
    expect(install).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
    expect(findAll("form", "")).toEqual([]);
  });

  it("can't be accepted in its first moment", async () => {
    const { install } = await show(start, changes);
    expect(button(accept).getAttribute("aria-disabled")).toBe("true");
    expect(button(accept).disabled).toBe(false); // so it keeps its place, and focus if it has it
    await click(button(accept));
    act(() => button(accept).focus());
    await pressEnter();
    await wait(MOMENT - 1);
    await click(button(accept));
    expect(install).not.toHaveBeenCalled();

    await wait(1);
    expect(button(accept).getAttribute("aria-disabled")).not.toBe("true");
    expect(document.activeElement).toBe(button(accept));
    await pressEnter();
    expect(install.mock.calls).toEqual([["r1"]]);
  });
});

describe("the review", () => {
  it("isn't accepted by a key that's held down", async () => {
    const { install } = await show(link);
    await wait(MOMENT);
    act(() => button("Install").focus());
    await pressEnter({ repeat: true });
    expect(await press(" ", { repeat: true })).toBe(true);
    expect(await press("Tab", { repeat: true, shiftKey: true })).toBe(false); // other keys work
    expect(install).not.toHaveBeenCalled();
    await pressEnter();
    expect(install).toHaveBeenCalledTimes(1);
  });

  it("isn't accepted by the Enter that asked for it", async () => {
    const { install, prepareGitHub } = await show({ kind: "ref", ref: "" });
    const input = document.querySelector("input");
    expect(document.activeElement).toBe(input);
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
      set?.call(input, "john/one");
      input?.dispatchEvent(new Event("input", { bubbles: true }));
    });
    await act(async () => input?.form?.requestSubmit());
    expect(prepareGitHub).toHaveBeenCalledWith("john/one");
    expect(document.activeElement?.tagName).toBe("H3");
    for (let i = 0; i < 20; i++) {
      await pressEnter({ repeat: true });
      await wait(100);
    }
    expect(install).not.toHaveBeenCalled();
  });

  it("is declined with Cancel or Escape, and says what would run", async () => {
    const { install, discard, onClose } = await show(link);
    expect(text()).toContain("npm ci");
    expect(text()).toContain("Nothing runs until you click Install.");
    await click(button("Cancel"));
    expect(discard).toHaveBeenCalledWith("r1");
    expect(onClose).toHaveBeenCalledTimes(1);
    await press("Escape");
    expect(onClose).toHaveBeenCalledTimes(2);
    expect(install).not.toHaveBeenCalled();
  });

  it("stays up while it installs, whatever is pressed", async () => {
    const { install, onClose } = await show(link);
    install.mockImplementation(() => new Promise(() => {})); // still installing
    await wait(MOMENT);
    await click(button("Install"));
    expect(text()).toContain("Installing");
    await press("Escape");
    await act(async () => {
      document.querySelector(".modal__backdrop")?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
    });
    expect(onClose).not.toHaveBeenCalled();
  });

  it("discards a review that arrives after it was closed", async () => {
    let arrive: (outcome: { kind: "review"; review: Review }) => void = () => {};
    const client = {
      prepareGitHub: vi.fn(() => new Promise((resolve) => (arrive = resolve))),
      discard: vi.fn(async () => undefined),
      cancelSignIn: vi.fn(async () => undefined),
    };
    const onClose = vi.fn();
    await render(
      <InstallDialog
        client={client as Partial<LibraryClient> as LibraryClient}
        start={link}
        onAccountChange={vi.fn()}
        onDone={vi.fn()}
        onClose={onClose}
      />,
    );
    await press("Escape"); // while it's still fetching
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(client.discard).not.toHaveBeenCalled();
    await act(async () => arrive({ kind: "review", review }));
    expect(client.discard.mock.calls).toEqual([["r1"]]);
  });
});

describe("what isn't a review", () => {
  it("isn't dismissed by a key held since before it appeared", async () => {
    const { prepareGitHub, onClose } = await show({ kind: "file", path: "/a/one.cubby" });
    expect(prepareGitHub).not.toHaveBeenCalled();
    await render(null);
    const client = {
      prepareFile: async () => ({ kind: "failed" as const, message: "not a Cubby file", diagnostics: [], needsSignIn: false }),
      cancelSignIn: async () => undefined,
    };
    await render(
      <InstallDialog
        client={client as Partial<LibraryClient> as LibraryClient}
        start={{ kind: "file", path: "/a/one.cubby" }}
        onAccountChange={vi.fn()}
        onDone={vi.fn()}
        onClose={onClose}
      />,
    );
    expect(text()).toContain("Not a Cubby file.");
    await pressEnter({ repeat: true });
    await press("Escape", { repeat: true });
    expect(onClose).not.toHaveBeenCalled();
    await press("Escape");
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

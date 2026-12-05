// Rendering components in tests, in happy-dom. A test file that uses this
// starts with "@vitest-environment happy-dom", and imports it before them.
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, vi } from "vitest";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// Wails's runtime looks for an optional script when it's imported.
vi.stubGlobal("fetch", () => Promise.reject(new Error("there's no network in tests")));

let root: Root | undefined;

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(async () => {
  await act(async () => root?.unmount());
  root = undefined;
  document.body.replaceChildren();
  vi.useRealTimers();
});

/** Shows ui, replacing what an earlier call in the same test showed. */
export async function render(ui: ReactNode): Promise<void> {
  if (!root) {
    const container = document.createElement("div");
    document.body.append(container);
    root = createRoot(container);
  }
  await act(async () => root?.render(ui));
}

/** Lets time pass, and whatever it brings finish. */
export async function wait(ms: number): Promise<void> {
  await act(async () => vi.advanceTimersByTimeAsync(ms));
}

/** Everything the page says. */
export function text(): string {
  return document.body.textContent ?? "";
}

/** The one element matching selector whose accessible name (its label or text) is name. */
export function find<E extends HTMLElement = HTMLElement>(selector: string, name: string): E {
  const all = findAll<E>(selector, name);
  const [el] = all;
  if (!el || all.length > 1) {
    throw new Error(`${all.length} of ${selector} are named "${name}" in: ${text()}`);
  }
  return el;
}

export function findAll<E extends HTMLElement = HTMLElement>(selector: string, name: string): E[] {
  return [...document.querySelectorAll<E>(selector)].filter((el) => nameOf(el) === name);
}

export function button(name: string): HTMLButtonElement {
  return find<HTMLButtonElement>("button", name);
}

/** The text of what describes el to a screen reader. */
export function describedBy(el: HTMLElement): string {
  return textOf(el.getAttribute("aria-describedby"));
}

/** Moves focus to el and activates it, as from the keyboard. */
export async function click(el: HTMLElement): Promise<void> {
  await act(async () => {
    el.focus();
    el.click();
  });
}

/** Presses a key where the focus is; reports whether the page handled it. */
export async function press(key: string, options: KeyboardEventInit = {}): Promise<boolean> {
  const event = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...options });
  await act(async () => (document.activeElement ?? document.body).dispatchEvent(event));
  return event.defaultPrevented;
}

/** Presses Enter as a browser takes it: on a button it's a click, unless the page handles it. */
export async function pressEnter(options: KeyboardEventInit = {}): Promise<void> {
  const el = document.activeElement;
  if (!(await press("Enter", options)) && el instanceof HTMLButtonElement && !el.disabled) {
    await act(async () => el.click());
  }
}

function nameOf(el: HTMLElement): string {
  const label = el.getAttribute("aria-label") ?? textOf(el.getAttribute("aria-labelledby"));
  if (label) {
    return label;
  }
  const own = el instanceof HTMLInputElement ? el.labels?.[0]?.textContent : el.textContent;
  return (own ?? "").replace(/\s+/g, " ").trim();
}

function textOf(ids: string | null): string {
  return (ids ?? "")
    .split(" ")
    .map((id) => [...(document.getElementById(id)?.childNodes ?? [])].map((n) => n.textContent).join(" "))
    .join(" ")
    .replace(/\s+/g, " ")
    .trim();
}

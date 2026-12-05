// What dialogs and menus share: keys go to the one on top, and modal dialogs
// keep focus inside until they close.
import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type RefObject } from "react";

type KeyHandler = (event: KeyboardEvent) => unknown;

/** Everything open that takes keys, the topmost last. */
const layers: RefObject<KeyHandler>[] = [];

function toTopLayer(event: KeyboardEvent) {
  layers.at(-1)?.current(event);
}

/** Calls onKey for each key pressed while nothing that takes keys is open on top. */
export function useKeyLayer(onKey: KeyHandler) {
  const handler = useRef(onKey);
  useLayoutEffect(() => {
    handler.current = onKey;
  });
  useEffect(() => {
    layers.push(handler);
    if (layers.length === 1) {
      window.addEventListener("keydown", toTopLayer);
    }
    return () => {
      layers.splice(layers.indexOf(handler), 1);
      if (layers.length === 0) {
        window.removeEventListener("keydown", toTopLayer);
      }
    };
  }, []);
}

/** How long something new is up before presses count as meant for it. */
const MOMENT = 500;

/**
 * Whether the component has been up for a moment. One dialog can follow
 * another, and a press meant for the first can land on the second.
 */
export function useSettled(): boolean {
  const [settled, setSettled] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(true), MOMENT);
    return () => clearTimeout(timer);
  }, []);
  return settled;
}

/**
 * For buttons that run other people's code: a key held since before the
 * button had focus doesn't press it.
 */
export function ignoreHeldKeys(event: ReactKeyboardEvent) {
  if (event.repeat && (event.key === "Enter" || event.key === " ")) {
    event.preventDefault();
  }
}

const focusable = "button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex='0']";

/**
 * Makes an element (with tabIndex -1) a modal dialog for the keyboard: it
 * takes focus, at what's marked data-autofocus or else the first control,
 * keeps it, and gives it back when it closes. Escape closes it, unless it's
 * busy or the key has been held since before; other keys go to onKey.
 */
export function useModal(
  dialog: RefObject<HTMLElement | null>,
  { busy = false, onClose, onKey }: { busy?: boolean; onClose: () => void; onKey?: KeyHandler },
) {
  const [opener] = useState(() => document.activeElement); // before the dialog takes focus

  useEffect(() => {
    const el = dialog.current;
    if (el && !el.contains(document.activeElement)) {
      (el.querySelector<HTMLElement>("[data-autofocus]") ?? el.querySelector<HTMLElement>(focusable) ?? el).focus();
    }
    return () => {
      // What opened it may be gone by now, such as with an uninstalled app's
      // page. (And Safari's engine doesn't focus buttons that are clicked.)
      const usable = opener instanceof HTMLElement && opener.isConnected && opener !== document.body;
      (usable ? opener : document.querySelector("main"))?.focus();
    };
  }, [dialog, opener]);

  // Moving to another step can remove the element that had focus.
  useEffect(() => {
    if (document.activeElement === document.body) {
      dialog.current?.focus();
    }
  });

  useKeyLayer((event) => {
    if (event.key === "Escape") {
      if (!busy && !event.repeat) {
        onClose();
      }
    } else if (event.key === "Tab" && dialog.current) {
      keepFocusIn(dialog.current, event);
    } else {
      onKey?.(event);
    }
  });
}

/** Wraps Tab and Shift+Tab around within el. */
function keepFocusIn(el: HTMLElement, event: KeyboardEvent) {
  const items = [...el.querySelectorAll<HTMLElement>(focusable)];
  const first = items[0];
  const last = items.at(-1);
  if (!first || !last) {
    event.preventDefault();
    el.focus();
    return;
  }
  const active = document.activeElement;
  const outside = !el.contains(active);
  if (event.shiftKey ? outside || active === first || active === el : outside || active === last) {
    event.preventDefault();
    (event.shiftKey ? last : first).focus();
  }
}

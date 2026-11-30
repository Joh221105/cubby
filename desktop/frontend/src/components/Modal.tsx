import { useEffect, useId, useRef, useState, type ReactNode } from "react";

const focusable = "button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex='0']";

/**
 * A centered dialog over the window. Escape or a click outside closes it,
 * unless it's busy. Focus stays inside while it's open, starting at the
 * element marked data-autofocus or else the first one, and goes back to where
 * it was afterwards.
 */
export function Modal({
  title,
  busy = false,
  onClose,
  children,
}: {
  title: string;
  /** Something is under way that closing can't stop. */
  busy?: boolean;
  onClose: () => void;
  children: ReactNode;
}) {
  const titleId = useId();
  const dialog = useRef<HTMLDivElement>(null);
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
  }, [opener]);

  // Moving to another step can remove the element that had focus.
  useEffect(() => {
    if (document.activeElement === document.body) {
      dialog.current?.focus();
    }
  });

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !busy) {
        onClose();
      } else if (event.key === "Tab" && dialog.current) {
        keepFocusIn(dialog.current, event);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [busy, onClose]);

  return (
    <div className="modal__backdrop" onMouseDown={busy ? undefined : onClose}>
      <div
        ref={dialog}
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-busy={busy}
        tabIndex={-1}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <h2 id={titleId} className="modal__title">
          {title}
        </h2>
        {children}
      </div>
    </div>
  );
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

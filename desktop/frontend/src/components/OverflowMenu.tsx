import { useEffect, useId, useRef, useState } from "react";
import { useKeyLayer } from "../dialog";
import { DotsIcon } from "./icons";

export interface MenuItem {
  label: string;
  onSelect: () => void;
  /** Shown on the right, such as a version. */
  meta?: string;
  danger?: boolean;
  /** Why it can't be chosen right now; the item is disabled and says so. */
  unavailable?: string;
  /** Starts a new section of the menu. */
  separated?: boolean;
}

/** A "•••" button with a menu of less common actions. */
export function OverflowMenu({ label, items }: { label: string; items: MenuItem[] }) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const id = useId();

  useEffect(() => {
    if (!open) {
      return;
    }
    const close = (event: MouseEvent) => {
      if (!root.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    window.addEventListener("mousedown", close);
    // The first item that can be chosen takes focus, so the keyboard can go on from there.
    root.current?.querySelector<HTMLButtonElement>("[role=menuitem]:not(:disabled)")?.focus();
    return () => window.removeEventListener("mousedown", close);
  }, [open]);

  return (
    <div className="overflow" ref={root}>
      <button
        ref={trigger}
        type="button"
        className="chip-button chip-button--icon"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <DotsIcon />
      </button>
      {open && (
        <div className="overflow__menu" role="menu" aria-label={label}>
          <EscapeCloses onClose={() => setOpen(false)} />
          {items.map((item, i) => (
            <div key={item.label} className={item.separated && i > 0 ? "overflow__section" : undefined}>
              <button
                type="button"
                role="menuitem"
                className={`overflow__item ${item.danger ? "overflow__item--danger" : ""}`}
                disabled={Boolean(item.unavailable)}
                aria-describedby={item.unavailable ? `${id}-${i}` : undefined}
                onClick={() => {
                  // The item goes away with the menu: focus the button, so a
                  // dialog the item opens gives focus back to it.
                  trigger.current?.focus();
                  setOpen(false);
                  item.onSelect();
                }}
              >
                {item.label}
                {item.meta && <span className="overflow__meta">{item.meta}</span>}
              </button>
              {item.unavailable && (
                <p id={`${id}-${i}`} className="overflow__hint">
                  {item.unavailable}
                </p>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function EscapeCloses({ onClose }: { onClose: () => void }) {
  useKeyLayer((event) => event.key === "Escape" && onClose());
  return null;
}

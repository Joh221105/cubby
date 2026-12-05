import { useId, useRef, type ReactNode } from "react";
import { useModal, useSettled } from "../dialog";

/**
 * A centered dialog over the window. Escape or a click outside closes it,
 * unless it's busy, or a click comes too soon to be meant for it.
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
  useModal(dialog, { busy, onClose });
  const settled = useSettled(); // a double click can close one dialog and land outside the next

  return (
    <div className="modal__backdrop" onMouseDown={busy || !settled ? undefined : onClose}>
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

import { ignoreHeldKeys, useSettled } from "../dialog";

/**
 * A button that runs other people's code, so it only takes a press that's
 * meant for it. What's pressed in its first moment, or a key held down since
 * before, was meant for whatever was there until now. It never has focus to
 * begin with, and isn't in a form that Enter could submit.
 */
export function AcceptButton({ label, busy, onAccept }: { label: string; busy: boolean; onAccept: () => void }) {
  const settled = useSettled();
  return (
    <button
      type="button"
      className="button button--primary"
      disabled={busy}
      aria-disabled={!settled} // not disabled, which would take focus away from it
      onKeyDown={ignoreHeldKeys}
      onClick={() => settled && onAccept()}
    >
      {label}
    </button>
  );
}

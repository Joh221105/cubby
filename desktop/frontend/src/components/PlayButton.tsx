import { ignoreHeldKeys } from "../dialog";
import type { LibraryApp } from "../library/types";
import { PlayIcon, StopIcon } from "./icons";

/** The main action for an app, which depends on its status. */
export function PlayButton({
  app,
  size,
  onPlay,
}: {
  app: LibraryApp;
  size: "small" | "large";
  onPlay: (app: LibraryApp) => void;
}) {
  const { label, kind, disabled } = actionFor(app);
  return (
    <button
      type="button"
      className={`play play--${kind} play--${size}`}
      disabled={disabled}
      onKeyDown={ignoreHeldKeys}
      onClick={(event) => {
        event.stopPropagation(); // don't also open the app page from a card
        onPlay(app);
      }}
    >
      {kind === "play" && <PlayIcon />}
      {kind === "stop" && <StopIcon />}
      {label}
    </button>
  );
}

function actionFor(app: LibraryApp): { label: string; kind: string; disabled: boolean } {
  switch (app.status) {
    case "ready":
    case "crashed":
      return { label: "Play", kind: "play", disabled: false };
    case "running":
      return { label: "Stop", kind: "stop", disabled: false };
    case "installing":
      return { label: "Installing…", kind: "busy", disabled: true };
    case "starting":
      return { label: "Starting…", kind: "busy", disabled: true };
    case "stopping":
      return { label: "Stopping…", kind: "busy", disabled: true };
    case "setup-failed":
      if (app.incoming?.status === "installing") {
        return { label: "Installing…", kind: "busy", disabled: true }; // what Retry would do is under way
      }
      return { label: "Retry setup", kind: "retry", disabled: false };
  }
}

import type { LibraryApp } from "../library/types";
import { statusLabels } from "../library/view";
import { AppArt } from "./AppArt";
import { PlayButton } from "./PlayButton";

/** A tile in the library grid or the Recent shelf. */
export function AppCapsule({
  app,
  shape,
  onOpen,
  onPlay,
}: {
  app: LibraryApp;
  shape: "capsule" | "wide";
  onOpen: (app: LibraryApp) => void;
  onPlay: (app: LibraryApp) => void;
}) {
  return (
    <article className={`capsule capsule--${shape}`}>
      <button type="button" className="capsule__open" onClick={() => onOpen(app)} aria-label={`Open ${app.name}`}>
        <AppArt app={app} variant={shape} />
      </button>
      {app.status !== "ready" ? (
        <span className={`badge badge--${app.status}`}>{statusLabels[app.status]}</span>
      ) : (
        app.update && <span className="badge badge--update">Update</span>
      )}
      <div className="capsule__hover">
        <PlayButton app={app} size="small" onPlay={onPlay} />
      </div>
      <h3 className="capsule__name">{app.name}</h3>
    </article>
  );
}

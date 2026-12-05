import { useId } from "react";
import type { LibraryApp } from "../library/types";
import { appBadges } from "../library/view";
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
  const badgesId = useId();
  const badges = appBadges(app);
  return (
    <article className={`capsule capsule--${shape}`}>
      <button
        type="button"
        className="capsule__open"
        onClick={() => onOpen(app)}
        aria-label={`Open ${app.name}`}
        aria-describedby={badges.length > 0 ? badgesId : undefined}
      >
        <AppArt app={app} variant={shape} />
      </button>
      <div id={badgesId} className="capsule__badges">
        {badges.map((badge) => (
          <span key={badge.kind} className={`badge badge--${badge.kind}`}>
            {badge.label}
          </span>
        ))}
      </div>
      <div className="capsule__hover">
        <PlayButton app={app} size="small" onPlay={onPlay} />
      </div>
      <h3 className="capsule__name">{app.name}</h3>
    </article>
  );
}

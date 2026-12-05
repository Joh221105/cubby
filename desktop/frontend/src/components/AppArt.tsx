import type { CSSProperties } from "react";
import type { LibraryApp } from "../library/types";

type Variant = "icon" | "tile" | "capsule" | "wide";

/**
 * An app's art. Icons and the app page's tile use the app's icon. Landscape
 * art (the Recent shelf) uses its first screenshot, which is landscape too; tall capsules
 * use it only for apps without an icon, since cropping a wide screenshot to a
 * narrow tile rarely shows anything. Otherwise it's a gradient derived from
 * the app's ID (so it never changes) with the icon or initials on top.
 */
export function AppArt({ app, variant }: { app: LibraryApp; variant: Variant }) {
  const className = `art art--${variant}`;
  const image =
    variant === "icon" || variant === "tile"
      ? app.iconUrl
      : variant === "capsule" && app.iconUrl
        ? undefined
        : app.artUrl;
  if (image) {
    return <img className={className} src={image} alt="" draggable={false} loading="lazy" />;
  }
  return (
    <div className={className} style={gradientFor(app.id)} aria-hidden="true">
      {app.iconUrl && variant !== "icon" && variant !== "tile" ? (
        <img className="art__icon" src={app.iconUrl} alt="" draggable={false} loading="lazy" />
      ) : (
        <span className="art__initials">{initials(app.name)}</span>
      )}
    </div>
  );
}

/** The hue an app's art and page are tinted with, from its ID so it never changes. */
export function hueFor(id: string): number {
  return hash(id) % 360;
}

function gradientFor(id: string): CSSProperties {
  const hue = hueFor(id);
  return {
    backgroundImage: `linear-gradient(135deg, hsl(${hue} 55% 42%), hsl(${(hue + 40) % 360} 60% 20%))`,
  };
}

function initials(name: string): string {
  const words = name.split(/\s+/).filter(Boolean);
  return words
    .slice(0, 2)
    .map((word) => word[0]?.toUpperCase() ?? "")
    .join("");
}

/** A small, stable string hash (FNV-1a). */
function hash(text: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

// Rules for links and images in an app's README, which is untrusted when the
// app came from someone else.
import { appFileUrl } from "./client";

export function isWebLink(href: string): boolean {
  return /^https?:\/\//i.test(href);
}

/**
 * The URL of an image the app ships, resolved against the README's folder,
 * or undefined for anything else (web images, data URLs, paths leaving the
 * app).
 */
export function localImage(appId: string, base: string, src: string): string | undefined {
  if (/^[a-z][a-z0-9+.-]*:/i.test(src) || src.startsWith("//") || src.startsWith("/")) {
    return undefined;
  }
  const parts: string[] = [];
  for (const part of `${base}${src.split(/[?#]/)[0]}`.split("/")) {
    if (part === "..") {
      if (parts.pop() === undefined) {
        return undefined;
      }
    } else if (part !== "." && part !== "") {
      parts.push(part);
    }
  }
  return parts.length > 0 ? appFileUrl(appId, parts.join("/")) : undefined;
}

/** "docs/README.md" → "docs/", "README.md" → "". */
export function folderOf(path: string): string {
  const cut = path.lastIndexOf("/");
  return cut < 0 ? "" : path.slice(0, cut + 1);
}

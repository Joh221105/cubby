import { describe, expect, it } from "vitest";
import { folderOf, isWebLink, localImage } from "./links";

describe("localImage", () => {
  it("resolves images the app ships against the README's folder", () => {
    expect(localImage("dev.john.app", "", "assets/shot.png")).toBe("/app-files/dev.john.app/assets/shot.png");
    expect(localImage("dev.john.app", "docs/", "../assets/shot.png")).toBe("/app-files/dev.john.app/assets/shot.png");
    expect(localImage("dev.john.app", "docs/", "./img/a b.png?raw=1")).toBe("/app-files/dev.john.app/docs/img/a%20b.png");
  });

  it("refuses web images and paths leaving the app", () => {
    for (const src of ["https://tracker.example/pixel.png", "//cdn.example/x.png", "data:image/png;base64,xx", "/etc/x.png", "../../x.png"]) {
      expect(localImage("dev.john.app", "", src)).toBeUndefined();
    }
  });
});

describe("links", () => {
  it("only treats http and https links as openable", () => {
    expect(isWebLink("https://github.com/john/serve")).toBe(true);
    expect(isWebLink("javascript:alert(1)")).toBe(false);
    expect(isWebLink("file:///etc/passwd")).toBe(false);
    expect(isWebLink("docs/setup.md")).toBe(false);
  });

  it("finds the README's folder", () => {
    expect(folderOf("README.md")).toBe("");
    expect(folderOf("docs/README.md")).toBe("docs/");
  });
});

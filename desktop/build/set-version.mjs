// Stamps a version into every file that carries the desktop app's version:
//
//   node desktop/build/set-version.mjs 1.2.3
//
// The release workflow runs it with the tag's version before building, so the
// tag is the only place a release's version is chosen. A prerelease suffix
// ("1.2.3-rc.1") is dropped, because the Windows and macOS version fields only
// take numbers. It fails, rather than skipping, if a file no longer looks the
// way it expects.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const build = dirname(fileURLToPath(import.meta.url));

// Each pattern captures what surrounds the version; count is how many times
// it must match.
const targets = [
  { file: "config.yml", pattern: /^(  version: ")[^"]*(")$/gm, count: 1 },
  { file: "darwin/Info.plist", pattern: plistVersions(), count: 2 },
  { file: "darwin/Info.dev.plist", pattern: plistVersions(), count: 2 },
  { file: "windows/info.json", pattern: /("(?:file_version|product_version|FileVersion|ProductVersion)": ")[^"]*(")/g, count: 4 },
  { file: "windows/wails.exe.manifest", pattern: /(name="dev\.john\.cubby" version=")[^"]*(")/g, count: 1 },
  { file: "windows/nsis/wails_tools.nsh", pattern: /^(\s*!define INFO_PRODUCTVERSION ")[^"]*(")/gm, count: 1 },
];

function plistVersions() {
  return /(<key>CFBundle(?:ShortVersionString|Version)<\/key>\s*<string>)[^<]*(<\/string>)/g;
}

const match = /^v?(\d+\.\d+\.\d+)(?:-[0-9A-Za-z.-]+)?$/.exec(process.argv[2] ?? "");
if (!match) {
  console.error("usage: node set-version.mjs <major.minor.patch[-prerelease]>");
  process.exit(2);
}
const version = match[1];

// Check every file before writing any, so a failure changes nothing.
const stamped = targets.map(({ file, pattern, count }) => {
  const path = join(build, file);
  const before = readFileSync(path, "utf8");
  const found = [...before.matchAll(pattern)].length;
  if (found !== count) {
    console.error(`${file}: expected ${count} version(s), found ${found}; update set-version.mjs`);
    process.exit(1);
  }
  return { file, path, text: before.replace(pattern, (_, open, close) => open + version + close) };
});
for (const { file, path, text } of stamped) {
  writeFileSync(path, text);
  console.log(`${file}: ${version}`);
}

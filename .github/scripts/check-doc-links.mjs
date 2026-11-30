// Checks every link in the repo's Markdown files: relative links must point at
// a file or folder in the repository, and #anchors at a heading or line in the
// target. Links to other sites aren't fetched, so the result doesn't depend on
// them.
//
//   node .github/scripts/check-doc-links.mjs [files...]
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, statSync } from "node:fs";
import { dirname, join, normalize, relative, resolve, sep } from "node:path";

const git = (...args) => execFileSync("git", args, { encoding: "utf8" });
const root = git("rev-parse", "--show-toplevel").trim();
const named = process.argv.slice(2).map((f) => relative(root, resolve(f)));
process.chdir(root);

// Tracked files plus new ones that aren't ignored, so it works before a commit.
const files = git("ls-files", "-z", "--cached", "--others", "--exclude-standard").split("\0").filter(Boolean);
const known = new Set(files);
for (const file of files) {
  for (let dir = dirname(file); dir !== "."; dir = dirname(dir)) known.add(dir);
}
const docs = named.length > 0 ? named : files.filter((f) => f.endsWith(".md"));

// Code can hold things that look like links or headings. Headings keep their
// inline code, which is part of their anchor.
const withoutBlocks = (text) => text.replace(/^(`{3,}|~{3,})[^\n]*\n[\s\S]*?^\1[^\n]*$/gm, "");
const withoutCode = (text) => withoutBlocks(text).replace(/`[^`\n]*`/g, "code");

// GitHub's anchors: lower case, punctuation dropped, spaces to dashes.
function anchors(text) {
  const seen = new Map();
  const out = new Set([...text.matchAll(/<a\s+(?:id|name)="([^"]+)"/g)].map((m) => m[1]));
  for (const [, heading] of withoutBlocks(text).matchAll(/^#{1,6}\s+(.+?)\s*#*$/gm)) {
    const plain = heading.replace(/\[([^\]]*)\]\([^)]*\)/g, "$1").replace(/[`*]/g, "");
    const slug = plain.toLowerCase().replace(/[^\p{L}\p{N}\p{M}_\- ]/gu, "").replace(/ /g, "-");
    const n = seen.get(slug) ?? 0;
    seen.set(slug, n + 1);
    out.add(n ? `${slug}-${n}` : slug);
  }
  return out;
}

const problems = [];
let checked = 0;
for (const doc of docs) {
  const body = withoutCode(readFileSync(doc, "utf8"));
  const targets = [
    ...[...body.matchAll(/\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)/g)].map((m) => m[1]),
    ...[...body.matchAll(/^\[[^\]]+\]:\s*(\S+)/gm)].map((m) => m[1]),
  ];
  for (const target of targets) {
    if (/^[a-z][a-z0-9+.-]*:/i.test(target)) continue; // another site
    checked++;
    const [path, anchor] = target.split("#", 2);
    const file = path ? normalize(join(dirname(doc), decodeURIComponent(path))).split(sep).join("/").replace(/\/$/, "") : doc;
    if (!existsSync(file) || (file !== "." && !known.has(file))) {
      problems.push(`${doc}: ${target}: no such file in the repository`);
    } else if (anchor && statSync(file).isFile()) {
      const line = /^L(\d+)(?:-L(\d+))?$/.exec(anchor);
      const content = readFileSync(file, "utf8");
      const found = line ? Number(line[2] ?? line[1]) <= content.split("\n").length : anchors(content).has(anchor);
      if (!found) problems.push(`${doc}: ${target}: no such heading or line`);
    }
  }
}
for (const problem of problems) console.error(problem);
console.log(`Checked ${checked} links in ${docs.length} files: ${problems.length} broken.`);
process.exit(problems.length ? 1 : 0);

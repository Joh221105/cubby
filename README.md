# Cubby

A desktop launcher for macOS and Windows that turns scattered personal projects into one game-library-style app library. Each app describes itself in a small `cubby.toml`; Cubby validates it, will provision its runtime (Python, Node, or none), and launches, tracks, and stops it with one click. Apps can be shared privately, through a private GitHub repo or a single `.cubby` file, without hosting anything.

**Status:** milestone M6 (Lifecycle and file sharing), past Gate 1. Static sites, native apps, and Python and Node web apps can be imported, set up, launched, and stopped, with nothing left running afterwards on macOS or Windows (checked in CI). Cubby downloads the Node and Python each app asks for and never uses what's installed on the machine. Crashes are recorded with the end of the app's stderr, and play time and recents come from launch history. The library has favorites, collections, app pages with screenshots and READMEs, a ⌘K palette, and drag-and-drop import (M4). Apps install from public or private GitHub repositories after a review of exactly what they'll run, with GitHub sign-in, `cubby://install` share links, and update checks (M5). Every version stays installed, so a broken update rolls back in one click with the app's data intact, and apps can be shared as `.cubby` files that are checked file by file before the same review. Uninstalling removes an app but keeps its saved data, and Free up space clears old versions, unused toolchains, and old logs (M6). See [`Cubby.md`](Cubby.md) for the full spec and roadmap, and [`DECISIONS.md`](DECISIONS.md) for why things are built the way they are.

## Layout

```text
cmd/cubby/         the `cubby` CLI
internal/
  library/         the core: import, install from GitHub, set up, list, launch, stop
  github/          refs, the GitHub API, device-flow sign-in, keychain storage
  manifest/        cubby.toml schema v1: parser and validator
  scaffold/        drafts a cubby.toml for an existing project (`cubby init`)
  snapshot/        copies an app into the library and hashes it
  archive/         safe tar.gz and zip extraction
  bundle/          .cubby files: write, and check before unpacking
  toolchain/       downloads and caches Node, uv, and Python
  proc/            process groups (macOS) and Job Objects (Windows)
  staticserve/     the built-in server for static-site apps
  store/           SQLite library database and migrations
  layout/          where Cubby keeps its files on each OS
  cli/             CLI commands
desktop/           the desktop app (Wails v3 + React + TypeScript)
  frontend/        the UI
examples/          sample apps to import
```

The CLI and the desktop app are thin front ends over the same Go packages. The UI never runs commands or touches files; it only calls Go services.

## The manifest

```toml
schema = 1

[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "1.0.0"
network = "none"

[runtime]
kind = "static"          # native | static | python | node

[launch]
type = "static-site"     # window | web-server | static-site | cli
root = "site"
```

`cubby validate` reports every problem at once, each with its line and a suggested fix:

```text
$ cubby validate ./textbook
textbook/cubby.toml:4:1: error: `app.id` must be a reverse-DNS id, got "Textbook"
    fix: use lowercase dot-separated names that stay the same forever, e.g. "dev.yourname.appname"

Invalid: 1 error, 0 warnings
```

## Try it

```sh
go run ./cmd/cubby import examples/textbook   # copies it into your library
cd desktop && wails3 dev                       # then press Play
```

To add one of your own projects:

```sh
cubby init ~/dev/myapp       # drafts a commented cubby.toml from the project's files
cubby validate ~/dev/myapp   # check it
cubby import ~/dev/myapp     # copy it in and set it up (downloads its Node or Python)
```

From GitHub (the latest release, or the default branch; add `@tag`, `@branch`, or `@commit` to choose):

```sh
cubby import github:owner/repo   # shows what it will run, then asks
cubby login                      # for private repositories
```

Updating, rolling back, and sharing as a file:

```sh
cubby update dev.you.myapp          # from its folder, or a reviewed GitHub update
cubby versions dev.you.myapp
cubby rollback dev.you.myapp        # back to the version before
cubby export dev.you.myapp          # writes MyApp-1.0.0.cubby; anyone can `cubby import` it
cubby uninstall dev.you.myapp       # keeps its data; --delete-data removes that too
cubby clean --dry-run               # what Free up space would remove
```

Private repositories need the Cubby GitHub App installed on them, with each person who installs invited as a collaborator.

## Development

Requires Go 1.27+, Node 24+, and the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

```sh
# Go: tests, lint, CLI
go test ./cmd/... ./internal/... ./desktop
CUBBY_NETWORK_TESTS=1 go test -run Real ./internal/...   # downloads real Node, uv, and Python
golangci-lint run
go run ./cmd/cubby validate path/to/app

# Desktop app
cd desktop
wails3 dev      # live-reloading app
wails3 build    # binary in desktop/bin

# UI only, in a browser, with a sample library
cd desktop/frontend
npm install
npm run dev     # http://127.0.0.1:9245
npm test && npm run lint && npm run typecheck
```

`CUBBY_HOME` points Cubby at a different data folder, which is handy for testing without touching your real library.

GitHub sign-in uses the Cubby GitHub App ("Cubby Launcher"), whose public client ID is built into `internal/github`. To sign in with your own App instead, set `CUBBY_GITHUB_CLIENT_ID` when running; register it with Contents and Metadata read-only, no webhook, and "Enable Device Flow" on. `CUBBY_GITHUB_TOKEN` uses a token directly instead of signing in.

To click through the real app, with its Go side, in a browser (useful for automated UI checks), build it in Wails server mode: `go build -tags server,production -o /tmp/cubby-server ./desktop` after `npm run build`, then open http://localhost:8080. Native dialogs, like Add app's folder picker, need the desktop build.

CI runs all of the above on macOS and Windows.

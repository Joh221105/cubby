# Cubby

A desktop launcher for macOS and Windows that turns scattered personal projects into one game-library-style app library. Each app describes itself in a small `cubby.toml`; Cubby validates it, will provision its runtime (Python, Node, or none), and launches, tracks, and stops it with one click. Apps can be shared privately, through a private GitHub repo or a single `.cubby` file, without hosting anything.

**Status:** milestone M0 (Foundations). The manifest format, its validator, the library database, and the desktop shell are in place. Importing and launching apps arrive in M1. See [`Cubby.md`](Cubby.md) for the full spec and roadmap, and [`DECISIONS.md`](DECISIONS.md) for why things are built the way they are.

## Layout

```text
cmd/cubby/         the `cubby` CLI
internal/
  manifest/        cubby.toml schema v1: parser and validator
  store/           SQLite library database and migrations
  layout/          where Cubby keeps its files on each OS
  cli/             CLI commands
desktop/           the desktop app (Wails v3 + React + TypeScript)
  frontend/        the UI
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

## Development

Requires Go 1.27+, Node 24+, and the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

```sh
# Go: tests, lint, CLI
go test ./cmd/... ./internal/... ./desktop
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

CI runs all of the above on macOS and Windows.

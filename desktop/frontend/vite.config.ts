import { writeFileSync } from "node:fs";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";

// The Go binary embeds dist/, so dist/ must exist even before the frontend is
// built. A committed dist/.gitkeep keeps `go build ./...` working on a fresh
// clone; vite empties dist/ on every build, so this puts the file back.
const keepGitkeep: Plugin = {
  name: "keep-gitkeep",
  closeBundle() {
    writeFileSync("dist/.gitkeep", "");
  },
};

export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [react(), wails("./bindings"), keepGitkeep],
});

package library

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/proc"
)

// TestNoOrphansAfterStop is the spec's Gate 1 check: launch a fixture app of
// every runtime, stop it, and find none of its processes left. It downloads
// real Node and Python, so it runs with CUBBY_NETWORK_TESTS=1 (as in CI, on
// macOS and Windows).
func TestNoOrphansAfterStop(t *testing.T) {
	if os.Getenv("CUBBY_NETWORK_TESTS") == "" {
		t.Skip("set CUBBY_NETWORK_TESTS=1 to download real toolchains")
	}
	fixtures := []struct {
		id       string
		files    map[string]string
		minProcs int // processes expected in the tree while it runs
	}{
		{
			id:    "dev.cubby.static",
			files: map[string]string{"cubby.toml": fixtureManifest("static", "static", "", `type = "static-site"`+"\nroot = \"site\""), "site/index.html": "hi"},
		},
		{
			id:       "dev.cubby.python",
			files:    map[string]string{"cubby.toml": fixtureManifest("python", "python", `version = "3.12"`, `type = "web-server"`+"\n"+`run = "python -m http.server $CUBBY_PORT --bind 127.0.0.1"`)},
			minProcs: 1,
		},
		{
			// npm starts a shell, which starts node: a three-level tree.
			id: "dev.cubby.node",
			files: map[string]string{
				"cubby.toml":   fixtureManifest("node", "node", `version = "24"`, `type = "web-server"`+"\nrun = \"npm run serve\"\nenv = { PORT = \"$CUBBY_PORT\" }"),
				"package.json": `{"name": "fixture", "private": true, "scripts": {"serve": "node server.js"}}`,
				"server.js":    `require("http").createServer((_, res) => res.end("ok")).listen(process.env.PORT, "127.0.0.1");`,
			},
			minProcs: 2,
		},
	}

	ctx := context.Background()
	lib, _ := openLibrary(t)
	for _, f := range fixtures {
		if _, err := lib.Import(ctx, newAppFolder(t, f.files)); err != nil {
			t.Fatalf("%s: %v", f.id, err)
		}
	}
	// The native fixture is this test binary, starting a child of its own.
	if _, err := lib.Import(ctx, helperApp(t, "tree", "", "")); err != nil {
		t.Fatal(err)
	}
	fixtures = append(fixtures, struct {
		id       string
		files    map[string]string
		minProcs int
	}{id: "dev.john.game", minProcs: 2})
	lib.WaitForSetups()

	for _, f := range fixtures {
		t.Run(f.id, func(t *testing.T) {
			if status := statusOf(t, lib, f.id); status != StatusReady {
				t.Fatalf("status after setup = %q, want ready (see %s)", status, lib.Logs(f.id))
			}
			start := time.Now()
			if _, err := lib.Launch(ctx, f.id); err != nil {
				t.Fatal(err)
			}
			launched := time.Since(start)
			pids := treeOf(t, lib, f.id, f.minProcs)
			start = time.Now()
			if err := lib.Stop(f.id); err != nil {
				t.Fatal(err)
			}
			t.Logf("launched in %s; %d processes stopped in %s", launched.Round(time.Millisecond), len(pids), time.Since(start).Round(time.Millisecond))
			for _, pid := range pids {
				deadline := time.Now().Add(10 * time.Second)
				for proc.Alive(pid) {
					if time.Now().After(deadline) {
						t.Fatalf("process %d of %s survived Stop", pid, f.id)
					}
					time.Sleep(50 * time.Millisecond)
				}
			}
		})
	}
}

// treeOf lists the processes of a running app, waiting until at least atLeast
// have started.
func treeOf(t *testing.T, lib *Library, id string, atLeast int) []int {
	t.Helper()
	lib.mu.Lock()
	inst := lib.running[id]
	lib.mu.Unlock()
	group, ok := inst.runner.(*proc.Group)
	if !ok {
		return nil // a static site: Cubby serves it, so there's no process
	}
	var pids []int
	eventually(t, func() bool {
		var err error
		pids, err = group.Pids()
		return err == nil && len(pids) >= atLeast
	}, fmt.Sprintf("%s to start %d processes", id, atLeast))
	return pids
}

func fixtureManifest(name, kind, version, launch string) string {
	return fmt.Sprintf(`schema = 1
[app]
id = "dev.cubby.%s"
name = "Fixture %s"
version = "1.0.0"
[runtime]
kind = %q
%s
[launch]
%s
`, name, name, kind, version, launch)
}

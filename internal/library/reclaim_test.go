package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// ids are a cleanup's items as the UI passes them back.
func ids(c Cleanup) []string {
	out := []string{}
	for _, item := range c.Items {
		out = append(out, item.ID)
	}
	return out
}

func assertReclaimed(t *testing.T, r Reclaimed, err error, skipped []string, removed ...string) {
	t.Helper()
	assertCleanup(t, r.Removed, err, removed...)
	if !slices.Equal(r.Skipped, skipped) {
		t.Errorf("skipped = %q, want %q", r.Skipped, skipped)
	}
}

// Reclaim removes what the user was shown, and nothing that has become
// removable since.
func TestReclaimRemovesOnlyWhatWasPreviewed(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0")
	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err)

	v = append(v, importTextbook(t, lib, "1.2.0")...) // makes 1.0.0 removable
	done, err := lib.Reclaim(ctx, ids(plan))
	assertReclaimed(t, done, err, []string{})
	assertExists(t, lib.versionDir(v[0]))

	plan, err = lib.Reclaimable(ctx)
	assertCleanup(t, plan, err, "version: Interactive Textbook 1.0.0")
	v = append(v, importTextbook(t, lib, "1.3.0")...) // and now 1.1.0 too
	done, err = lib.Reclaim(ctx, ids(plan))
	assertReclaimed(t, done, err, []string{}, "version: Interactive Textbook 1.0.0")
	assertGone(t, lib.versionDir(v[0]))
	for _, version := range v[1:] {
		assertExists(t, lib.versionDir(version))
	}
}

// What's in use again, or already gone, is skipped and said to be.
func TestReclaimSkipsWhatsNoLongerReclaimable(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err, "version: Interactive Textbook 1.0.0", "version: Interactive Textbook 1.1.0")
	previewed := ids(plan)

	if err := lib.UseVersion(ctx, textbookID, v[0].ID); err != nil {
		t.Fatal(err)
	}
	done, err := lib.Reclaim(ctx, previewed)
	assertReclaimed(t, done, err, previewed) // 1.0.0 is current, 1.1.0 is newer than it
	for _, version := range v {
		assertExists(t, lib.versionDir(version))
	}

	if err := lib.UseVersion(ctx, textbookID, v[3].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, textbookID); err != nil {
		t.Fatal(err)
	}
	done, err = lib.Reclaim(ctx, previewed)
	assertReclaimed(t, done, err, previewed) // the app is running
	if err := lib.Stop(textbookID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		again, err := lib.Reclaimable(ctx)
		return err == nil && len(again.Items) == len(plan.Items)
	}, "the app to stop")

	done, err = lib.Reclaim(ctx, previewed)
	assertReclaimed(t, done, err, []string{}, labels(plan)...)
	done, err = lib.Reclaim(ctx, previewed)
	assertReclaimed(t, done, err, previewed) // already gone
}

// IDs only pick from what Cubby itself finds to be removable.
func TestReclaimIDsCantNameAnythingElse(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	data := filepath.Join(lib.layout.Data(textbookID), "notes.txt")
	write(t, data, "my notes")
	plan, err := lib.Reclaimable(ctx)
	if err != nil || len(plan.Items) != 1 {
		t.Fatalf("Reclaimable() = %+v, %v", plan, err)
	}
	id := plan.Items[0].ID
	made := []string{
		"", ".", "..", "/", plan.Items[0].Path, lib.versionDir(v[2]), data,
		"data/" + textbookID, "leftover/apps/" + textbookID, "leftover/apps/" + textbookID + "/../../data",
		id + "/..", strings.ToUpper(id), strings.ReplaceAll(id, "1.0.0", "1.2.0"), "log/logs/" + textbookID,
	}
	done, err := lib.Reclaim(ctx, made)
	assertReclaimed(t, done, err, made)
	for _, version := range v {
		assertExists(t, lib.versionDir(version))
	}
	assertExists(t, data)

	// Naming something twice removes it once.
	done, err = lib.Reclaim(ctx, []string{id, id})
	assertReclaimed(t, done, err, []string{}, "version: Interactive Textbook 1.0.0")
	assertExists(t, data)
}

// A toolchain may be used by any version that isn't being removed, so if one
// that could be stays, so do the toolchains.
func TestReclaimKeepsToolchainsAVersionThatStaysMayUse(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	node := filepath.Join(lib.layout.Toolchains(), "node", "20.18.1")
	write(t, filepath.Join(node, "bin"), "node")
	importTextbook(t, lib, "1.0.0", "1.1.0")
	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err, "toolchain: Node 20.18.1")

	importTextbook(t, lib, "1.2.0") // makes 1.0.0 removable, but it wasn't previewed
	done, err := lib.Reclaim(ctx, ids(plan))
	assertReclaimed(t, done, err, ids(plan))
	assertExists(t, node)

	again, err := lib.Reclaimable(ctx)
	assertCleanup(t, again, err, "toolchain: Node 20.18.1", "version: Interactive Textbook 1.0.0")
	done, err = lib.Reclaim(ctx, ids(again))
	assertReclaimed(t, done, err, []string{}, labels(again)...)
	assertGone(t, node)
}

// What can't be removed is an error, as it is for FreeUpSpace, and isn't also
// skipped. A toolchain that stays because of it is.
func TestReclaimReportsWhatCantBeRemoved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder its owner can't change")
	}
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	write(t, filepath.Join(lib.layout.Toolchains(), "node", "20.18.1", "bin"), "node")
	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err, "toolchain: Node 20.18.1", "version: Interactive Textbook 1.0.0")
	if err := os.Chmod(lib.layout.App(textbookID), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lib.layout.App(textbookID), 0o700) })

	done, err := lib.Reclaim(ctx, ids(plan))
	if err == nil || !strings.Contains(err.Error(), "removing Interactive Textbook 1.0.0") {
		t.Errorf("Reclaim() error = %v, want 1.0.0 named", err)
	}
	assertReclaimed(t, done, nil, []string{plan.Items[1].ID})
	assertExists(t, lib.versionDir(v[0]))
}

func TestEveryReclaimableHasItsOwnID(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	// Two versions in one folder still differ.
	if err := lib.store.Reinstalled(ctx, v[0].ID, filepath.Base(lib.versionDir(v[1])), "ready"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"node", "uv"} {
		write(t, filepath.Join(lib.layout.Toolchains(), name, "1.0.0", "bin"), "x")
	}
	plan, err := lib.Reclaimable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, item := range plan.Items {
		if item.ID == "" || seen[item.ID] {
			t.Errorf("%s: %s has ID %q", item.Kind, item.Label, item.ID)
		}
		seen[item.ID] = true
	}
	if len(seen) < 5 {
		t.Errorf("only %d reclaimable: %q", len(seen), labels(plan))
	}
}

func TestReclaimNeedsTheLibrary(t *testing.T) {
	lib, _ := openLibrary(t)
	ro, err := OpenWith(context.Background(), lib.layout, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ro.Close() })
	if _, err := ro.Reclaim(context.Background(), nil); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Reclaim() = %v, want ErrReadOnly", err)
	}
	if err := ro.ClearIncoming(context.Background(), textbookID); !errors.Is(err, ErrReadOnly) {
		t.Errorf("ClearIncoming() = %v, want ErrReadOnly", err)
	}
}

// An uninstall that couldn't remove everything still says where the data it
// kept is.
func TestAPartialUninstallSaysWhereTheDataIs(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder its owner can't change")
	}
	for _, deleteData := range []bool{false, true} {
		ctx := context.Background()
		lib, _ := openLibrary(t)
		installTextbook(t, lib)
		apps := filepath.Dir(lib.layout.App(textbookID))
		if err := os.Chmod(apps, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(apps, 0o700) })

		want := ""
		if !deleteData {
			want = lib.layout.Data(textbookID)
		}
		result, err := lib.Uninstall(ctx, textbookID, deleteData)
		if err == nil || result.ID != textbookID || result.DataDir != want {
			t.Errorf("Uninstall(%v) = %+v, %v; want an error, and data in %q", deleteData, result, err, want)
		}
	}
}

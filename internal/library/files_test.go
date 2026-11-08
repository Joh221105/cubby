package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An app exported from one library installs in another as the same code,
// without the sharer's setup output or data.
func TestSharingACubbyFile(t *testing.T) {
	ctx := context.Background()
	sharer, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "<h1>v1</h1>"})
	if _, err := sharer.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	const id = "dev.john.textbook"
	a, _ := sharer.store.App(ctx, id)
	// Pretend setup built something, and the app saved data.
	write(t, filepath.Join(sharer.versionDir(a.Current), "dist", "bundle.js"), "built")
	write(t, filepath.Join(sharer.layout.Data(id), "notes.txt"), "private notes")

	name, err := sharer.ExportName(ctx, id)
	if err != nil || name != "Interactive-Textbook-1.0.0.cubby" {
		t.Errorf("ExportName() = %q, %v", name, err)
	}
	file := filepath.Join(t.TempDir(), name)
	exported, err := sharer.Export(ctx, id, file)
	if err != nil || exported.Size == 0 || exported.Large {
		t.Fatalf("Export() = %+v, %v", exported, err)
	}

	friend, _ := openLibrary(t)
	review, _, err := friend.PrepareFile(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	if review.Source != "file" || review.File != name || review.Publisher != "" || review.Update || review.AppID != id {
		t.Errorf("review = %+v", review)
	}
	if apps, _ := friend.Apps(ctx); len(apps) != 0 {
		t.Fatal("the file installed before its review was accepted")
	}
	result, err := friend.Install(ctx, review.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := friend.store.App(ctx, id)
	if got.Current.ContentHash != a.Current.ContentHash {
		t.Errorf("content hash = %s, want the sharer's %s", got.Current.ContentHash, a.Current.ContentHash)
	}
	if result.App.Source.Kind != "file" {
		t.Errorf("source = %+v", result.App.Source)
	}
	dir := friend.versionDir(got.Current)
	if _, err := os.Stat(filepath.Join(dir, "dist")); !os.IsNotExist(err) {
		t.Error("the sharer's build output came along")
	}
	if _, err := os.Stat(filepath.Join(friend.layout.Data(id), "notes.txt")); !os.IsNotExist(err) {
		t.Error("the sharer's data came along")
	}

	// A newer file for the same app is an update, with what changed.
	write(t, filepath.Join(src, "cubby.toml"), strings.Replace(
		strings.Replace(textbookManifest, `version = "1.0.0"`, `version = "1.1.0"`, 1), `network = "none"`, `network = "optional"`, 1))
	if _, err := sharer.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	newer := filepath.Join(t.TempDir(), "newer.cubby")
	if _, err := sharer.Export(ctx, id, newer); err != nil {
		t.Fatal(err)
	}
	update, _, err := friend.PrepareFile(ctx, newer)
	if err != nil {
		t.Fatal(err)
	}
	if !update.Update || update.FromVersion != "1.0.0" || len(update.Changes) != 1 ||
		update.Changes[0] != "Network use changes from none to optional" {
		t.Errorf("update review = %+v", update)
	}
}

func TestOpeningSomethingThatIsntACubbyFile(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	file := filepath.Join(t.TempDir(), "notes.cubby")
	write(t, file, "just text")
	if _, _, err := lib.PrepareFile(ctx, file); err == nil || !strings.Contains(err.Error(), "not a .cubby file") {
		t.Errorf("PrepareFile() = %v", err)
	}
	if entries, _ := os.ReadDir(lib.layout.Staging()); len(entries) != 0 {
		t.Errorf("staging kept %v", entries)
	}
}

// Versions installed before Cubby recorded file lists can still be exported
// while their folder holds only the imported files.
func TestExportingAVersionWithoutAFileList(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})); err != nil {
		t.Fatal(err)
	}
	a, _ := lib.store.App(ctx, "dev.john.textbook")
	dir := lib.versionDir(a.Current)
	if err := os.RemoveAll(filepath.Join(dir, ".cubby")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Export(ctx, a.ID, filepath.Join(t.TempDir(), "a.cubby")); err != nil {
		t.Errorf("Export() of a clean old version = %v", err)
	}

	if err := os.RemoveAll(filepath.Join(dir, ".cubby")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "site", "built.js"), "from setup")
	if _, err := lib.Export(ctx, a.ID, filepath.Join(t.TempDir(), "b.cubby")); err == nil {
		t.Error("Export() included files setup added")
	}
}

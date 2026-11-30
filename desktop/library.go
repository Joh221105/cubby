package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/library"
	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
)

// changedEvent tells the UI to reload the library: an app was added, or one
// started or stopped (including on its own).
const changedEvent = "library:changed"

// importedEvent carries the result of importing a folder dropped on the
// window, so the UI can show what happened.
const importedEvent = "library:imported"

func init() {
	application.RegisterEvent[AddAppResult](importedEvent)
}

// LibraryService gives the UI access to Cubby's library. Its exported methods
// are callable from TypeScript through generated bindings.
type LibraryService struct {
	lib      *library.Library
	quitting atomic.Bool // the user confirmed stopping running apps

	mu      sync.Mutex
	windows map[string]*appWindow // open app windows, by app ID
	window  *application.WebviewWindow
	opened  []OpenRequest // installs the UI hasn't picked up yet, oldest first
}

// appWindow is a viewer process showing one web app (see viewer.go).
type appWindow struct {
	group *proc.Group
	stdin io.WriteCloser // for commands such as "focus"
}

// Status summarizes the library's storage for the UI.
type Status struct {
	DataDir       string `json:"dataDir"`
	SchemaVersion int    `json:"schemaVersion"`
}

// AddAppResult reports what adding an app did. Import failures are reported
// here rather than as errors so the UI can show the manifest's diagnostics.
type AddAppResult struct {
	// Canceled is true when the user closed the folder picker.
	Canceled bool                 `json:"canceled"`
	Import   library.ImportResult `json:"import"`
	// Error explains why the app wasn't added; empty on success.
	Error string `json:"error"`
}

// openLibrary opens the library, migrating its database if needed. main calls it
// before Cubby's services start, while it can still show what went wrong.
func (s *LibraryService) openLibrary(ctx context.Context) error {
	l, err := layout.Default()
	if err != nil {
		return err
	}
	s.windows = make(map[string]*appWindow)
	s.lib, err = library.Open(ctx, l, s.changed)
	return err
}

// ServiceShutdown closes app windows, stops every running app, and closes
// the library.
func (s *LibraryService) ServiceShutdown() error {
	if s.lib == nil {
		return nil
	}
	s.quitting.Store(true)
	s.mu.Lock()
	windows := s.windows
	s.windows = map[string]*appWindow{}
	s.mu.Unlock()
	for _, w := range windows {
		_ = w.group.Stop() // closing a viewer can't fail in a way worth reporting during shutdown
	}
	return s.lib.Close()
}

// Status returns where the library lives and its database schema version.
func (s *LibraryService) Status(ctx context.Context) (Status, error) {
	if s.lib == nil {
		return Status{}, errors.New("the library isn't open")
	}
	version, err := s.lib.SchemaVersion(ctx)
	if err != nil {
		return Status{}, err
	}
	return Status{DataDir: s.lib.Location(), SchemaVersion: version}, nil
}

// Apps lists every app in the library.
func (s *LibraryService) Apps(ctx context.Context) ([]library.App, error) {
	return s.lib.Apps(ctx)
}

// AddApp asks the user for an app folder and imports it.
func (s *LibraryService) AddApp(ctx context.Context) (AddAppResult, error) {
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("Add an app").
		SetMessage("Choose a folder with a cubby.toml at its root.").
		SetButtonText("Add").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil {
		return AddAppResult{}, err
	}
	if path == "" {
		return AddAppResult{Canceled: true}, nil
	}
	return s.importFolder(ctx, path), nil
}

func (s *LibraryService) importFolder(ctx context.Context, path string) AddAppResult {
	result, err := s.lib.Import(ctx, path)
	out := AddAppResult{Import: result}
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		out.Error = fmt.Sprintf("There's no %s in %s.", manifest.FileName, path)
	default:
		out.Error = err.Error()
	}
	return out
}

// Launch starts an app. A web app then opens in a window of its own (or the
// browser, if its manifest asks), including when it was already running.
func (s *LibraryService) Launch(ctx context.Context, id string) error {
	launched, err := s.lib.Launch(ctx, id)
	if errors.Is(err, library.ErrStopped) {
		return nil // which is what the user asked for
	}
	if err != nil {
		return err
	}
	if launched.URL == "" {
		return nil
	}
	switch launched.Open {
	case manifest.OpenWindow:
		return s.showWindow(ctx, id, launched.URL)
	case manifest.OpenBrowser:
		if app := application.Get(); app != nil {
			return app.Browser.OpenURL(launched.URL)
		}
	}
	return nil
}

// showWindow opens the app's window, or brings it to the front if it's
// already open.
func (s *LibraryService) showWindow(ctx context.Context, id, url string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.windows[id]; ok {
		_, err := io.WriteString(w.stdin, "focus\n")
		return err
	}

	app, err := s.lib.App(ctx, id)
	if err != nil {
		return err
	}
	icon := ""
	if app.Icon != "" {
		icon, _ = s.lib.AppFile(ctx, id, app.Icon) // no icon just means the default one
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, viewerArgs(id, url, app.Name, icon)...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	group, err := proc.Start(cmd)
	if err != nil {
		return fmt.Errorf("opening %s's window: %w", app.Name, err)
	}
	w := &appWindow{group: group, stdin: stdin}
	s.windows[id] = w
	go s.watchWindow(id, w)
	return nil
}

// watchWindow stops the app once its window closes, as quitting a desktop
// app would.
func (s *LibraryService) watchWindow(id string, w *appWindow) {
	<-w.group.Done()
	s.mu.Lock()
	if s.windows[id] == w {
		delete(s.windows, id)
	}
	s.mu.Unlock()
	if !s.quitting.Load() && s.lib.IsRunning(id) {
		_ = s.lib.Stop(id) // a failed stop shows in the library as the app still running
	}
}

// closeStaleWindows closes the windows of apps that are no longer running,
// such as after Stop or a crash.
func (s *LibraryService) closeStaleWindows() {
	if s.lib == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, w := range s.windows {
		if !s.lib.IsRunning(id) {
			delete(s.windows, id)
			go func() { _ = w.group.Stop() }() // the app is gone; its window has nothing to show
		}
	}
}

// changed runs whenever the library changes: it updates the UI and the app
// windows.
func (s *LibraryService) changed() {
	emitChanged()
	s.closeStaleWindows()
}

// RetrySetup runs an app's setup again after it failed.
func (s *LibraryService) RetrySetup(ctx context.Context, id string) error {
	return s.lib.RetrySetup(ctx, id)
}

// Stop stops an app and everything it started.
func (s *LibraryService) Stop(id string) error {
	return s.lib.Stop(id)
}

// Collections lists every collection, including empty ones.
func (s *LibraryService) Collections(ctx context.Context) ([]library.Collection, error) {
	return s.lib.Collections(ctx)
}

// AddToCollection puts an app in the named collection, creating it if needed.
func (s *LibraryService) AddToCollection(ctx context.Context, appID, name string) error {
	return s.lib.AddToCollection(ctx, appID, name)
}

// RemoveFromCollection takes an app out of a collection.
func (s *LibraryService) RemoveFromCollection(ctx context.Context, appID string, collectionID int64) error {
	return s.lib.RemoveFromCollection(ctx, appID, collectionID)
}

// RenameCollection renames a collection.
func (s *LibraryService) RenameCollection(ctx context.Context, id int64, name string) error {
	return s.lib.RenameCollection(ctx, id, name)
}

// DeleteCollection deletes a collection; its apps stay in the library.
func (s *LibraryService) DeleteCollection(ctx context.Context, id int64) error {
	return s.lib.DeleteCollection(ctx, id)
}

// SetFavorite marks or unmarks an app as a favorite.
func (s *LibraryService) SetFavorite(ctx context.Context, appID string, favorite bool) error {
	return s.lib.SetFavorite(ctx, appID, favorite)
}

// Readme returns the text of the app's README, or "" if it has none.
func (s *LibraryService) Readme(ctx context.Context, appID string) (string, error) {
	return s.lib.Readme(ctx, appID)
}

// OpenSetupLog opens the app's latest setup log in the default viewer.
func (s *LibraryService) OpenSetupLog(ctx context.Context, id string) error {
	app, err := s.lib.App(ctx, id)
	if err != nil {
		return err
	}
	if app.SetupLogPath == "" {
		return fmt.Errorf("%s has no setup log", app.Name)
	}
	return application.Get().Browser.OpenFile(app.SetupLogPath)
}

// importDropped imports folders dropped on the window, one at a time in the
// background, and reports each result to the UI. A dropped .cubby file opens
// its install review instead.
func (s *LibraryService) importDropped(paths []string) {
	go func() {
		for _, p := range paths {
			if s.openArg(p) {
				continue
			}
			result := s.importFolder(context.Background(), p)
			if app := application.Get(); app != nil {
				app.Event.Emit(importedEvent, result)
			}
		}
	}()
}

// OpenLog opens the app's most recent launch log in the default viewer.
func (s *LibraryService) OpenLog(ctx context.Context, id string) error {
	app, err := s.lib.App(ctx, id)
	if err != nil {
		return err
	}
	if app.LogPath == "" {
		return fmt.Errorf("%s hasn't been launched yet, so it has no log", app.Name)
	}
	return application.Get().Browser.OpenFile(app.LogPath)
}

// confirmQuit runs when the user quits Cubby. With apps running, it asks
// before stopping them and returns false; if the user agrees, it quits again,
// and shutdown stops the apps.
func (s *LibraryService) confirmQuit() bool {
	running := 0
	if s.lib != nil {
		running = s.lib.RunningCount()
	}
	if running == 0 || s.quitting.Load() {
		return true
	}
	app := application.Get()
	message := "1 app is running. Quitting Cubby stops it."
	if running > 1 {
		message = fmt.Sprintf("%d apps are running. Quitting Cubby stops them.", running)
	}
	dialog := app.Dialog.Question().SetTitle("Quit Cubby?").SetMessage(message)
	stop := dialog.AddButton("Stop and Quit").OnClick(func() {
		s.quitting.Store(true)
		app.Quit()
	})
	cancel := dialog.AddButton("Cancel")
	dialog.SetDefaultButton(stop).SetCancelButton(cancel)
	dialog.Show()
	return false
}

func emitChanged() {
	if app := application.Get(); app != nil {
		app.Event.Emit(changedEvent)
	}
}

// Versions lists an app's installed versions, newest first.
func (s *LibraryService) Versions(ctx context.Context, appID string) ([]library.VersionInfo, error) {
	return s.lib.Versions(ctx, appID)
}

// UseVersion switches an app to another installed version, such as rolling
// back a broken update.
func (s *LibraryService) UseVersion(ctx context.Context, appID string, versionID int64) error {
	if err := s.lib.UseVersion(ctx, appID, versionID); err != nil {
		return err
	}
	// A GitHub app may now be behind; errors just wait for the next check.
	go func() { _ = s.lib.CheckUpdates(context.Background()) }()
	return nil
}

// UpdateFromSource imports an app again from the folder it came from.
func (s *LibraryService) UpdateFromSource(ctx context.Context, appID string) AddAppResult {
	result, err := s.lib.UpdateFromSource(ctx, appID)
	out := AddAppResult{Import: result}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

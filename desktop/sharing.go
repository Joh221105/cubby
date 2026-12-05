package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Joh221105/cubby/internal/bundle"
	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/library"
)

// openEvent tells the UI something asked Cubby to install an app: a
// cubby://install link or a .cubby file, opened by the OS or dropped on the
// window.
const openEvent = "library:open"

func init() {
	application.RegisterEvent[OpenRequest](openEvent)
}

// OpenRequest kinds.
const (
	openGitHub = "github"
	openFile   = "file"
)

// OpenRequest is an app to show the install review for.
type OpenRequest struct {
	Kind   string `json:"kind"`   // openGitHub or openFile
	Target string `json:"target"` // owner/repo[@ref], or a file path
}

// ReviewResult is a review ready to accept, or why there isn't one. Errors
// come back here rather than as exceptions so the UI can act on them.
type ReviewResult struct {
	Review      *library.Review      `json:"review,omitempty"`
	Import      library.ImportResult `json:"import"`
	Error       string               `json:"error"`
	NeedsSignIn bool                 `json:"needsSignIn"` // signing in might help
	UpToDate    bool                 `json:"upToDate"`
}

func reviewResult(review library.Review, result library.ImportResult, err error) ReviewResult {
	if err != nil {
		return ReviewResult{Import: result, Error: err.Error(),
			NeedsSignIn: errors.Is(err, library.ErrNeedsSignIn), UpToDate: errors.Is(err, library.ErrUpToDate)}
	}
	return ReviewResult{Review: &review, Import: result}
}

// ExportResult reports an export. Like AddAppResult, failures come back as
// Error so the UI can show them.
type ExportResult struct {
	Canceled bool                 `json:"canceled"`
	File     library.ExportResult `json:"file"`
	Error    string               `json:"error"`
}

// ChooseAppFile asks the user for a .cubby file; "" means they canceled.
func (s *LibraryService) ChooseAppFile() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Open a Cubby app").
		AddFilter("Cubby apps", "*"+bundle.Ext).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForSingleSelection()
}

// PrepareFile unpacks a .cubby file and returns what it will run. Nothing
// runs until Install is called with the review's ID.
func (s *LibraryService) PrepareFile(ctx context.Context, path string) ReviewResult {
	review, result, err := s.lib.PrepareFile(ctx, path)
	return reviewResult(review, result, err)
}

// Install installs an app the user reviewed and accepted.
func (s *LibraryService) Install(ctx context.Context, reviewID string) AddAppResult {
	result, err := s.lib.Install(ctx, reviewID)
	out := AddAppResult{Import: result}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

// Discard deletes a review the user declined.
func (s *LibraryService) Discard(reviewID string) error {
	return s.lib.Discard(reviewID)
}

// Export asks where to save, then writes the app's current version to a
// .cubby file there.
func (s *LibraryService) Export(ctx context.Context, appID string) (ExportResult, error) {
	name, err := s.lib.ExportName(ctx, appID)
	if err != nil {
		return ExportResult{}, err
	}
	path, err := application.Get().Dialog.SaveFile().
		SetMessage("Anyone with Cubby can install this file. It doesn't include the app's data.").
		SetFilename(name).
		AddFilter("Cubby apps", "*"+bundle.Ext).
		PromptForSingleSelection()
	if err != nil {
		return ExportResult{}, err
	}
	if path == "" {
		return ExportResult{Canceled: true}, nil
	}
	if !strings.EqualFold(filepath.Ext(path), bundle.Ext) {
		path += bundle.Ext
	}
	file, err := s.lib.Export(ctx, appID, path)
	if err != nil {
		return ExportResult{Error: err.Error()}, nil
	}
	return ExportResult{File: file}, nil
}

// ShowFile opens the folder holding path in Finder or Explorer.
func (s *LibraryService) ShowFile(path string) error {
	return application.Get().Browser.OpenFile(filepath.Dir(path))
}

// TakeOpenRequest returns the next install Cubby was asked to show, once, or
// nil if there are no more. The UI takes them when it's ready, and whenever
// an event says there's another.
func (s *LibraryService) TakeOpenRequest() *OpenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.opened) == 0 {
		return nil
	}
	r := s.opened[0]
	s.opened = s.opened[1:]
	return &r
}

func (s *LibraryService) takeOpenRequests() []OpenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	requests := s.opened
	s.opened = nil
	return requests
}

// openArg shows the install review for an argument Cubby was opened with: a
// cubby://install link or a .cubby file. It reports whether arg was either.
func (s *LibraryService) openArg(arg string) bool {
	switch {
	case strings.HasPrefix(arg, "cubby://"):
		ref, err := github.ParseInstallLink(arg)
		if err != nil {
			return false
		}
		s.open(OpenRequest{Kind: openGitHub, Target: ref.String()})
	case strings.EqualFold(filepath.Ext(arg), bundle.Ext):
		s.open(OpenRequest{Kind: openFile, Target: arg})
	default:
		return false
	}
	return true
}

func (s *LibraryService) open(r OpenRequest) {
	s.mu.Lock()
	s.opened = append(s.opened, r)
	window := s.window
	s.mu.Unlock()
	if app := application.Get(); app != nil {
		app.Event.Emit(openEvent, r)
	}
	if window != nil {
		window.Show()
		window.Focus()
	}
}

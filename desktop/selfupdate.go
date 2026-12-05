package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	ghupdate "github.com/wailsapp/wails/v3/pkg/updater/providers/github"

	"github.com/Joh221105/cubby/internal/httpclient"
	"github.com/Joh221105/cubby/internal/library"
	"github.com/Joh221105/cubby/internal/updatesig"
)

// version is the release this build is, without a leading v. Release builds
// set it with -ldflags "-X main.version=1.2.3"; builds without one, such as
// local and development builds, never update themselves (D-051).
var version = ""

const (
	// releasesRepo is where Cubby's own releases are published.
	releasesRepo = "Joh221105/cubby"
	// selfUpdateEvent tells the UI that a newer Cubby is available.
	selfUpdateEvent = "cubby:update"
	// firstSelfUpdateCheck waits a little after startup, so the check never
	// slows down opening the library.
	firstSelfUpdateCheck = 20 * time.Second
)

func init() {
	application.RegisterEvent[SelfUpdate](selfUpdateEvent)
}

// SelfUpdate is a newer release of Cubby, as the UI shows it. The event
// carries an empty one when an update that was offered is withdrawn.
type SelfUpdate struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

// SelfUpdateStatus is what the UI needs to offer an update.
type SelfUpdateStatus struct {
	// Enabled is false in builds without a version, which never update.
	Enabled   bool        `json:"enabled"`
	Version   string      `json:"version"`
	Available *SelfUpdate `json:"available"`
	// Blocked says why an available update can't install on this machine,
	// such as Cubby running from a folder it can't write to.
	Blocked string `json:"blocked"`
}

// SelfUpdateService checks GitHub Releases for a newer Cubby and installs it
// when the user asks. Releases are signed; anything unsigned, or signed with
// another key, is refused (see signedReleases).
type SelfUpdateService struct {
	library *LibraryService
	stop    context.CancelFunc

	mu        sync.Mutex
	available *SelfUpdate
	installer selfInstaller // nil when updates are off
}

// selfInstaller is the part of Wails's updater the service drives, so tests
// can stand in for it.
type selfInstaller interface {
	Check(ctx context.Context) (*updater.Release, error)
	DownloadAndInstall(ctx context.Context) error
	Restart(ctx context.Context) error
}

// ServiceStartup configures the updater and starts checking for updates.
//
//nolint:unparam // the signature is Wails's service interface
func (s *SelfUpdateService) ServiceStartup(context.Context, application.ServiceOptions) error {
	if version == "" {
		return nil
	}
	if err := recordInstalledVersion(version); err != nil {
		log.Printf("recording Cubby's version for Settings: %v", err)
	}
	app := application.Get()
	provider, err := newSignedReleases(releasesRepo, "", "https://github.com", httpclient.New(), updatesig.PublicKeyBytes())
	if err != nil {
		log.Printf("self-update off: %v", err)
		return nil
	}
	err = app.Updater.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{provider},
		PublicKey:      updatesig.PublicKeyBytes(),
		Window:         updater.WindowNone, // Cubby's own UI offers the update
	})
	if err != nil {
		log.Printf("self-update off: %v", err)
		return nil
	}
	s.installer = app.Updater
	ctx, stop := context.WithCancel(context.Background())
	s.stop = stop
	go s.checkPeriodically(ctx)
	return nil
}

// ServiceShutdown stops the checks.
//
//nolint:unparam // the signature is Wails's service interface
func (s *SelfUpdateService) ServiceShutdown() error {
	if s.stop != nil {
		s.stop()
	}
	return nil
}

func (s *SelfUpdateService) checkPeriodically(ctx context.Context) {
	wait := firstSelfUpdateCheck
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if err := s.check(ctx); err != nil && ctx.Err() == nil {
			// Offline, rate-limited, or a release without this platform's
			// files: try again next time, and say nothing to the user.
			log.Printf("checking for a Cubby update: %v", err)
		}
		wait = updateCheckEvery
	}
}

// check asks GitHub for a newer release and tells the UI when there is one.
func (s *SelfUpdateService) check(ctx context.Context) error {
	release, err := s.installer.Check(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if release == nil {
		if s.available != nil {
			// The release was withdrawn: take the offer back.
			s.available = nil
			if app := application.Get(); app != nil {
				app.Event.Emit(selfUpdateEvent, SelfUpdate{})
			}
		}
		return nil
	}
	found := &SelfUpdate{Version: release.Version, Notes: release.Notes}
	if s.available == nil || s.available.Version != found.Version {
		s.available = found
		if app := application.Get(); app != nil {
			app.Event.Emit(selfUpdateEvent, *found)
		}
	}
	return nil
}

// Status reports this build's version and any update found so far.
func (s *SelfUpdateService) Status() SelfUpdateStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := SelfUpdateStatus{Enabled: s.installer != nil, Version: version, Available: s.available}
	if status.Available != nil {
		status.Blocked = installBlocker()
	}
	return status
}

// Install downloads the update found by the last check, verifies its
// signature, and restarts into it. The UI has already said that running apps
// will stop, so quitting doesn't ask again.
func (s *SelfUpdateService) Install(ctx context.Context) error {
	s.mu.Lock()
	installer, available := s.installer, s.available
	s.mu.Unlock()
	if installer == nil || available == nil {
		return errors.New("there's no update to install")
	}
	if blocked := installBlocker(); blocked != "" {
		return errors.New(blocked)
	}
	// Quitting cancels setups, and Wails's helper gives up on a Cubby that
	// takes more than 30 seconds to quit, so don't start while one runs.
	if names := s.settingUp(ctx); len(names) > 0 {
		return fmt.Errorf("wait for %s to finish setting up, then update", strings.Join(names, " and "))
	}
	if err := installer.DownloadAndInstall(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // the user canceled the download
		}
		return fmt.Errorf("couldn't install Cubby %s: %w", available.Version, err)
	}
	if ctx.Err() != nil {
		return ctx.Err() // canceled just as the download finished: don't restart
	}
	if s.library != nil {
		s.library.quitting.Store(true)
	}
	if err := installer.Restart(ctx); err != nil {
		if s.library != nil {
			s.library.quitting.Store(false)
		}
		return fmt.Errorf("downloaded Cubby %s but couldn't restart into it: %w", available.Version, err)
	}
	return nil
}

// settingUp names the apps whose setup is running.
func (s *SelfUpdateService) settingUp(ctx context.Context) []string {
	if s.library == nil || s.library.lib == nil {
		return nil
	}
	apps, err := s.library.lib.Apps(ctx)
	if err != nil {
		return nil
	}
	var names []string
	for _, app := range apps {
		if app.Status == library.StatusInstalling || (app.Incoming != nil && app.Incoming.Status == library.StatusInstalling) {
			names = append(names, app.Name)
		}
	}
	return names
}

// installBlocker says why Cubby can't replace itself here, or "" if it can.
// The updater stages the new version next to the current one and swaps it
// in, so it needs to write to the folder Cubby is in.
var installBlocker = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return blockerFor(installTarget(exe))
}

// installTarget is what an update replaces: Cubby.app on macOS, the
// executable elsewhere.
func installTarget(exe string) string {
	if dir := filepath.Dir(exe); filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
		return filepath.Dir(filepath.Dir(dir))
	}
	return exe
}

func blockerFor(target string) string {
	if strings.Contains(target, "/AppTranslocation/") {
		return "macOS is running Cubby from a temporary copy, so it can't update itself. Move Cubby to your Applications folder, open it from there, and try again"
	}
	dir := filepath.Dir(target)
	probe, err := os.MkdirTemp(dir, ".cubby-update-check-")
	if err != nil {
		return fmt.Sprintf("Cubby can't write to %s, so it can't replace itself. Move Cubby to a folder you can change, such as Applications, or download the new version from GitHub", dir)
	}
	_ = os.Remove(probe)
	return ""
}

// signedReleases reads Cubby's releases through Wails's GitHub provider and
// adds each update's signatures, published next to it as "<archive>.sig". It
// refuses a release unless the key says its archive is that version (so an
// old archive can't come back under a newer tag), and hands the digest
// signature to the updater, which checks it against the downloaded bytes.
type signedReleases struct {
	inner     updater.Provider
	repo      string
	web       string // https://github.com, where release files download from
	http      *http.Client
	publicKey []byte
}

// maxSignatureSize bounds a signature file; a real one is under 100 bytes.
const maxSignatureSize = 1024

// newSignedReleases reads repo's releases from the GitHub API at api ("" for
// api.github.com) and their files from web.
func newSignedReleases(repo, api, web string, client *http.Client, publicKey []byte) (*signedReleases, error) {
	inner, err := ghupdate.New(ghupdate.Config{
		Repository:    repo,
		BaseURL:       api,
		ChecksumAsset: "SHA256SUMS",
		AssetMatcher:  matchUpdateArchive,
		HTTPClient:    client,
	})
	if err != nil {
		return nil, err
	}
	return &signedReleases{inner: inner, repo: repo, web: strings.TrimSuffix(web, "/"), http: client, publicKey: publicKey}, nil
}

func (p *signedReleases) Name() string { return "github" }

func (p *signedReleases) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	release, err := p.inner.Check(ctx, req)
	if err != nil || release == nil {
		return release, err
	}
	if release.Verification == nil || len(release.Verification.Digest) == 0 {
		return nil, fmt.Errorf("release %s has no checksum for %s", release.Version, release.Artifact.Filename)
	}
	tag, _ := release.Metadata["github.release.tag"].(string)
	if tag == "" {
		return nil, fmt.Errorf("release %s doesn't say its tag", release.Version)
	}
	sigURL := fmt.Sprintf("%s/%s/releases/download/%s/%s", p.web, p.repo,
		url.PathEscape(tag), url.PathEscape(release.Artifact.Filename+updatesig.Ext))
	file, err := p.fetch(ctx, sigURL)
	if err != nil {
		return nil, fmt.Errorf("release %s: signature: %w", release.Version, err)
	}
	sigs, err := updatesig.ParseSignatures(file)
	if err != nil {
		return nil, fmt.Errorf("release %s: %w", release.Version, err)
	}
	err = updatesig.VerifyStatement(p.publicKey, release.Version, release.Artifact.Filename, release.Verification.Digest, sigs)
	if err != nil {
		return nil, fmt.Errorf("release %s: %w", release.Version, err)
	}
	release.Verification.SignatureAlgo = updatesig.Algo
	release.Verification.Signature = sigs.Digest
	return release, nil
}

func (p *signedReleases) Download(ctx context.Context, r *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return p.inner.Download(ctx, r, dst, onProgress)
}

func (p *signedReleases) fetch(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() // a read error says more than a close error
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxSignatureSize))
}

// updateArchiveSuffix is how a release names this platform's update archive:
// "Cubby-1.2.3-macos-universal-update.zip" holds Cubby.app, and
// "Cubby-1.2.3-windows-amd64-update.zip" holds Cubby.exe.
func updateArchiveSuffix(goos, goarch string) string {
	switch goos {
	case "darwin":
		return "-macos-universal-update.zip"
	case "windows":
		return "-windows-" + goarch + "-update.zip"
	}
	return ""
}

// matchUpdateArchive picks this platform's update archive from a release.
func matchUpdateArchive(req updater.CheckRequest, assets []ghupdate.ReleaseAsset) int {
	goos, goarch := req.Platform, req.Arch
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	suffix := updateArchiveSuffix(goos, goarch)
	if suffix == "" {
		return -1
	}
	for i, a := range assets {
		if strings.HasPrefix(a.Name, "Cubby-") && strings.HasSuffix(a.Name, suffix) {
			return i
		}
	}
	return -1
}

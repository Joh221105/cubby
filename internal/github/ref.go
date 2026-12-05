// Package github installs apps from GitHub: it parses repository references,
// resolves them to commits, downloads source archives, and signs users in
// with the device flow so private repositories can be installed too.
package github

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Ref names a repository and, optionally, a tag, branch, or commit in it.
type Ref struct {
	Owner string
	Repo  string
	// Ref is a tag, branch, or commit SHA. Empty means the latest release,
	// or the default branch if the repository has no releases.
	Ref string
}

var (
	ownerName = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
)

// ParseRef reads a repository reference in any of the forms people paste:
//
//	owner/repo
//	github:owner/repo
//	github.com/owner/repo
//	https://github.com/owner/repo(.git)
//	https://github.com/owner/repo/tree/<branch>
//
// each optionally followed by @tag, @branch, or @sha.
func ParseRef(s string) (Ref, error) {
	in := strings.TrimSpace(s)
	rest := strings.TrimPrefix(in, "github:")
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "https://"), "http://")
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "www."), "github.com/")

	var r Ref
	rest, r.Ref, _ = strings.Cut(rest, "@")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	switch {
	case len(parts) == 2:
	case len(parts) >= 4 && parts[2] == "tree" && r.Ref == "":
		r.Ref = strings.Join(parts[3:], "/") // a branch link; branch names can contain slashes
	default:
		return Ref{}, fmt.Errorf("%q isn't a GitHub repository; use owner/repo or a github.com link", s)
	}
	r.Owner, r.Repo = parts[0], strings.TrimSuffix(parts[1], ".git")
	if !ownerName.MatchString(r.Owner) || !repoName.MatchString(r.Repo) || r.Repo == "." || r.Repo == ".." ||
		strings.HasSuffix(r.Repo, ".git") { // GitHub has no such names, and the suffix would be dropped on the next read
		return Ref{}, fmt.Errorf("%q isn't a valid GitHub repository name", r.Owner+"/"+r.Repo)
	}
	if !validRefName(r.Ref) {
		return Ref{}, fmt.Errorf("%q isn't a valid tag, branch, or commit", r.Ref)
	}
	return r, nil
}

// validRefName follows the rules of git check-ref-format that keep a name
// readable and inside its own repository in a URL. Empty is valid.
func validRefName(ref string) bool {
	return utf8.ValidString(ref) && !strings.ContainsAny(ref, "~^:?*[\\") && !strings.ContainsFunc(ref, misleading) &&
		!strings.Contains(ref, "..") && ref != "."
}

// misleading reports spaces, control characters, and invisible ones, which
// could make a review show a different name. Joiners are part of how some
// languages are written.
func misleading(r rune) bool {
	const zwnj, zwj = '\u200c', '\u200d'
	return unicode.IsSpace(r) || unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != zwnj && r != zwj)
}

// FullName is "owner/repo".
func (r Ref) FullName() string {
	return r.Owner + "/" + r.Repo
}

// String is "owner/repo", or "owner/repo@ref".
func (r Ref) String() string {
	if r.Ref == "" {
		return r.FullName()
	}
	return r.FullName() + "@" + r.Ref
}

// URL is the repository's page on GitHub.
func (r Ref) URL() string {
	return "https://github.com/" + r.FullName()
}

// InstallLink is a link that opens Cubby's install screen for the repository.
func (r Ref) InstallLink() string {
	q := url.Values{"repo": {r.FullName()}}
	if r.Ref != "" {
		q.Set("ref", r.Ref)
	}
	return "cubby://install?" + q.Encode()
}

// ParseInstallLink reads a cubby://install link.
func ParseInstallLink(link string) (Ref, error) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "cubby" || (u.Host != "install" && u.Opaque != "install") {
		return Ref{}, fmt.Errorf("%q isn't a Cubby install link", link)
	}
	repo := u.Query().Get("repo")
	if ref := u.Query().Get("ref"); ref != "" {
		repo += "@" + ref
	}
	return ParseRef(repo)
}

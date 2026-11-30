package github_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/github"
)

// Whatever ParseRef accepts must name the same thing again when it's written
// out and read back, since that's how references are stored and shared, and
// must stay inside its own repository in an API path.
func FuzzParseRef(f *testing.F) {
	for _, seed := range []string{
		"john/serve", "github:john/serve@v1.2.0", "https://github.com/john/serve.git",
		"https://github.com/john/serve/tree/feat/ui", "john/my.app_2@4f2a9c1", "  john/serve\n",
		"john/serve.git.git", "john/serve@..", "john/serve@../../x", "john/serve/tree/x\r/", "john/serve@v1@v2",
		"john/serve@a//b", "john/serve@/x", "john/serve@x/", "john/serve@\xff", "john/..git", "", "@", "//@",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		r, err := github.ParseRef(in)
		if err != nil {
			if r != (github.Ref{}) {
				t.Errorf("ParseRef(%q) = %+v with an error", in, r)
			}
			return
		}
		if back, err := github.ParseRef(r.String()); err != nil || back != r {
			t.Errorf("ParseRef(%q) = %+v; reading back %q = %+v, %v", in, r, r, back, err)
		}
		if back, err := github.ParseInstallLink(r.InstallLink()); err != nil || back != r {
			t.Errorf("ParseRef(%q) = %+v; reading back %q = %+v, %v", in, r, r.InstallLink(), back, err)
		}
		if back, err := github.ParseRef(r.URL()); err != nil || back.FullName() != r.FullName() {
			t.Errorf("ParseRef(%q) = %+v; reading back %q = %+v, %v", in, r, r.URL(), back, err)
		}
		for _, part := range strings.Split(r.FullName()+"/"+url.PathEscape(r.Ref), "/") {
			if part == "." || part == ".." {
				t.Errorf("ParseRef(%q) = %+v, which leaves its repository", in, r)
			}
		}
	})
}

package proc

import (
	"slices"
	"strings"
	"testing"
)

func TestEnvironLeavesOutGitHubSettings(t *testing.T) {
	t.Setenv("CUBBY_GITHUB_TOKEN", "s3cret")
	t.Setenv("CUBBY_GITHUB_API_URL", "http://localhost")
	t.Setenv("CUBBY_HOME", "/cubby")
	t.Setenv("MY_CUBBY_GITHUB_TOKEN", "mine")
	env := Environ()
	for _, entry := range env {
		if strings.HasPrefix(entry, "CUBBY_GITHUB_") {
			name, _, _ := strings.Cut(entry, "=")
			t.Errorf("Environ() includes %s", name)
		}
	}
	for _, want := range []string{"CUBBY_HOME=/cubby", "MY_CUBBY_GITHUB_TOKEN=mine"} {
		if !slices.Contains(env, want) {
			t.Errorf("Environ() is missing %s", want)
		}
	}
}

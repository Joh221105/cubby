package github_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
)

func deviceFlow(gh *githubtest.Server) *github.DeviceFlow {
	return &github.DeviceFlow{ClientID: "Iv1.test", Web: gh.URL, HTTP: http.DefaultClient}
}

func TestStartingASignInThatGitHubRefuses(t *testing.T) {
	for code, want := range map[string]string{
		"device_flow_disabled":         "turn on Device Flow",
		"incorrect_client_credentials": "incorrect_client_credentials",
	} {
		gh := githubtest.New(t)
		gh.CodeError = code
		if _, err := deviceFlow(gh).Start(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Start() with %s = %v, want it to say %q", code, err, want)
		}
	}

	gh := githubtest.New(t)
	gh.Close()
	if _, err := deviceFlow(gh).Start(context.Background()); err == nil || !strings.Contains(err.Error(), "reaching GitHub") {
		t.Errorf("Start() offline = %v", err)
	}
}

func TestSignInsThatEndWithoutAToken(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*githubtest.Server)
		is   error  // the error, or
		says string // part of its message
	}{
		{name: "expired_token", set: func(gh *githubtest.Server) { gh.TokenError = "expired_token" }, is: github.ErrCodeExpired},
		{name: "token_expired", set: func(gh *githubtest.Server) { gh.TokenError = "token_expired" }, is: github.ErrCodeExpired},
		{name: "access_denied", set: func(gh *githubtest.Server) { gh.TokenError = "access_denied" }, is: github.ErrAccessDenied},
		{name: "device flow disabled", set: func(gh *githubtest.Server) { gh.TokenError = "device_flow_disabled" }, says: "turn on Device Flow"},
		{name: "unknown error", set: func(gh *githubtest.Server) { gh.TokenError = "surprise" }, says: "surprise"},
		{name: "described error", set: func(gh *githubtest.Server) {
			gh.TokenBody = `{"error":"x","error_description":"The code is wrong."}`
		}, says: "The code is wrong."},
		{name: "standard error status", set: func(gh *githubtest.Server) {
			gh.TokenStatus, gh.TokenError = http.StatusBadRequest, "access_denied"
		}, is: github.ErrAccessDenied},
		{name: "server error", set: func(gh *githubtest.Server) {
			gh.TokenStatus, gh.TokenBody = http.StatusInternalServerError, `{"error":"access_denied"}`
		}, says: "500"},
		{name: "not JSON", set: func(gh *githubtest.Server) { gh.TokenBody = "<html>" }, says: "sign-in answer"},
		{name: "no token", set: func(gh *githubtest.Server) { gh.TokenBody = "{}" }, says: "no token"},
		{name: "offline", set: func(gh *githubtest.Server) { gh.Close() }, says: "reaching GitHub"},
	} {
		t.Run(c.name, func(t *testing.T) {
			gh := githubtest.New(t)
			flow := deviceFlow(gh)
			code, err := flow.Start(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			c.set(gh)
			token, err := flow.Wait(context.Background(), code)
			if err == nil || token != (github.Token{}) {
				t.Fatalf("Wait() = %+v, %v; want an error", token, err)
			}
			if c.is != nil && !errors.Is(err, c.is) {
				t.Errorf("Wait() = %v, want %v", err, c.is)
			}
			if !strings.Contains(err.Error(), c.says) {
				t.Errorf("Wait() = %v, want it to say %q", err, c.says)
			}
		})
	}
}

func TestASignInCodeNobodyEnters(t *testing.T) {
	gh := githubtest.New(t)
	gh.TokenError, gh.ExpiresIn = "authorization_pending", 1
	flow := deviceFlow(gh)
	code, err := flow.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := flow.Wait(context.Background(), code); !errors.Is(err, github.ErrCodeExpired) {
		t.Errorf("Wait() = %v, want ErrCodeExpired", err)
	}
}

func TestSlowDownIsObeyed(t *testing.T) {
	gh := githubtest.New(t)
	gh.TokenError, gh.TokenInterval = "slow_down", 1
	polls := 0
	gh.OnToken = func() {
		if polls++; polls == 2 {
			gh.TokenError = "" // signed in
		}
	}
	flow := deviceFlow(gh)
	code, err := flow.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	token, err := flow.Wait(context.Background(), code)
	if err != nil || token.Access != githubtest.Token || polls != 2 {
		t.Errorf("Wait() = %+v, %v after %d polls", token, err, polls)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Errorf("polled again after %v; slow_down asked for a second", waited)
	}
}

func TestCancelingASignIn(t *testing.T) {
	gh := githubtest.New(t)
	gh.TokenError = "authorization_pending"
	flow := deviceFlow(gh)
	ctx, cancel := context.WithCancel(context.Background())
	code, err := flow.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	code.Interval = 60
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, err := flow.Wait(ctx, code); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait() = %v, want context.Canceled", err)
	}
}

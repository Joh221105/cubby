package main

import "testing"

// Requests that arrive together, or before the UI is ready, all wait for it.
func TestOpenRequestsWaitInOrder(t *testing.T) {
	var s LibraryService
	for _, arg := range []string{"cubby://install?repo=john%2Fserve", "notes.cubby", "cubby://nonsense", "--flag", "cubby://install?repo=john%2Fserve"} {
		s.openArg(arg)
	}
	want := []OpenRequest{{"github", "john/serve"}, {"file", "notes.cubby"}, {"github", "john/serve"}}
	for i, w := range want {
		if got := s.TakeOpenRequest(); got == nil || *got != w {
			t.Errorf("request %d = %+v, want %+v", i, got, w)
		}
	}
	if got := s.TakeOpenRequest(); got != nil {
		t.Errorf("one more request: %+v", got)
	}
}

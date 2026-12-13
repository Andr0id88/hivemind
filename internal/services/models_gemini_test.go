package services

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func TestGeminiChoicesAreRecentFirstThenAgyModels(t *testing.T) {
	hub, h := modelsHub(t)
	hub.Store.Apply("f", storeState(), []agent.Event{
		agent.Usage{Agent: "gemini", Key: "c/gen/0", Model: "gemini-4-alpha-high", At: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC), Output: 1},
	})
	s := NewModelService(hub)
	s.homes = h
	calls := 0
	s.geminiModels = func() (string, error) {
		calls++
		return "gemini-4-alpha-medium\tGemini 4 Alpha (Medium)\ngemini-4-alpha-high\tGemini 4 Alpha (High)\n", nil
	}
	got, err := s.Choices("gemini", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelChoice{{Name: "gemini-4-alpha-high", Recent: true}, {Name: "gemini-4-alpha-medium"}}
	if !reflect.DeepEqual(got.Models, want) || got.CatalogError != "" || got.Current.Model != "" {
		t.Errorf("choices = %+v", got)
	}
	s.Choices("gemini", "")
	if calls != 1 {
		t.Errorf("agy models ran %d times; a listing that worked is kept", calls)
	}
}

// A listing that fails is said, with what agy said, beside the models used
// before; it is asked again once the failure is a minute old.
func TestGeminiListingThatFailsIsAVisibleError(t *testing.T) {
	hub, h := modelsHub(t)
	hub.Store.Apply("f", storeState(), []agent.Event{
		agent.Usage{Agent: "gemini", Key: "c/gen/0", Model: "gemini-4-alpha-high", At: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC), Output: 1},
	})
	s := NewModelService(hub)
	s.homes = h
	clock := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	calls := 0
	s.geminiModels = func() (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("agy: not signed in")
		}
		return "Fetching models failed\n", nil
	}
	got, err := s.Choices("gemini", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Models, []ModelChoice{{Name: "gemini-4-alpha-high", Recent: true}}) || !strings.Contains(got.CatalogError, "not signed in") {
		t.Errorf("failed listing: %+v", got)
	}
	clock = clock.Add(geminiRetry + time.Second)
	got, _ = s.Choices("gemini", "")
	if !strings.Contains(got.CatalogError, "listed no models") || calls != 2 {
		t.Errorf("unparsable listing: %+v after %d calls", got, calls)
	}
}

// With agy offline every listing takes up to 30 s: a failure is kept for a
// minute, so picker refreshes in that time neither run agy again nor queue
// behind a run, and they still show the error.
func TestGeminiFailureIsKeptForAMinute(t *testing.T) {
	hub, h := modelsHub(t)
	s := NewModelService(hub)
	s.homes = h
	clock := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	var calls atomic.Int32
	release := make(chan struct{})
	s.geminiModels = func() (string, error) {
		calls.Add(1)
		<-release
		return "", errors.New("agy: offline")
	}
	// Several pickers ask while one listing is still running.
	var wg sync.WaitGroup
	errs := make([]string, 5)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, _ := s.Choices("gemini", "")
			errs[i] = got.CatalogError
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	for i, e := range errs {
		if !strings.Contains(e, "offline") {
			t.Errorf("caller %d: catalog error %q", i, e)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("agy models ran %d times for callers that came together", n)
	}
	clock = clock.Add(geminiRetry - time.Second)
	if got, _ := s.Choices("gemini", ""); !strings.Contains(got.CatalogError, "offline") || calls.Load() != 1 {
		t.Fatalf("within the minute: %+v after %d runs", got, calls.Load())
	}
	clock = clock.Add(2 * time.Second)
	s.Choices("gemini", "")
	if calls.Load() != 2 {
		t.Fatalf("after the minute agy models ran %d times; want it asked again", calls.Load())
	}
}

// The listing runs agy's own command and passes on what it wrote to stderr
// when it fails. A fake agy stands in for the real one.
func TestListingRunsTheCommandAndKeepsItsError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir) // the login shell reads this home's profile only
	ok := filepath.Join(dir, "agy-ok")
	os.WriteFile(ok, []byte("#!/bin/sh\nprintf '\\r⠋ Fetching available models...\\r' >&2\nprintf 'fake-model\\tFake Model\\n'\n"), 0o755)
	out, err := runListing("/bin/sh", ok+" models", 10*time.Second)
	if err != nil || out != "fake-model\tFake Model\n" {
		t.Errorf("listing = %q, %v", out, err)
	}
	bad := filepath.Join(dir, "agy-bad")
	os.WriteFile(bad, []byte("#!/bin/sh\nprintf '\\r⠋ Fetching available models...\\r\\033[K' >&2\necho 'Error: you are not signed in' >&2\nexit 1\n"), 0o755)
	if _, err := runListing("/bin/sh", bad+" models", 10*time.Second); err == nil || !strings.Contains(err.Error(), "you are not signed in") || strings.Contains(err.Error(), "Fetching") {
		t.Errorf("error = %v", err)
	}
}

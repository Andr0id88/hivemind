package services

import (
	"errors"
	"reflect"
	"testing"
)

func TestFirefoxReceivesOneValidatedURLArgument(t *testing.T) {
	var got []string
	s := &BrowserService{start: func(name string, args ...string) error { got = append([]string{name}, args...); return nil }}
	url := "https://example.org/search?q=$(touch%20x)&next=--private-window"
	if err := s.OpenURL(url); err != nil {
		t.Fatal(err)
	}
	if want := []string{"firefox", "--new-tab", url}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, url := range []string{"--private-window", "javascript:alert(1)", "file:///etc/passwd", "ftp://example.org", "https://", "https://example.org\n--new-window"} {
		got = nil
		if err := s.OpenURL(url); err == nil || got != nil {
			t.Errorf("accepted %q: %v, %q", url, err, got)
		}
	}
}

func TestFirefoxLaunchFailureReachesThePicker(t *testing.T) {
	s := &BrowserService{start: func(string, ...string) error { return errors.New("not installed") }}
	if err := s.OpenURL("http://localhost:3000"); err == nil {
		t.Fatal("launch failure hidden")
	}
}

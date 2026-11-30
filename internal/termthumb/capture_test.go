package termthumb

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCaptureOnlyReadsAndChecksIdentityAroundScreen(t *testing.T) {
	var calls [][]string
	meta := "42:100\t/dev/pts/9\t80\t24"
	run := func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, args)
		if args[0] == "display-message" {
			return meta, nil
		}
		return "\x1b[32mready\x1b[0m\n", nil
	}
	checks := 0
	got, err := Capture(context.Background(), "%7", run, func(tty string) bool { checks++; return tty == "/dev/pts/9" })
	if err != nil || got.Text != "\x1b[32mready\x1b[0m\n" || got.Columns != 80 || got.Rows != 24 || checks != 2 {
		t.Fatalf("%+v %v checks=%d", got, err, checks)
	}
	want := [][]string{{"display-message", "-p", "-t", "%7", format}, {"capture-pane", "-p", "-e", "-t", "%7", "-S", "0", "-E", "23"}, {"display-message", "-p", "-t", "%7", format}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("commands %v", calls)
	}
}
func TestCaptureRejectsWrongOrReusedIdentity(t *testing.T) {
	for _, mode := range []string{"wrong process", "process exits", "server replaced", "pane replaced", "bad geometry", "read failure", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			metaCalls, checks := 0, 0
			run := func(_ context.Context, args ...string) (string, error) {
				if args[0] == "display-message" {
					metaCalls++
					if mode == "read failure" {
						return "", errors.New("fixture")
					}
					if mode == "bad geometry" {
						return "1:2\t/dev/pts/9\t0\t24", nil
					}
					if metaCalls == 2 && mode == "server replaced" {
						return "2:3\t/dev/pts/9\t80\t24", nil
					}
					if metaCalls == 2 && mode == "pane replaced" {
						return "1:2\t/dev/pts/10\t80\t24", nil
					}
					return "1:2\t/dev/pts/9\t80\t24", nil
				}
				if mode == "oversized" {
					return strings.Repeat("x", MaxBytes+1), nil
				}
				return "private screen", nil
			}
			got, err := Capture(context.Background(), "%7", run, func(string) bool {
				checks++
				return mode != "wrong process" && (mode != "process exits" || checks == 1)
			})
			if err == nil || got.Text != "" {
				t.Fatalf("leaked snapshot %+v err=%v", got, err)
			}
		})
	}
}
func TestCaptureRejectsArbitraryTargetsBeforeCommand(t *testing.T) {
	for _, target := range []string{"", "other:0", "%1;new-window", "-a", "%1\n", "%"} {
		_, err := Capture(context.Background(), target, func(context.Context, ...string) (string, error) { t.Fatal("command ran"); return "", nil }, func(string) bool { return true })
		if err == nil {
			t.Fatal(target)
		}
	}
}
func TestRunBoundsBytesAndDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := Run(ctx, "/bin/sh", []string{"-c", "sleep 10"}); err == nil {
		t.Fatal("timeout succeeded")
	}
	if _, err := Run(context.Background(), "/bin/sh", []string{"-c", "head -c 150000 /dev/zero"}); err == nil {
		t.Fatal("oversized succeeded")
	}
	if _, err := Run(context.Background(), "/bin/sh", []string{"-c", "printf private-secret >&2; exit 1"}); err == nil || strings.Contains(err.Error(), "private-secret") {
		t.Fatal("stderr leaked", err)
	}
}

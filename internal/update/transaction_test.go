package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStableSelectionLeavesCLIChannelUnchanged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"tag_name":"v1.0.0"},{"tag_name":"v2.0.0-rc.1","prerelease":true},{"tag_name":"v3.0.0","draft":true}]`))
	}))
	defer server.Close()
	u := &Updater{API: server.URL, Repo: "o/r", Client: server.Client(), StableOnly: true}
	rel, err := u.Latest(context.Background())
	if err != nil || rel.Tag != "v1.0.0" {
		t.Fatalf("stable: %+v %v", rel, err)
	}
	u.StableOnly = false
	rel, err = u.Latest(context.Background())
	if err != nil || rel.Tag != "v2.0.0-rc.1" {
		t.Fatalf("CLI: %+v %v", rel, err)
	}
}

func TestInstallRollsBackEarlierReplacement(t *testing.T) {
	for _, brokenRollback := range []bool{false, true} {
		t.Run(map[bool]string{false: "restored", true: "recovery"}[brokenRollback], func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range []string{"hive", "hivemind"} {
				os.WriteFile(filepath.Join(dir, name), []byte("old "+name), 0755)
			}
			swaps := 0
			u := &Updater{Dir: dir, rename: func(from, to string) error {
				swaps++
				if swaps == 2 || brokenRollback && swaps == 3 {
					return errors.New("fixture replacement denied")
				}
				return os.Rename(from, to)
			}}
			done, err := u.install(tarGz(t, map[string]string{"hive": "new hive", "hivemind": "new hivemind"}))
			if err == nil {
				t.Fatal("expected failure")
			}
			if brokenRollback {
				if len(done) != 1 || !strings.Contains(err.Error(), "rollback incomplete") {
					t.Fatalf("%v %v", done, err)
				}
				matches, _ := filepath.Glob(filepath.Join(dir, ".*.previous-*"))
				if len(matches) != 1 {
					t.Fatalf("backup lost: %v", matches)
				}
				return
			}
			if len(done) != 0 || !strings.Contains(err.Error(), "previous binaries restored") {
				t.Fatalf("%v %v", done, err)
			}
			for _, name := range []string{"hive", "hivemind"} {
				data, _ := os.ReadFile(filepath.Join(dir, name))
				if string(data) != "old "+name {
					t.Fatalf("%s changed", name)
				}
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 2 {
				t.Fatalf("staging leaked: %v", entries)
			}
		})
	}
}

func TestMissingInstalledAssetAndCancellationNeverReplace(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"hive", "hivemind"} {
		os.WriteFile(filepath.Join(dir, name), []byte("old"), 0755)
	}
	u := &Updater{Dir: dir}
	if _, err := u.install(tarGz(t, map[string]string{"hive": "new"})); err == nil {
		t.Fatal("missing installed asset accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := u.installContext(ctx, tarGz(t, map[string]string{"hive": "new", "hivemind": "new"})); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, name := range []string{"hive", "hivemind"} {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		if string(data) != "old" {
			t.Fatalf("%s replaced", name)
		}
	}
}

func TestMeasuredProgressAndCancellationBoundary(t *testing.T) {
	for _, cancelAt := range []string{"verifying", "installing"} {
		t.Run(cancelAt, func(t *testing.T) {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "hive"), []byte("old"), 0755)
			f := newFake(t, "v0.2.0", map[string]string{"hive": "new"})
			u := updater(f, dir)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var phases []string
			measured := false
			u.Progress = func(p Progress) {
				if len(phases) == 0 || phases[len(phases)-1] != p.Phase {
					phases = append(phases, p.Phase)
				}
				if p.Phase == "downloading" && p.Received > 0 {
					measured = true
				}
				if p.Phase == cancelAt {
					cancel()
				}
			}
			result, err := u.Run(ctx, "v0.1.0", false)
			if !measured {
				t.Fatal("no measured progress")
			}
			data, _ := os.ReadFile(filepath.Join(dir, "hive"))
			if cancelAt == "verifying" {
				if !errors.Is(err, context.Canceled) || string(data) != "old" || len(result.Replaced) != 0 {
					t.Fatalf("cancel: %+v %v %s", result, err, data)
				}
			} else {
				if err != nil || string(data) != "new" || len(result.Replaced) != 1 {
					t.Fatalf("replacement must finish after boundary: %+v %v", result, err)
				}
			}
		})
	}
}

func TestReleaseAuthenticationFailuresAreActionable(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
			defer srv.Close()
			const secret = "secret-fixture-token"
			u := &Updater{API: srv.URL, Repo: "o/r", Client: srv.Client(), TokenSource: func() string { return secret }}
			_, err := u.Latest(context.Background())
			if err == nil || strings.Contains(err.Error(), secret) {
				t.Fatalf("bad diagnostic: %v", err)
			}
			if !strings.Contains(err.Error(), "sign in") && !strings.Contains(err.Error(), "access") && !strings.Contains(err.Error(), "wait") {
				t.Fatalf("no remediation: %v", err)
			}
		})
	}
}

func TestInstallSyncFailuresProtectOriginal(t *testing.T) {
	for _, stage := range []string{"binary", "backups", "replacement"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			dst := filepath.Join(dir, "hive")
			if err := os.WriteFile(dst, []byte("original"), 0755); err != nil {
				t.Fatal(err)
			}
			failure := errors.New("fixture writeback failure")
			u := &Updater{Dir: dir, syncFile: func(f *os.File) error {
				info, err := f.Stat()
				if err != nil {
					return err
				}
				current := "binary"
				if info.IsDir() {
					data, err := os.ReadFile(dst)
					if err != nil {
						return err
					}
					current = "backups"
					if string(data) == "new" {
						current = "replacement"
					}
					if backups, _ := filepath.Glob(filepath.Join(dir, ".hive.previous-*")); len(backups) == 0 {
						return f.Sync() // cleanup or rollback
					}
				} else if info.Mode().Perm() != 0755 || info.Size() != 3 {
					t.Fatalf("binary synced before content and permissions: %v", info)
				}
				if current == stage {
					return failure
				}
				return f.Sync()
			}}
			done, err := u.install(tarGz(t, map[string]string{"hive": "new"}))
			if !errors.Is(err, failure) || len(done) != 0 {
				t.Fatalf("replaced %v, error %v", done, err)
			}
			if data, err := os.ReadFile(dst); err != nil || string(data) != "original" {
				t.Fatalf("destination %q: %v", data, err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
				t.Fatalf("staging leaked: %v, %v", files, err)
			}
		})
	}
}

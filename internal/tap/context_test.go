package tap

import (
	"github.com/Andr0id88/hivemind/internal/contextwindow"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExistingTapCapturesContextWithoutQuotaOrPrivatePaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	Ingest(strings.NewReader(`{"session_id":"session-private","cwd":"/private/checkout","context_window":{"context_window_size":200000,"current_usage":{"input_tokens":1000,"cache_read_input_tokens":40000}}}`), path, now)
	got := contextwindow.Statusline(path, "session-private", now.Add(-time.Hour), now)
	if got.Tokens == nil || *got.Tokens != 41000 || got.Limit == nil || *got.Limit != 200000 {
		t.Fatalf("context=%+v", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("context-only event wrote quota file: %v", err)
	}
}

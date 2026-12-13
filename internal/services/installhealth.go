package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/version"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/tap"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

type InstallHealthItem struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	Status    string     `json:"status"`
	Detail    string     `json:"detail"`
	Action    string     `json:"action"`
	Path      string     `json:"path,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

type InstallHealth struct {
	CheckedAt    time.Time           `json:"checkedAt"`
	InitialSetup bool                `json:"initialSetup"`
	LastScan     *time.Time          `json:"lastScan,omitempty"`
	Items        []InstallHealthItem `json:"items"`
}

// InstallHealthService reads existing observations and local metadata only.
// It has no launch, scan, repair or configuration-writing methods.
type InstallHealthService struct {
	hub      *overview.Hub
	overview *OverviewService
	settings *SettingsService
	// notifyProblem is why notifications that are on cannot be shown
	// (NotifyService.Problem), or ""; nil leaves the row out.
	notifyProblem func() string
}

func NewInstallHealthService(hub *overview.Hub, ov *OverviewService, settings *SettingsService) *InstallHealthService {
	return &InstallHealthService{hub: hub, overview: ov, settings: settings}
}

func (s *InstallHealthService) Get() InstallHealth {
	out := InstallHealth{CheckedAt: time.Now().UTC(), Items: []InstallHealthItem{}}
	s.overview.mu.Lock()
	scanned := s.overview.scanned
	reports := map[string]ingest.AgentReport{}
	if s.overview.report != nil {
		for _, r := range s.overview.report.Agents {
			reports[r.ID] = r
		}
	}
	s.overview.mu.Unlock()
	if !scanned.IsZero() {
		out.LastScan = &scanned
	}
	diagnostics, diagnosticErr := s.hub.Store.FormatStats()
	for _, a := range s.hub.Scanner.Adapters() {
		label, notFound := a.Name()+" executable", "Not found on the app's PATH."
		if bin := agent.Binary(a.ID()); bin != a.ID() {
			// The program to install is not the agent's name: say which.
			label, notFound = a.Name()+" ("+bin+") executable", "Not found on the app's PATH (the program is "+bin+")."
		}
		row := InstallHealthItem{ID: "agent-" + a.ID(), Label: label, Status: "missing", Detail: notFound, Action: "Install this agent if wanted, or make its executable available on the app's PATH."}
		// LookPath examines files and executable bits. Unlike Adapter.Probe it never
		// invokes --version, which can create session files for some providers.
		binary, err := agent.LookPath(agent.Binary(a.ID()))
		if err == nil {
			row.Status = "ok"
			row.Path = binary
			row.Detail = "Executable found; it was not started by this check."
			row.Action = "No action needed."
		} else if !errors.Is(err, exec.ErrNotFound) {
			row.Status = "error"
			row.Detail = err.Error()
			row.Action = "Check executable permissions and the app's PATH."
		}
		out.Items = append(out.Items, row)
		files := InstallHealthItem{ID: "files-" + a.ID(), Label: a.Name() + " session files", Status: "unknown", Detail: "No completed scan has been observed yet.", Action: "Wait for the normal startup scan, then refresh this report."}
		if r, ok := reports[a.ID()]; ok {
			files.UpdatedAt = out.LastScan
			switch {
			case r.Err != "":
				files.Status = "error"
				files.Detail = r.Err
				files.Action = "Check the reported path and read permissions. A failed read is not an empty history."
			case r.Skipped > 0:
				files.Status = "warn"
				files.Detail = fmt.Sprintf("%d malformed lines skipped in the latest scan of %d files.", r.Skipped, r.Files)
				files.Action = "Review the source file format or update Hivemind. Other recorded events remain available."
			case r.Files == 0:
				files.Status = "missing"
				files.Detail = "No session files found in the latest scan."
				files.Action = "Start a session when ready, or check the agent's configured data directory."
			default:
				files.Status = "ok"
				files.Detail = fmt.Sprintf("%d files checked; %d read for changes. No malformed lines reported in that scan.", r.Files, r.Read)
				files.Action = "This is the last scan's observation, not validation of every event format."
			}
		}
		if diagnosticErr == nil {
			if n := diagnostics[a.ID()].Unread; n > 0 && files.UpdatedAt != nil {
				// Known to exist and skipped on purpose: a note, no warning.
				files.Detail += fmt.Sprintf(" %d known records of a kind Hivemind does not read are skipped; this is not a format problem.", n)
			}
		}
		if diagnosticErr != nil {
			files.Status = "error"
			files.Detail = "Stored format diagnostics could not be read: " + diagnosticErr.Error()
			files.Action = "Retry the health check; an unreadable diagnostic cache is not a clean scan."
		} else if warning := diagnostics[a.ID()].Warning(); warning != "" {
			if files.Status != "error" {
				files.Status = "warn"
			}
			files.Detail += " Persistent cache diagnostics: " + warning
			files.Action = "Review the source format or update Hivemind. Unchanged scans keep this warning; it clears after the affected data is successfully reparsed or removed."
		}
		out.Items = append(out.Items, files)
	}
	out.Items = append(out.Items, s.tapHealth())
	config := s.settings.All()
	cfg := userconfig.Load(config.Path)
	vault := InstallHealthItem{ID: "vault", Label: "Memory vault", Status: "unknown", Action: "Resolve configuration problems before checking the vault path."}
	if cfg.Error != "" {
		vault.Detail = "The configured vault cannot be resolved while config.toml is invalid."
	} else if p, err := vaultFolder(s.settings.st); err != nil {
		vault.Status = "error"
		vault.Detail = err.Error()
		vault.Action = "Set Memory vault in Settings → Knowledge to a full path or one starting with ~/."
	} else {
		vault.Path = p
		if err := readableDirectory(p); errors.Is(err, os.ErrNotExist) {
			// The vault is optional: without one, Knowledge's memories and
			// the sweep stay idle and nothing else is affected.
			vault.Status = "optional"
			vault.Detail = "No memory vault at this path. It is optional; agents work without one."
			vault.Action = "To use shared memory, create it in Knowledge, or choose an existing folder under Memory vault in Settings → Knowledge."
		} else if err != nil {
			vault.Status = "error"
			vault.Detail = err.Error()
			vault.Action = "Make the folder readable, or choose another under Memory vault in Settings → Knowledge."
		} else {
			vault.Status = "ok"
			vault.Detail = "The vault folder is readable."
			vault.Action = "No action needed."
		}
	}
	out.Items = append(out.Items, vault)
	if s.notifyProblem != nil {
		row := InstallHealthItem{ID: "notify", Label: "Desktop notifications", Status: "ok", Detail: "Notifications that are on can be shown, or none are on.", Action: "No action needed."}
		if problem := s.notifyProblem(); problem != "" {
			row.Status = "warn"
			row.Detail = strings.ToUpper(problem[:1]) + problem[1:] + ", so none are shown."
			row.Action = "Install notify-send (the libnotify tools package of your distribution), or turn the notifications off in Settings → Notifications."
		}
		out.Items = append(out.Items, row)
	}
	cache := InstallHealthItem{ID: "cache", Label: "Cache", Path: s.hub.Paths.Cache, Status: "error", Action: "Check the cache path and read permissions; this check never rebuilds it."}
	if st, err := os.Stat(cache.Path); err != nil {
		cache.Detail = err.Error()
	} else if !st.Mode().IsRegular() {
		cache.Detail = "The cache path is not a regular file."
	} else if info, err := s.hub.Store.Health(); err != nil {
		cache.Detail = err.Error()
	} else {
		updated := st.ModTime()
		// SQLite can have newer data in the WAL while the main database is unchanged.
		if wal, err := os.Stat(cache.Path + "-wal"); err == nil && wal.ModTime().After(updated) {
			updated = wal.ModTime()
		}
		cache.UpdatedAt = &updated
		cache.Detail = fmt.Sprintf("Schema %d (expected %d); %d indexed files. Modification time includes the write-ahead log.", info.Schema, info.ExpectedSchema, info.Files)
		out.InitialSetup = info.Files == 0
		if info.Schema != info.ExpectedSchema {
			cache.Status = "warn"
			cache.Action = "The cache schema does not match this build. Reopen the matching Hivemind version or review cache recovery."
		} else {
			cache.Status = "ok"
			cache.Action = "No action needed. Last completed scan is shown separately."
		}
	}
	out.Items = append(out.Items, cache)
	configuration := InstallHealthItem{ID: "config", Label: "Configuration", Path: config.Path, Status: "ok", Detail: "No configuration problems found.", Action: "No action needed."}
	if cfg.Error != "" {
		configuration.Status = "error"
		configuration.Detail = cfg.Error
		configuration.Action = "Correct the reported config.toml problem; no file was changed."
	} else if len(config.Problems) > 0 {
		configuration.Status = "warn"
		configuration.Detail = strings.Join(config.Problems, "\n")
		configuration.Action = "Correct these settings in config.toml. Invalid values currently use their defaults or saved UI values."
	} else if _, err := os.Stat(config.Path); errors.Is(err, os.ErrNotExist) {
		configuration.Status = "missing"
		configuration.Detail = "No config.toml; defaults and saved UI preferences are in use."
		configuration.Action = "No action required unless you want file-based overrides."
	} else if err != nil {
		configuration.Status = "error"
		configuration.Detail = err.Error()
		configuration.Action = "Check config.toml read permissions."
	}
	out.Items = append(out.Items, configuration)
	return out
}

func readableDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("the selected vault path is not a directory")
	}
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func (s *InstallHealthService) tapHealth() InstallHealthItem {
	row := InstallHealthItem{ID: "tap", Label: "Claude quota tap", Path: s.hub.Paths.Settings, Status: "unknown"}
	// tap.Status intentionally tolerates an absent/broken saved state for normal
	// use. A health report must distinguish malformed state from never enabled.
	if b, err := os.ReadFile(s.hub.Paths.TapState); err == nil {
		var state tap.State
		if err := json.Unmarshal(b, &state); err != nil {
			row.Status = "error"
			row.Detail = "Could not read tap state: " + err.Error()
			row.Action = "Review the tap-state file before reconfiguring the statusline."
			return row
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		row.Status = "error"
		row.Detail = err.Error()
		row.Action = "Check tap-state file permissions."
		return row
	}
	state, err := tap.Status(s.hub.Paths.Settings, s.hub.Paths.TapState)
	if err != nil {
		row.Status = "error"
		row.Detail = err.Error()
		row.Action = "Check Claude settings.json before changing its statusline."
	} else if state.Enabled {
		running, _ := os.Executable()
		if drift := tap.Drift(state, running, version.Version); drift != "" {
			row.Status = "warn"
			row.Detail = drift
			row.Action = "Run hive tap enable from the current hive so the statusline uses it. This report does not change the statusline."
		} else {
			row.Status = "ok"
			row.Detail = "The recorded tap is in the current statusline configuration."
			if state.Shim != "" {
				row.Detail += " It runs the hive on PATH through " + state.Shim + ", falling back to " + state.Hive + "."
			} else if state.Hive != "" {
				row.Detail += " It runs " + state.Hive + "; hive tap enable moves it onto a shim that follows updates."
			} else {
				row.Detail += " Which binary it runs was not recorded; hive tap disable then hive tap enable records it."
			}
			row.Action = "No action needed."
		}
	} else {
		row.Status = "missing"
		row.Detail = "The tap is not enabled."
		row.Action = "Run hive tap enable if you want Claude quota readings. This report does not enable it."
	}
	return row
}

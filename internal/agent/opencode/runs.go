package opencode

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// A headless run uses a disposable database. Only accounting rows survive
// in the runs directory so a cache rebuild can recover their token counts.
const UsageFile = "opencode-usage.jsonl"

func RecordRunUsage(dataDir, runs string) error {
	db, err := Read(dataDir)
	if err != nil {
		return err
	}
	var rows []byte
	for i := range db.Sessions {
		s := &db.Sessions[i]
		evs, _ := events(s, rootOf(db, s))
		for _, ev := range evs {
			if u, ok := ev.(agent.Usage); ok {
				b, err := json.Marshal(u)
				if err != nil {
					return err
				}
				rows = append(rows, b...)
				rows = append(rows, '\n')
			}
		}
	}
	if len(rows) == 0 {
		return nil
	}
	// The app and CLI may finish runs together. Append in one write.
	f, err := os.OpenFile(filepath.Join(runs, UsageFile), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(rows)
	return errors.Join(err, f.Close())
}

type usageParser struct{}

func (usageParser) Line(line []byte) ([]agent.Event, error) {
	var u agent.Usage
	if err := json.Unmarshal(line, &u); err != nil {
		return nil, err
	}
	if u.Agent != id || u.Key == "" {
		return nil, errors.New("invalid opencode usage record")
	}
	return []agent.Event{u}, nil
}

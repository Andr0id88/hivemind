package services

import (
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/record"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// recordSinceKey is the preference that holds when the track record was
// last reset.
const recordSinceKey = "record.since"

// recordSince is when the track record starts: its last reset, or ever.
func recordSince(hub *overview.Hub) time.Time {
	p := prefs.Open(filepath.Join(hub.Paths.Data, "prefs.json"))
	t, _ := time.Parse(time.RFC3339Nano, p.All()[recordSinceKey])
	return t
}

// RecordService is the agents' track record: how their tasks ended, which
// the board's router weighs next to quota.
type RecordService struct {
	hub *overview.Hub
	p   *prefs.Prefs
}

func NewRecordService(hub *overview.Hub, p *prefs.Prefs) *RecordService {
	return &RecordService{hub: hub, p: p}
}

// RecordView is the record as a table.
type RecordView struct {
	Rows  []record.Row `json:"rows"`
	Since time.Time    `json:"since"` // zero: never reset
	Min   int          `json:"min"`   // ended tasks of a kind before it counts
}

func (s *RecordService) Record() (RecordView, error) {
	ts, err := tasks.Open(s.hub.Paths.Data).List()
	if err != nil {
		return RecordView{}, err
	}
	since := recordSince(s.hub)
	rows := record.FromTasks(ts, since).Rows()
	if rows == nil {
		rows = []record.Row{}
	}
	return RecordView{Rows: rows, Since: since, Min: record.Min}, nil
}

// Reset starts the record again from now: tasks that ended before it no
// longer count.
func (s *RecordService) Reset() error {
	return s.p.Set(recordSinceKey, time.Now().UTC().Format(time.RFC3339Nano))
}

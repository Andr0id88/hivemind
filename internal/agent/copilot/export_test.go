package copilot

import (
	"encoding/json"
	"github.com/Andr0id88/hivemind/internal/agent"
	"strings"
	"testing"
)

func TestFullExportLeavesNormalIndexBounded(t *testing.T) {
	text := strings.Repeat("word ", 3000)
	encoded, _ := json.Marshal(text)
	line := `{"type":"assistant.message","id":"a","timestamp":"2026-01-01T00:00:00Z","data":{"content":` + string(encoded) + `}}`
	for _, tc := range []struct {
		p    agent.Parser
		want int
	}{{newParser(), agent.MaxAnswerText}, {NewExportParser("s"), len(text)}} {
		events, err := tc.p.Line([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, event := range events {
			if a, ok := event.(agent.Answer); ok {
				found = true
				if len(a.Text) != tc.want {
					t.Fatalf("got %d want %d", len(a.Text), tc.want)
				}
			}
		}
		if !found {
			t.Fatal("no answer")
		}
	}
}

package prompts

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type blankCase struct {
	Text   string            `json:"text"`
	Values map[string]string `json:"values"`
	Blanks []Blank           `json:"blanks"`
	Out    string            `json:"out"`
	Empty  []string          `json:"empty"`
}

// The same table drives frontend/scripts/blanks.test.ts: the form's live
// preview and what is launched must agree with the CLI.
func TestBlankGrammar(t *testing.T) {
	b, err := os.ReadFile("testdata/blanks.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []blankCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got := Blanks(c.Text)
		if got == nil {
			got = []Blank{}
		}
		if !reflect.DeepEqual(got, c.Blanks) {
			t.Errorf("Blanks(%q) = %+v, want %+v", c.Text, got, c.Blanks)
		}
		out, empty := Fill(c.Text, c.Values)
		if empty == nil {
			empty = []string{}
		}
		if out != c.Out || !reflect.DeepEqual(empty, c.Empty) {
			t.Errorf("Fill(%q) = %q %v, want %q %v", c.Text, out, empty, c.Out, c.Empty)
		}
	}
}

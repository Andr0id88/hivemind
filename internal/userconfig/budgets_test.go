package userconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBudgetsReadOnlyValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	good := "# keep this comment\n[keys]\n\"go.analytics\" = \"g u\"\n[budgets]\n\"/work/app\" = { tokens = 1000000 }\n\"/work/other\" = { usd = 25.5 }\n"
	if err := os.WriteFile(path, []byte(good), 0600); err != nil {
		t.Fatal(err)
	}
	c := Load(path)
	if c.Error != "" || c.Budgets["/work/app"].Tokens != 1000000 || c.Budgets["/work/other"].USD != 25.5 {
		t.Fatalf("%+v", c)
	}
	b, _ := os.ReadFile(path)
	if string(b) != good {
		t.Fatal("config rewritten")
	}
	for _, row := range []string{`"relative" = { tokens = 10 }`, `"/work/app" = { tokens = 0 }`, `"/work/app" = { tokens = -1 }`, `"/work/app" = { usd = inf }`, `"/work/app" = { usd = nan }`, `"/work/app" = { tokens = 10, usd = 1 }`, `"/work/app" = { dollars = 1 }`} {
		os.WriteFile(path, []byte("[keys]\n\"go.analytics\" = \"g u\"\n[budgets]\n"+row), 0600)
		c = Load(path)
		if c.Error == "" || len(c.Budgets) != 0 || len(c.Keys["go.analytics"]) != 1 {
			t.Fatalf("accepted bad budget or lost keys %s: %+v", row, c)
		}
	}
}

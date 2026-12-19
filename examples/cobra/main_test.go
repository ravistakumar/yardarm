package main

import (
	"os"
	"strconv"
	"testing"

	"github.com/ravistakumar/yardarm/yardtest"
)

// TestRuns holds good and bad runs to yardarm's rules, as yardtest checks them.
func TestRuns(t *testing.T) {
	content, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("good.conf", content, 0o644); err != nil {
		t.Fatal(err)
	}
	misspelt := []byte("[server]\nhots = \"example.com\"\nport = 8080\n")
	if err := os.WriteFile("app.conf", misspelt, 0o644); err != nil {
		t.Fatal(err)
	}

	tool := yardtest.Main(run)
	for _, tc := range []struct {
		args []string
		exit int
	}{
		{[]string{"check", "good.conf"}, 0},
		{[]string{"check", "--json", "good.conf", "good.conf"}, 0},
		{[]string{"--json", "check", "--max-bytes=4096", "good.conf"}, 0},
		{[]string{"keys"}, 0},
		{[]string{"keys", "--json"}, 0},
		{[]string{"--help"}, 0},
		{[]string{"help", "check"}, 0},
		{[]string{"help", "--json"}, 0},
		{[]string{"check", "app.conf"}, 1},
		{[]string{"check", "--json", "app.conf", "good.conf"}, 1},
		{[]string{}, 2},
		{[]string{"hceck", "good.conf"}, 2},
		{[]string{"check", "--max-bites", "4096", "good.conf"}, 2},
		{[]string{"check", "--json", "--max-bytes"}, 2},
		{[]string{"check", "good.conf", "--max-bytes", "ten"}, 2},
		{[]string{"check", "god.conf"}, 2},
		{[]string{"keys", "extra"}, 2},
		{[]string{"help", "kyes"}, 2},
		{[]string{"check", "--max-bytes", "16", "good.conf"}, 3},
		{[]string{"check", "--json", "--max-bytes", "16", "good.conf"}, 3},
	} {
		r := tool(tc.args)
		yardtest.CheckRun(t, r)
		if r.Exit != tc.exit {
			t.Errorf("%q: exit %d, want %d: %q", tc.args, r.Exit, tc.exit, yardtest.LastLine(r.Merged))
		}
	}
}

// TestArgSlips plants slipcatch's argument slips in a good call: each must be refused, naming the
// slip, and the literal its advice writes must give back the good result.
func TestArgSlips(t *testing.T) {
	args := []string{"check", "--max-bytes", "4096", good}
	yardtest.CheckArgSlips(t, yardtest.Main(run), args, yardtest.Options{
		Subcommand: "check",
		TakesValue: []string{"--max-bytes"},
		JSON:       "--json",
	})
}

// TestLimits runs a ladder of --max-bytes on the good file: a limit that cuts it is "could not
// tell", never a refusal.
func TestLimits(t *testing.T) {
	tool := yardtest.Main(run)
	yardtest.CheckLimits(t, func(limit int) yardtest.Result {
		return tool([]string{"check", "--max-bytes", strconv.Itoa(limit), good})
	}, []int{0, 16, 64, 128, 4096, 1 << 20})
}

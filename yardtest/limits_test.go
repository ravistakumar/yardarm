package yardtest

import (
	"fmt"
	"strconv"
	"testing"
)

// limitRun returns the fake's limit runs: check --max-bytes LIMIT good.conf, with --json when
// json is set.
func limitRun(fk *fake, json bool) func(limit int) Result {
	return func(limit int) Result {
		args := []string{"check", "--max-bytes", strconv.Itoa(limit), "good.conf"}
		if json {
			args = append([]string{"check", "--json"}, args[1:]...)
		}
		return fk.runner()(args)
	}
}

// fixed returns a limit run whose result depends only on whether the limit is under 100.
func fixed(under, over Result) func(limit int) Result {
	return func(limit int) Result {
		if limit < 100 {
			return under
		}
		return over
	}
}

func TestLimitsGood(t *testing.T) {
	fk, _ := newFake(t, "")
	for _, json := range []bool{false, true} {
		wantNone(t, LimitProblems(limitRun(fk, json), []int{16, 64, 97, 98, 1 << 20}))
	}
}

// TestLimitRules runs ladders that break one rule of LimitProblems at a time and checks that it
// is reported.
func TestLimitRules(t *testing.T) {
	good, _ := newFake(t, "")
	refuses, _ := newFake(t, limitRefuses)
	done := tool("8 lines\n", "fake: done: 8 lines (exit 0)\n", 0)(nil)
	limit := tool("", "fake: limit: size limit met [size-limit]\nfake: could not tell: size-limit; nothing was found wrong (exit 3)\n", 3)(nil)
	internal := tool("", "fake: internal: no reason given [unclassified-error]\nfake: could not tell: unclassified-error; nothing was found wrong (exit 3)\n", 3)(nil)
	for _, c := range []struct {
		name   string
		run    func(limit int) Result
		limits []int
		want   string
	}{
		{"a limit run that exits 1", limitRun(refuses, false), []int{16, 4096},
			"limit 16: exit 1; a limit gives 0 (done) or 3 (could not tell), never a refusal"},
		{"a ladder that goes from 0 to 3", fixed(done, limit), []int{16, 4096},
			"limit 4096: exit 3, but the smaller limit 16 gave exit 0; every larger limit must too"},
		{"exit 3 with no limit finding", fixed(internal, done), []int{16, 4096},
			`limit 16: exit 3, but no finding of kind limit (a line with ": limit: ")`},
		{"no limit that is not met", limitRun(good, false), []int{16, 64},
			"no limit gave exit 0; add one large enough for the whole input"},
		{"no limit that is met", limitRun(good, false), []int{4096},
			"no limit gave exit 3; add one small enough to be met"},
		{"no limits", limitRun(good, false), nil,
			"there are no limits to run, so nothing was checked"},
		// A tool that reads only limit bytes of its input and says done from 8 bytes up: what it
		// read shows in its result, which differs from the largest limit's.
		{"a done run that read only part of its input", func(n int) Result {
			if n < 8 {
				return limit
			}
			return tool(fmt.Sprintf("%d bytes checked\n", min(n, 4096)), "fake: done: no findings (exit 0)\n", 0)(nil)
		}, []int{1, 4, 16, 64, 4096},
			"limit 16: done, but its result differs from that of the largest limit, 4096"},
		{"a limit run that breaks the text rules", fixed(tool("", "", 3)(nil), done), []int{16, 4096},
			"limit 16: exit 3, and nothing was written"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantProblem(t, LimitProblems(c.run, c.limits), c.want)
		})
	}
}

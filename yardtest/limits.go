package yardtest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// LimitProblems runs a ladder of limits on input that is known to be good and returns one line
// per problem, or nil. run(limit) runs the tool with that limit, such as a byte count for its
// --max-bytes. The limits run from the smallest up; each run must pass RunProblems and:
//
//   - exit 0 (done) or 3 (could not tell), never 1 or 2: meeting a limit is not a refusal;
//   - when it exits 3, hold a finding of kind limit (a line with ": limit: " in text form);
//   - once a limit gives exit 0, every larger one must give 0 too;
//   - every run that gives exit 0 gives the same result as the largest limit (stdout, or the
//     JSON report's data): a run that read only part of its input must say could not tell.
//     A tool whose result does not show what it read (no stdout, no data) cannot be judged
//     this way.
//
// The ladder must hold a limit that is met (exit 3) and one that is not (exit 0), or it tested
// nothing.
func LimitProblems(run func(limit int) Result, limits []int) []string {
	return limitCheck(run, limits).problems
}

// CheckLimits reports each of LimitProblems as a test error, then logs one summary line:
//
//	yardtest: 137 limits from 1 to 1048576: 133 could not tell, 4 done, 0 problems
//
// With no limits, the line reads "yardtest: 0 limits: 0 could not tell, 0 done, 1 problem".
func CheckLimits(t testing.TB, run func(limit int) Result, limits []int) {
	t.Helper()
	l := limitCheck(run, limits)
	what := plural(l.n, "limit")
	if l.n > 0 {
		what += fmt.Sprintf(" from %d to %d", l.lo, l.hi)
	}
	report(t, l.problems, fmt.Sprintf("yardtest: %s: %d could not tell, %d done, %s",
		what, l.unsure, l.done, plural(len(l.problems), "problem")))
}

type limitTally struct {
	n, lo, hi    int
	unsure, done int
	problems     []string
}

func (l *limitTally) add(format string, a ...any) {
	l.problems = append(l.problems, fmt.Sprintf(format, a...))
}

func limitCheck(run func(limit int) Result, limits []int) *limitTally {
	l := &limitTally{}
	if len(limits) == 0 {
		l.add("there are no limits to run, so nothing was checked; give a ladder from a limit that is met to one that is not")
		return l
	}
	ladder := slices.Clone(limits)
	slices.Sort(ladder)
	ladder = slices.Compact(ladder)
	l.n, l.lo, l.hi = len(ladder), ladder[0], ladder[len(ladder)-1]
	doneAt, done := 0, false
	type doneRun struct {
		limit  int
		result string
	}
	var dones []doneRun
	for _, limit := range ladder {
		add := prefixed(l.add, fmt.Sprintf("limit %d: ", limit))
		r := run(limit)
		for _, p := range RunProblems(r) {
			add("%s", p)
		}
		if r.Err != nil {
			continue
		}
		switch r.Exit {
		case 0:
			l.done++
			dones = append(dones, doneRun{limit, result(r)})
		case 3:
			l.unsure++
			if !hasLimitFinding(r) {
				add("exit 3, but no finding of kind limit (a line with \": limit: \")")
			}
		case 1, 2:
			add("exit %d; a limit gives 0 (done) or 3 (could not tell), never a refusal", r.Exit)
		}
		if done && r.Exit != 0 {
			add("exit %d, but the smaller limit %d gave exit 0; every larger limit must too", r.Exit, doneAt)
		}
		if r.Exit == 0 && !done {
			doneAt, done = limit, true
		}
	}
	// A done run must not have read only part of its input: every done run gives the result of
	// the largest limit, which is done when the ladder is right.
	if n := len(dones); n > 1 && dones[n-1].limit == l.hi {
		top := dones[n-1]
		for _, d := range dones[:n-1] {
			if d.result != top.result {
				l.add("limit %d: done, but its result differs from that of the largest limit, %d (%s); a run that read only part of its input must say could not tell",
					d.limit, top.limit, firstDiff(top.result, d.result))
			}
		}
	}
	if l.done == 0 {
		l.add("no limit gave exit 0; add one large enough for the whole input")
	}
	if l.unsure == 0 {
		l.add("no limit gave exit 3; add one small enough to be met")
	}
	return l
}

// result returns what a done run gives as its result: stdout in text form, the report's data in
// JSON form.
func result(r Result) string {
	if !isJSON(r) {
		return r.Stdout
	}
	var j struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal([]byte(r.Stdout), &j) != nil {
		return r.Stdout
	}
	return string(j.Data)
}

// hasLimitFinding reports whether run r reports a finding of kind limit.
func hasLimitFinding(r Result) bool {
	if !isJSON(r) {
		return strings.Contains(r.Merged, ": limit: ")
	}
	var j rawReport
	if json.Unmarshal([]byte(r.Stdout), &j) != nil {
		return false
	}
	for _, f := range j.Findings {
		if f.Kind == "limit" {
			return true
		}
	}
	return false
}

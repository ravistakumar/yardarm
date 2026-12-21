package yardtest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// slipLines returns each slip as one line: Slip.String, then the slipped arguments.
func slipLines(slips []Slip) []string {
	var out []string
	for _, s := range slips {
		out = append(out, s.String()+" | "+strings.Join(s.Args, " "))
	}
	return out
}

func sameLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\ngot  %d:\n%s\nwant %d:\n%s", what, len(got), strings.Join(got, "\n"), len(want), strings.Join(want, "\n"))
	}
}

// TestArgSlips pins the argument slips of fixed calls, kind by kind as the doc comment of
// ArgSlips lists them.
func TestArgSlips(t *testing.T) {
	for _, c := range []struct {
		args []string
		o    Options
		want []string
	}{{
		args: []string{"check", "--max-bytes", "4096", "testdata/good.conf"},
		o:    Options{Subcommand: "check", TakesValue: []string{"--max-bytes"}},
		want: []string{
			// flag-typo: two adjacent letters of --max-bytes swapped; the dash is not a letter.
			`flag-typo 1 "--max-bytes" → "--amx-bytes" | check --amx-bytes 4096 testdata/good.conf`,
			`flag-typo 1 "--max-bytes" → "--mxa-bytes" | check --mxa-bytes 4096 testdata/good.conf`,
			`flag-typo 1 "--max-bytes" → "--max-ybtes" | check --max-ybtes 4096 testdata/good.conf`,
			`flag-typo 1 "--max-bytes" → "--max-btyes" | check --max-btyes 4096 testdata/good.conf`,
			`flag-typo 1 "--max-bytes" → "--max-byets" | check --max-byets 4096 testdata/good.conf`,
			`flag-typo 1 "--max-bytes" → "--max-bytse" | check --max-bytse 4096 testdata/good.conf`,
			// subcommand-typo: the same in args[0].
			`subcommand-typo 0 "check" → "hceck" | hceck --max-bytes 4096 testdata/good.conf`,
			`subcommand-typo 0 "check" → "cehck" | cehck --max-bytes 4096 testdata/good.conf`,
			`subcommand-typo 0 "check" → "chcek" | chcek --max-bytes 4096 testdata/good.conf`,
			`subcommand-typo 0 "check" → "chekc" | chekc --max-bytes 4096 testdata/good.conf`,
			// missing-value: the value after --max-bytes dropped.
			`missing-value 2 "4096" → "" | check --max-bytes testdata/good.conf`,
			// missing-operand: the last operand dropped.
			`missing-operand 3 "testdata/good.conf" → "" | check --max-bytes 4096`,
			// swap: each pair of adjacent arguments.
			`swap 0 "check --max-bytes" → "--max-bytes check" | --max-bytes check 4096 testdata/good.conf`,
			`swap 1 "--max-bytes 4096" → "4096 --max-bytes" | check 4096 --max-bytes testdata/good.conf`,
			`swap 2 "4096 testdata/good.conf" → "testdata/good.conf 4096" | check --max-bytes testdata/good.conf 4096`,
		},
	}, {
		args: []string{"build", "-o", "out", "--tags=x", "--verbose", "--output", "bin"},
		o:    Options{Subcommand: "build", TakesValue: []string{"-o", "--output"}},
		want: []string{
			// The name before "=" is slipped; "=x" stays.
			`flag-typo 3 "--tags=x" → "--atgs=x" | build -o out --atgs=x --verbose --output bin`,
			`flag-typo 3 "--tags=x" → "--tgas=x" | build -o out --tgas=x --verbose --output bin`,
			`flag-typo 3 "--tags=x" → "--tasg=x" | build -o out --tasg=x --verbose --output bin`,
			`flag-typo 4 "--verbose" → "--evrbose" | build -o out --tags=x --evrbose --output bin`,
			`flag-typo 4 "--verbose" → "--vrebose" | build -o out --tags=x --vrebose --output bin`,
			`flag-typo 4 "--verbose" → "--vebrose" | build -o out --tags=x --vebrose --output bin`,
			`flag-typo 4 "--verbose" → "--verobse" | build -o out --tags=x --verobse --output bin`,
			`flag-typo 4 "--verbose" → "--verbsoe" | build -o out --tags=x --verbsoe --output bin`,
			`flag-typo 4 "--verbose" → "--verboes" | build -o out --tags=x --verboes --output bin`,
			`flag-typo 5 "--output" → "--uotput" | build -o out --tags=x --verbose --uotput bin`,
			`flag-typo 5 "--output" → "--otuput" | build -o out --tags=x --verbose --otuput bin`,
			`flag-typo 5 "--output" → "--ouptut" | build -o out --tags=x --verbose --ouptut bin`,
			`flag-typo 5 "--output" → "--outupt" | build -o out --tags=x --verbose --outupt bin`,
			`flag-typo 5 "--output" → "--outptu" | build -o out --tags=x --verbose --outptu bin`,
			`subcommand-typo 0 "build" → "ubild" | ubild -o out --tags=x --verbose --output bin`,
			`subcommand-typo 0 "build" → "biuld" | biuld -o out --tags=x --verbose --output bin`,
			`subcommand-typo 0 "build" → "bulid" | bulid -o out --tags=x --verbose --output bin`,
			`subcommand-typo 0 "build" → "buidl" | buidl -o out --tags=x --verbose --output bin`,
			// Both values are separate arguments; -o is short, so it has no flag-typo. bin is
			// the last argument, so it has no missing-value slip: nothing would take its place.
			`missing-value 2 "out" → "" | build -o --tags=x --verbose --output bin`,
			// No operand: build is the subcommand, out and bin are values.
			`swap 0 "build -o" → "-o build" | -o build out --tags=x --verbose --output bin`,
			`swap 1 "-o out" → "out -o" | build out -o --tags=x --verbose --output bin`,
			`swap 2 "out --tags=x" → "--tags=x out" | build -o --tags=x out --verbose --output bin`,
			`swap 3 "--tags=x --verbose" → "--verbose --tags=x" | build -o out --verbose --tags=x --output bin`,
			`swap 4 "--verbose --output" → "--output --verbose" | build -o out --tags=x --output --verbose bin`,
			`swap 5 "--output bin" → "bin --output" | build -o out --tags=x --verbose bin --output`,
		},
	}, {
		// Protected tokens: --no-color and -n (built in), b.conf (Options.Protect), and "--".
		// -n's value is never dropped, the protected last operand is not dropped (nor is
		// another one in its stead), and no swap holds a protected token.
		args: []string{"--format=text", "-n", "3", "--no-color", "a.conf", "--", "-x", "b.conf"},
		o:    Options{TakesValue: []string{"-n", "--format"}, Protect: []string{"b.conf"}},
		want: []string{
			`flag-typo 0 "--format=text" → "--ofrmat=text" | --ofrmat=text -n 3 --no-color a.conf -- -x b.conf`,
			`flag-typo 0 "--format=text" → "--fromat=text" | --fromat=text -n 3 --no-color a.conf -- -x b.conf`,
			`flag-typo 0 "--format=text" → "--fomrat=text" | --fomrat=text -n 3 --no-color a.conf -- -x b.conf`,
			`flag-typo 0 "--format=text" → "--foramt=text" | --foramt=text -n 3 --no-color a.conf -- -x b.conf`,
			`flag-typo 0 "--format=text" → "--formta=text" | --formta=text -n 3 --no-color a.conf -- -x b.conf`,
		},
	}, {
		// Equal letters and equal tokens are not swapped; after "--" every argument is an
		// operand, so --later is not an option.
		args: []string{"--aab", "x", "x", "--", "--later"},
		o:    Options{},
		want: []string{
			`flag-typo 0 "--aab" → "--aba" | --aba x x -- --later`,
			`missing-operand 4 "--later" → "" | --aab x x --`,
			`swap 0 "--aab x" → "x --aab" | x --aab x -- --later`,
		},
	}, {
		args: nil,
		o:    Options{},
		want: nil,
	}, {
		// The zero Options are safe for a tool without subcommands: the operand first is
		// not misspelt as a subcommand.
		args: []string{"file.conf"},
		o:    Options{},
		want: []string{`missing-operand 0 "file.conf" → "" | `},
	}, {
		// A6: the value before a protected token is not dropped, or --dry-run would become
		// the value of -o and the run would no longer be dry.
		args: []string{"run", "-o", "out", "--dry-run"},
		o:    Options{Subcommand: "run", TakesValue: []string{"-o"}},
		want: []string{
			`subcommand-typo 0 "run" → "urn" | urn -o out --dry-run`,
			`subcommand-typo 0 "run" → "rnu" | rnu -o out --dry-run`,
			`swap 0 "run -o" → "-o run" | -o run out --dry-run`,
			`swap 1 "-o out" → "out -o" | run out -o --dry-run`,
		},
	}, {
		// The subcommand is its first occurrence; a later "check" is an operand.
		args: []string{"check", "check"},
		o:    Options{Subcommand: "check"},
		want: []string{
			`subcommand-typo 0 "check" → "hceck" | hceck check`,
			`subcommand-typo 0 "check" → "cehck" | cehck check`,
			`subcommand-typo 0 "check" → "chcek" | chcek check`,
			`subcommand-typo 0 "check" → "chekc" | chekc check`,
			`missing-operand 1 "check" → "" | check`,
		},
	}, {
		// The zero Options name no subcommand: an option first has only its typos.
		args: []string{"--json"},
		o:    Options{},
		want: []string{
			`flag-typo 0 "--json" → "--sjon" | --sjon`,
			`flag-typo 0 "--json" → "--josn" | --josn`,
			`flag-typo 0 "--json" → "--jsno" | --jsno`,
		},
	}} {
		sameLines(t, fmt.Sprintf("ArgSlips(%q)", c.args), slipLines(ArgSlips(c.args, c.o)), c.want)
	}
}

// TestArgSlipsKeepProtected checks, slip by slip, that no slip edits, drops or moves a protected
// token.
func TestArgSlipsKeepProtected(t *testing.T) {
	o := Options{TakesValue: []string{"-i", "--offline", "--keep", "-o"}, Protect: []string{"--keep", "keep.txt"}}
	for _, args := range [][]string{
		{"run", "-n", "--dry-run", "--check", "x", "--offline", "y", "--no-cache", "--", "-i", "z"},
		{"run", "-i", "in.txt", "--keep", "keep.txt", "-o", "out.txt", "a", "b"},
		{"run", "--keep=1", "--no-x=2", "--dry-run=true", "keep.txt"},
		{"-n", "--", "-i"},
	} {
		var prot []string
		for _, tok := range args {
			if o.protected(tok) {
				prot = append(prot, tok)
			}
		}
		for _, s := range ArgSlips(args, o) {
			var kept []string
			for _, tok := range s.Args {
				if o.protected(tok) {
					kept = append(kept, tok)
				}
			}
			if !slices.Equal(kept, prot) {
				t.Errorf("%v: %s left the protected tokens %q of %q", args, s, kept, prot)
			}
			for i, tok := range args {
				if o.protected(tok) && slices.Index(s.Args, tok) != i && s.Kind != "missing-value" && s.Kind != "missing-operand" {
					t.Errorf("%v: %s moved the protected %q", args, s, tok)
				}
			}
			if s.Kind == "missing-value" && o.protected(args[s.Index-1]) {
				t.Errorf("%v: %s dropped the value of the protected %q", args, s, args[s.Index-1])
			}
		}
	}
}

func TestProtected(t *testing.T) {
	o := Options{Protect: []string{"--keep", "file.txt"}}
	for tok, want := range map[string]bool{
		"-n": true, "--dry-run": true, "--check": true, "--offline": true, "--": true, "-i": true,
		"--no-color": true, "--no-": true, "--no-cache=false": true, "--dry-run=1": true,
		"--keep": true, "--keep=2": true, "file.txt": true,
		"-nx": false, "--nocolor": false, "--checks": false, "check": false, "-i.bak": false, "file.txt.bak": false,
	} {
		if got := o.protected(tok); got != want {
			t.Errorf("protected(%q) = %v, want %v", tok, got, want)
		}
	}
}

// TestFileSlips pins the file slips of a fixed content, in file order, as the doc comment of
// FileSlips lists them.
func TestFileSlips(t *testing.T) {
	content := "a = [1, \"x\"]\nb = (c; d)\n"
	var got []string
	for _, s := range FileSlips([]byte(content)) {
		got = append(got, fmt.Sprintf("%s @%d | %q", s, s.Offset, s.Content))
	}
	sameLines(t, "FileSlips", got, []string{
		`swap-tokens 1:1 "a =" → "= a" @0 | "= a [1, \"x\"]\nb = (c; d)\n"`,
		`swap-tokens 1:3 "= [1," → "[1, =" @2 | "a [1, = \"x\"]\nb = (c; d)\n"`,
		`drop-open 1:5 "[" → "" @4 | "a = 1, \"x\"]\nb = (c; d)\n"`,
		`swap-tokens 1:5 "[1, \"x\"]" → "\"x\"] [1," @4 | "a = \"x\"] [1,\nb = (c; d)\n"`,
		`drop-separator 1:7 "," → "" @6 | "a = [1 \"x\"]\nb = (c; d)\n"`,
		`drop-quote 1:9 "\"" → "" @8 | "a = [1, x\"]\nb = (c; d)\n"`,
		`drop-quote 1:11 "\"" → "" @10 | "a = [1, \"x]\nb = (c; d)\n"`,
		`drop-close 1:12 "]" → "" @11 | "a = [1, \"x\"\nb = (c; d)\n"`,
		`swap-tokens 2:1 "b =" → "= b" @13 | "a = [1, \"x\"]\n= b (c; d)\n"`,
		`swap-tokens 2:3 "= (c;" → "(c; =" @15 | "a = [1, \"x\"]\nb (c; = d)\n"`,
		`drop-open 2:5 "(" → "" @17 | "a = [1, \"x\"]\nb = c; d)\n"`,
		`swap-tokens 2:5 "(c; d)" → "d) (c;" @17 | "a = [1, \"x\"]\nb = d) (c;\n"`,
		`drop-separator 2:7 ";" → "" @19 | "a = [1, \"x\"]\nb = (c d)\n"`,
		`drop-close 2:10 ")" → "" @22 | "a = [1, \"x\"]\nb = (c; d\n"`,
	})
	for _, s := range FileSlips([]byte(content)) {
		if s.Args != nil || s.Index != 0 {
			t.Errorf("%s: a file slip has Args %q and Index %d", s, s.Args, s.Index)
		}
	}
}

func TestFileSlipsEdges(t *testing.T) {
	for _, c := range []struct {
		content string
		want    []string
	}{
		{"", nil},
		{"plain words\n", []string{`swap-tokens 1:1 "plain words" → "words plain"`}},
		// Two spaces, a tab or a line break do not separate swappable tokens; equal tokens are
		// not swapped.
		{"a  b\na\tb\nc\nd\nsame same\n", nil},
		// A file without a final line break, and one with CRLF line ends.
		{"'q'", []string{`drop-quote 1:1 "'" → ""`, `drop-quote 1:3 "'" → ""`}},
		{"x y\r\n{z}\r\n", []string{`swap-tokens 1:1 "x y" → "y x"`, `drop-open 2:1 "{" → ""`, `drop-close 2:3 "}" → ""`}},
		// Multi-byte characters count as bytes in the column.
		{"é,\n", []string{`drop-separator 1:3 "," → ""`}},
	} {
		var got []string
		for _, s := range FileSlips([]byte(c.content)) {
			got = append(got, s.String())
		}
		sameLines(t, fmt.Sprintf("FileSlips(%q)", c.content), got, c.want)
	}
}

func TestChoose(t *testing.T) {
	var slips []Slip
	for i := range 10 {
		slips = append(slips, Slip{Kind: "swap", Index: i})
	}
	indexes := func(ss []Slip) []int {
		var out []int
		for _, s := range ss {
			out = append(out, s.Index)
		}
		return out
	}
	for _, o := range []Options{{}, {Max: 10}, {Max: 20}, {Max: -1}} {
		got, sampled := choose(slips, o)
		if sampled || len(got) != 10 {
			t.Errorf("choose with Max %d: %v, sampled %v; want all 10", o.Max, indexes(got), sampled)
		}
	}
	a, sampled := choose(slips, Options{Max: 4, Seed: 7})
	b, _ := choose(slips, Options{Max: 4, Seed: 7})
	if !sampled || len(a) != 4 || !slices.IsSorted(indexes(a)) || !slices.Equal(indexes(a), indexes(b)) {
		t.Errorf("choose Max 4 seed 7: %v and %v, sampled %v; want the same 4, in order", indexes(a), indexes(b), sampled)
	}
	differs := false
	for seed := int64(8); seed < 20 && !differs; seed++ {
		c, _ := choose(slips, Options{Max: 4, Seed: seed})
		differs = !slices.Equal(indexes(c), indexes(a))
	}
	if !differs {
		t.Errorf("choose gives %v for every seed", indexes(a))
	}
}

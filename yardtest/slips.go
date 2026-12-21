package yardtest

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// Options say how to plant slips in a call and how to judge the runs.
type Options struct {
	// JSON is the flag that asks the tool for its JSON report, such as "--json". The slip and
	// advice checks need it: they read the literal to write, and its place, from the report. It
	// goes into the call as one argument, so a flag that takes a value is written with its
	// value: "--format=json", not "--format json".
	JSON string
	// Subcommand is the subcommand as args spells it, such as "check", or "" for a tool without
	// one. Its first occurrence in args is the subcommand. The JSON flag is put right after it,
	// or first when there is none. A subcommand that args do not hold is a problem.
	Subcommand string
	// TakesValue lists the options that take their value in the next argument, spelled as args
	// spells them, such as "--max-bytes". Each one gives a missing-value slip, unless no
	// argument follows the value or the one that does is protected. An option written with its
	// value in one argument, "--max-bytes=4096", gives none.
	TakesValue []string
	// Protect lists tokens that slips never edit, drop or move, besides the built-in ones: -n,
	// --dry-run, --check, --offline, every --no-* option, -- and -i. An option written with
	// "=value" is protected when its name is.
	Protect []string
	// Max is the most slips a check runs; 0 runs them all. When there are more, Max of them are
	// chosen at random with Seed, and they run in their fixed order.
	Max int
	// Seed seeds the choice of slips when Max is less than their number.
	Seed int64
	// Lines is how far, in lines, the line a refusal names may be from a file slip's line. 0
	// means 1.
	Lines int
}

// subcommandAt returns the index in args of o.Subcommand, or -1 when the tool has none. ok is
// false when args do not hold it.
func (o Options) subcommandAt(args []string) (i int, ok bool) {
	if o.Subcommand == "" {
		return -1, true
	}
	i = slices.Index(args, o.Subcommand)
	return i, i >= 0
}

// builtinProtect are the tokens slips never change, the same ones as in slipcatch; every --no-*
// option too.
var builtinProtect = []string{"-n", "--dry-run", "--check", "--offline", "--", "-i"}

// protected reports whether slips must leave tok alone.
func (o Options) protected(tok string) bool {
	name := tok
	if strings.HasPrefix(tok, "-") {
		if k := strings.IndexByte(tok, '='); k >= 0 {
			name = tok[:k]
		}
	}
	if strings.HasPrefix(name, "--no-") {
		return true
	}
	for _, p := range builtinProtect {
		if tok == p || name == p {
			return true
		}
	}
	for _, p := range o.Protect {
		if tok == p || name == p {
			return true
		}
	}
	return false
}

// Slip is one small mistake planted in a known-good call or file. The kinds are slipcatch's.
type Slip struct {
	// Kind is the slip's kind. Argument slips: flag-typo, subcommand-typo, missing-value,
	// missing-operand and swap. File slips: drop-close, drop-open, drop-separator, drop-quote
	// and swap-tokens.
	Kind string
	// Args are the arguments with the slip (argument slips only).
	Args []string
	// Index is the index in the original arguments of the token the slip changed or dropped,
	// or of the first of two swapped tokens (argument slips only).
	Index int
	// Original is the text the slip changed or dropped, and Slipped what it became: "" for what
	// was dropped, and for a swap both tokens joined by a space.
	Original, Slipped string
	// Content is the file with the slip (file slips only).
	Content []byte
	// Line and Column (both 1-based, in bytes) and Offset (0-based) say where in the file the
	// slip is: the dropped character, or the first of two swapped tokens (file slips only).
	Line, Column, Offset int
}

// String names the slip as the checks' problems do: its kind, its index in the arguments or its
// line and column in the file, and the text before and after the slip.
func (s Slip) String() string {
	at := strconv.Itoa(s.Index)
	if s.Line > 0 {
		at = fmt.Sprintf("%d:%d", s.Line, s.Column)
	}
	return fmt.Sprintf("%s %s %q → %q", s.Kind, at, s.Original, s.Slipped)
}

// The roles of the arguments of a call, as the slips read them.
const (
	rolePositional = iota // an operand
	roleOption            // starts with "-", before "--"
	roleValue             // the value of an option in TakesValue
	roleEnd               // "--", which ends the options
	roleSubcommand        // the first occurrence of Options.Subcommand
)

// roles returns the role of each argument.
func roles(args []string, o Options) []int {
	rs := make([]int, len(args))
	sub, _ := o.subcommandAt(args)
	ended, value := false, false
	for i, tok := range args {
		switch {
		case ended:
			rs[i] = rolePositional
		case value:
			rs[i], value = roleValue, false
		case tok == "--":
			rs[i], ended = roleEnd, true
		case strings.HasPrefix(tok, "-") && tok != "-":
			rs[i], value = roleOption, slices.Contains(o.TakesValue, tok)
		case i == sub:
			rs[i] = roleSubcommand
		default:
			rs[i] = rolePositional
		}
	}
	return rs
}

// ArgSlips returns every slip of args, in a fixed order: kind by kind as listed below, and from
// left to right within a kind. A slip that leaves args as they were is skipped, and a protected
// token (Options.Protect) is never changed, dropped or moved.
//
//   - flag-typo: in each --long option before "--", two adjacent letters of its name (the part
//     before any "=") swapped, for each pair of letters that differ.
//   - subcommand-typo: the same in the subcommand.
//   - missing-value: the value after an option in TakesValue dropped, when it is a separate
//     argument and another argument, not protected, follows it. The option then takes that
//     argument as its value, and a protected token such as --dry-run never becomes one.
//   - missing-operand: the last operand dropped (not an option, an option's value or the
//     subcommand; after "--" every argument is an operand).
//   - swap: two adjacent arguments swapped, for each pair.
//
// ArgSlips ignores Options.Max: the checks choose among the slips it returns.
func ArgSlips(args []string, o Options) []Slip {
	rs := roles(args, o)
	var out []Slip
	typos := func(kind string, i int, prefix, name, rest string) {
		for j := 0; j+1 < len(name); j++ {
			a, b := name[j], name[j+1]
			if a == b || !isLetter(a) || !isLetter(b) {
				continue
			}
			swapped := []byte(name)
			swapped[j], swapped[j+1] = b, a
			tok := prefix + string(swapped) + rest
			out = append(out, Slip{Kind: kind, Args: replaced(args, i, tok), Index: i, Original: args[i], Slipped: tok})
		}
	}
	for i, tok := range args {
		if rs[i] != roleOption || !strings.HasPrefix(tok, "--") || o.protected(tok) {
			continue
		}
		name, rest := tok[2:], ""
		if k := strings.IndexByte(name, '='); k >= 0 {
			name, rest = name[:k], name[k:]
		}
		typos("flag-typo", i, "--", name, rest)
	}
	if i, _ := o.subcommandAt(args); i >= 0 && rs[i] == roleSubcommand && !o.protected(args[i]) {
		typos("subcommand-typo", i, "", args[i], "")
	}
	for i := range args {
		if rs[i] != roleValue || o.protected(args[i-1]) || o.protected(args[i]) ||
			i+1 == len(args) || o.protected(args[i+1]) {
			continue
		}
		out = append(out, Slip{Kind: "missing-value", Args: dropped(args, i), Index: i, Original: args[i]})
	}
	last := -1
	for i, r := range rs {
		if r == rolePositional {
			last = i
		}
	}
	if last >= 0 && !o.protected(args[last]) {
		out = append(out, Slip{Kind: "missing-operand", Args: dropped(args, last), Index: last, Original: args[last]})
	}
	for i := 0; i+1 < len(args); i++ {
		a, b := args[i], args[i+1]
		if a == b || o.protected(a) || o.protected(b) {
			continue
		}
		swapped := replaced(replaced(args, i, b), i+1, a)
		out = append(out, Slip{Kind: "swap", Args: swapped, Index: i, Original: a + " " + b, Slipped: b + " " + a})
	}
	return out
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// replaced returns a copy of args with args[i] set to tok.
func replaced(args []string, i int, tok string) []string {
	out := slices.Clone(args)
	out[i] = tok
	return out
}

// dropped returns a copy of args without args[i].
func dropped(args []string, i int) []string {
	return slices.Delete(slices.Clone(args), i, i+1)
}

// FileSlips returns every slip of content, in file order (and, at one place, in the order of the
// kinds below). Each one changes one place:
//
//   - drop-close: a ")", "]" or "}" dropped;
//   - drop-open: a "(", "[" or "{" dropped;
//   - drop-separator: a "," or ";" dropped;
//   - drop-quote: a double or single quote dropped;
//   - swap-tokens: two adjacent tokens (runs of characters other than white space) that one
//     space separates swapped, when they differ.
//
// Every occurrence counts, in comments and strings too. Each slip holds a whole copy of the
// file, so FileSlips is meant for small files.
func FileSlips(content []byte) []Slip {
	var out []Slip
	line, col := 1, 1
	for off := 0; off < len(content); off++ {
		c := content[off]
		kind := ""
		switch c {
		case ')', ']', '}':
			kind = "drop-close"
		case '(', '[', '{':
			kind = "drop-open"
		case ',', ';':
			kind = "drop-separator"
		case '"', '\'':
			kind = "drop-quote"
		}
		if kind != "" {
			b := make([]byte, 0, len(content)-1)
			b = append(append(b, content[:off]...), content[off+1:]...)
			out = append(out, Slip{Kind: kind, Original: string(c), Content: b, Line: line, Column: col, Offset: off})
		}
		if !isSpace(c) && (off == 0 || isSpace(content[off-1])) {
			if s, ok := swapTokens(content, off); ok {
				s.Line, s.Column = line, col
				out = append(out, s)
			}
		}
		if c == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return out
}

// swapTokens returns the slip that swaps the token starting at off with the next one, when one
// space separates them.
func swapTokens(content []byte, off int) (Slip, bool) {
	end := off
	for end < len(content) && !isSpace(content[end]) {
		end++
	}
	if end+1 >= len(content) || content[end] != ' ' || isSpace(content[end+1]) {
		return Slip{}, false
	}
	next := end + 1
	stop := next
	for stop < len(content) && !isSpace(content[stop]) {
		stop++
	}
	a, b := string(content[off:end]), string(content[next:stop])
	if a == b {
		return Slip{}, false
	}
	out := make([]byte, 0, len(content))
	out = append(out, content[:off]...)
	out = append(out, b+" "+a...)
	out = append(out, content[stop:]...)
	return Slip{Kind: "swap-tokens", Original: a + " " + b, Slipped: b + " " + a, Content: out, Offset: off}, true
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// choose returns the slips a check runs: all of them, or o.Max of them chosen at random with
// o.Seed and kept in their fixed order. sampled reports whether it chose.
func choose(slips []Slip, o Options) (chosen []Slip, sampled bool) {
	if o.Max <= 0 || o.Max >= len(slips) {
		return slips, false
	}
	idx := make([]int, len(slips))
	for i := range idx {
		idx[i] = i
	}
	rng := rand.New(rand.NewPCG(uint64(o.Seed), uint64(o.Seed)))
	rng.Shuffle(len(idx), func(i, j int) { idx[i], idx[j] = idx[j], idx[i] })
	idx = idx[:o.Max]
	slices.Sort(idx)
	chosen = make([]Slip, len(idx))
	for k, i := range idx {
		chosen[k] = slips[i]
	}
	return chosen, true
}

package yardarm

import (
	"errors"
	"flag"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Suggest returns the one candidate closest to word, or "" when none is close enough or when two
// are equally close. Close enough means at most two edits (insert, delete or change a byte, or
// swap two neighboring bytes) and fewer edits than half of word's length, rounded down. Leading
// dashes are compared too, so "--fromat" suggests "--format", and "chek" suggests "check".
func Suggest(word string, candidates []string) string {
	// A candidate qualifies when its distance is below limit: at most 2, and less than
	// len(word)/2.
	limit := min(len(word)/2, 3)
	best, bestDist, tie := "", limit, false
	for _, c := range candidates {
		if n := len(c) - len(word); n >= limit || -n >= limit {
			continue // the distance is at least the difference in length
		}
		switch d := usageDistance(word, c); {
		case d < bestDist:
			best, bestDist, tie = c, d, false
		case d == bestDist && d < limit && c != best:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}

// usageDistance returns the optimal string alignment distance between a and b: the fewest
// inserts, deletes and changes of a byte and swaps of two neighboring bytes that turn a into b,
// when no part of the text is edited twice.
func usageDistance(a, b string) int {
	// Three rows of the table: i-2, i-1 and i.
	before, prev, cur := make([]int, len(b)+1), make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			change := 1
			if a[i-1] == b[j-1] {
				change = 0
			}
			d := min(prev[j]+1, cur[j-1]+1, prev[j-1]+change)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d = min(d, before[j-2]+1)
			}
			cur[j] = d
		}
		before, prev, cur = prev, cur, before
	}
	return prev[len(b)]
}

// FlagError turns an error from (*flag.FlagSet).Parse into a usage finding: UnknownFlag,
// MissingValue or InvalidValue. args are the arguments that were given to Parse, and offset is
// the index in os.Args of args[0], so that the finding's place is the argument's index in
// os.Args. The flag is named as the caller wrote it, with one dash or two.
//
// It returns false for flag.ErrHelp and for an error it does not know. Look for flag.ErrHelp
// with errors.Is before calling FlagError, and print the help; any other error it returns false
// for goes to Report.AddError.
//
// An UnknownFlag finding suggests the closest flag when one is close; for --flag=value the
// suggestion is the whole argument, value included, since it replaces the whole argument. An
// InvalidValue finding says what the flag's type takes (a whole number, a duration, true or
// false) and suggests nothing; a reason that the flag's own Set returned is not kept. Its place
// is the argument that holds the flag, so a tool that adds a suggestion of its own for the
// value must first set Place to the argument that holds the value: a suggestion is written over
// the whole argument at the place.
//
// Give the flag set flag.ContinueOnError and io.Discard as its output, so that it prints
// nothing itself.
func FlagError(fs *flag.FlagSet, args []string, offset int, err error) (Finding, bool) {
	e, ok := usageParse(fs, args, err)
	if !ok {
		return Finding{}, false
	}
	var p Place
	if e.index >= 0 {
		p = Arg(offset + e.index)
	}
	switch e.kind {
	case usageMissing:
		return MissingValue.At(p, "flag", e.flag, "value", usageValueName(fs.Lookup(e.name))), true
	case usageInvalid:
		value := e.value
		if value == "" {
			// A boolean flag's empty value ("--json="): an unset field would leave the text
			// with two spaces and no value to point at.
			value = `""`
		}
		return InvalidValue.At(p, "value", value, "flag", e.flag, "expected", usageExpected(fs.Lookup(e.name))), true
	}
	// An unknown flag, or bad syntax: name the set's flags as the caller writes flags.
	flags := usageFlags(fs, e.dashes)
	kv := []any{"flag", e.flag}
	if e.kind == usageUnknown {
		if s := Suggest(e.flag, flags); s != "" {
			kv = append(kv, "suggestion", s+e.tail)
		}
	}
	if len(flags) > 0 {
		kv = append(kv, "flags", flags)
	}
	return UnknownFlag.At(p, kv...), true
}

// usageKind says which of the flag package's errors usageParse read.
type usageKind int

const (
	usageUnknown usageKind = iota + 1 // flag provided but not defined
	usageMissing                      // flag needs an argument, or its value is another flag
	usageInvalid                      // invalid value, or invalid boolean value
	usageSyntax                       // bad flag syntax
)

// The beginnings of the errors that (*flag.FlagSet).Parse returns, as the flag package words
// them. TestFlagErrorParse pins each one against a real parse.
const (
	usageMsgUnknown     = "flag provided but not defined: -"
	usageMsgMissing     = "flag needs an argument: -"
	usageMsgInvalid     = "invalid value "
	usageMsgInvalidBool = "invalid boolean value "
	usageMsgSyntax      = "bad flag syntax: "
)

// usageFlagErr is what usageParse reads from an error of (*flag.FlagSet).Parse and the
// arguments it parsed.
type usageFlagErr struct {
	kind usageKind
	// name is the flag's name as the error gives it, without dashes or value; for usageSyntax,
	// the whole argument.
	name string
	// flag is the flag as the caller wrote it: its dashes and name, without "=value"; for
	// usageSyntax, the whole argument.
	flag string
	// dashes are the caller's dashes, "-" or "--", with which to write the set's other flags.
	dashes string
	// tail is the argument's "=value", or "" when it has none.
	tail string
	// value is the value the flag was given: for usageInvalid, and for a usageMissing whose
	// value was another flag.
	value string
	// index is the index in args of the argument that holds the flag, or -1 when none does.
	index int
}

// usageParse reads err, an error of fs.Parse(args), as one of the flag package's errors. It
// returns false for nil, for flag.ErrHelp and for an error it does not know.
func usageParse(fs *flag.FlagSet, args []string, err error) (usageFlagErr, bool) {
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return usageFlagErr{}, false
	}
	e := usageFlagErr{index: -1}
	msg, isBool, ok := err.Error(), false, true
	switch {
	case strings.HasPrefix(msg, usageMsgUnknown):
		e.kind, e.name = usageUnknown, msg[len(usageMsgUnknown):]
	case strings.HasPrefix(msg, usageMsgMissing):
		e.kind, e.name = usageMissing, msg[len(usageMsgMissing):]
	case strings.HasPrefix(msg, usageMsgSyntax):
		e.kind, e.name = usageSyntax, msg[len(usageMsgSyntax):]
	case strings.HasPrefix(msg, usageMsgInvalid):
		e.kind = usageInvalid
		e.name, e.value, ok = usageCutValue(fs, msg[len(usageMsgInvalid):], " for flag -")
	case strings.HasPrefix(msg, usageMsgInvalidBool):
		e.kind, isBool = usageInvalid, true
		e.name, e.value, ok = usageCutValue(fs, msg[len(usageMsgInvalidBool):], " for -")
	default:
		ok = false
	}
	if !ok || e.name == "" {
		return usageFlagErr{}, false
	}

	e.index = usageLocate(fs, args, e)
	e.flag, e.dashes = "-"+e.name, "-" // as the flag package names it
	switch {
	case e.kind == usageSyntax:
		e.flag = e.name
		if strings.HasPrefix(e.name, "--") {
			e.dashes = "--"
		}
	case e.index >= 0:
		dashes, name, value, hasValue, _ := usageSplit(args[e.index])
		e.flag, e.dashes = dashes+name, dashes
		if hasValue {
			e.tail = "=" + value
		}
	}

	// A flag that is not boolean takes the next argument as its value, even another flag: a
	// value that names a flag of the set means the value itself was left out. So does an empty
	// value, as in "--max-bytes=". A boolean flag needs no value, so for one both stay invalid.
	if e.kind == usageInvalid && !isBool && (e.value == "" || usageNamesFlag(fs, e.value)) {
		e.kind = usageMissing
	}
	return e, true
}

// usageCutValue reads the rest of an invalid-value error: the value, quoted as Go quotes it,
// then sep, the flag's name, ": " and the reason the flag's Set gave.
func usageCutValue(fs *flag.FlagSet, rest, sep string) (name, value string, ok bool) {
	quoted, err := strconv.QuotedPrefix(rest)
	if err != nil {
		return "", "", false
	}
	value, _ = strconv.Unquote(quoted) // QuotedPrefix returns only what Unquote reads
	if rest, ok = strings.CutPrefix(rest[len(quoted):], sep); !ok {
		return "", "", false
	}
	if name, _, ok = strings.Cut(rest, ": "); !ok {
		return "", "", false
	}
	// A name may hold ": " too: take the first end that names a flag of the set.
	for i := len(name); i < len(rest); i++ {
		if strings.HasPrefix(rest[i:], ": ") && fs.Lookup(rest[:i]) != nil {
			return rest[:i], value, true
		}
	}
	return name, value, true
}

// usageLocate returns the index in args of the argument that holds the flag of e, or -1 when
// none does. It first reads args as Parse does, to find the argument Parse stopped at; when that
// fails (args are not what Parse read), it takes the first argument that holds a flag of that
// name, its dashes stripped and any "=value" cut off.
func usageLocate(fs *flag.FlagSet, args []string, e usageFlagErr) int {
	if i := usageWalk(fs, args, e); i >= 0 {
		return i
	}
	for i, arg := range args {
		if e.kind == usageSyntax {
			if arg == e.name {
				return i
			}
			continue
		}
		if _, name, _, _, ok := usageSplit(arg); ok && name == e.name {
			return i
		}
	}
	return -1
}

// usageWalk reads args as (*flag.FlagSet).Parse does and returns the index of the argument at
// which Parse stopped with the error e, or -1. Parse reads "-name" and "--name", with "=value"
// or, for a flag that is not boolean, the next argument as the value. It stops at the first
// argument that is not a flag, after "--", and at an error.
func usageWalk(fs *flag.FlagSet, args []string, e usageFlagErr) int {
	for i := 0; i < len(args); i++ {
		_, name, value, hasValue, ok := usageSplit(args[i])
		if !ok {
			// Parse stops here: with bad syntax, or with no error at all.
			if e.kind == usageSyntax && args[i] == e.name {
				return i
			}
			return -1
		}
		f := fs.Lookup(name)
		if f == nil {
			// Parse stops at a flag the set does not define, "-h" and "-help" included.
			if e.kind == usageUnknown && name == e.name {
				return i
			}
			return -1
		}
		at := i
		if !hasValue && !usageIsBool(f) {
			if i+1 == len(args) {
				if e.kind == usageMissing && name == e.name {
					return at
				}
				return -1
			}
			i++
			value, hasValue = args[i], true
		}
		if e.kind == usageInvalid && hasValue && name == e.name && value == e.value {
			return at
		}
	}
	return -1
}

// usageSplit reads arg as the flag package reads an argument: one or two dashes, the flag's
// name, and "=value" when arg holds "=" after the name's first byte. ok is false when arg is not
// a flag ("-", "--", or no leading dash) or is malformed ("---x", "-=x").
func usageSplit(arg string) (dashes, name, value string, hasValue, ok bool) {
	if len(arg) < 2 || arg[0] != '-' {
		return "", "", "", false, false
	}
	dashes = "-"
	if arg[1] == '-' {
		if len(arg) == 2 {
			return "", "", "", false, false
		}
		dashes = "--"
	}
	name = arg[len(dashes):]
	if name[0] == '-' || name[0] == '=' {
		return "", "", "", false, false
	}
	if i := strings.IndexByte(name[1:], '='); i >= 0 {
		return dashes, name[:i+1], name[i+2:], true, true
	}
	return dashes, name, "", false, true
}

// usageNamesFlag reports whether Parse would read arg as a flag of fs.
func usageNamesFlag(fs *flag.FlagSet, arg string) bool {
	_, name, _, _, ok := usageSplit(arg)
	return ok && fs.Lookup(name) != nil
}

// usageIsBool reports whether f is a boolean flag, which never takes the next argument as its
// value.
func usageIsBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// usageFlags returns every flag of fs written with dashes, sorted.
func usageFlags(fs *flag.FlagSet, dashes string) []string {
	var flags []string
	fs.VisitAll(func(f *flag.Flag) { flags = append(flags, dashes+f.Name) })
	slices.Sort(flags)
	return flags
}

// usageValueName returns the name of f's value for "write FLAG VALUE": the name that
// flag.UnquoteUsage gives, upper-cased, or "VALUE" when it gives none.
func usageValueName(f *flag.Flag) string {
	if f == nil {
		return "VALUE"
	}
	if name, _ := flag.UnquoteUsage(f); name != "" {
		return strings.ToUpper(name)
	}
	return "VALUE"
}

// usageExpected says what kind of value f takes, from the type its flag.Getter returns.
func usageExpected(f *flag.Flag) string {
	if f == nil {
		return "a valid value"
	}
	g, ok := f.Value.(flag.Getter)
	if !ok {
		return "a valid value"
	}
	switch g.Get().(type) {
	case bool:
		return "true or false"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr:
		return "a whole number"
	case float32, float64:
		return "a number"
	case time.Duration:
		return "a duration such as 30s"
	}
	return "a valid value"
}

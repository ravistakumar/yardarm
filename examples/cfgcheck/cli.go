package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/ravistakumar/yardarm"
	"github.com/ravistakumar/yardarm/examples/cfgcheck/conf"
)

// commands are cfgcheck's commands, as the advice lists them.
var commands = []string{"check", "keys", "version", "help"}

// defaultMaxBytes is the default of check's --max-bytes.
const defaultMaxBytes = 1 << 20

// helpText is what help prints.
const helpText = `cfgcheck checks .conf files against the schema it holds

usage:
  cfgcheck check [--json] [--max-bytes N] FILE...
  cfgcheck keys [--json]
  cfgcheck version [--json]
  cfgcheck help [--json]

commands:
  check     check each FILE; flags and files may come in any order, and -- ends the flags
  keys      list every key of the schema with its type and rule
  version   print the version
  help      print this help (also -h, --help)

flags:
  --json          write the report as JSON on stdout instead of text on stderr
  --max-bytes N   check at most N bytes of each file (default 1048576)

the format: [section] headers, key = value lines and # comment lines; a value is
"text", a whole number, true, false or a list of text such as ["a", "b"]

exit status: 0 done, 1 refused, 2 usage error, 3 could not tell
`

// run runs cfgcheck with args, the arguments after the program's name, and returns the exit
// status. The report goes to stderr as text, or to stdout as JSON with --json.
func run(args []string, stdout, stderr io.Writer) int {
	return yardarm.Run(tool(), stdout, stderr, func(r *yardarm.Report) {
		dispatch(r, args, stdout)
	})
}

// tool returns the tool the report names.
func tool() yardarm.Tool {
	return yardarm.Tool{Name: "cfgcheck", Version: version(), Whole: "rerun with --json for all of it"}
}

// version returns the version Go's build information gives, or "devel" for a build from a checkout.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return "devel"
}

// dispatch runs the command that args name.
func dispatch(r *yardarm.Report, args []string, stdout io.Writer) {
	if len(args) == 0 {
		r.Add(yardarm.MissingOperand.At(yardarm.Place{}, "operand", "COMMAND", "usage", "cfgcheck check FILE"))
		return
	}
	name, rest := args[0], args[1:]
	switch name {
	case "check":
		r.Command = name
		checkCommand(r, rest, stdout)
	case "keys":
		r.Command = name
		keysCommand(r, rest, stdout)
	case "version":
		r.Command = name
		versionCommand(r, rest, stdout)
	case "help", "-h", "-help", "--help":
		r.Command = "help"
		helpCommand(r, rest, stdout)
	default:
		r.JSON = wantsJSON(args)
		r.Add(yardarm.UnknownCommand.At(yardarm.Arg(1), "command", name,
			"suggestion", yardarm.Suggest(name, commands), "commands", commands))
	}
}

// checkCommand checks the files args name, all in one report.
func checkCommand(r *yardarm.Report, args []string, stdout io.Writer) {
	set := newFlagSet("check")
	jsonOut := set.Bool("json", false, "write the report as JSON on stdout")
	maxBytes := set.Int64("max-bytes", defaultMaxBytes, "check at most N bytes of each file")
	ops, ok := parse(r, set, args, stdout)
	if !ok {
		return
	}
	r.JSON = *jsonOut
	if *maxBytes < 0 {
		i, written := lastFlag(args, "max-bytes")
		r.Add(yardarm.InvalidValue.At(yardarm.Arg(2+i), "value", strconv.FormatInt(*maxBytes, 10),
			"flag", written, "expected", "a whole number of bytes, 0 or more"))
		return
	}
	if len(ops) == 0 {
		r.Add(yardarm.MissingOperand.At(yardarm.Place{}, "operand", "FILE", "usage", "cfgcheck check FILE"))
		return
	}

	// Every file must exist before any is checked: a wrong call is answered before the work.
	var paths []operand
	for _, op := range ops {
		info, err := os.Stat(op.text)
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			r.Add(yardarm.NoSuchFile.At(yardarm.Arg(op.arg), "path", op.text, "suggestion", suggestFile(op.text)))
		case err != nil:
			r.AddError(err)
		case info.IsDir():
			r.Add(conf.NotAFile.At(yardarm.Arg(op.arg), "path", op.text, "example", confIn(op.text)))
		default:
			paths = append(paths, op)
		}
	}
	if r.Status() == yardarm.Usage {
		return
	}

	limit := int(min(*maxBytes, int64(math.MaxInt)))
	var files []conf.File
	keys := 0
	for _, op := range paths {
		content, err := readAtMost(op.text, *maxBytes)
		if err != nil {
			r.AddError(err)
			continue
		}
		f := conf.CheckFile(r, op.text, content, limit)
		files = append(files, f)
		keys += f.Keys
	}
	// The summary holds no input: a file name can hold any word, and the last line's words must
	// agree with the exit status.
	switch len(files) {
	case 0:
		return
	case 1:
		f := files[0]
		r.Summary = fmt.Sprintf("1 file, %s, %s", count(f.Sections, "section"), count(f.Keys, "key"))
	default:
		r.Summary = fmt.Sprintf("%d files, %s", len(files), count(keys, "key"))
	}
	r.Data = files
}

// keyRow is one key as `cfgcheck keys --json` gives it.
type keyRow struct {
	Key      string   `json:"key"`
	Type     string   `json:"type"`
	Rule     string   `json:"rule"`
	Required bool     `json:"required"`
	Min      int64    `json:"min,omitempty"`
	Max      int64    `json:"max,omitempty"`
	OneOf    []string `json:"one_of,omitempty"`
}

// keysCommand lists the schema's keys: on stdout as text, or in the JSON report's data.
func keysCommand(r *yardarm.Report, args []string, stdout io.Writer) {
	set := newFlagSet("keys")
	jsonOut := set.Bool("json", false, "write the report as JSON on stdout")
	ops, ok := parse(r, set, args, stdout)
	if !ok {
		return
	}
	r.JSON = *jsonOut
	if extraOperands(r, ops, "cfgcheck keys") {
		return
	}
	var rows []keyRow
	for _, k := range conf.Keys() {
		row := keyRow{Key: k.Path(), Type: k.Type.String(), Rule: k.Rule(), Required: k.Required, OneOf: k.OneOf}
		if k.Max > k.Min {
			row.Min, row.Max = k.Min, k.Max
		}
		rows = append(rows, row)
	}
	if !r.JSON {
		w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		for _, row := range rows {
			fmt.Fprintf(w, "%s\t%s\t%s\n", row.Key, row.Type, row.Rule)
		}
		w.Flush()
	}
	r.Data = rows
	r.Summary = count(len(rows), "key")
}

// versionCommand prints the version.
func versionCommand(r *yardarm.Report, args []string, stdout io.Writer) {
	set := newFlagSet("version")
	jsonOut := set.Bool("json", false, "write the report as JSON on stdout")
	ops, ok := parse(r, set, args, stdout)
	if !ok {
		return
	}
	r.JSON = *jsonOut
	if extraOperands(r, ops, "cfgcheck version") {
		return
	}
	v := "cfgcheck " + r.Tool.Version
	if r.JSON {
		r.Data = map[string]string{"version": r.Tool.Version}
	} else {
		fmt.Fprintln(stdout, v)
	}
	r.Summary = v
}

// helpCommand prints the help.
func helpCommand(r *yardarm.Report, args []string, stdout io.Writer) {
	set := newFlagSet("help")
	jsonOut := set.Bool("json", false, "write the report as JSON on stdout")
	ops, ok := parse(r, set, args, stdout)
	if !ok {
		return
	}
	r.JSON = *jsonOut
	if extraOperands(r, ops, "cfgcheck help") {
		return
	}
	printHelp(r, stdout)
}

// printHelp prints the help on stdout, or puts it in the JSON report's data.
func printHelp(r *yardarm.Report, stdout io.Writer) {
	if r.JSON {
		r.Data = helpText
	} else {
		fmt.Fprint(stdout, helpText)
	}
	r.Summary = "printed help"
}

// newFlagSet returns a flag set that prints nothing: its errors become findings.
func newFlagSet(name string) *flag.FlagSet {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.Usage = func() {}
	return set
}

// operand is an argument that is not a flag, with its index in os.Args.
type operand struct {
	text string
	arg  int
}

// parse parses args, the arguments after the command, with set. Flags and operands may come in any
// order, as an agent may write them; "--" ends the flags. It adds a finding for a wrong flag, and
// prints the help for -h or --help; ok is false when the command must not go on.
func parse(r *yardarm.Report, set *flag.FlagSet, args []string, stdout io.Writer) (ops []operand, ok bool) {
	const base = 2 // os.Args[0] is the program and os.Args[1] the command
	for i := 0; i < len(args); {
		sub := args[i:]
		if err := set.Parse(sub); err != nil {
			r.JSON = set.Lookup("json") != nil && wantsJSON(args)
			if errors.Is(err, flag.ErrHelp) {
				printHelp(r, stdout)
			} else if f, known := yardarm.FlagError(set, sub, base+i, err); known {
				r.Add(f)
			} else {
				r.AddError(err)
			}
			return nil, false
		}
		read := len(sub) - set.NArg()
		i += read
		if read > 0 && sub[read-1] == "--" {
			// The flags ended. (No flag of cfgcheck takes "--" as its value: a bool takes no
			// separate value, and a number cannot be "--".)
			for ; i < len(args); i++ {
				ops = append(ops, operand{args[i], base + i})
			}
			break
		}
		if i < len(args) {
			ops = append(ops, operand{args[i], base + i})
			i++
		}
	}
	return ops, true
}

// wantsJSON reports whether args ask for the JSON report, before any "--": the last --json or
// -json, with or without "=true", decides. A run that stops before its command reads the flags,
// such as one with an unknown command or a wrong flag, uses it, so that a caller who asked for
// JSON gets JSON even then.
func wantsJSON(args []string) bool {
	on := false
	for _, a := range args {
		if a == "--" {
			break
		}
		name, value, hasValue := strings.Cut(a, "=")
		if name != "--json" && name != "-json" {
			continue
		}
		on = true
		if hasValue {
			on, _ = strconv.ParseBool(value)
		}
	}
	return on
}

// lastFlag returns the index in args of the last token that sets the flag name, and the flag as
// that token writes it ("--max-bytes" or "-max-bytes").
func lastFlag(args []string, name string) (int, string) {
	at, written := -1, "--"+name
	for i, a := range args {
		if a == "--" {
			break
		}
		flagPart, _, _ := strings.Cut(a, "=")
		if strings.TrimLeft(flagPart, "-") == name && strings.HasPrefix(flagPart, "-") {
			at, written = i, flagPart
		}
	}
	return at, written
}

// extraOperands adds a finding for each operand of a command that takes none, and reports whether
// there was one.
func extraOperands(r *yardarm.Report, ops []operand, usage string) bool {
	for _, op := range ops {
		r.Add(yardarm.ExtraOperand.At(yardarm.Arg(op.arg), "operand", op.text, "usage", usage))
	}
	return len(ops) > 0
}

// readAtMost reads at most n bytes of the file path, and one more when there is one, so that the
// checker knows whether the file goes on past n.
func readAtMost(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if n < math.MaxInt64 {
		n++
	}
	return io.ReadAll(io.LimitReader(f, n))
}

// splitPath splits path after its last separator: "testdata/good.conf" gives "testdata/" and
// "good.conf".
func splitPath(path string) (dir, base string) {
	i := len(path) - 1
	for i >= 0 && !os.IsPathSeparator(path[i]) {
		i--
	}
	return path[:i+1], path[i+1:]
}

// suggestFile returns the file in path's folder whose name is closest to path, written as the
// caller wrote path: with the same folder part. It returns "" when no name is close.
func suggestFile(path string) string {
	dir, _ := splitPath(path)
	return yardarm.Suggest(path, filesIn(dir, ""))
}

// confIn returns a shell pattern that names the .conf files in the folder dir, such as
// "conf.d/*.conf", or "" when it holds none.
func confIn(dir string) string {
	if dir != "" && !os.IsPathSeparator(dir[len(dir)-1]) {
		dir += string(os.PathSeparator)
	}
	if len(filesIn(dir, ".conf")) == 0 {
		return ""
	}
	return dir + "*.conf"
}

// filesIn returns the files (not folders) in the folder dir whose names end in suffix, sorted, each
// written as dir followed by its name.
func filesIn(dir, suffix string) []string {
	read := dir
	if read == "" {
		read = "."
	}
	entries, err := os.ReadDir(read)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), suffix) {
			out = append(out, dir+e.Name())
		}
	}
	slices.Sort(out)
	return out
}

// count returns n and the noun, in the plural unless n is 1: "1 key", "5 keys".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

package main

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// good is the file of cfgcheck's example that its schema accepts.
const good = "../cfgcheck/testdata/good.conf"

// result is one in-process run of a program.
type result struct {
	exit           int
	stdout, stderr string
	report         *yardarm.Report // the JSON report, when stdout holds one
}

// runIt runs run, or the program a test builds, with args.
func runIt(t *testing.T, program func([]string, io.Writer, io.Writer) int, args ...string) result {
	t.Helper()
	var stdout, stderr strings.Builder
	res := result{exit: program(args, &stdout, &stderr)}
	res.stdout, res.stderr = stdout.String(), stderr.String()
	if strings.HasPrefix(res.stdout, "{") {
		res.report = new(yardarm.Report)
		if err := res.report.UnmarshalJSON([]byte(res.stdout)); err != nil {
			t.Fatalf("%q: stdout is not a JSON report: %v", args, err)
		}
		if res.stderr != "" {
			t.Errorf("%q: a JSON run wrote %q on stderr", args, res.stderr)
		}
	}
	return res
}

// first runs program with args, which ask for JSON, and returns the report's first finding.
func first(t *testing.T, program func([]string, io.Writer, io.Writer) int, args ...string) (yardarm.Finding, int) {
	t.Helper()
	res := runIt(t, program, args...)
	if res.report == nil {
		t.Fatalf("%q: no JSON report; stdout %q, stderr %q", args, res.stdout, res.stderr)
	}
	fs := res.report.Findings()
	if len(fs) == 0 {
		t.Fatalf("%q: exit %d with no findings", args, res.exit)
	}
	return fs[0], res.exit
}

// testProgram is a program with the flags that cfgcheck's commands lack: a shorthand that takes a
// value (-n, --count) and a boolean shorthand (-v, --verbose).
func testProgram(args []string, stdout, stderr io.Writer) int {
	return execute(yardarm.Tool{Name: "tool"}, args, stdout, stderr, func(r *yardarm.Report) *cobra.Command {
		root := &cobra.Command{Use: "tool", Args: commandArgs(args), RunE: func(*cobra.Command, []string) error { return nil }}
		root.PersistentFlags().BoolVar(&r.JSON, "json", false, "write JSON")
		cmd := &cobra.Command{Use: "run", Args: operands(args, 0, -1, "", "tool run"), RunE: func(*cobra.Command, []string) error { return nil }}
		cmd.Flags().IntP("count", "n", 1, "run `N` times")
		cmd.Flags().BoolP("verbose", "v", false, "say more")
		root.AddCommand(cmd)
		return root
	})
}

// TestPflagMessages pins the errors of the pflag this module requires, as Cobra parses a
// command's flags: their words, which docs/cobra.md quotes, and their types, which flagError
// reads. Then it checks the finding each one becomes.
func TestPflagMessages(t *testing.T) {
	for _, tc := range []struct {
		args    []string // the command's arguments, after "check" (or "run" for testProgram)
		message string   // what pflag says
		typ     any      // the type of pflag's error
		code    string   // the finding's code
		fields  map[string]any
		arg     int // the finding's place: an index in os.Args
	}{
		{
			args:    []string{"--max-bites", "4096", good},
			message: "unknown flag: --max-bites",
			typ:     &pflag.NotExistError{},
			code:    "unknown-flag",
			fields:  map[string]any{"flag": "--max-bites", "suggestion": "--max-bytes", "flags": []string{"--help", "--json", "--max-bytes"}},
			arg:     2,
		},
		{
			args:    []string{good, "--max-bites=4096"},
			message: "unknown flag: --max-bites",
			typ:     &pflag.NotExistError{},
			code:    "unknown-flag",
			fields:  map[string]any{"flag": "--max-bites", "suggestion": "--max-bytes=4096", "flags": []string{"--help", "--json", "--max-bytes"}},
			arg:     3,
		},
		{
			args:    []string{"-x", good},
			message: "unknown shorthand flag: 'x' in -x",
			typ:     &pflag.NotExistError{},
			code:    "unknown-flag",
			fields:  map[string]any{"flag": "-x", "flags": []string{"--help", "--json", "--max-bytes"}},
			arg:     2,
		},
		{
			args:    []string{"-hx", good},
			message: "unknown shorthand flag: 'x' in -x",
			typ:     &pflag.NotExistError{},
			code:    "unknown-flag",
			fields:  map[string]any{"flag": "-x", "flags": []string{"--help", "--json", "--max-bytes"}},
			arg:     2,
		},
		{
			args:    []string{good, "--max-bytes"},
			message: "flag needs an argument: --max-bytes",
			typ:     &pflag.ValueRequiredError{},
			code:    "missing-value",
			fields:  map[string]any{"flag": "--max-bytes", "value": "N"},
			arg:     3,
		},
		{
			args:    []string{"--max-bytes", "ten", good},
			message: `invalid argument "ten" for "--max-bytes" flag: strconv.ParseInt: parsing "ten": invalid syntax`,
			typ:     &pflag.InvalidValueError{},
			code:    "invalid-value",
			fields:  map[string]any{"value": "ten", "flag": "--max-bytes", "expected": "a whole number"},
			arg:     2,
		},
		{
			args:    []string{"--max-bytes", "--json", good},
			message: `invalid argument "--json" for "--max-bytes" flag: strconv.ParseInt: parsing "--json": invalid syntax`,
			typ:     &pflag.InvalidValueError{},
			code:    "missing-value",
			fields:  map[string]any{"flag": "--max-bytes", "value": "N"},
			arg:     2,
		},
		{
			args:    []string{"--max-bytes=", good},
			message: `invalid argument "" for "--max-bytes" flag: strconv.ParseInt: parsing "": invalid syntax`,
			typ:     &pflag.InvalidValueError{},
			code:    "missing-value",
			fields:  map[string]any{"flag": "--max-bytes", "value": "N"},
			arg:     2,
		},
		{
			args:    []string{"--help=maybe", good},
			message: `invalid argument "maybe" for "-h, --help" flag: strconv.ParseBool: parsing "maybe": invalid syntax`,
			typ:     &pflag.InvalidValueError{},
			code:    "invalid-value",
			fields:  map[string]any{"value": "maybe", "flag": "--help", "expected": "true or false"},
			arg:     2,
		},
		{
			args:    []string{"---x", good},
			message: "bad flag syntax: ---x",
			typ:     &pflag.InvalidSyntaxError{},
			code:    "unknown-flag",
			fields:  map[string]any{"flag": "---x", "flags": []string{"--help", "--json", "--max-bytes"}},
			arg:     2,
		},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			// pflag, as Cobra sets up check's flags.
			set := pflag.NewFlagSet("check", pflag.ContinueOnError)
			set.SetOutput(io.Discard)
			set.Int64("max-bytes", defaultMaxBytes, "check at most `N` bytes of each file")
			set.Bool("json", false, "write the report as JSON on stdout instead of text on stderr")
			set.BoolP("help", "h", false, "help for check")
			err := set.Parse(tc.args)
			if err == nil || err.Error() != tc.message {
				t.Fatalf("pflag says %v, want %q", err, tc.message)
			}
			if target := reflect.New(reflect.TypeOf(tc.typ)); !errors.As(err, target.Interface()) {
				t.Errorf("pflag's error is a %T, want %T", err, tc.typ)
			}

			// The finding it becomes.
			f, exit := first(t, run, append([]string{"check", "--json"}, tc.args...)...)
			if exit != 2 {
				t.Errorf("exit %d, want 2", exit)
			}
			wantFinding(t, f, tc.code, tc.fields, tc.arg+1) // --json went in before the arguments
		})
	}
}

// TestShorthands checks the forms that cfgcheck's commands cannot show: a shorthand that takes a
// value, alone and at the end of a group, and an unknown shorthand in a group.
func TestShorthands(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		message string
		code    string
		fields  map[string]any
		arg     int
	}{
		{
			args:    []string{"-n"},
			message: "flag needs an argument: 'n' in -n",
			code:    "missing-value",
			fields:  map[string]any{"flag": "-n", "value": "N"},
			arg:     3,
		},
		{
			args:    []string{"-vn"},
			message: "flag needs an argument: 'n' in -n",
			code:    "missing-value",
			fields:  map[string]any{"flag": "-n", "value": "N"},
			arg:     3,
		},
		{
			args:    []string{"-vx"},
			message: "unknown shorthand flag: 'x' in -x",
			code:    "unknown-flag",
			fields:  map[string]any{"flag": "-x", "flags": []string{"--count", "--help", "--json", "--verbose"}},
			arg:     3,
		},
		{
			args:    []string{"-v", "-n", "ten"},
			message: `invalid argument "ten" for "-n, --count" flag: strconv.ParseInt: parsing "ten": invalid syntax`,
			code:    "invalid-value",
			fields:  map[string]any{"value": "ten", "flag": "-n", "expected": "a whole number"},
			arg:     4,
		},
		{
			args:    []string{"-n=ten"},
			message: `invalid argument "ten" for "-n, --count" flag: strconv.ParseInt: parsing "ten": invalid syntax`,
			code:    "invalid-value",
			fields:  map[string]any{"value": "ten", "flag": "-n", "expected": "a whole number"},
			arg:     3,
		},
		{
			args:    []string{"--count", "ten"},
			message: `invalid argument "ten" for "-n, --count" flag: strconv.ParseInt: parsing "ten": invalid syntax`,
			code:    "invalid-value",
			fields:  map[string]any{"value": "ten", "flag": "--count", "expected": "a whole number"},
			arg:     3,
		},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			set := pflag.NewFlagSet("run", pflag.ContinueOnError)
			set.SetOutput(io.Discard)
			set.IntP("count", "n", 1, "run `N` times")
			set.BoolP("verbose", "v", false, "say more")
			if err := set.Parse(tc.args); err == nil || err.Error() != tc.message {
				t.Fatalf("pflag says %v, want %q", err, tc.message)
			}
			f, exit := first(t, testProgram, append([]string{"run", "--json"}, tc.args...)...)
			if exit != 2 {
				t.Errorf("exit %d, want 2", exit)
			}
			wantFinding(t, f, tc.code, tc.fields, tc.arg)
		})
	}
}

// wantFinding checks a finding's code, fields and place in the command line.
func wantFinding(t *testing.T, f yardarm.Finding, code string, fields map[string]any, arg int) {
	t.Helper()
	if f.Code != code || f.Kind != yardarm.KindUsage {
		t.Errorf("finding %s (%s), want %s (usage): %q", f.Code, f.Kind, code, f.Finding)
	}
	if !reflect.DeepEqual(f.Fields, fields) {
		t.Errorf("fields = %#v, want %#v", f.Fields, fields)
	}
	if f.Place != yardarm.Arg(arg) {
		t.Errorf("place = %+v, want argument %d", f.Place, arg)
	}
}

// TestCommandFindings checks the findings of the Args validators, the help command and the root.
func TestCommandFindings(t *testing.T) {
	commands := []string{"check", "help", "keys"}
	for _, tc := range []struct {
		args   []string
		code   string
		fields map[string]any
		arg    int
	}{
		{[]string{"--json"}, "missing-operand", map[string]any{"operand": "COMMAND", "usage": "cfgcheck check FILE"}, 0},
		{[]string{"hceck", "--json", good}, "unknown-command", map[string]any{"command": "hceck", "suggestion": "check", "commands": commands}, 1},
		{[]string{"--json", "lint", good}, "unknown-command", map[string]any{"command": "lint", "commands": commands}, 2},
		// The word before a flag the root does not know is the first mistake.
		{[]string{"hceck", "--json", "--max-bytes", "4096", good}, "unknown-command", map[string]any{"command": "hceck", "suggestion": "check", "commands": commands}, 1},
		// Cobra finds the command as if a flag it does not know took a value: here "check" is
		// that value, so --max-bytes is a flag of the root, which does not have it.
		{[]string{"--max-bytes", "check", "--json", "4096", good}, "unknown-flag", map[string]any{"flag": "--max-bytes", "flags": []string{"--help", "--json"}}, 1},
		{[]string{"check", "--json", "--max-bytes", "4096"}, "missing-operand", map[string]any{"operand": "FILE", "usage": "cfgcheck check FILE"}, 0},
		{[]string{"keys", "--json", "extra", "more"}, "extra-operand", map[string]any{"operand": "extra", "usage": "cfgcheck keys"}, 3},
		{[]string{"--json", "keys", "--", "-v"}, "extra-operand", map[string]any{"operand": "-v", "usage": "cfgcheck keys"}, 4},
		{[]string{"help", "--json", "kyes"}, "unknown-command", map[string]any{"command": "kyes", "suggestion": "keys", "commands": commands}, 3},
		{[]string{"help", "--json", "check", "extra"}, "extra-operand", map[string]any{"operand": "extra", "usage": "cfgcheck help [command]"}, 4},
		{[]string{"check", "--json", "--max-bytes", "-1", good}, "invalid-value", map[string]any{"value": "-1", "flag": "--max-bytes", "expected": "a whole number of bytes, 0 or more"}, 3},
		{[]string{"check", "--json", good, "no-such.conf"}, "no-such-file", map[string]any{"path": "no-such.conf"}, 4},
		{[]string{"check", "--json", "../cfgcheck/testdata/god.conf"}, "no-such-file", map[string]any{"path": "../cfgcheck/testdata/god.conf", "suggestion": good}, 3},
		{[]string{"check", "--json", "../cfgcheck/testdata"}, "not-a-file", map[string]any{"path": "../cfgcheck/testdata"}, 3},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			f, exit := first(t, run, tc.args...)
			if exit != 2 {
				t.Errorf("exit %d, want 2", exit)
			}
			wantFinding(t, f, tc.code, tc.fields, tc.arg)
		})
	}
}

// TestHelp checks that help, from the flag and from the command, ends through the report: the
// help on stdout, the last line on stderr, or the help in the JSON report's data.
func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"check", "--help"}, {"help"}, {"help", "check"}, {"keys", "-h", "extra"}} {
		res := runIt(t, run, args...)
		if res.exit != 0 || !strings.Contains(res.stdout, "Usage:") || res.stderr != "cfgcheck: done: printed help (exit 0)\n" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, res.exit, res.stdout, res.stderr)
		}
	}
	res := runIt(t, run, "help", "--json", "check")
	if res.report == nil || res.exit != 0 || res.report.LastLine() != "cfgcheck: done: printed help (exit 0)" {
		t.Fatalf("help --json check: exit %d, stdout %q", res.exit, res.stdout)
	}
	// A decoded report holds its data as JSON, for the reader to decode into its own type.
	var help string
	if raw, _ := res.report.Data.(json.RawMessage); json.Unmarshal(raw, &help) != nil || !strings.Contains(help, "--max-bytes N") {
		t.Errorf("help --json check: data = %s, want check's help", raw)
	}
}

// TestCobraOnItsOwn pins what Cobra does without the glue's validators and help command, which
// is why the glue has them: an unknown command without Args is plain text, which the report can
// only call an unclassified error (exit 3), and its help command passes a topic it does not know.
func TestCobraOnItsOwn(t *testing.T) {
	tree := func(rootArgs cobra.PositionalArgs) (*cobra.Command, *strings.Builder) {
		var out strings.Builder
		root := &cobra.Command{Use: "tool", Args: rootArgs, SilenceErrors: true, SilenceUsage: true}
		root.AddCommand(&cobra.Command{Use: "check", RunE: func(*cobra.Command, []string) error { return nil }})
		root.SetOut(&out)
		root.SetErr(&out)
		return root, &out
	}

	root, _ := tree(nil)
	root.SetArgs([]string{"hceck"})
	err := root.Execute()
	want := "unknown command \"hceck\" for \"tool\"\n\nDid you mean this?\n\tcheck\n"
	if err == nil || err.Error() != want {
		t.Errorf("Cobra without Args says %q, want %q", err, want)
	}
	r := yardarm.NewReport(yardarm.Tool{Name: "tool"})
	r.AddError(err)
	if r.Status() != yardarm.CouldNotTell || r.Findings()[0].Code != yardarm.Unclassified.ID {
		t.Errorf("Report.AddError gives %s %v, want could-not-tell unclassified-error", r.Status(), r.Findings())
	}

	root, out := tree(commandArgs(nil))
	root.SetArgs([]string{"help", "hceck"})
	if err := root.Execute(); err != nil || !strings.Contains(out.String(), "Available Commands:") {
		t.Errorf("Cobra's help command for an unknown topic: %v, %q; want the root's help and no error", err, out.String())
	}
}

// TestScan checks the tokens of command lines, which give findings their places.
func TestScan(t *testing.T) {
	root := &cobra.Command{Use: "tool"}
	root.PersistentFlags().Bool("json", false, "")
	cmd := &cobra.Command{Use: "run", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().IntP("count", "n", 1, "")
	cmd.Flags().BoolP("verbose", "v", false, "")
	root.AddCommand(cmd)
	cmd.InheritedFlags() // merges --json into cmd.Flags(), as Cobra does before it parses
	for _, tc := range []struct {
		args []string
		want []string // flag=value@arg, or operand@arg
	}{
		{[]string{"run", "a", "b"}, []string{"a@2", "b@3"}},
		{[]string{"--json", "run", "a"}, []string{"--json=@1", "a@3"}},
		{[]string{"run", "--count", "3", "a"}, []string{"--count=3@2", "a@4"}},
		{[]string{"run", "--count=3", "a"}, []string{"--count=3@2", "a@3"}},
		{[]string{"run", "-vn3", "a"}, []string{"-v=@2", "-n=3@2", "a@3"}},
		{[]string{"run", "-vn", "3", "a"}, []string{"-v=@2", "-n=3@2", "a@4"}},
		{[]string{"run", "-n=3", "a"}, []string{"-n=3@2", "a@3"}},
		{[]string{"run", "--bogus", "a"}, []string{"--bogus=@2", "a@3"}},
		{[]string{"run", "a", "--", "-v", "run"}, []string{"a@2", "-v@4", "run@5"}},
		{[]string{"run", "run", "-"}, []string{"run@2", "-@3"}},
		{[]string{"run", "--count"}, []string{"--count=@2"}},
	} {
		var got []string
		for _, tok := range scan(cmd, tc.args) {
			if tok.flag != "" {
				got = append(got, tok.flag+"="+tok.value+"@"+strconv.Itoa(tok.arg))
			} else {
				got = append(got, tok.value+"@"+strconv.Itoa(tok.arg))
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("scan(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// TestWantsJSON checks how the glue reads --json before Cobra does.
func TestWantsJSON(t *testing.T) {
	for args, want := range map[string]bool{
		"check --json a.conf":                 true,
		"check a.conf":                        false,
		"--json=false check --json a.conf":    true,
		"check --json --json=false a.conf":    false,
		"check -- --json":                     false,
		"check --json=maybe a.conf":           false,
		"--max-bytes --json check":            true,
		"check --jsonx a.conf":                false,
		"check --json=1 a.conf":               true,
		"hceck --json --max-bytes 4096 a.cnf": true,
	} {
		if got := wantsJSON(strings.Fields(args)); got != want {
			t.Errorf("wantsJSON(%q) = %v, want %v", args, got, want)
		}
	}
}

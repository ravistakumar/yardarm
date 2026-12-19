package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// call runs cfgcheck with args, as main does, and returns its exit status, stdout and stderr.
func call(args ...string) (exit int, stdout, stderr string) {
	var out, errOut strings.Builder
	exit = run(args, &out, &errOut)
	return exit, out.String(), errOut.String()
}

// usage returns what stderr holds after a usage error with one finding: the finding's line and
// the last line.
func usage(line, code string) string {
	return "cfgcheck: usage: " + line + " [" + code + "]\n" +
		"cfgcheck: usage error: 1 finding; first: " + code + " (exit 2)\n"
}

const keysText = `server.host  text          required
server.port  number        required, 1 to 65535
server.tags  list of text  optional
log.level    text          optional, one of debug, info, warn, error
log.file     text          optional
`

func TestRun(t *testing.T) {
	const helpDone = "cfgcheck: done: printed help (exit 0)\n"
	tests := []struct {
		args   []string
		exit   int
		stdout string
		stderr string
	}{
		// Done.
		{
			args:   []string{"check", "testdata/good.conf"},
			stderr: "cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)\n",
		},
		{
			args:   []string{"check", "testdata/good.conf", "testdata/good.conf"},
			stderr: "cfgcheck: done: 2 files, 10 keys (exit 0)\n",
		},
		{
			// Flags may follow the files.
			args:   []string{"check", "testdata/good.conf", "--max-bytes", "4096"},
			stderr: "cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)\n",
		},
		{
			args:   []string{"check", "-max-bytes=4096", "testdata/good.conf"},
			stderr: "cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)\n",
		},
		{
			// The file is exactly as long as the limit: nothing is cut.
			args:   []string{"check", "--max-bytes", "134", "testdata/good.conf"},
			stderr: "cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)\n",
		},
		{
			args:   []string{"keys"},
			stdout: keysText,
			stderr: "cfgcheck: done: 5 keys (exit 0)\n",
		},
		{
			args:   []string{"version"},
			stdout: "cfgcheck devel\n",
			stderr: "cfgcheck: done: cfgcheck devel (exit 0)\n",
		},
		{args: []string{"help"}, stdout: helpText, stderr: helpDone},
		{args: []string{"-h"}, stdout: helpText, stderr: helpDone},
		{args: []string{"--help"}, stdout: helpText, stderr: helpDone},
		{args: []string{"check", "-h"}, stdout: helpText, stderr: helpDone},
		{args: []string{"check", "testdata/good.conf", "--help"}, stdout: helpText, stderr: helpDone},
		{args: []string{"keys", "-help"}, stdout: helpText, stderr: helpDone},

		// Refused: what the files say.
		{
			args: []string{"check", "testdata/typo-key.conf"},
			exit: 1,
			stderr: "testdata/typo-key.conf:4:1: input: unknown key prot in [server]; did you mean port? [unknown-key]\n" +
				"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)\n",
		},
		{
			// One report for all the files.
			args: []string{"check", "testdata/good.conf", "testdata/open-header.conf", "testdata/level-typo.conf"},
			exit: 1,
			stderr: "testdata/open-header.conf:2:8: input: unclosed header [server; expected ']' [unclosed-header]\n" +
				"testdata/level-typo.conf:7:10: input: unknown value \"inof\" for log.level; did you mean info? [not-one-of]\n" +
				"cfgcheck: refused: 2 findings; first: unclosed-header (exit 1)\n",
		},

		// Could not tell: the limit cut the file before anything was found.
		{
			args: []string{"check", "--max-bytes", "30", "testdata/good.conf"},
			exit: 3,
			stderr: "testdata/good.conf: limit: size limit reached before all of the input was read; raise the limit of 30 bytes with --max-bytes [size-limit]\n" +
				"cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)\n",
		},
		{
			// A refusal in the part that was read stands, with the limit beside it. The first 50
			// bytes hold the comment and the header, whole.
			args: []string{"check", "--max-bytes", "50", "testdata/typo-section.conf"},
			exit: 1,
			stderr: "testdata/typo-section.conf:2:2: input: unknown section [servr]; did you mean server? [unknown-section]\n" +
				"testdata/typo-section.conf: limit: size limit reached before all of the input was read; raise the limit of 50 bytes with --max-bytes [size-limit]\n" +
				"cfgcheck: refused: 1 finding; first: unknown-section (exit 1)\n",
		},

		// Usage errors: the call, not the files.
		{
			args:   nil,
			exit:   2,
			stderr: usage("missing operand COMMAND; write cfgcheck check FILE", "missing-operand"),
		},
		{
			args:   []string{"chek", "testdata/good.conf"},
			exit:   2,
			stderr: usage("unknown command chek; did you mean check?", "unknown-command"),
		},
		{
			args:   []string{"lint"},
			exit:   2,
			stderr: usage("unknown command lint; the commands are check, keys, version, help", "unknown-command"),
		},
		{
			args:   []string{"check"},
			exit:   2,
			stderr: usage("missing operand FILE; write cfgcheck check FILE", "missing-operand"),
		},
		{
			args:   []string{"check", "--max-bytes", "4096"},
			exit:   2,
			stderr: usage("missing operand FILE; write cfgcheck check FILE", "missing-operand"),
		},
		{
			args:   []string{"check", "testdata/god.conf"},
			exit:   2,
			stderr: usage("no such file testdata/god.conf; did you mean testdata/good.conf?", "no-such-file"),
		},
		{
			// A wrong name is answered before any file is checked.
			args:   []string{"check", "testdata/typo-key.conf", "testdata/nothing-here.conf"},
			exit:   2,
			stderr: usage("no such file testdata/nothing-here.conf; name a file that exists", "no-such-file"),
		},
		{
			args:   []string{"check", "testdata/good.conf/app.conf"},
			exit:   2,
			stderr: usage("no such file testdata/good.conf/app.conf; name a file that exists", "no-such-file"),
		},
		{
			args:   []string{"check", "testdata"},
			exit:   2,
			stderr: usage("expected a file, found folder testdata; name the files in it, such as testdata/*.conf", "not-a-file"),
		},
		{
			args:   []string{"check", "conf"},
			exit:   2,
			stderr: usage("expected a file, found folder conf; name a file, not a folder", "not-a-file"),
		},
		{
			args:   []string{"check", "--", "--json"},
			exit:   2,
			stderr: usage("no such file --json; name a file that exists", "no-such-file"),
		},
		{
			args:   []string{"keys", "extra"},
			exit:   2,
			stderr: usage("unexpected operand extra; write cfgcheck keys", "extra-operand"),
		},
		{
			args:   []string{"version", "2"},
			exit:   2,
			stderr: usage("unexpected operand 2; write cfgcheck version", "extra-operand"),
		},
		{
			args:   []string{"check", "--amx-bytes", "4096", "testdata/good.conf"},
			exit:   2,
			stderr: usage("unknown flag --amx-bytes; did you mean --max-bytes?", "unknown-flag"),
		},
		{
			args:   []string{"check", "--max-bytes", "-1", "testdata/good.conf"},
			exit:   2,
			stderr: usage("invalid value -1 for --max-bytes; --max-bytes takes a whole number of bytes, 0 or more", "invalid-value"),
		},
		{
			args:   []string{"check", "--max-bytes", "testdata/good.conf"},
			exit:   2,
			stderr: usage("invalid value testdata/good.conf for --max-bytes; --max-bytes takes a whole number", "invalid-value"),
		},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			exit, stdout, stderr := call(tt.args...)
			if exit != tt.exit {
				t.Errorf("exit %d, want %d", exit, tt.exit)
			}
			if stdout != tt.stdout {
				t.Errorf("stdout:\n%s\nwant:\n%s", stdout, tt.stdout)
			}
			if stderr != tt.stderr {
				t.Errorf("stderr:\n%s\nwant:\n%s", stderr, tt.stderr)
			}
		})
	}
}

// report is the part of a JSON report these tests read.
type report struct {
	Status   string `json:"status"`
	Exit     int    `json:"exit"`
	Command  string `json:"command"`
	LastLine string `json:"last_line"`
	Findings []struct {
		Code  string `json:"code"`
		Place struct {
			File   string `json:"file"`
			Arg    int    `json:"arg"`
			Line   int    `json:"line"`
			Column int    `json:"column"`
			Length int    `json:"length"`
		} `json:"place"`
		Write string `json:"write"`
	} `json:"findings"`
	Data json.RawMessage `json:"data"`
}

func TestRunJSON(t *testing.T) {
	tests := []struct {
		args     []string
		exit     int
		lastLine string
		code     string // the first finding's
		write    string
		at       string // the first finding's place, as file:line:column+length or arg N
		data     string // compact
	}{
		{
			args:     []string{"check", "--json", "testdata/good.conf"},
			lastLine: "cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)",
			data:     `[{"file":"testdata/good.conf","sections":2,"keys":5}]`,
		},
		{
			args:     []string{"check", "testdata/typo-key.conf", "--json"},
			exit:     1,
			lastLine: "cfgcheck: refused: 1 finding; first: unknown-key (exit 1)",
			code:     "unknown-key",
			write:    "port",
			at:       "testdata/typo-key.conf:4:1+4",
			data:     `[{"file":"testdata/typo-key.conf","sections":1,"keys":2}]`,
		},
		{
			// The first 61 bytes hold three whole lines: the comment, [server] and host.
			args:     []string{"check", "--json", "--max-bytes", "61", "testdata/good.conf"},
			exit:     3,
			lastLine: "cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)",
			code:     "size-limit",
			at:       "testdata/good.conf:0:0+0",
			data:     `[{"file":"testdata/good.conf","sections":1,"keys":1,"cut":true}]`,
		},
		{
			args:     []string{"keys", "--json"},
			lastLine: "cfgcheck: done: 5 keys (exit 0)",
			data: `[{"key":"server.host","type":"text","rule":"required","required":true},` +
				`{"key":"server.port","type":"number","rule":"required, 1 to 65535","required":true,"min":1,"max":65535},` +
				`{"key":"server.tags","type":"list of text","rule":"optional","required":false},` +
				`{"key":"log.level","type":"text","rule":"optional, one of debug, info, warn, error","required":false,"one_of":["debug","info","warn","error"]},` +
				`{"key":"log.file","type":"text","rule":"optional","required":false}]`,
		},
		{
			args:     []string{"check", "--json", "-h"},
			lastLine: "cfgcheck: done: printed help (exit 0)",
			data:     mustJSON(helpText),
		},
		{
			args:     []string{"version", "--json"},
			lastLine: "cfgcheck: done: cfgcheck devel (exit 0)",
			data:     `{"version":"devel"}`,
		},
		{
			args:     []string{"help", "--json"},
			lastLine: "cfgcheck: done: printed help (exit 0)",
			data:     mustJSON(helpText),
		},
		{
			args:     []string{"--help", "--json"},
			lastLine: "cfgcheck: done: printed help (exit 0)",
			data:     mustJSON(helpText),
		},
		{
			args:     []string{"version", "--json", "extra"},
			exit:     2,
			lastLine: "cfgcheck: usage error: 1 finding; first: extra-operand (exit 2)",
			code:     "extra-operand",
			at:       "arg 3",
		},
		{
			// A wrong command still gives JSON to a caller who asked for it.
			args:     []string{"chek", "--json", "testdata/good.conf"},
			exit:     2,
			lastLine: "cfgcheck: usage error: 1 finding; first: unknown-command (exit 2)",
			code:     "unknown-command",
			write:    "check",
			at:       "arg 1",
		},
		{
			args:     []string{"--json", "check", "testdata/good.conf"},
			exit:     2,
			lastLine: "cfgcheck: usage error: 1 finding; first: unknown-command (exit 2)",
			code:     "unknown-command",
			at:       "arg 1",
		},
		{
			// So does a wrong flag: the place counts the program as argument 0.
			args:     []string{"check", "--json", "--amx-bytes", "4096", "testdata/good.conf"},
			exit:     2,
			lastLine: "cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)",
			code:     "unknown-flag",
			write:    "--max-bytes",
			at:       "arg 3",
		},
		{
			args:     []string{"check", "testdata/god.conf", "--json"},
			exit:     2,
			lastLine: "cfgcheck: usage error: 1 finding; first: no-such-file (exit 2)",
			code:     "no-such-file",
			write:    "testdata/good.conf",
			at:       "arg 2",
		},
		{
			args:     []string{"check", "--json", "--max-bytes", "-1", "testdata/good.conf"},
			exit:     2,
			lastLine: "cfgcheck: usage error: 1 finding; first: invalid-value (exit 2)",
			code:     "invalid-value",
			at:       "arg 3",
		},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			exit, stdout, stderr := call(tt.args...)
			if exit != tt.exit {
				t.Errorf("exit %d, want %d", exit, tt.exit)
			}
			if stderr != "" {
				t.Errorf("stderr has %q; the JSON report holds everything", stderr)
			}
			var r report
			if err := json.Unmarshal([]byte(stdout), &r); err != nil {
				t.Fatalf("stdout is not a JSON report: %v\n%s", err, stdout)
			}
			if r.Exit != tt.exit || r.LastLine != tt.lastLine {
				t.Errorf("exit %d, last line %q; want %d, %q", r.Exit, r.LastLine, tt.exit, tt.lastLine)
			}
			code, write, at := "", "", ""
			if len(r.Findings) > 0 {
				f := r.Findings[0]
				code, write = f.Code, f.Write
				if f.Place.Arg > 0 {
					at = "arg " + itoa(f.Place.Arg)
				} else {
					at = f.Place.File + ":" + itoa(f.Place.Line) + ":" + itoa(f.Place.Column) + "+" + itoa(f.Place.Length)
				}
			}
			if code != tt.code || write != tt.write || at != tt.at {
				t.Errorf("first finding %q, write %q, at %q; want %q, %q, %q", code, write, at, tt.code, tt.write, tt.at)
			}
			if tt.data != "" {
				if got, want := compact(t, r.Data), compact(t, json.RawMessage(tt.data)); got != want {
					t.Errorf("data:\n%s\nwant:\n%s", got, want)
				}
			}
		})
	}
}

func TestWantsJSON(t *testing.T) {
	tests := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--json"}, true},
		{[]string{"-json"}, true},
		{[]string{"--json=true"}, true},
		{[]string{"--json=false"}, false},
		{[]string{"--json", "--json=0"}, false},
		{[]string{"--", "--json"}, false},
		{[]string{"--jsonx"}, false},
		{[]string{"file.conf", "--json"}, true},
	}
	for _, tt := range tests {
		if got := wantsJSON(tt.args); got != tt.want {
			t.Errorf("wantsJSON(%q) = %v, want %v", tt.args, got, tt.want)
		}
	}
}

func TestCount(t *testing.T) {
	for _, tt := range []struct {
		n    int
		want string
	}{{0, "0 keys"}, {1, "1 key"}, {2, "2 keys"}} {
		if got := count(tt.n, "key"); got != tt.want {
			t.Errorf("count(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

// mustJSON returns v in JSON.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// compact returns the JSON value raw holds in one form, its object keys sorted, so that two
// values compare equal when they hold the same.
func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("data: %v", err)
	}
	return mustJSON(v)
}

// itoa returns n in decimal.
func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ravistakumar/yardarm"
	"github.com/ravistakumar/yardarm/examples/cfgcheck/conf"
	"github.com/ravistakumar/yardarm/yardtest"
)

// cfgcheck runs cfgcheck in the test's process, the way main runs it.
var cfgcheck = yardtest.Main(run)

// slipOptions say how cfgcheck's check calls are written: the subcommand check, --json for the JSON
// report, and --max-bytes with its value in the next argument.
var slipOptions = yardtest.Options{JSON: "--json", Subcommand: "check", TakesValue: []string{"--max-bytes"}}

// optionsFor returns slipOptions for a call of subcommand sub.
func optionsFor(sub string) yardtest.Options {
	o := slipOptions
	o.Subcommand = sub
	return o
}

// skill is what the generated skill says beyond the codes.
var skill = yardarm.SkillInfo{
	Name: "check-config-files",
	Description: "Checks .conf files ([section] headers, key = value lines, # comments) with cfgcheck, the " +
		"example tool of the yardarm kit, and reads its findings to fix them. Use when a .conf file in this " +
		"format fails to load, must be checked before it is used, or when cfgcheck refused a file.",
	License: "Apache-2.0",
	Title:   "Check .conf files with cfgcheck",
	Intro: "cfgcheck checks `.conf` files against the schema it holds: `[section]` headers, `key = value` lines " +
		"and `#` comment lines, with text in double quotes, whole numbers, `true`, `false` and lists of text " +
		"such as `[\"a\", \"b\"]`.\n\n" +
		"- `cfgcheck check FILE...` checks each file; `--max-bytes N` reads at most N bytes of each.\n" +
		"- `cfgcheck keys` lists every key of the schema with its type and rule.\n" +
		"- `cfgcheck version` prints the version, and `cfgcheck help` the help.\n\n" +
		"Flags come after the command. cfgcheck is an example of the kit, not a product.",
	JSON: "add --json after the command",
}

// inTemp copies the named files of testdata to a testdata folder in a new temporary folder, and
// makes that the working folder for the rest of the test. A check that rewrites a file then
// never touches the committed copy, and still names it testdata/NAME.
func inTemp(t *testing.T, names ...string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "testdata", name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
}

func TestArgSlips(t *testing.T) {
	yardtest.CheckArgSlips(t, cfgcheck, []string{"check", "--max-bytes", "4096", "testdata/good.conf"}, slipOptions)
	yardtest.CheckArgSlips(t, cfgcheck, []string{"keys"}, optionsFor("keys"))
	yardtest.CheckArgSlips(t, cfgcheck, []string{"keys", "--json"}, optionsFor("keys"))
}

func TestFileSlips(t *testing.T) {
	inTemp(t, "good.conf")
	yardtest.CheckFileSlips(t, cfgcheck, []string{"check", "testdata/good.conf"}, "testdata/good.conf", slipOptions)
}

func TestLimits(t *testing.T) {
	good, err := os.ReadFile("testdata/good.conf")
	if err != nil {
		t.Fatal(err)
	}
	// Every limit from 1 byte to one past the file's size, then two that are far past it.
	var limits []int
	for n := 1; n <= len(good)+1; n++ {
		limits = append(limits, n)
	}
	limits = append(limits, 4096, 1<<20)
	yardtest.CheckLimits(t, func(limit int) yardtest.Result {
		return cfgcheck([]string{"check", "--max-bytes", strconv.Itoa(limit), "testdata/good.conf"})
	}, limits)
}

// adviceFixtures are the files in testdata with slips planted in them that cfgcheck's advice
// mends: writing the literal of each first finding ends at exit 0.
var adviceFixtures = []string{
	"typo-key.conf",
	"typo-section.conf",
	"open-header.conf",
	"list-comma.conf",
	"string-quote.conf",
	"level-typo.conf",
	"port-text.conf",
	"bare-host.conf",
	"several.conf",
}

func TestAdvice(t *testing.T) {
	inTemp(t, adviceFixtures...)
	for _, name := range adviceFixtures {
		path := "testdata/" + name
		yardtest.CheckAdvice(t, cfgcheck, []string{"check", path}, path, slipOptions)
	}
}

func TestCatalog(t *testing.T) {
	yardtest.CheckCatalog(t, conf.Codes)
}

// testdataOut is what `cfgcheck check testdata/NAME` writes on stderr, for each file in testdata.
var testdataOut = map[string]string{
	"good.conf": "cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)\n",

	"bare-host.conf": "testdata/bare-host.conf:3:8: input: invalid value example.com for server.host; " +
		"did you mean \"example.com\"? [invalid-literal]\n" +
		"cfgcheck: refused: 1 finding; first: invalid-literal (exit 1)\n",
	"comment-after.conf": "testdata/comment-after.conf:4:13: input: unexpected '# the web port' after the value of " +
		"server.port; remove it; a comment takes a line of its own [unexpected-text]\n" +
		"cfgcheck: refused: 1 finding; first: unexpected-text (exit 1)\n",
	"dup-key.conf": "testdata/dup-key.conf:5:1: input: unexpected duplicate key port in [server]; keep one; the " +
		"first is on line 4 [duplicate-key]\n" +
		"cfgcheck: refused: 1 finding; first: duplicate-key (exit 1)\n",
	"level-typo.conf": "testdata/level-typo.conf:7:10: input: unknown value \"inof\" for log.level; did you mean " +
		"info? [not-one-of]\n" +
		"cfgcheck: refused: 1 finding; first: not-one-of (exit 1)\n",
	"list-comma.conf": "testdata/list-comma.conf:5:14: input: missing ',' between items of server.tags; " +
		"expected ',' [missing-comma]\n" +
		"cfgcheck: refused: 1 finding; first: missing-comma (exit 1)\n",
	"no-port.conf": "testdata/no-port.conf:2:1: input: missing key port in [server]; add a line such as " +
		"port = 8080 [missing-key]\n" +
		"cfgcheck: refused: 1 finding; first: missing-key (exit 1)\n",
	"open-header.conf": "testdata/open-header.conf:2:8: input: unclosed header [server; expected ']' " +
		"[unclosed-header]\n" +
		"cfgcheck: refused: 1 finding; first: unclosed-header (exit 1)\n",
	"port-range.conf": "testdata/port-range.conf:4:8: input: invalid server.port 70000: out of range 1 to 65535; " +
		"write a whole number from 1 to 65535 [out-of-range]\n" +
		"cfgcheck: refused: 1 finding; first: out-of-range (exit 1)\n",
	"port-text.conf": "testdata/port-text.conf:4:8: input: invalid type for server.port: expected a whole number, " +
		"found text; did you mean 8080? [wrong-type]\n" +
		"cfgcheck: refused: 1 finding; first: wrong-type (exit 1)\n",
	"several.conf": "testdata/several.conf:2:7: input: unclosed header [servr; expected ']' [unclosed-header]\n" +
		"testdata/several.conf:5:14: input: missing ',' between items of servr.tags; expected ',' [missing-comma]\n" +
		"testdata/several.conf:8:10: input: unknown value \"inof\" for log.level; did you mean info? [not-one-of]\n" +
		"cfgcheck: refused: 3 findings; first: unclosed-header (exit 1)\n",
	"string-quote.conf": "testdata/string-quote.conf:3:20: input: unterminated string in server.host; " +
		"expected '\"' [unterminated-string]\n" +
		"cfgcheck: refused: 1 finding; first: unterminated-string (exit 1)\n",
	"typo-key.conf": "testdata/typo-key.conf:4:1: input: unknown key prot in [server]; did you mean port? " +
		"[unknown-key]\n" +
		"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)\n",
	"typo-section.conf": "testdata/typo-section.conf:2:2: input: unknown section [servr]; did you mean server? " +
		"[unknown-section]\n" +
		"cfgcheck: refused: 1 finding; first: unknown-section (exit 1)\n",
}

// TestTestdata checks every file in testdata, in text and in JSON form: each run keeps the
// rules of yardarm's forms, and the text is as testdataOut says.
func TestTestdata(t *testing.T) {
	paths, err := filepath.Glob("testdata/*.conf")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != len(testdataOut) {
		t.Errorf("testdata has %d files and testdataOut %d", len(paths), len(testdataOut))
	}
	for _, path := range paths {
		want, ok := testdataOut[filepath.Base(path)]
		if !ok {
			t.Errorf("%s is not in testdataOut", path)
			continue
		}
		for _, args := range [][]string{{"check", path}, {"check", "--json", path}} {
			r := cfgcheck(args)
			for _, p := range yardtest.RunProblems(r) {
				t.Errorf("%q: %s", args, p)
			}
			if len(args) == 2 && r.Stderr != want {
				t.Errorf("%q: stderr:\n%s\nwant:\n%s", args, r.Stderr, want)
			}
		}
	}
}

func TestGoldenCodesPage(t *testing.T) {
	yardtest.Golden(t, "docs/codes.md", conf.Codes.Page())
}

func TestGoldenSkill(t *testing.T) {
	yardtest.Golden(t, "skills/check-config-files/SKILL.md", conf.Codes.Skill(skill))
}

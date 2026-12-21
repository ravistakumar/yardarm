package yardarm_test

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ravistakumar/yardarm"
)

// A tiny tool that checks the keys of a file. Its codes are declared once, beside its source; a
// run adds findings to its report, and Run writes the report and returns the exit status.
func Example() {
	codes := yardarm.NewCatalog("keycheck")
	unknownKey := codes.Add(yardarm.Code{
		ID:      "unknown-key",
		Kind:    yardarm.KindInput,
		Finding: "unknown key {key} in [{section}]",
		Advice:  []string{"did you mean {suggestion}?", "the keys are {keys}"},
		Write:   "suggestion",
		Means:   "The file has a key that its section does not define.",
		Fix:     "Write the key the advice names.",
		Example: map[string]any{"key": "colour", "section": "server", "suggestion": "color", "keys": []string{"color", "host"}},
	})

	// A real main passes os.Stdout and os.Stderr and calls os.Exit with the status; here the
	// text form goes to a buffer so that the example can print it.
	var stdout, stderr bytes.Buffer
	exit := yardarm.Run(yardarm.Tool{Name: "keycheck"}, &stdout, &stderr, func(r *yardarm.Report) {
		keys := []string{"color", "host", "port"}
		// The tool read the key "colour" at line 3, column 1 of app.conf.
		r.Add(unknownKey.At(yardarm.At("app.conf", 3, 1).Span(len("colour")),
			"key", "colour", "section", "server",
			"suggestion", yardarm.Suggest("colour", keys), "keys", keys))
	})
	fmt.Print(stderr.String())
	fmt.Println("exit status:", exit)
	// Output:
	// app.conf:3:1: input: unknown key colour in [server]; did you mean color? [unknown-key]
	// keycheck: refused: 1 finding; first: unknown-key (exit 1)
	// exit status: 1
}

// A long value is cut in the middle in text; the finding's data keeps it whole.
func ExampleFinding_Line() {
	codes := yardarm.NewCatalog("tool")
	badValue := codes.Add(yardarm.Code{ID: "bad-value", Kind: yardarm.KindInput, Finding: "bad value {value}"})

	f := badValue.At(yardarm.Arg(2), "value", strings.Repeat("0123456789", 10))
	line, cut := f.Line("tool")
	fmt.Println(line)
	fmt.Println("values cut:", cut)
	fmt.Println("bytes in the data:", len(f.Fields["value"].(string)))
	// Output:
	// tool: input: bad value 0123456789012345678901234567890123456789…[cut 44 bytes]…4567890123456789 [bad-value]
	// values cut: 1
	// bytes in the data: 100
}

// The JSON form holds the same findings, whole, with the value to write as data.
func ExampleReport_WriteJSON() {
	r := yardarm.NewReport(yardarm.Tool{Name: "cfgcheck", Version: "v0.1.0"})
	r.Command = "check"
	r.Add(yardarm.UnknownFlag.At(yardarm.Arg(2), "flag", "--jsno", "suggestion", "--json"))
	r.WriteJSON(os.Stdout)
	// Output:
	// {
	//   "schema": 1,
	//   "tool": "cfgcheck",
	//   "version": "v0.1.0",
	//   "command": "check",
	//   "status": "usage",
	//   "exit": 2,
	//   "last_line": "cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)",
	//   "findings": [
	//     {
	//       "kind": "usage",
	//       "code": "unknown-flag",
	//       "place": {
	//         "arg": 2
	//       },
	//       "finding": "unknown flag --jsno",
	//       "advice": "did you mean --json?",
	//       "write": "--json",
	//       "fields": {
	//         "flag": "--jsno",
	//         "suggestion": "--json"
	//       }
	//     }
	//   ]
	// }
}

// An error that is not a Finding never reads as a refusal: the run could not tell.
func ExampleReport_AddError() {
	var stdout, stderr bytes.Buffer
	exit := yardarm.Run(yardarm.Tool{Name: "fetch"}, &stdout, &stderr, func(r *yardarm.Report) {
		r.AddError(fmt.Errorf("open data.bin: %w", os.ErrPermission))
	})
	fmt.Print(stderr.String())
	fmt.Println("exit status:", exit)
	// Output:
	// fetch: internal: open data.bin: permission denied [unclassified-error]
	// fetch: could not tell: unclassified-error; nothing was found wrong (exit 3)
	// exit status: 3
}

// A Finding that a function returned as an error keeps its code and its place, however the
// error was wrapped on the way up.
func ExampleReport_AddError_wrapped() {
	var stdout, stderr bytes.Buffer
	exit := yardarm.Run(yardarm.Tool{Name: "fetch"}, &stdout, &stderr, func(r *yardarm.Report) {
		err := yardarm.NoSuchFile.At(yardarm.Arg(1), "path", "data.bni", "suggestion", "data.bin")
		r.AddError(fmt.Errorf("reading the input: %w", err))
	})
	fmt.Print(stderr.String())
	fmt.Println("exit status:", exit)
	// Output:
	// fetch: usage: no such file data.bni; did you mean data.bin? [no-such-file]
	// fetch: usage error: 1 finding; first: no-such-file (exit 2)
	// exit status: 2
}

// Suggest returns the one name that is close to what was written, or "" when none is.
func ExampleSuggest() {
	names := []string{"check", "keys", "version"}
	fmt.Printf("%q\n", yardarm.Suggest("chek", names))
	fmt.Printf("%q\n", yardarm.Suggest("deploy", names))
	// Output:
	// "check"
	// ""
}

// Give the flag set flag.ContinueOnError and io.Discard, so that it prints nothing itself.
func ExampleFlagError() {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Bool("json", false, "write the report as JSON on stdout")

	args := []string{"--jsno", "app.conf"} // os.Args[2:], after "cfgcheck check"
	err := fs.Parse(args)
	if f, ok := yardarm.FlagError(fs, args, 2, err); ok {
		line, _ := f.Line("cfgcheck")
		fmt.Println(line)
		fmt.Println("write", f.Write, "at argument", f.Place.Arg)
	}
	// Output:
	// cfgcheck: usage: unknown flag --jsno; did you mean --json? [unknown-flag]
	// write --json at argument 2
}

// An MCP server returns the report as the result of the tool call.
func ExampleReport_MCPResult() {
	r := yardarm.NewReport(yardarm.Tool{Name: "check_config"})
	r.Add(yardarm.NoSuchFile.At(yardarm.Place{Key: "file"}, "path", "app.cnf", "suggestion", "app.conf"))
	res := r.MCPResult()
	fmt.Println("isError:", res.IsError)
	fmt.Print(res.Content[0].Text)
	// Output:
	// isError: true
	// check_config: usage: no such file app.cnf; did you mean app.conf? [no-such-file]
	// check_config: usage error: 1 finding; first: no-such-file (exit 2)
}

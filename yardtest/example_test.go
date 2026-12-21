package yardtest_test

import (
	"fmt"
	"io"

	"github.com/ravistakumar/yardarm"
	"github.com/ravistakumar/yardarm/yardtest"
)

// A tool that calls a missing operand "could not tell" fails the check: a slip in the call must
// be refused. In a test, CheckArgSlips reports the same problems as test errors.
func ExampleArgSlipProblems() {
	run := func(args []string, stdout, stderr io.Writer) int {
		return yardarm.Run(yardarm.Tool{Name: "lint"}, stdout, stderr, func(r *yardarm.Report) {
			if len(args) > 0 && args[0] == "--json" {
				r.JSON, args = true, args[1:]
			}
			if len(args) == 0 {
				r.AddError(fmt.Errorf("no file"))
			}
		})
	}
	o := yardtest.Options{JSON: "--json"}
	for _, p := range yardtest.ArgSlipProblems(yardtest.Main(run), []string{"app.conf"}, o) {
		fmt.Println(p)
	}
	// Output:
	// missing-operand 0 "app.conf" → "": exit 3 (could not tell); a slip must be refused, with exit 1 or 2, or be harmless
}

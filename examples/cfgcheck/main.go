// Command cfgcheck checks .conf files against a schema it holds. It is the example tool of the
// yardarm kit, not a product: every run ends through one yardarm.Report, so its findings are data,
// its lines fit 200 bytes, and its last line, its exit status and its JSON report agree.
//
//	cfgcheck check [--json] [--max-bytes N] FILE...
//	cfgcheck keys [--json]
//	cfgcheck version
//	cfgcheck help
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

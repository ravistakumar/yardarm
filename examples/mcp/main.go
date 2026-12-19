// Command mcp is an MCP server with one tool, check_config, built with the yardarm kit.
//
// check_config takes the name and the content of a .conf file, checks the content with the
// rules of the example checker cfgcheck (package conf), and answers with the kit's report as
// the tool's result: Report.MCPResult. The text content is the report's text form, the
// structured content its JSON form, and isError is true unless the report's status is done.
//
// The server speaks the stdio transport of the Model Context Protocol: one JSON-RPC 2.0
// message per line, requests on stdin, responses on stdout. It reads no files and writes
// nothing on stderr unless it stops on an error. docs/mcp.md says which revisions of the
// protocol it follows.
//
//	go run ./examples/mcp
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newServer().serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, serverName+":", err)
		os.Exit(1)
	}
}

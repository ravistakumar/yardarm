package yardarm

import "encoding/json"

// MCPResult is the result of an MCP tool call, as an MCP server sends it in reply to
// tools/call. It has the fields of the Model Context Protocol's CallToolResult that the kit
// fills; docs/mcp.md says which version of the specification it follows.
type MCPResult struct {
	// Content holds one text item: the report's text form, findings and last line.
	Content []MCPContent `json:"content"`
	// StructuredContent is the report's JSON form.
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	// IsError is true unless the report's status is Done.
	IsError bool `json:"isError"`
}

// MCPContent is one content item of an MCP tool result.
type MCPContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// MCPResult returns the report as the result of an MCP tool call. An MCP server has no exit
// status, so IsError carries the outcome, and the text and the structured content say which
// status it was.
func (r *Report) MCPResult() MCPResult {
	s, b := r.final()
	return MCPResult{
		Content:           []MCPContent{{Type: "text", Text: s.text()}},
		StructuredContent: json.RawMessage(b),
		IsError:           s.status != Done,
	}
}

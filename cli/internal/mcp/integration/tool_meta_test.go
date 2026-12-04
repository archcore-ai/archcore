package integration

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// TestListTools_ReadToolsAskToStayLoaded: only the two read tools ask Claude
// Code to skip tool search (read-tools-load-upfront-in-claude-code.adr).
func TestListTools_ReadToolsAskToStayLoaded(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, initArchcore(t))
	res, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range res.Tools {
		want := tool.Name == "search_documents" || tool.Name == "get_document"
		if want {
			if tool.Meta == nil || tool.Meta.AdditionalFields["anthropic/alwaysLoad"] != true {
				t.Errorf("%s carries _meta %v, want anthropic/alwaysLoad: true", tool.Name, tool.Meta)
			}
		} else if tool.Meta != nil {
			t.Errorf("%s carries _meta %v, want none", tool.Name, tool.Meta)
		}
	}
}

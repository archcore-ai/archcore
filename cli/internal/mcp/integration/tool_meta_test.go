package integration

import (
	"context"
	"encoding/json"
	"testing"

	mcpserver "archcore-cli/internal/mcp"

	"github.com/mark3labs/mcp-go/client"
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

// toolsListBudget caps the tools/list schemas a session pays for before its
// first call (field audit of v0.16.0: 35,441 bytes for 11 tools).
const toolsListBudget = 24_000

// TestToolsList_FitsTheSchemaBudget holds the whole tools/list result, as the
// client receives it, inside toolsListBudget bytes.
func TestToolsList_FitsTheSchemaBudget(t *testing.T) {
	t.Parallel()
	srv := mcpserver.NewServer(initArchcore(t), "test", mcpserver.WithHostWiring(func(string, string, bool) ([]byte, error) { return nil, nil }))
	c, err := client.NewInProcessClient(srv)
	if err != nil {
		t.Fatal(err)
	}
	startClient(t, c)
	res, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	total, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		data, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%-20s %6d bytes (description %d)", tool.Name, len(data), len(tool.Description))
	}
	t.Logf("tools/list: %d tools, %d bytes", len(res.Tools), len(total))
	if len(res.Tools) != 11 {
		t.Errorf("listed %d tools, want every registered tool", len(res.Tools))
	}
	if len(total) > toolsListBudget {
		t.Errorf("tools/list holds %d bytes, budget %d", len(total), toolsListBudget)
	}
}

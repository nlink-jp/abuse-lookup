package mcp

import (
	"strings"
	"testing"
)

// TestUsageDocumentsEveryTool keeps usage.md coherent with the advertised tool
// set: a renamed or added tool that the manual does not mention fails here.
func TestUsageDocumentsEveryTool(t *testing.T) {
	tools := toolsList()
	if len(tools) == 0 {
		t.Fatal("toolsList returned no tools")
	}
	for _, tl := range tools {
		name, _ := tl["name"].(string)
		if !strings.Contains(usageMarkdown, name) {
			t.Errorf("usage.md does not document tool %q", name)
		}
	}
	// Result fields and knobs that agents depend on must stay documented.
	for _, term := range []string{
		"has_next_page", "per_page", "page",
		"refresh", "cached", "rate limit",
	} {
		if !strings.Contains(usageMarkdown, term) {
			t.Errorf("usage.md missing key term %q", term)
		}
	}
}

// Every code a tool answers has a row in the manual's recovery table: the
// table is read by code (ADR-0002). Closed schemas need no test of their own
// here: mcptool refuses to register an open one.
func TestUsageDocumentsEveryCode(t *testing.T) {
	for _, code := range []string{
		"invalid_arguments", "missing_argument", "internal_error",
		CodeRateLimited, CodeNoAPIKey, CodeAPIError, CodeRequestFailed, CodeCacheError,
	} {
		if !strings.Contains(usageMarkdown, "| `"+code+"`") {
			t.Errorf("usage.md's recovery table has no row for %q", code)
		}
	}
}

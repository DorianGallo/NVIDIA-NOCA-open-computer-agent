package agent_context

import (
	"strings"
	"testing"
)

func TestActionsDoc(t *testing.T) {
	doc := ActionsDoc()
	if doc == "" {
		t.Fatal("ActionsDoc() returned empty string")
	}
	for _, want := range []string{"Browser:", "Computer:", "Terminal:", "run_command <shell_command>"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("ActionsDoc() = %q, want %q", doc, want)
		}
	}
}

package agent_context

import (
	_ "embed"
	"strings"
)

//go:embed actions.md
var actionsDoc string

func ActionsDoc() string {
	return strings.TrimSpace(actionsDoc)
}

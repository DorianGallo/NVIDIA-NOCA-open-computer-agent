package agent_skills

import "embed"

const SkillName = "nemocua-cli"

// FS contains the editable skill source packaged into released binaries.
//
//go:embed nemocua-cli/**
var FS embed.FS

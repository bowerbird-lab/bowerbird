package skills

import _ "embed"

const (
	DefaultSkillName        = "bowerbird"
	DefaultSkillURI         = "bowerbird://skill/SKILL.md"
	DefaultSkillDescription = "Usage guide and composable workflows for Bowerbird's atomic MCP tools"
)

//go:embed bowerbird/SKILL.md
var DefaultSkillMarkdown string

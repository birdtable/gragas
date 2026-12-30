package plugins

import "github.com/birdtable/gragas/internal/model/plugin"

// judgeAtRepository holds config.at_repository and the feature
// config-at-repository to each other, and the member to true: the schema's form
// takes false too.
func judgeAtRepository(m plugin.Tool) error {
	var says *bool
	if m.Config != nil {
		says = m.Config.AtRepository
	}
	return judgeFlag(m, plugin.FeatureConfigAtRepository, says, "config.at_repository", "a tool that takes no config from the repository's root")
}

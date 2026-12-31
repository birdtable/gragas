package plugins

import "github.com/birdtable/gragas/internal/model/plugin"

// judgeGoModule holds wiring.go_module and the feature go-module to each
// other, and the member to true: the schema's form takes false too.
func judgeGoModule(m plugin.Tool) error {
	var says *bool
	if m.Wiring != nil {
		says = m.Wiring.GoModule
	}
	return judgeFlag(m, plugin.FeatureGoModule, says, "wiring.go_module", "a tool that needs no Go module")
}

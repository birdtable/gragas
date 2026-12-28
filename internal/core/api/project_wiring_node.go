package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// nodeStep are the lines of a GitHub Actions step that puts node into a folder
// of the account's own: a hosted runner's node lies in a folder others can
// write, and no program is started from one. The last is word for word one
// check reads as writing nothing it runs.
func nodeStep() []string {
	return []string{
		`install -d -m 755 "$RUNNER_TEMP/gragas-bin"`,
		`install -m 755 "$(command -v node)" "$RUNNER_TEMP/gragas-bin/node"`,
		`echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`,
	}
}

// nodeStepWhen says where the step goes, and why.
const nodeStepWhen = "after the step that sets node up, before check"

const nodeReason = "gragas starts no program from a folder others can write, and a hosted runner's node lies in one"

// nodeLines are the CI lines a tool of ask that runs as node needs, none where
// none does. A CI that is not GitHub Actions gets the reason alone.
func nodeLines(ask ProjectWiringAsk, files wired) []model.WiringLine {
	asNode := slices.ContainsFunc(ask.Tools, func(tool string) bool {
		return slices.ContainsFunc(ask.Released[tool].Programs, func(p modelplugin.Program) bool {
			return p.Script != nil && p.Script.Interpreter == "node"
		})
	})
	if !asNode {
		return nil
	}
	line := func(text, note string) model.WiringLine {
		return atPlace(model.WiringLine{Kind: model.WiringCI, Text: text}, files.ci(), note)
	}
	if !files.hasWorkflow() && files.holds(".gitlab-ci.yml") {
		return []model.WiringLine{line("Put node in a folder of the job's own account and first on PATH, before check", nodeReason)}
	}
	note := "on GitHub Actions, " + nodeStepWhen + ": " + nodeReason
	step := nodeStep()
	out := make([]model.WiringLine, len(step))
	for i, text := range step {
		out[i], note = line(text, note), nodeStepWhen
	}
	return out
}

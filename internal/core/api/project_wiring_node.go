package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// gitlabAlone says the project has GitLab's CI file and no workflow.
func gitlabAlone(files wired) bool { return !files.hasWorkflow() && files.holds(".gitlab-ci.yml") }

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
const nodeStepWhen = "after the step that sets node up and after every global npm install, before check"

const nodeReason = "gragas starts no program from a folder others can write, and a hosted runner's node lies in one"

// baseRefSays is what the CI step that runs check needs on GitHub Actions: a
// checkout is on no branch there, so check is told the one to compare with.
const baseRefSays = "on GitHub Actions, give that step the env GRAGAS_BASE_REF: origin/${{ github.base_ref || github.event.repository.default_branch }} " +
	"and the checkout fetch-depth: 0, or check finds no merge base"

// baseRefGitLab is the same for GitLab CI, in its words.
const baseRefGitLab = "on GitLab CI, give that job the variable GRAGAS_BASE_REF naming the branch this one merges into, such as origin/main, " +
	"and fetch the whole history, or check finds no merge base"

// ciLines are the lines of the project's CI, each with its place in files: the
// node step where a tool needs one, then the line that runs check.
func ciLines(ask ProjectWiringAsk, files wired) ([]model.WiringLine, error) {
	inCI, err := lineOrWords(ask.Line, []string{"gragas", "check", "--ci"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check in CI: %w", err)
	}
	node, said := nodeLines(ask, files)
	// what the step needs comes first: a finding ends in this note and the line
	needs := baseRefSays
	if gitlabAlone(files) {
		needs = baseRefGitLab
	}
	if said != "" {
		needs += "; " + said
	}
	return append(node, atPlace(model.WiringLine{Kind: model.WiringCI, Text: inCI}, files.ci(), needs+"; after the install")), nil
}

// nodeLines are the CI lines a tool of ask that runs as node needs, none where
// none does. A CI that is not GitHub Actions gets no line of its own: said is
// what the line that runs check says of it, since a line's Text is pasted as
// written.
func nodeLines(ask ProjectWiringAsk, files wired) (lines []model.WiringLine, said string) {
	asNode := slices.ContainsFunc(ask.Tools, func(tool string) bool {
		return slices.ContainsFunc(ask.Released[tool].Programs, func(p modelplugin.Program) bool {
			return p.Script != nil && p.Script.Interpreter == "node"
		})
	})
	if !asNode {
		return nil, ""
	}
	if gitlabAlone(files) {
		return nil, "before check, put node in a folder of the job's own account and first on PATH: " + nodeReason
	}
	note := "on GitHub Actions' Linux and macOS runners, " + nodeStepWhen + ": " + nodeReason
	for _, text := range nodeStep() {
		lines = append(lines, atPlace(model.WiringLine{Kind: model.WiringCI, Text: text}, files.ci(), note))
		note = nodeStepWhen
	}
	return lines, ""
}

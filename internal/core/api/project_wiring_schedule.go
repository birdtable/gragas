package coreapi

// The scheduled workflow init prints for a project with no package manager: it
// asks whether a newer release of its rulebook is out.

import (
	"github.com/birdtable/gragas/internal/model"
)

// upgradeWorkflowFile is the file the scheduled workflow is saved as.
const upgradeWorkflowFile = workflowsFolder + "/gragas-upgrade.yml"

// upgradeWorkflow is the workflow that asks once a week whether a newer release
// is out, whole, for a project on GitHub Actions at its repository's root. None
// where the project has a package manager or may have one, where a runner cannot
// reach the pin's source, or where something stands at the file's name.
func (w wired) upgradeWorkflow(ask ProjectWiringAsk) []model.WiringFile {
	text := ask.Words.read.UpgradeWorkflow
	if text == "" || w.above != nil || !w.hasWorkflow() || !model.PortableSource(ask.Source) {
		return nil
	}
	if w.holds("package.json") || packageManagerOf(w.repo) != (packageManager{}) || w.holds(upgradeWorkflowFile) {
		return nil
	}
	return []model.WiringFile{{File: upgradeWorkflowFile, Text: text}}
}

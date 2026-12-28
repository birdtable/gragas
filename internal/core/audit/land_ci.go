package audit

import "strconv"

// noWorkflow is why nothing is said of a repository with no workflow.
const noWorkflow = "there is no workflow in .github/workflows, and gragas reads no other CI"

// CIRead is what the workflows of a repository say of one command.
type CIRead struct {
	// Files is how many workflows the repository has.
	Files int
	// Held is whether a job runs the command for every change, so that its
	// failing fails the job.
	Held bool
	// Fault is why the first job that names the command does not, and File the
	// workflow it is in; both empty where none names it.
	Fault, File string
	// Unread is the first thing gragas cannot read that may run the command.
	Unread string
	// OverLimit is why the first workflow past a YAML limit is not read, and
	// OverLimitFile that workflow.
	OverLimit, OverLimitFile string
}

// landInCI holds the land task to a CI job that runs it before a change is on
// main. What cannot be read is said as a row and is no finding, since a job
// there may run it; so is a repository with no workflow, which may land by a CI
// gragas does not read.
func (t *tierRun) landInCI(rule, key string) {
	if t.in.CI == nil {
		return
	}
	command := TaskTool + " " + t.in.Tiers.Land.Task
	said := strconv.Quote(command)
	ci := t.in.CI(command)
	unread := func(why string) {
		t.res.NotChecked = append(t.res.NotChecked, NotChecked{Tool: TaskTool, Partial: true,
			Why: "whether a CI job runs " + said + " before a change is on main: " + why})
	}
	switch {
	case ci.Held:
	case ci.OverLimit != "":
		t.addAt(ci.OverLimitFile, rule, key+" in CI", 0, ci.OverLimit)
	case ci.Files == 0:
		unread(noWorkflow)
	case ci.Unread != "":
		unread(ci.Unread)
	case ci.Fault != "":
		t.addAt(ci.File, rule, key+" in CI", 0, "no CI job runs the land task so that its failing counts: "+ci.Fault)
	default:
		t.add(rule, key+" in CI", 0, "no job in .github/workflows runs "+said+", so nothing gragas can read runs the land task before a change is on main: "+
			"write it as a step of a job that a pull request, a merge queue or a push starts")
	}
}

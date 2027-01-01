package proof

import (
	"slices"
	"strconv"
)

// RecordedAsk is what one rule asks of a recorded run. The zero value holds no run.
type RecordedAsk struct {
	// Judge is the name the rule's binding gives.
	Judge string
	// Words is the tool and the arguments of the project's command for the rule.
	Words []string
	// Commit and Tree are HEAD's, each a full object name.
	Commit, Tree string
	// Beside is how many changes and untracked files the work tree holds beside HEAD's tree, the folder of the runs left
	// out. Nil is a tree nobody asked about, and no run is held to that.
	Beside *int
	// InTree is whether a path is a file of HEAD's tree.
	InTree func(path string) bool
	Facts  RecordFacts
	// Today is the day of the check as YYYY-MM-DD, empty where nobody gave one.
	Today string
	// Example is set for a committed example alone. It can know neither its own tree nor its commit, so a tree it names
	// is refused, and none of Commit, Tree, Beside, InTree and Today is asked for, nor whether git said what changed.
	Example bool
}

// RecordedUses is the names of a project's line that a judge reads, and false where there is no judge of that name.
func RecordedUses(judge string) ([]string, bool) {
	if !slices.ContainsFunc(RecordedJudges(), func(j RecordedJudge) bool { return j.Name == judge }) {
		return nil, false
	}
	switch judge {
	case "schema":
		return []string{"migrations", "queries"}, true
	case "store-port", "each-engine":
		return []string{"floors"}, true
	case "crash-restart":
		return []string{"workload"}, true
	case "restore":
		return []string{"minimums"}, true
	case "design-parts":
		return []string{"design"}, true
	case "dependency-health":
		return []string{"private"}, true
	case "field-vitals":
		return []string{"days_old", "factors", "source"}, true
	case "module-lag":
		return []string{"shared"}, true
	case "separable-link":
		return []string{"forbidden"}, true
	case "reconnect":
		return []string{"longest_wait_millis"}, true
	case "request-budget":
		return []string{"request_budgets"}, true
	case "one-folder":
		return []string{"folder"}, true
	}
	return nil, true
}

// Wrote is the command that wrote the run's record, and false where the run holds none.
func (r *RecordedRun) Wrote() (RecordedCommand, bool) {
	for _, c := range r.Commands {
		if slices.ContainsFunc(c.Outputs, func(o RecordedOutput) bool { return o.Name == recordFile }) {
			return c, true
		}
	}
	return RecordedCommand{}, false
}

// Is is whether the command is those words, the tool first.
func (c RecordedCommand) Is(words []string) bool {
	return len(words) > 0 && c.Tool == words[0] && slices.Equal(c.Args, words[1:])
}

// By is whether the run was made by the command of those words. Where the run holds a record it is the command that
// wrote it, so no other command of the run stands in for that one.
func (r *RecordedRun) By(words []string) bool {
	if c, ok := r.Wrote(); ok {
		return c.Is(words)
	}
	return slices.ContainsFunc(r.Commands, func(c RecordedCommand) bool { return c.Is(words) })
}

// HoldRecorded holds one opened run to what a rule asks. A run that is not the project's own for its tree and its
// command is refused before a judge is asked, and every value taken on the run's own word is named in Own.
func HoldRecorded(run OpenedRun, ask RecordedAsk) RecordVerdict {
	if run.Err != nil || run.Run == nil {
		return only(RecordRefused, "the run could not be read")
	}
	if why := ask.unheld(run.Run); why != "" {
		return only(RecordRefused, why)
	}
	if f := stepsOf(ask.Judge); f != nil {
		return f.hold(run.Run, ask)
	}
	by, wrote := run.Run.Wrote()
	_, known := RecordedUses(ask.Judge)
	switch {
	case !known:
		return only(RecordNotChecked, "this gragas has no judge of that name; a newer gragas may have it")
	case !wrote || run.Record == nil:
		return only(RecordNotChecked, "the run holds no "+recordFile)
	case by.Exit != 0:
		return only(RecordRefused, "the command that wrote "+recordFile+" did not exit 0")
	case run.Run.failedGenerator(ask.Judge, run.Record) != "":
		return only(RecordRefused, "the command whose output "+run.Run.failedGenerator(ask.Judge, run.Record)+" names did not exit 0")
	case !ask.Example && (ask.Commit == "" || run.Record.Commit != ask.Commit):
		return only(RecordRefused, "made at another commit than HEAD")
	case ask.Judge == "selection" && !ask.Example && ask.Facts.Changed == nil:
		return only(RecordNotChecked, "git did not say what changed")
	case ask.Judge == "selection" && !ask.Example && ask.InTree == nil:
		return only(RecordNotChecked, "the files of HEAD's tree were not given")
	case ask.Judge == "selection" && !ask.Example && ask.plantedInTree(run.Record):
		return only(RecordRefused, "the planted path is a file of HEAD's tree")
	case !ask.Example && ask.otherTree(run.Record):
		return only(RecordRefused, "an item names another tree than run.json's")
	}
	if v, ended := ask.heldToDay(run.Record); ended {
		return ask.besideDay(run.Record, v)
	}
	facts := ask.Facts
	if facts.Tree = ask.Tree; ask.Example {
		facts.Tree = ""
	}
	v, judged := JudgeRecorded(ask.Judge, run.Record, facts)
	if !judged || v.Answer == RecordUnjudged {
		return only(RecordRefused, "the record was not judged")
	}
	v = ask.besideDay(run.Record, v)
	v.Own = append(v.Own, RecordPart{Why: "the tool's version", Labels: labelled("version", by.Version)})
	return v
}

// generatorItems are the items of the judge whose outputs a generator wrote.
func generatorItems(judge string) []string {
	switch judge {
	case "catalogue-regenerated":
		return []string{"regenerated"}
	case "generated-fresh":
		return []string{"generated"}
	case "surface-marks":
		return []string{"surface-written"}
	}
	return nil
}

// failedGenerator is the item that names an output of no command that exited 0,
// and empty where each one does. A generator that failed can leave the old file,
// which reads as the committed one.
func (r *RecordedRun) failedGenerator(judge string, rec *Record) string {
	for _, it := range rec.Items {
		if !slices.Contains(generatorItems(judge), it.Name) {
			continue
		}
		name := it.Values.Text("output")
		named := func(o RecordedOutput) bool { return o.Name == name }
		if !slices.ContainsFunc(r.Commands, func(c RecordedCommand) bool {
			return c.Exit == 0 && slices.ContainsFunc(c.Outputs, named)
		}) {
			return it.Name
		}
	}
	return ""
}

// unheld is why the run is not one made for ask's tree by its command, and empty where it is.
func (ask RecordedAsk) unheld(run *RecordedRun) string {
	switch {
	case ask.Example && run.Tree != "":
		return runFile + " of an example names a tree"
	case !ask.Example && run.Tree == "":
		return runFile + " names no tree"
	case !ask.Example && run.Tree != ask.Tree:
		return "made on another tree than HEAD's"
	case !ask.Example && ask.Beside == nil:
		return "nobody asked whether the work tree is HEAD's"
	case !ask.Example && *ask.Beside != 0:
		return "the work tree is not HEAD's: " + strconv.Itoa(*ask.Beside) + " changed or untracked; git status names them"
	case stepsOf(ask.Judge) == nil && !run.By(ask.Words):
		return "made by another command than the project's own"
	}
	return ""
}

// plantedInTree is whether a path a selection's second run adds is in the tree after all.
func (ask RecordedAsk) plantedInTree(r *Record) bool {
	for _, it := range r.Items {
		if it.Name != "planted" {
			continue
		}
		added := beyond(it.Values.List("changed"), ask.Facts.Changed)
		if slices.ContainsFunc(added, ask.InTree) {
			return true
		}
	}
	return false
}

// only is a verdict of one thing to say about the run as a whole.
func only(answer RecordAnswer, why string) RecordVerdict {
	return RecordVerdict{Answer: answer, Parts: []RecordPart{{Answer: answer, Why: why}}}
}

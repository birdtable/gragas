package proof

import (
	"slices"
	"strconv"
	"strings"
)

// A judge of a run's steps reads the commands of run.json and their outputs, and no record: its row says so, never the
// run. Each such judge has one sequence of commands, and a run shows it only where its commands are that sequence, one
// for one.

// runStep is one command of a sequence.
type runStep struct {
	// own is the project's command, with words after its own; else words is the whole command.
	own   bool
	words []string
	// from, when not nil, is the whole command as the system of the run has it.
	from func(runSystem) []string
	// named is one word more at the end, which the run chooses: the same one in every step of the run that has it.
	named bool
}

// runForm is what a judge of a run's steps asks of a run.
type runForm struct {
	name  string
	steps []runStep
	// fault is the step a finding stands at, by its standard output.
	fault int
	// shut is what the project's command may not hold beside the words of every sequence.
	shut  []string
	judge func(*stepBench)
}

// stepWords is the words a sequence adds to the project's command, or that change what it shows. A command that holds
// one already can't be run without it.
func stepWords() []string { return []string{"--apply", "--yes", "--confirm", "--explain"} }

func ownStep(more ...string) runStep { return runStep{own: true, words: more} }

// sevenSteps is the sequence five judges share: a dry run and two runs that write, with a listing around each.
func sevenSteps() []runStep {
	return []runStep{listed(), ownStep(), listed(), ownStep("--apply"), listed(), ownStep("--apply"), listed()}
}

// stepJudges is each judge of a run's steps, a closed list.
func stepJudges() []runForm {
	json := []string{"--json"}
	confirmed := ownStep("--apply", "--confirm")
	confirmed.named = true
	return []runForm{
		{name: "dry-run", steps: sevenSteps(), fault: 3, judge: allPassed(judgeDryRun)},
		{name: "apply-twice", steps: sevenSteps(), fault: 7, judge: allPassed(judgeApplyTwice)},
		{name: "one-folder", steps: sevenSteps(), fault: 5, judge: allPassed(judgeOneFolder)},
		{name: "one-footer", steps: sevenSteps(), fault: 2, shut: json, judge: allPassed(judgeOneFooter)},
		{name: "names-changes", steps: sevenSteps(), fault: 4, shut: json, judge: allPassed(judgeNamesChanges)},
		{name: "confirm-by-name",
			steps: []runStep{listed(), ownStep("--apply", "--yes"), listed(), confirmed, listed()},
			fault: 2, judge: judgeConfirmByName,
		},
		{name: "done-twice", steps: []runStep{ownStep("--apply"), ownStep("--apply")}, fault: 2, judge: judgeDoneTwice},
		{name: "explain-only",
			steps: []runStep{listed(), ownStep("--explain", "--apply"), listed()}, fault: 3, judge: judgeExplainOnly,
		},
		{name: "unknown-key",
			steps: []runStep{{words: []string{"cat"}, named: true}, ownStep()}, fault: 2, judge: judgeUnknownKey,
		},
		{name: "unread-config",
			steps: []runStep{kindStep(), ownStep(), kindStep(), ownStep()}, fault: 4, judge: judgeUnreadConfig,
		},
		{name: "writable-config",
			steps: []runStep{modeStep(), ownStep(), modeStep(), ownStep()}, fault: 4, judge: judgeWritableConfig,
		},
		{name: "asks-for-yes",
			steps: []runStep{ownStep("--apply"), ownStep("--apply", "--yes")}, fault: 1, judge: judgeAsksForYes,
		},
	}
}

// stepsOf is what the judge of that name asks of a run's steps, nil where it reads a record or is not there.
func stepsOf(judge string) *runForm {
	for _, j := range stepJudges() {
		if j.name == judge {
			return &j
		}
	}
	return nil
}

// RunFit is how a run stands to one row of a project's line. The values are ordered.
type RunFit int

const (
	// RunFitsNot is a run that holds no command of the row.
	RunFitsNot RunFit = iota
	// RunFitsPart is a run that holds a command of the row and is not what its judge asks for.
	RunFitsPart
	// RunFitsWhole is a run made by the row's command that holds what its judge reads: the whole sequence, or else a record.
	RunFitsWhole
)

// FitOf is how run stands to a row whose command is words and whose rule names judge.
func FitOf(judge string, run *RecordedRun, words []string, systems *RunSystems) RunFit {
	f := stepsOf(judge)
	system, _ := systems.of(run.OS)
	switch {
	case f == nil && run.By(words):
		// a run that holds no record may be the run of another rule's steps
		if _, wrote := run.Wrote(); !wrote {
			return RunFitsPart
		}
		return RunFitsWhole
	case f == nil || len(words) == 0:
		return RunFitsNot
	case StepsShut(judge, words) != "":
		if run.By(words) {
			return RunFitsPart
		}
		return RunFitsNot
	}
	if _, whole := f.sequence(run, words, system); whole {
		return RunFitsWhole
	}
	for _, c := range run.Commands {
		if slices.ContainsFunc(f.steps, func(s runStep) bool { _, is := s.is(c, words, system); return s.own && is }) {
			return RunFitsPart
		}
	}
	return RunFitsNot
}

// StepsShut is why no sequence of judge can be made of a command of those words, and empty where one can.
func StepsShut(judge string, words []string) string {
	f := stepsOf(judge)
	if f == nil {
		return ""
	}
	for _, shut := range append(stepWords(), f.shut...) {
		if slices.ContainsFunc(words, func(w string) bool { return w == shut || strings.HasPrefix(w, shut+"=") }) {
			return "the row's command holds " + shut + ", which this rule's run is made with and without"
		}
	}
	return ""
}

// is whether c is the step for a project's command of those words, and the word the run chose for it.
func (s runStep) is(c RecordedCommand, words []string, system runSystem) (string, bool) {
	want := s.words
	switch {
	case s.own:
		want = slices.Concat(words, s.words)
	case s.from != nil:
		want = s.from(system)
	}
	if !s.named {
		return "", c.Is(want)
	}
	n := len(c.Args) - 1
	if n < 0 || c.Args[n] == "" || strings.HasPrefix(c.Args[n], "-") {
		return "", false
	}
	word := c.Args[n]
	c.Args = c.Args[:n]
	return word, c.Is(want)
}

// sequence is the word the run chose, and whether the run's commands are the steps, one for one.
func (f *runForm) sequence(run *RecordedRun, words []string, system runSystem) (string, bool) {
	if len(run.Commands) != len(f.steps) {
		return "", false
	}
	chosen := ""
	for i, s := range f.steps {
		word, is := s.is(run.Commands[i], words, system)
		if !is || s.named && chosen != "" && word != chosen {
			return "", false
		}
		if s.named {
			chosen = word
		}
	}
	return chosen, true
}

// ownWords is the project's command as the run gives it in the first step that holds it, for an example with no line.
func (f *runForm) ownWords(run *RecordedRun) ([]string, bool) {
	at := slices.IndexFunc(f.steps, func(s runStep) bool { return s.own })
	if at < 0 || at >= len(run.Commands) {
		return nil, false
	}
	c, more := run.Commands[at], len(f.steps[at].words)
	if len(c.Args) < more {
		return nil, false
	}
	return append([]string{c.Tool}, c.Args[:len(c.Args)-more]...), true
}

// hold is the judge's answer over a run that is held to the project's tree already.
func (f *runForm) hold(run *RecordedRun, ask RecordedAsk) RecordVerdict {
	if why := StepsShut(ask.Judge, ask.Words); why != "" {
		return only(RecordNotChecked, why)
	}
	if ask.Facts.Systems == nil {
		return only(RecordRefused, "nobody gave the command lines of a run's steps")
	}
	system, known := ask.Facts.Systems.of(run.OS)
	if !known && slices.ContainsFunc(f.steps, func(s runStep) bool { return s.from != nil }) {
		return only(RecordNotChecked, "this gragas has no command lines for the system of the run; a newer gragas may have them")
	}
	switch FitOf(ask.Judge, run, ask.Words, ask.Facts.Systems) {
	case RunFitsNot:
		return only(RecordNotChecked, "the run holds none of the commands this rule is shown by")
	case RunFitsPart:
		return only(RecordRefused, "the run's commands are not the ones this rule is shown by, one for one and in their order")
	case RunFitsWhole:
	}
	if run.outputs == nil {
		return only(RecordNotChecked, "the run's outputs were not read")
	}
	chosen, _ := f.sequence(run, ask.Words, system)
	b := &stepBench{folder: ask.Facts.Folder, chosen: chosen, system: system, verdict: RecordVerdict{Answer: RecordNothingFound}}
	version, why := b.read(f, run)
	if why != "" {
		return only(RecordRefused, why)
	}
	f.judge(b)
	b.verdict.Own = []RecordPart{{Why: "the tool's version", Labels: labelled("version", version)}}
	if chosen != "" {
		b.verdict.Own = append(b.verdict.Own, RecordPart{Why: "the name the run chose", Labels: labelled("name", chosen)})
	}
	return b.verdict
}

// stepBench is what a judge of a run's steps works on.
type stepBench struct {
	folder, chosen string
	system         runSystem
	steps          []ranStep
	verdict        RecordVerdict
}

// ranStep is one step as it ran. Its outputs are the project's text: no part of a verdict holds a word of them.
type ranStep struct {
	exit     int64
	out, err string
}

// read takes each step's two outputs, and is the project's program's one version. A step keeps its standard output as
// <n>.out and its standard error as <n>.err, and nothing beside them but the run's record.
func (b *stepBench) read(f *runForm, run *RecordedRun) (version, why string) {
	for i, c := range run.Commands {
		n := strconv.Itoa(i + 1)
		out, err := n+".out", n+".err"
		kept := map[string]bool{}
		for _, o := range c.Outputs {
			if o.Name != out && o.Name != err && o.Name != recordFile {
				return "", "command " + n + " keeps another output than " + out + " and " + err
			}
			kept[o.Name] = true
		}
		step := ranStep{exit: c.Exit, out: string(run.outputs[out]), err: string(run.outputs[err])}
		switch {
		case !kept[out] || !kept[err]:
			return "", "command " + n + " does not keep both " + out + " and " + err
		case f.steps[i].own && max(len(step.out), len(step.err)) > maxPrinted:
			return "", "command " + n + " printed more than 1 MiB"
		case f.steps[i].own && version != "" && c.Version != version:
			return "", "the project's program is not of one version in the run"
		case f.steps[i].own:
			version = c.Version
		}
		b.steps = append(b.steps, step)
	}
	return version, ""
}

// step is the nth step, from 1.
func (b *stepBench) step(n int) ranStep { return b.steps[n-1] }

func (b *stepBench) say(answer RecordAnswer, n int, why string, count int64) {
	b.verdict.Answer = max(b.verdict.Answer, answer)
	b.verdict.Parts = append(b.verdict.Parts, RecordPart{Answer: answer, Why: "command " + strconv.Itoa(n) + " " + why, Count: count})
}

// refuse says that step n does not show what the rule is about, and is false.
func (b *stepBench) refuse(n int, why string) bool {
	b.say(RecordRefused, n, why, 0)
	return false
}

func (b *stepBench) finds(n int, why string) { b.say(RecordFinding, n, why, 0) }

// passed is whether step n exited 0, and refuses the run where it did not.
func (b *stepBench) passed(n int) bool {
	return b.step(n).exit == 0 || b.refuse(n, "did not exit 0")
}

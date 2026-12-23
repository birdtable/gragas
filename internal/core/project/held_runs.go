package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// HeldReading is the texts a held rule stands on: a change to one of them is a
// change to what holds the rule.
type HeldReading struct {
	// Entry is the text of the wired entry that runs the command.
	Entry string
	// Followed is the scripts and the task commands the command calls, in its
	// order: one step down, and no further.
	Followed []string
}

// ReadHeld reads where h is wired and runs nothing. The error says why the
// rule is not held: the command is not there, its failing would not fail the
// entry, or what it calls cannot fail.
func ReadHeld(read func(string) ([]byte, error), h model.HeldCheck) (HeldReading, error) {
	data, err := read(h.Wired.File)
	if err != nil {
		return HeldReading{}, unread(h.Wired.File, err)
	}
	texts, under, err := wiredTexts(h, data)
	if err != nil {
		return HeldReading{}, err
	}
	if kindOfWired(h.Wired.File) == wiredLefthook {
		if err := besideLefthook(read, h.Wired.File); err != nil {
			return HeldReading{}, err
		}
	}
	// of a package.json, the root's prepare alone gets this far
	if kindOfWired(h.Wired.File) == wiredPackage {
		if err := leftOut(read, data); err != nil {
			return HeldReading{}, err
		}
	}
	if why := passes(h.Command); why != "" {
		return HeldReading{}, fmt.Errorf("the command %q %s", h.Command, why)
	}
	where := h.Wired.File
	if h.Wired.Name != "" {
		where = h.Wired.Name + " in " + where
	}
	fault := fmt.Errorf("%s does not run %q", where, h.Command)
	said := false
	for _, t := range texts {
		ok, why := runs(t, h.Command)
		if ok {
			followed, err := follow(read, h)
			return HeldReading{Entry: t.text, Followed: followed}, err
		}
		if why != "" && !said {
			fault, said = fmt.Errorf("%s does not run %q so that its failing counts: %s", where, h.Command, why), true
		}
	}
	for _, c := range under {
		if strings.Contains(c.text, h.Command) {
			return HeldReading{}, fmt.Errorf("%s runs %q only under a condition (%s)", where, h.Command, c.by)
		}
	}
	return HeldReading{}, fault
}

// runs says whether text runs command so that the command's failing fails the
// text, and why not where it only names it.
func runs(t heldText, command string) (ok bool, why string) {
	if why := noShell(t.text); why != "" {
		return false, why
	}
	want, _ := shellLine(command)
	var before, found string // what stands in the way of a later line, and the first reason
	ends, last := t.ends, false
	for line := range strings.Lines(t.text) {
		line = strings.TrimRight(line, "\n")
		parts, whole := shellLine(line)
		if whole && len(parts) == 0 {
			continue
		}
		if last {
			last = false
			found = first(found, "a line comes after it, and no set -e before it ends the text where it fails")
		}
		switch why := lineRuns(parts, whole, want); {
		case why != "":
			if strings.Contains(uncommented(line, parts, whole), command) || whole && begins(parts, want) {
				found = first(found, first(before, why))
			}
		case before != "":
			found = first(found, before)
		case ends && len(parts) == 1 && !turned(parts[0].text):
			// set -e ends no shell at a command that has && after it or ! before it
			return true, ""
		default:
			last = true
		}
		var in string
		ends, in = after(parts, whole, ends)
		before = first(before, in)
	}
	return last, found
}

// noShell is why gragas reads no line of text, empty where it does.
func noShell(text string) string {
	if strings.Contains(text, "\r") {
		return "it holds a carriage return, which the shell takes for a part of a word: save it with LF line ends"
	}
	if !shellScript(text) {
		return "it is no shell script, and gragas reads no other"
	}
	return ""
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// uncommented is what of a line can run: all of it where it cannot be read.
func uncommented(line string, parts []shellPart, whole bool) string {
	if !whole {
		return line
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.text + " " + p.end + " ")
	}
	return b.String()
}

// lineRuns is why a line does not run want so that its failing fails the line,
// empty where it does.
func lineRuns(parts []shellPart, whole bool, want []shellPart) string {
	if !whole {
		return "gragas cannot read its line by itself: write the command on one line of its own"
	}
	const start = "write it at the start of a line of its own, word for word"
	if !begins(parts, want) {
		return start
	}
	for _, p := range parts[:len(want)-1] {
		if p.end != "&&" {
			return start
		}
	}
	if !joined(parts[len(want)-1:]) {
		return "what follows it on its line hides its failing: only && may"
	}
	return ""
}

// begins is whether parts start with the commands of want, however they are
// joined.
func begins(parts, want []shellPart) bool {
	return len(parts) >= len(want) && slices.EqualFunc(parts[:len(want)], want, func(p, w shellPart) bool { return p.text == w.text })
}

// joined is whether && alone joins parts, so the first that fails fails them
// all; one ; may close them.
func joined(parts []shellPart) bool {
	for i, p := range parts {
		if p.end != "&&" && p.end != "" && (p.end != ";" || i != len(parts)-1) {
			return false
		}
	}
	return true
}

// after is what a line does to the lines below it: whether a failing command
// ends the text there, and why gragas cannot say that a command there runs.
func after(parts []shellPart, whole, ends bool) (now bool, why string) {
	if !whole {
		return ends, "gragas cannot read a line before it by itself"
	}
	for i, p := range parts {
		words := shellWords(p.text)
		switch word, ok := program(words); {
		case !ok:
			return ends, "a line before it starts a command with a word gragas cannot name, so gragas cannot say that it runs"
		case word == "set":
			on, known := setLine(words[1:], ends)
			if !known || len(parts) > 1 || p.end == "&" {
				return false, "a line before it sets the shell in a way gragas does not read: write set -e on a line of its own"
			}
			ends = on
		case word == "exit" && i > 0 && parts[i-1].end == "||" && slices.Equal(words[1:], []string{"1"}):
			// the text itself fails there
		case leaves(word), word == "cd", word == "pushd":
			return ends, fmt.Sprintf("a line before it holds %s, so gragas cannot say that it runs, and where", word)
		}
	}
	return ends, ""
}

// leaves is whether a command that starts with word can end a text early, or
// run what follows it on a condition or not at all.
func leaves(word string) bool {
	switch word {
	case ".", "source", "exit", "return", "exec", "if", "case", "for", "while", "until", "select", "function", "{", "trap", "alias", "eval",
		"command", "builtin", "shopt", "setopt", "unsetopt", "enable", "time", "coproc", "noglob", "nocorrect", "-", "repeat", "foreach":
		return true
	default:
		return false
	}
}

// setLine is whether a failing command ends the shell after set with these
// words, which ended it before or did not; known is false for an option gragas
// does not know.
func setLine(words []string, before bool) (ends, known bool) {
	ends = before
	for i := 0; i < len(words); i++ {
		w := words[i]
		if len(w) < 2 || w[0] != '-' && w[0] != '+' || strings.Trim(w[1:], "euxo") != "" {
			return ends, false
		}
		if strings.Contains(w, "e") {
			ends = w[0] == '-'
		}
		if !strings.Contains(w, "o") {
			continue
		}
		i++
		if i == len(words) || !slices.Contains([]string{"errexit", "nounset", "pipefail", "xtrace"}, words[i]) {
			return ends, false
		}
		if words[i] == "errexit" {
			ends = w[0] == '-'
		}
	}
	return ends, true
}

// shellScript is false for a text whose first line names a program that is no
// shell, or a shell with an option gragas does not know.
func shellScript(text string) bool {
	line, _, _ := strings.Cut(text, "\n")
	named, ok := strings.CutPrefix(line, "#!")
	if !ok {
		return true
	}
	words := strings.Fields(named)
	if len(words) > 1 && path.Base(words[0]) == "env" {
		words = words[1:]
	}
	if len(words) == 0 || !isShell(words[0]) {
		return false
	}
	return !slices.ContainsFunc(words[1:], func(w string) bool { return w[0] != '-' || strings.Trim(w[1:], "eux") != "" })
}

// isShell is whether gragas reads the shell of this name. zsh has words of its
// own that run or skip a command, so it is none of them.
func isShell(name string) bool {
	return slices.Contains([]string{"sh", "bash", "dash", "ksh"}, toolName(name))
}

// passes is why a text of one line can pass when a command of it fails, empty
// where it cannot. It holds the command a project names, the script and the
// task command that one calls.
func passes(text string) string {
	if strings.TrimSpace(text) == "" {
		return "is empty"
	}
	if strings.Contains(strings.TrimRight(text, "\n"), "\n") {
		return "is not one line"
	}
	if strings.Contains(text, "||") {
		return "holds a ||, so it can pass where the check fails"
	}
	parts, whole := shellLine(strings.TrimRight(text, "\n"))
	if !whole {
		return "is a line gragas cannot read"
	}
	if len(parts) == 0 {
		return "is empty"
	}
	if !joined(parts) {
		return "can pass where the check fails: only && may join its commands"
	}
	runsOne := false
	for i, p := range parts {
		name, ok := program(shellWords(p.text))
		runsOne = runsOne || name != "" && !declares(name)
		if !ok {
			return "starts a command with a word gragas cannot name, so gragas cannot say what it runs"
		}
		if why := partPasses(p.text, name); why != "" {
			return why
		}
		if (i == 0 || i == len(parts)-1) && idle(name) {
			return fmt.Sprintf("starts or ends with %s, which never fails", name)
		}
	}
	if !runsOne {
		return "runs no command: it only sets a variable"
	}
	return ""
}

// partPasses is why one command of a text, which starts the program name, can
// pass when what it runs fails, empty where it cannot.
func partPasses(text, name string) string {
	switch {
	case leaves(name):
		return fmt.Sprintf("holds %s, so gragas cannot say what it runs", name)
	case strings.Contains(text, "&>"):
		return "holds &>, which sh reads as a command in the background: write >file 2>&1"
	case turned(text) && calls(name):
		return fmt.Sprintf("calls %s with ! before it, so it passes where the check fails", toolName(name))
	case declares(name) && substitutes(text):
		return fmt.Sprintf("loses behind %s the result of a command in $( ): write that command by itself", name)
	case callsInside(text):
		return "calls a script or a task in $( ), where its failing is lost: call it by itself"
	default:
		return ""
	}
}

// declares is whether a word of the shell only sets variables, and passes
// whatever the command that gives them their value does.
func declares(name string) bool {
	return slices.Contains([]string{"export", "readonly", "declare", "typeset", "local"}, name)
}

// calledPasses is passes for a script or a task command that another command
// calls. A ! is refused there: the project can write the check so that it
// fails by itself.
func calledPasses(text string) string {
	if why := passes(text); why != "" {
		return why
	}
	parts, _ := shellLine(strings.TrimRight(text, "\n"))
	if slices.ContainsFunc(parts, func(p shellPart) bool { return turned(p.text) }) {
		return "turns a result round with !: write the check so that it fails by itself"
	}
	return ""
}

func idle(name string) bool { return slices.Contains([]string{"true", ":", "echo"}, toolName(name)) }

// tasksCalled are the commands of the tasks args name, the default one where
// they name none, in the Taskfile a call from dir reads.
func tasksCalled(read func(string) ([]byte, error), h model.HeldCheck, dir string, args []string) ([]string, error) {
	var names []string
	for _, a := range args {
		a = unquoted(a)
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "-") {
			return nil, fmt.Errorf("%q calls task with %s, and gragas reads no option of task", h.Command, a)
		}
		if !isAssignment(a) {
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		names = []string{"default"}
	}
	// task's own names, in its order
	file, data, err := calledFile(read, dir, "Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
		"Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, notInFolder(h, "Taskfile", dir)
	}
	if err != nil {
		return nil, unread(file, err)
	}
	top, err := mapping(file, data)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range names {
		texts, err := taskFails(top, file, name)
		if err != nil {
			return nil, err
		}
		out = append(out, texts...)
	}
	return out, nil
}

func noTask(file, name string) error {
	return fmt.Errorf("%s has no task %s: gragas reads no included Taskfile and no alias", file, name)
}

// taskFails is the commands of the task name, one of which at least can fail.
func taskFails(top *ordered.Map, file, name string) ([]string, error) {
	entry, ok := sub(top, "tasks").Get(name)
	if !ok {
		return nil, noTask(file, name)
	}
	if by := taskCondition(entry); by != "" {
		return nil, fmt.Errorf("the task %s in %s runs only under a condition (%s)", name, file, by)
	}
	texts := taskTexts(entry)
	fails := false
	for i, text := range texts {
		if parts, whole := shellLine(text); whole && len(parts) == 1 && parts[0].end == "" {
			if name, ok := program(shellWords(parts[0].text)); ok && (name == "" || idle(name) || declares(name)) && !callsInside(text) {
				continue
			}
		}
		if why := calledPasses(text); why != "" {
			// its number and not its text, which may hold what no report should
			return nil, fmt.Errorf("command %d of the task %s in %s, calls of other tasks not counted, %s", i+1, name, file, why)
		}
		fails = true
	}
	if !fails {
		return nil, fmt.Errorf("the task %s in %s runs no command of its own that can fail, and gragas does not read a call of another task", name, file)
	}
	return texts, nil
}

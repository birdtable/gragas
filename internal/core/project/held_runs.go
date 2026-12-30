package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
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
func (ws Words) ReadHeld(read func(string) ([]byte, error), h model.HeldCheck) (HeldReading, error) {
	if ws.Missing() != "" {
		return HeldReading{}, errors.New(ws.notJudged())
	}
	data, err := read(h.Wired.File)
	if err != nil {
		return HeldReading{}, unread(h.Wired.File, err)
	}
	texts, under, err := ws.wiredTexts(h, data)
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
	t.text = plugin.SameQuotes(t.text, command)
	// the line reader reads no $( ), so each one the command itself writes is
	// one word, in the command and in the text
	for i, s := range substitution.FindAllString(command, -1) {
		word := "gragas-substituted-" + strconv.Itoa(i)
		command, t.text = strings.ReplaceAll(command, s, word), strings.ReplaceAll(t.text, s, word)
	}
	want, _ := shellLine(command)
	if len(want) == 0 {
		return false, ""
	}
	var before, found string // what stands in the way of a later line, and the first reason
	ends, last := t.ends, false
	for line := range strings.Lines(t.text) {
		line = strings.TrimRight(line, "\n")
		parts, whole := readLine(line, t.goPath)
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
		before = first(before, first(in, namedPath(line, t.goPath)))
	}
	return last, found
}

// substitution is a $( ) with no quote, variable or other command in it.
var substitution = regexp.MustCompile("\\$\\([^()\"'$`]*\\)")

// goPath is the usual lines of a Go project that add the folder of its programs
// to PATH, the folder init's own GITHUB_PATH line names, where reads is set,
// and none else.
func (ws Words) goPath(reads bool) []string {
	if reads {
		return ws.GoPathLines
	}
	return nil
}

// readLine is shellLine, with such a line read as a command that does nothing
// where as says so.
func readLine(line string, as []string) ([]shellPart, bool) {
	if slices.Contains(as, strings.TrimSpace(line)) {
		line = "true"
	}
	return shellLine(line)
}

// setsPath is whether a command of these words sets the shell's own PATH, which
// changes what every name after it runs: an export or its kin, or a command of
// assignments alone. An assignment before a command's name is that command's.
func setsPath(words []string) bool {
	path := func(w string) bool {
		w = unquoted(w)
		return strings.HasPrefix(w, "PATH=") || strings.HasPrefix(w, "PATH+=")
	}
	if len(words) == 0 || !slices.Contains([]string{"export", "declare", "typeset", "readonly"}, words[0]) {
		if slices.ContainsFunc(words, func(w string) bool { return !isAssignment(w) }) {
			return false
		}
	}
	return slices.ContainsFunc(words, path)
}

// pathName is PATH as a whole word.
var pathName = regexp.MustCompile(`\bPATH\b`)

// namedPath is why a line that names PATH keeps a later command from counting:
// a shell has more ways to set it than gragas reads. Where as, the usual line
// of a Go project is not one.
func namedPath(line string, as []string) string {
	line = strings.TrimSpace(line)
	if slices.Contains(as, line) || !pathName.MatchString(unquoted(line)) {
		return ""
	}
	return "a line before it names PATH (" + line + "), and gragas reads that as one that sets PATH: put the command in a step of its own, or before that line"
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
// joined, each word for word (addsToCheck has the one exception).
func begins(parts, want []shellPart) bool {
	return len(parts) >= len(want) && slices.EqualFunc(parts[:len(want)], want, func(p, w shellPart) bool {
		rest, isIt := strings.CutPrefix(p.text, w.text)
		return isIt && (rest == "" || addsToCheck(w.text, rest))
	})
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
		case setsPath(rawWords(p.text)), word == "hash":
			return ends, "a line before it sets PATH, which can change what a name runs: put the command in a step of its own, or before that line"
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

// setOptions and setLetters are the options of a shell, by name and by
// letter, that never hide a command's failure.
func setOptions() []string { return []string{"errexit", "nounset", "pipefail", "xtrace"} }

const setLetters = "eux"

// setLine is whether a failing command ends the shell after set with these
// words, which ended it before or did not; known is false for an option gragas
// does not know.
func setLine(words []string, before bool) (ends, known bool) {
	ends = before
	for i := 0; i < len(words); i++ {
		w := words[i]
		if len(w) < 2 || w[0] != '-' && w[0] != '+' || strings.Trim(w[1:], setLetters+"o") != "" {
			return ends, false
		}
		if strings.Contains(w, "e") {
			ends = w[0] == '-'
		}
		if !strings.Contains(w, "o") {
			continue
		}
		i++
		if i == len(words) || !slices.Contains(setOptions(), words[i]) {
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

// shebangEnds is whether the first line names a shell with -e, which ends the
// script at its first failing command. It counts only where the file is started
// by itself, as a git hook is: a shell that is handed the text reads that line
// as a comment. runs refuses a text of another interpreter before it counts.
func shebangEnds(text string) bool {
	line, _, _ := strings.Cut(text, "\n")
	named, ok := strings.CutPrefix(line, "#!")
	return ok && slices.ContainsFunc(strings.Fields(named), func(w string) bool {
		return strings.HasPrefix(w, "-") && strings.Contains(w, "e")
	})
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
	top, err := mapping(file, data, ordered.ParseTaskfile)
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
	if !plainSet(top) || !plainSets(entry) {
		return nil, fmt.Errorf("the task %s in %s runs under a set, at the top of the file, on the task or on a command, that is no list of %s and %s alone, so a failure may not count", name, file, strings.Join(strings.Split(setLetters, ""), ", "), strings.Join(setOptions(), ", "))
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

// plainSets is whether the task v and each cmd of it write no set but a plain
// one.
func plainSets(v any) bool {
	switch t := v.(type) {
	case []any:
		return !slices.ContainsFunc(t, func(c any) bool { return !plainSets(c) })
	case *ordered.Map:
		return plainSet(t) && plainSets(t.Val("cmd")) && plainSets(t.Val("cmds"))
	}
	return true
}

// plainSet is whether m writes no set, or a list of options that never hide a
// failure.
func plainSet(m *ordered.Map) bool {
	v, ok := m.Get("set")
	if !ok {
		return true
	}
	list, ok := v.([]any)
	return ok && !slices.ContainsFunc(list, func(o any) bool {
		name, ok := o.(string)
		return !ok || !slices.Contains(setOptions(), name) && (len(name) != 1 || !strings.Contains(setLetters, name))
	})
}

// NamesTool is whether text holds name as whole words.
func NamesTool(text, name string) bool {
	words := strings.ReplaceAll(regexp.QuoteMeta(name), " ", `[ \t]+`)
	return regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])` + words + `(?:$|[^A-Za-z0-9_-])`).MatchString(text)
}

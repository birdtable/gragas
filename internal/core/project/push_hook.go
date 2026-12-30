package project

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

const prePush = "pre-push"

// PushCommand is one command a project's pre-push hook runs, as the hook
// writes it.
type PushCommand struct {
	Text string
	// Why is why no job is asked for it, empty where one can be.
	Why string
	// Place is where the hook holds it, for a caller that does not show Text.
	Place string
}

// PushHook is what a project's pre-push hook runs.
type PushHook struct {
	// Commands are its commands in the order of the hook, one written twice
	// once for each reason.
	Commands []PushCommand
	// Unread is the first reason gragas cannot say all it runs, empty where it
	// can.
	Unread string
	// Line is the line Unread quotes, whole and as it stands, empty where it
	// quotes none.
	Line string

	counted int // the commands of the file in hand so far
}

// ReadPushHook reads the commands of the pre-push hook at a repository's root:
// of its lefthook file, and of the script in .husky or .githooks. It runs
// nothing, and what a command itself calls is not read.
func ReadPushHook(read func(file string) ([]byte, error)) PushHook {
	var out PushHook
	found := false
	for _, file := range append(lefthookFiles(), ".husky/"+prePush, ".githooks/"+prePush) {
		data, err := read(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		found = true
		if err != nil {
			err = unread(file, err)
		} else {
			err = out.entry(read, file, data)
		}
		if err != nil {
			out.Unread = first(out.Unread, err.Error())
		}
	}
	switch {
	case !found:
		out.Unread = "there is no lefthook file and no pre-push script in .husky or .githooks at the root, and gragas reads no other hook"
	case len(out.Commands) == 0:
		out.Unread = first(out.Unread, "the pre-push hook holds no command gragas can read")
	}
	return out
}

// entry gathers the commands of one hook file. The error says why it is not
// read.
func (h *PushHook) entry(read func(string) ([]byte, error), file string, data []byte) error {
	w := model.HeldWired{File: file}
	h.counted = 0
	if kindOfWired(file) == wiredLefthook {
		if _, err := mapping(file, data, ordered.ParseAliased); err != nil {
			// the parser's own words can quote the file
			return fmt.Errorf("%s cannot be read as a mapping", file)
		}
	}
	if kindOfWired(file) != wiredHook {
		w.Name = prePush
		if err := besideLefthook(read, file); err != nil {
			return err
		}
	}
	r, err := entryTexts(w, data)
	if err != nil {
		return err
	}
	for _, text := range r.texts {
		h.text(file, text, "")
	}
	for _, c := range r.under {
		why := ""
		if c.moved {
			why = "lefthook runs it in another folder (root)"
		}
		h.text(file, c.text, why)
	}
	if r.scripts {
		return fmt.Errorf("%s runs script files at %s, which gragas does not follow", file, prePush)
	}
	return nil
}

// text gathers the commands of one run text of file. before is what already
// stands in the way of saying where they run. It stops at a line that is not
// whole by itself, since what follows may be a part of it.
func (h *PushHook) text(file, text, before string) {
	if why := noShell(text); why != "" {
		h.Unread = first(h.Unread, file+" is not read: "+why)
		return
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		parts, whole := shellLine(line)
		if whole && len(parts) == 0 {
			continue
		}
		if !whole || opens(parts) {
			if h.Unread == "" {
				h.Unread, h.Line = fmt.Sprintf("%s is read only up to its line %.60q", file, line), line
			}
			return
		}
		for _, command := range lineCommands(parts) {
			h.add(file, command, before)
		}
		_, in := after(parts, whole, true)
		before = first(before, in)
	}
}

// add takes one command of file, once for each reason. why is what already
// stands in the way of saying where it runs.
func (h *PushHook) add(file, command, why string) {
	if fault := passes(command); why == "" && fault != "" {
		why = "it " + fault
	}
	h.counted++
	if !slices.ContainsFunc(h.Commands, func(c PushCommand) bool { return c.Text == command && c.Why == why }) {
		h.Commands = append(h.Commands, PushCommand{command, why, fmt.Sprintf("command %d of %s", h.counted, file)})
	}
}

// opens is whether a command of parts starts a form of the shell that later
// lines are a part of.
func opens(parts []shellPart) bool {
	return slices.ContainsFunc(parts, func(p shellPart) bool {
		name, _ := program(shellWords(p.text))
		return slices.Contains([]string{"if", "case", "for", "while", "until", "select", "function", "{", "repeat", "foreach"}, name)
	})
}

// lineCommands are the commands of a line that can check something: each by
// itself where && alone joins them, else the line as one. What only prints,
// moves, ends the text or sets the shell is none.
func lineCommands(parts []shellPart) []string {
	if n := len(parts); n == 2 && parts[0].end == "||" && parts[1] == (shellPart{text: "exit 1"}) {
		// the command by itself fails the text as well
		parts = []shellPart{{text: parts[0].text}}
	}
	var out []string
	apart := joined(parts)
	for _, p := range parts {
		name, ok := program(shellWords(p.text))
		switch {
		case name == "cd", name == "pushd", name == "exit", name == "return":
			apart = false
		case ok && (name == "" || name == "set" || declares(name) || idle(name)):
		default:
			out = append(out, p.text)
		}
	}
	if len(out) == 0 || apart {
		return out
	}
	return []string{strings.TrimSpace(uncommented("", parts, true))}
}

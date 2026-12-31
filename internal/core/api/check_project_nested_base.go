package coreapi

import (
	"context"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// landThePin is the way to a nested project of a pin the change adds.
const landThePin = "land the pin alone on the base branch first, and it is a project of its own"

// nestedSinceBase is n without the projects whose pin the change adds: a file
// of the change takes no folder out of the check. Where there is no merge base
// to ask, n stays as it is and says why (Unasked). A merge base that fails to be
// read is an error, which leaves the run not ready.
func nestedSinceBase(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, n project.Nested) (project.Nested, error) {
	if len(n.Projects)+len(n.Packages)+len(n.Refused) == 0 {
		return n, nil
	}
	h, base, why, failed := askBase(ctx, l, ask)
	switch {
	case failed != nil:
		return n, pinNotAsked(p, ask, failed)
	case why != "":
		n.Unasked = why
		return n, nil
	}
	out, err := n.Since(p.FileNames, l, func(pin string) ([]byte, error) { return h.Blob(ctx, l.Root, base, pin) })
	if err != nil {
		return n, pinNotAsked(p, ask, err)
	}
	return out, nil
}

// pinNotAsked is err, a merge base that failed to be read, as a project that is
// not ready, with no listed name in it.
func pinNotAsked(p port.Ports, ask ProjectAsk, err error) error {
	return maskedRefusal(p.Owned, ask.NamesFile, &project.NotReady{
		Why: "whether the pin of a nested project is new since the merge base could not be read: " + err.Error(), Err: err})
}

// answeredHere is why this project's pin answers for a path below the folders
// of n, none of which is a project of its own: the last whose pin is new since
// the merge base, and the last whose pin makes no project. It is "" where no
// folder holds a pin. mask hides the listed names, before a path is escaped.
func answeredHere(n project.Nested, mask func(string) string) string {
	var why []string
	if len(n.New) > 0 {
		why = append(why, mask(copyPath(n.New[len(n.New)-1]))+": its pin is new since the merge base, so this project's pin answers: "+landThePin)
	}
	if len(n.Refused) > 0 {
		last := n.Refused[len(n.Refused)-1]
		last.Mask(mask) // its words, before the escape
		why = append(why, mask(copyPath(last.Path))+": "+last.Msg+"; it is no project of its own, so this project's pin answers")
	}
	return strings.Join(why, "; ")
}

// nestedTitle is the section of an init's plan on the nested projects.
const nestedTitle = "Folders with a pin of their own"

// initNested is what init says of the nested projects it left out: it asks no
// merge base whether their pins are new, as check does. Then each folder whose
// pin makes no project, with why. None where no folder holds a pin.
func initNested(n project.Nested) []project.Said {
	var out []project.Said
	if len(n.Projects) > 0 {
		out = append(out, func(say func(string) string) string {
			return "whether the pin of " + say(strings.Join(n.Projects, ", ")) + " is new since the merge base was not checked: init asks no merge base and takes such a folder as a project of its own. gragas check asks one, and checks the folder here where its pin is new"
		})
	}
	for _, r := range n.Refused {
		out = append(out, func(say func(string) string) string {
			r.Mask(say) // its words, before the escape
			return say(copyPath(r.Path)) + ": " + r.Msg + "; it is no project of its own, so this project reads it as one of its folders"
		})
	}
	return out
}

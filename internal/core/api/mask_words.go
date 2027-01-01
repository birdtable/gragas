package coreapi

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// MaskWords is the run's list as it hides names in the sentences a run ends
// on, read as MaskRefusal reads it. With no list a text comes back as it is. It
// takes no login out: a plan goes through it, and a person approves a plan's
// lines as they are run. What a run says of itself goes through MaskEnding.
func MaskWords(owned port.Owned, namesFile string) (func(string) string, error) {
	names, _, unread := readBookNames(owned, namesFile)
	if unread != nil {
		return nil, unread
	}
	return names.Mask, nil
}

// wordUnread stands for a word a message would name where the list that would
// hide its names cannot be read.
const wordUnread = "(not shown: the names list cannot be read)"

// SayBeforeCut is MaskEnding for a word a message cuts to a length: it is laid
// on the whole word before the cut, so a login and a listed name of several
// words are found whole. The word can be the log of a run, so its logins are
// hidden line by line (linesNoLogin). The list is read once, at the first word
// said, and where it cannot be read every word is hidden. The answer goes into
// the text of a message alone.
func SayBeforeCut(owned port.Owned, namesFile string) func(string) string {
	read := sync.OnceValue(func() func(string) string {
		mask, err := MaskWords(owned, namesFile)
		if err != nil {
			return func(string) string { return wordUnread }
		}
		return func(word string) string { return mask(linesNoLogin(word)) }
	})
	return func(word string) string { return read()(word) }
}

// MaskEnding is MaskWords for what a run says of itself: how it ended and why.
// Each login in it is hidden first (sayNoLogin), with a list and with none, since
// a name hidden inside one would leave the rest of it.
func MaskEnding(owned port.Owned, namesFile string) (func(string) string, error) {
	mask, err := MaskWords(owned, namesFile)
	if err != nil {
		return nil, err
	}
	return func(text string) string { return mask(sayNoLogin(text)) }, nil
}

// MaskSentences is MaskEnding for the sentences a run ends on, which quote words
// of others that are already in them: each word is said apart, so the sentence
// around a listed name stands.
func MaskSentences(owned port.Owned, namesFile string) (func(string) string, error) {
	mask, err := MaskWords(owned, namesFile)
	if err != nil {
		return nil, err
	}
	return func(text string) string { return saidSentence(sayNoLogin(text), mask) }, nil
}

// planWords is MaskWords for a command that makes a plan: a list that cannot be
// read, for whatever reason, ends the command not ready before there is one.
func planWords(owned port.Owned, namesFile string) (func(string) string, error) {
	mask, err := MaskWords(owned, namesFile)
	return mask, unreadNotReady(err)
}

// unreadNotReady is err, not ready where it is a names list whose read failed:
// readBookNames says so of a list that is refused or holds a bad line alone.
// Every other error is as it is.
func unreadNotReady(err error) error {
	if _, unread := errors.AsType[*namesUnread](err); !unread || errors.Is(err, ErrNotReady) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrNotReady, err)
}

// inBothForms are a plan's sections as they are, which its digest names, and
// beside each the one a screen shows, made by the same steps with each word
// through mask. sections decides nothing by what say answers.
func inBothForms(mask func(string) string, sections func(say func(string) string) []model.Section) []model.Section {
	held, shown := sections(asIs), sections(mask)
	for i := range held {
		held[i].Shown = &model.Section{Title: shown[i].Title, Lines: shown[i].Lines}
	}
	return held
}

// ofFile is a line on the file at name, whose path is said part by part.
func ofFile(before, name, after string) project.Said {
	return func(say func(string) string) string { return before + saidBy("/", name, say) + after }
}

// byWords are sentences ready made, each said word by word.
func byWords(lines []string) []project.Said {
	out := make([]project.Said, len(lines))
	for i, line := range lines {
		out[i] = func(say func(string) string) string { return saidSentence(line, say) }
	}
	return out
}

// UnusedNames is why a names list that is set hides nothing, "" where it hides
// or none is set: it is not there, or holds no name. A list that cannot be read
// is MaskWords's error.
func UnusedNames(owned port.Owned, namesFile string) string {
	_, notice, err := readBookNames(owned, namesFile)
	if err != nil {
		return ""
	}
	return notice
}

// UnsureNames is the warning of each line of the names list that holds a tab,
// or a space or sign that does not show, by its number and with nothing of the
// line. A list that cannot be read is MaskWords's error.
func UnsureNames(owned port.Owned, namesFile string) []string {
	names, _, err := readBookNames(owned, namesFile)
	if err != nil {
		return nil
	}
	return names.Unsure()
}

// Unshown stands for a line of standard error where the list that would hide
// its names cannot be read; it names the setting and never its value.
const Unshown = "not shown: the names list of GRAGAS_NAMES_FILE cannot be read"

// ErrHiddenName and ErrUnshown are why a restore gives no line: a path holds a
// listed name, and a line with <name> in it names no file; or the list cannot
// be read. Neither names a word or a path.
var (
	ErrHiddenName = errors.New("a path holds a listed name, so its lines are not shown; they come whole when the command runs without that list")
	ErrUnshown    = errors.New(Unshown)
)

// ShownRestore is nil where every line and path of got may be given as it is.
func ShownRestore(owned port.Owned, namesFile string, got model.Restoration) error {
	mask, err := MaskWords(owned, namesFile)
	if err != nil {
		return ErrUnshown
	}
	words := slices.Clone(got.Lines)
	for _, f := range got.Files {
		words = append(words, f.Path, f.From)
	}
	for _, w := range words {
		if mask(w) != w {
			return ErrHiddenName
		}
	}
	return nil
}

// HideLines is lines for standard error with each login and each listed name
// hidden (MaskEnding), or the one line Unshown where the list cannot be read.
func HideLines(owned port.Owned, namesFile string, lines []string) []string {
	mask, err := MaskEnding(owned, namesFile)
	if err != nil {
		return []string{Unshown}
	}
	out := slices.Clone(lines)
	for i, line := range out {
		out[i] = mask(line)
	}
	return out
}

// eachSaid is each of lines as say lets it be said.
func eachSaid(lines []project.Said, say func(string) string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = line(say)
	}
	return out
}

// heldWiring is said in place of a line to add that the names mask would change.
const heldWiring = "(not given: it holds a listed name, and comes whole when the command runs without that list)"

// shownWiring is a line to add as it may be given: the line itself, or, where
// the mask would change it, the words that say why it is not.
func shownWiring(mask func(string) string, line string) string {
	if mask(line) != line {
		return heldWiring
	}
	return line
}

// heldLogin is said in place of a line to add that holds a login: no run gives it.
// It says may: what reads as a login can be none, such as npm:name@latest.
const heldLogin = "(not given: it may hold a login; the line as it is stands in the manifest of its tool's plugin)"

// whyNotGiven is why text, a line to add or a file made of such lines, is not given,
// "" where it may be given as it is: a login in it, with a names list and with
// none, or a word mask would change. A part of it hidden would be pasted broken.
func whyNotGiven(mask func(string) string, text string) string {
	switch {
	case linesNoLogin(text) != text:
		return heldLogin
	case mask(text) != text:
		return heldWiring
	}
	return ""
}

// SaidWiring is w as it may be said under mask, which says its lines too
// (MaskWords): one read of the list holds a line back and hides the names in the
// rest. A line with a login is held back, and each other word loses its login.
func SaidWiring(mask func(string) string, w model.ProjectWiring) model.ProjectWiring {
	say := func(text string) string { return mask(linesNoLogin(text)) }
	w.Lines = slices.Clone(w.Lines)
	// why a line of each file is held back: no such file is given whole
	held := map[string]string{}
	for i, l := range w.Lines {
		if why := whyNotGiven(mask, l.Text); why != "" && held[l.Place.File] != heldLogin {
			held[l.Place.File] = why
		}
		w.Lines[i] = wiringLineSaid(mask, l)
	}
	// a file is made of the lines as they are said; one that a line was held back from would be saved broken
	w.Files = slices.Clone(w.Files)
	for i := range w.Files {
		f := &w.Files[i]
		if why := firstSaid(whyNotGiven(mask, f.File), firstSaid(whyNotGiven(mask, f.Text), held[f.File])); why != "" {
			f.File, f.Text, f.Unknown = say(f.File), "", why
		}
		f.Unknown = say(f.Unknown)
	}
	w.From, w.Spoiled = say(w.From), say(w.Spoiled)
	w.NoHook = slices.Clone(w.NoHook)
	for i := range w.NoHook {
		w.NoHook[i].Tool, w.NoHook[i].Why = say(w.NoHook[i].Tool), say(w.NoHook[i].Why)
	}
	for _, words := range []*[]string{&w.Without, &w.FromRules, &w.Proposed, &w.Unjudged, &w.NoPackageLine} {
		*words = slices.Clone(*words)
		for i := range *words {
			(*words)[i] = say((*words)[i])
		}
	}
	w.Remove = slices.Clone(w.Remove)
	for i := range w.Remove {
		w.Remove[i].File, w.Remove[i].Command = say(w.Remove[i].File), say(w.Remove[i].Command)
	}
	w.Plain = slices.Clone(w.Plain)
	for i := range w.Plain {
		w.Plain[i].File = say(w.Plain[i].File)
	}
	return w
}

// wiringLineSaid is l with every word of it said through mask and without a login,
// those of the line it takes the place of too.
func wiringLineSaid(mask func(string) string, l model.WiringLine) model.WiringLine {
	say := func(text string) string { return mask(linesNoLogin(text)) }
	l.Text = firstSaid(whyNotGiven(mask, l.Text), l.Text)
	// a file's name and a place in it are the project's and the plugin's words
	if why := firstSaid(whyNotGiven(mask, l.Place.File), whyNotGiven(mask, l.Place.At)); why != "" {
		l.Place.File, l.Place.At, l.Place.Unknown = "", "", why
	}
	l.Place.Unknown, l.Where, l.Tool = say(l.Place.Unknown), say(l.Where), say(l.Tool)
	if l.Was != nil {
		was := wiringLineSaid(mask, *l.Was)
		l.Was = &was
	}
	return l
}

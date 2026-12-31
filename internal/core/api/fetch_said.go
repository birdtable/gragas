package coreapi

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// fetchSaid is err as a rulebook's fetch and the read of a withdrawn list say
// it: each login hidden and each name of the list at namesFile. A list that
// cannot be read is the error instead, so nothing is said unmasked.
func fetchSaid(owned port.Owned, namesFile string, err error) error {
	if err == nil {
		return nil
	}
	names, _, unread := readBookNames(owned, namesFile)
	if unread != nil {
		return unread
	}
	return saidBeneath(saidAgain(err, func(text string) (string, bool) {
		out, hid := hideLogins(text)
		if names == nil {
			return out, hid
		}
		return names.Mask(out), true
	}), memberSay(names))
}

// saidBeneath is err with a refusal that AsRefusal finds in it made again in the
// words say gives: a command reads such a refusal from under
// the masked error and prints its words. A refusal already masked comes out
// the same.
func saidBeneath(err error, say func(string) string) error {
	ref, ok := AsRefusal(err)
	if !ok {
		return saidStepped(err, say)
	}
	out := &saidRefusal{err: err, word: ref.Word(), observed: say(ref.Observed()), steps: ref.Steps()}
	changed := out.observed != ref.Observed()
	for i, step := range out.steps {
		out.steps[i] = say(step)
		changed = changed || out.steps[i] != step
	}
	if !changed {
		return err
	}
	return out
}

// saidStepped is err with the lines to type that model.StepsOf takes from it,
// masked, when it is no refusal: everything else of it is kept.
func saidStepped(err error, say func(string) string) error {
	steps := model.StepsOf(err)
	out, changed := &saidSteps{error: err, steps: slices.Clone(steps)}, false
	for i, step := range steps {
		out.steps[i] = say(step)
		changed = changed || out.steps[i] != step
	}
	if !changed {
		return err
	}
	return out
}

// saidSteps is an error over its own lines to type, in the words they may be
// said in.
type saidSteps struct {
	error
	steps []string
}

func (e *saidSteps) Unwrap() error   { return e.error }
func (e *saidSteps) Steps() []string { return slices.Clone(e.steps) }

// saidRefusal is a refusal in the words it may be said in, over the error that
// held it, where errors.Is still looks.
type saidRefusal struct {
	err      error
	word     model.Word
	observed string
	steps    []string
}

func (e *saidRefusal) Error() string    { return e.err.Error() }
func (e *saidRefusal) Unwrap() error    { return e.err }
func (e *saidRefusal) Word() model.Word { return e.word }
func (e *saidRefusal) Observed() string { return e.observed }
func (e *saidRefusal) Hint() string     { return strings.Join(e.steps, "\n") }
func (e *saidRefusal) Steps() []string  { return slices.Clone(e.steps) }

// notCheckedSaid is the note that the withdrawn list was not checked, and
// why, as fetchSaid says it: the reason may say the pin's source.
func notCheckedSaid(owned port.Owned, namesFile, why string) string {
	return fetchSaid(owned, namesFile, errors.New(project.NotCheckedWithdrawn+": "+why)).Error()
}

// fetchShown is a fetch's answer as it is said, beside its error: a copy, in
// which each login is hidden as an error's is and each name of the list at
// namesFile. It is made last, so what was fetched and kept
// is by the pin's own words. NotChecked is masked where it is made. A list
// that cannot be read is the error instead.
func fetchShown(owned port.Owned, namesFile string, f model.Fetch, err error) (model.Fetch, error) {
	names, _, unread := readBookNames(owned, namesFile)
	if unread != nil {
		return model.Fetch{}, unread
	}
	shown := func(member *string) { *member = memberSaid(names, *member) }
	for _, member := range []*string{&f.Pin, &f.Rulebook, &f.Version, &f.Source, &f.Why} {
		shown(member)
	}
	if f.Withdrawn != nil {
		list := *f.Withdrawn
		if list.Release != nil {
			release := *list.Release
			shown(&release.Reason)
			list.Release = &release
		}
		if list.Archived != nil {
			archive := *list.Archived
			shown(&archive.Successor)
			list.Archived = &archive
		}
		f.Withdrawn = &list
	}
	f.Further = slices.Clone(f.Further)
	for i := range f.Further {
		next, unshown := fetchShown(owned, namesFile, f.Further[i], nil)
		if unshown != nil {
			return model.Fetch{}, unshown
		}
		f.Further[i] = next
	}
	return f, err
}

// memberSaid is one member of an answer as it is said.
func memberSaid(names *format.Names, member string) string {
	out, _ := hideLogins(member)
	return names.Mask(out)
}

// memberSay is memberSaid under names, as a finding's words are given to it.
func memberSay(names *format.Names) func(string) string {
	return func(text string) string { return memberSaid(names, text) }
}

// wholeSaid is v, a value a file holds, as a finding writes it out: a list or a
// mapping whose words together tell a login is not shown, and else each of its
// words is as say gives it.
func wholeSaid(v any, say func(string) string) any {
	switch v.(type) {
	case []any, *ordered.Map, map[string]any:
		if apart := wordsOf(v, " : "); wordsTellLogin(apart) || wordsTellLogin(wordsOf(v, ":")) ||
			slices.ContainsFunc(splitAt(apart, wordGaps), endsAtHost) {
			return loginNotShown
		}
	}
	return project.MaskedWhole(v, say)
}

// wordsTellLogin is whether text, the words of a list or a mapping, tells a
// login. A pattern may hold a ?, a # or an @ and is no address, so
// model.SecretFault is not asked of the whole: say judges each word by itself.
func wordsTellLogin(text string) bool {
	return tellsLogin(text) || slices.ContainsFunc(splitAt(text, wordGaps), saysLogin)
}

// endsAtHost is whether word has an @ past its first letter with a host after
// it: the end of a login whose password has a space in it. A bracket opens an
// address where a digit of one or a colon follows, as it does not in @[^/.
func endsAtHost(word string) bool {
	return word != "" && slices.ContainsFunc(strings.Split(word[1:], "@")[1:], func(host string) bool {
		inner, bracket := strings.CutPrefix(host, "[")
		return namesHost(host) && (!bracket || strings.IndexAny(inner, "0123456789abcdefABCDEF:") == 0)
	})
}

// wordsOf is each word of v, a value a file holds, for a judge of the whole to
// read, with joint between a key and its value: where the two are one word they
// may tell a login together, and apart each may tell one alone. The keys of a
// plain mapping are in sorted order.
func wordsOf(v any, joint string) string {
	var words []string
	pair := func(k string, v any) { words = append(words, k+joint+wordsOf(v, joint)) }
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			words = append(words, wordsOf(e, joint))
		}
	case *ordered.Map:
		for _, k := range t.Keys() {
			pair(k, t.Val(k))
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			pair(k, t[k])
		}
	default:
		return fmt.Sprint(v)
	}
	return strings.Join(words, " ")
}

// refusedSaid is a new refusal of e's cause in the words say gives: each word
// e names is said before it is cut or quoted, where e can be said again so.
// Its sentence then gets the logins step alone, so its own words stand where
// say answers the same for any text; the run's end lays the list on it.
func refusedSaid(e *release.Refused, say func(string) (string, bool)) *release.Refused {
	word := func(text string) string {
		out, _ := say(text)
		return out
	}
	msg, whole := e.Masked(word)
	if whole {
		msg, _ = loginsSaid(msg)
	} else {
		msg = word(e.Msg)
	}
	return &release.Refused{Cause: e.Cause, Msg: msg, NotBuilt: e.NotBuilt, Given: e.Given}
}

// loginsSaid is refusedSaid's say where no names list is set.
func loginsSaid(text string) (string, bool) {
	said := memberSaid(nil, text)
	return said, said != text
}

// saidAgain is err in the words say gives. A typed refusal is made again in
// them: its reader takes its own words from under any wrapper.
func saidAgain(err error, say func(string) (string, bool)) error {
	if err == nil {
		return nil
	}
	word := func(text string) string {
		out, _ := say(text)
		return out
	}
	if e, ok := errors.AsType[*baseRefused](err); ok {
		return &baseRefused{msg: word(e.msg), hint: word(e.hint)}
	}
	if e, ok := errors.AsType[withdrawnRefused](err); ok {
		return withdrawnRefused{refusedSaid(e.Refused, say)}
	}
	if e, ok := errors.AsType[*ParentError](err); ok {
		out := *e
		out.Msg, out.Why, out.Err = word(e.Msg), word(e.Why), saidAgain(e.Err, say)
		return &out
	}
	if e, ok := errors.AsType[*release.Refused](err); ok {
		return refusedSaid(e, say)
	}
	// a newer list's reader takes its sentence from under any wrapper
	if e, ok := errors.AsType[*release.NotReady](err); ok {
		out := *e
		out.Msg = word(e.Msg)
		return &maskedError{err: &out, text: word(err.Error())}
	}
	if text, masked := say(err.Error()); masked {
		return &maskedError{err: err, text: text}
	}
	return err
}

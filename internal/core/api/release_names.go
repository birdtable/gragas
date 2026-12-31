package coreapi

// The names list a release is held to: the rulebook as validate holds it, then
// the finished files, in the plan and again at the tag.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// MaskReleaseRefusal is MaskRefusal for a release: a names list that cannot be
// read is not ready, whatever err was.
func MaskReleaseRefusal(owned port.Owned, namesFile string, err error) error {
	return listNotReady(MaskRefusal(owned, namesFile, err))
}

// listNotReady is err, a refusal that is not ready where it is a names list that
// could not be read, in namesWords's closed words. Any other error is as it is.
func listNotReady(err error) error {
	words := namesWords(err)
	if words == "" {
		return err
	}
	return &release.Refusal{Word: model.NotReady, Msg: words, Hint: "mend the names list, then run this again", Advice: true}
}

// listThere is not ready for a names list that is set and is not there, or holds
// no name, as notice says: nothing could be held to it. With no list set
// there is nothing to hold, whether notice says so or says nothing.
func listThere(notice string) error {
	hint := "put the names list where the setting says, or set none, then run this again"
	switch notice {
	case "", format.NamesUnlisted:
		return nil
	case namesEmpty:
		hint = "put the names in the list, or set none, then run this again"
	}
	return &release.Refusal{Word: model.NotReady, Msg: notice, Hint: hint, Advice: true}
}

// releaseInput is what a listed name came into a release from. It is one of the
// words below and never made of a path, so it tells nothing of the name.
type releaseInput string

const (
	inRulebook    releaseInput = "the rulebook"
	inNote        releaseInput = "the release note"
	inOwnerFolder releaseInput = "the owner's folder for a check"
	// inNoOne is a file made from more than one input, and says none.
	inNoOne releaseInput = ""
)

// bookToRelease is the rulebook a release is made of, held to the names list as
// validate holds it, and the words given for its release note with it.
func bookToRelease(ctx context.Context, p port.Ports, ask ReleaseAsk) (BookReport, error) {
	say := ask.Releases.Say
	none := BookReport{say: say}
	rep, err := LoadBookNamed(ctx, p, ask.Root, ask.NamesFile)
	if err != nil {
		return none, listNotReady(err)
	}
	if err := heldToBase(rep.Book.Identity); err != nil {
		return none, err
	}
	if err := listThere(rep.NamesOff); err != nil {
		return none, err
	}
	if len(rep.NamesFound()) > 0 {
		return none, listedInRelease(inRulebook)
	}
	if rep.names != nil {
		note := []string{ask.Note}
		for _, sentence := range ask.Sentences {
			note = append(note, sentence)
		}
		for _, text := range note {
			if rep.names.Mask(text) != text {
				return none, listedInRelease(inNote)
			}
		}
	}
	return rep.saying(say), nil
}

// holdsNoName holds the finished files of a release to the names list its
// rulebook was read with, and says what was asked.
func holdsNoName(rep BookReport, files []model.File) (string, error) {
	paths, data := make(map[releaseInput][]string), make(map[string][]byte, len(files))
	for _, f := range files {
		in := madeFrom(f.Path)
		paths[in], data[f.Path] = append(paths[in], f.Path), f.Data
	}
	read := func(at string) ([]byte, error) { return data[at], nil }
	var unjudged int
	for _, in := range []releaseInput{inOwnerFolder, inRulebook, inNoOne} {
		n, err := release.Unlisted(paths[in], read, sayOf(rep.names))
		if r, ok := errors.AsType[*release.Refused](err); ok && r.Cause == release.ListedName {
			return "", listedInRelease(in)
		}
		if err != nil {
			return "", installRefusal(err)
		}
		unjudged += n
	}
	return namesAsked(rep.names, unjudged), nil
}

// madeFrom is the input the release's file at was made from. The changelog and
// the rule maps hold what the releases before said too, so they have no one.
func madeFrom(at string) releaseInput {
	switch {
	case strings.HasPrefix(at, folderCheckers+"/"):
		return inOwnerFolder
	case at == FolderChangelog, strings.HasPrefix(at, release.RuleMapDir+"/"):
		return inNoOne
	}
	return inRulebook
}

// sayOf is what hides the names of a list, nil for no list.
func sayOf(names *format.Names) func(string) string {
	if names == nil {
		return nil
	}
	return names.Mask
}

// listedInRelease refuses a release that would hold a listed name, and says the
// input it came from where in is one. It says neither the name nor where it
// stands.
func listedInRelease(in releaseInput) error {
	msg, from := "a name on the names list stands in what the release would write, and nothing was written", "what the release is made from"
	if in != inNoOne {
		msg, from = msg+": it comes from "+string(in), string(in)
	}
	return &release.Refusal{Msg: msg, Hint: "take the name out of " + from + ", then run this again", Advice: true}
}

// listedInTag is listedInRelease for a release folder that is to be tagged.
func listedInTag() error {
	return &release.Refusal{
		Msg:  "a name on the names list stands in the release folder the tag would hold, and no tag was made",
		Hint: "take the name out of the rulebook, make the release again and tag the folder it writes", Advice: true,
	}
}

// namesAsked is what a plan says of the names list: that the names check did not
// run where none is set, else what it was asked of and how many files are no
// text.
func namesAsked(names *format.Names, unjudged int) string {
	if names == nil {
		return format.NamesUnlisted
	}
	return fmt.Sprintf("the names list was asked of each path and each text file; not text, so not judged: %s", model.Plural(unjudged, "file"))
}

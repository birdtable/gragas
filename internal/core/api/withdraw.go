package coreapi

// withdraw: the plan that adds one release of this rulebook to its withdrawn
// list (S11), with its history entry. The list is read unsigned and written
// with no signature (release-pin-by-hash): its trust is the rulebook's own
// repository. A withdrawal is never taken back (A9), so the change names the
// release, which the form asks for besides the yes (cli.commands.3).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// withdrawing is one reading of the rulebook for a withdraw: the book, the
// list as the tree holds it and the bytes it was read from.
type withdrawing struct {
	l format.Loaded
	standingList
	listed bool
	entry  release.Withdrawal
	at     model.Yes
}

// Withdraw is the change that withdraws req.Release from the rulebook in
// ask.Root. A release this rulebook has no tag v<release> for, a reason the
// list cannot hold and a list that does not parse are refused; a release
// the list withdraws already is a plan with nothing to do. The names list is
// read once, before anything else: one that cannot be read ends it not ready.
func Withdraw(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.WithdrawRelease) (*Change, *model.Refusal, error) {
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, nil, unreadNotReady(err)
	}
	first, err := readWithdrawal(ctx, p, ask, req, names)
	if r, refused, err := refusalOf(err); refused || err != nil {
		return nil, r, err
	}
	history := path.Join(first.l.Dir, format.HistoryFile)
	var cur withdrawing
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{release.WithdrawnPath, history}, Name: req.Release,
		Plan: func(ctx context.Context) (model.Plan, error) {
			w, err := readWithdrawal(ctx, p, ask, req, names)
			if err != nil {
				return model.Plan{}, err
			}
			cur = w
			return w.plan(ask.Command, history, loginsThen(names.Mask)), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			return cur.targets(d, "withdrawal", func() ([]byte, error) { return release.WithWithdrawal(cur.list, cur.entry) })
		},
		Record: func(y model.Yes) (model.Target, error) {
			return recordRelease(p, ask.Root, cur.l, release.WithdrawRecord(req.Release))(y)
		},
	}
	ch := NewChange(p, ask.Root, spec)
	ch.closing = func() (string, string) { return "release " + textSaid(names, req.Release) + " is withdrawn", "" }
	return ch, nil, nil
}

// readWithdrawal reads what a withdraw of req plans against: the book, for
// its history, the rulebook's tags and the withdrawn list as the tree holds
// it. An absent list withdraws nothing.
func readWithdrawal(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.WithdrawRelease, names *format.Names) (withdrawing, error) {
	say := loginsThen(names.Mask)
	asked := say(req.Release)
	if err := release.Reason(req.Reason); err != nil {
		line := "gragas withdraw " + req.Release + ` --reason "<one sentence>"`
		if losesWord(line, say) {
			line = "gragas withdraw --help" // a person would type the mask
		}
		return withdrawing{}, &release.Refusal{Msg: saidSentence(err.Error(), say), Hint: line, Word: model.Usage}
	}
	l, err := loadWritten(ctx, p, ask.Root, names)
	if err != nil {
		return withdrawing{}, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return withdrawing{}, err
	}
	tags, err := p.History.Tags(ctx, ask.Root)
	if err != nil {
		return withdrawing{}, maskErr(names, fmt.Errorf("read the rulebook's tags: %w", err))
	}
	if !slices.ContainsFunc(tags, func(t model.Tag) bool { return t.Name == "v"+req.Release }) {
		return withdrawing{}, &release.Refusal{
			Msg:  fmt.Sprintf("%s is not a release of this rulebook: it has no tag v%s, and a rulebook withdraws only its own releases", asked, asked),
			Hint: "git tag --list 'v*'"}
	}
	w := withdrawing{l: l.Loaded}
	if w.standingList, err = readStandingList(p.Tree, ask.Root, say, "withdraw"); err != nil {
		return withdrawing{}, err
	}
	now := p.Clock.Now().UTC()
	w.entry, w.listed = release.Listed(w.list, req.Release)
	if !w.listed {
		w.entry = release.Withdrawal{Release: req.Release, Reason: req.Reason, Date: now.Format("2006-01-02")}
	}
	w.at = model.Yes{Who: who, At: now.Unix(), Command: ask.Command}
	return w, nil
}

// standingList is the withdrawn list as the rulebook's tree holds it, and the
// bytes it was read from: what withdraw and archive write over.
type standingList struct {
	list   release.Withdrawn
	data   []byte
	exists bool
}

// readStandingList reads the withdrawn list at root. An absent list holds nothing.
// One at the name that is not read and one that does not parse are refused,
// each with what to do before the person can do again, a verb.
func readStandingList(tree port.Tree, root model.Root, say func(string) string, again string) (standingList, error) {
	data, err := tree.Read(root, release.WithdrawnPath)
	if errors.Is(err, fs.ErrNotExist) {
		if holdsOldList(tree, root) {
			return standingList{}, &release.Refusal{Msg: release.OldWithdrawnPath + " is not read, so what it withdraws is not known",
				Hint: "write the list as " + release.CarriedList + ", then " + again + " again", Advice: true}
		}
		return standingList{}, nil
	}
	if err != nil {
		return standingList{}, fmt.Errorf("read the withdrawn list: %w", err)
	}
	list, err := release.ParseWithdrawn(data)
	if err != nil {
		return standingList{}, &release.Refusal{Msg: listRefused(err, say), Hint: "fix " + release.WithdrawnPath + " by hand, then " + again + " again", Advice: true}
	}
	return standingList{list: list, data: data, exists: true}, nil
}

// input is the list as a plan's input: with no digest where there is none.
func (h standingList) input() model.Input {
	in := model.Input{Path: release.WithdrawnPath}
	if h.exists {
		in.Digest = apply.DigestBytes(h.data)
	}
	return in
}

// targets is what a plan with the delta d writes over the list: the list with
// what is added to it, as with has it, and nothing where nothing changes.
func (h standingList) targets(d model.Delta, added string, with func() ([]byte, error)) ([]model.Target, error) {
	if len(d.Changes) == 0 {
		return nil, nil
	}
	next, err := with()
	if err != nil {
		return nil, fmt.Errorf("add the %s: %w", added, err)
	}
	return []model.Target{{Path: release.WithdrawnPath, Data: next, Before: h.input().Digest}}, nil
}

// holdsOldList says whether the rulebook at root holds a list at the name that
// is not read (release.OldWithdrawnPath). One that cannot be asked about
// counts as there.
func holdsOldList(tree port.Tree, root model.Root) bool {
	_, err := tree.Stat(root, release.OldWithdrawnPath)
	return !errors.Is(err, fs.ErrNotExist)
}

// listAtHead is the withdrawn list head holds, nil when it holds none, and
// whether it holds one at the name that is not read alone.
func listAtHead(head port.Tree, root model.Root) (list []byte, old bool, err error) {
	list, err = readOr(head, root, release.WithdrawnPath)
	return list, err == nil && list == nil && holdsOldList(head, root), err
}

// listRefused is why err, release.ParseWithdrawn's, refused the list, as mask
// has it: each word it names is asked for as it was read, before it is cut and
// quoted. One that carries the text of an error holds words that came ready
// made, and is said as a sentence.
func listRefused(err error, mask func(string) string) string {
	if r, ok := errors.AsType[*release.Refused](err); ok {
		if said, whole := r.Masked(func(word string) string { return saidSentence(word, mask) }); whole {
			return said
		}
	}
	return saidSentence(err.Error(), mask)
}

// plan is the plan of w: nothing to do when the list withdraws the release
// already, and otherwise one entry added and the history line, each word shown
// as mask has it.
func (w withdrawing) plan(command, history string, mask func(string) string) model.Plan {
	y := w.at
	out := model.Plan{Command: command, Inputs: []model.Input{w.input()}, Yes: &y}
	if w.listed {
		return out
	}
	e := w.entry
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "withdrawn:" + e.Release, After: e.Reason}}}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section {
		return []model.Section{
			{Title: "what changes", Lines: []string{"release " + say(e.Release) + ": published, then withdrawn on " + e.Date}},
			{Title: "reason", Lines: []string{say(e.Reason)}},
			{Title: "what is written where", Lines: []string{
				release.WithdrawnPath + ": one entry added",
				saidBy("/", history, say) + ": appends one entry (withdraw)",
			}},
		}
	})
	return out
}

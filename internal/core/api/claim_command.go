package coreapi

// The command a claim tries its rule's examples with, and the digest a
// person's yes to it is recorded under.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// commandKind is the kind the digest of a command is taken over names, so the
// document is never that of anything else.
const commandKind = "claim-command"

// noNameShown is why a command the names list hides part of has no digest.
const noNameShown = "the names list hides part of what would be shown, so no digest is given: a yes is to all of it, seen"

var (
	// ErrCommandDigest is an approval asked with a digest that is none of the
	// commands shown.
	ErrCommandDigest = errors.New("the digest given is of no command shown")
	// ErrNoCommandDigest is an approval asked to be recorded with no digest.
	ErrNoCommandDigest = errors.New("no digest was given, and there is no default: give the one shown for the command you read")
)

// ClaimCommandsDoc is the document of verify approve.
type ClaimCommandsDoc struct {
	Schema   int                  `json:"schema"`
	Contract string               `json:"contract"`
	Command  string               `json:"command"`
	Commands []model.ClaimCommand `json:"commands"`
}

// ClaimCommandsDocument is commands as the document.
func ClaimCommandsDocument(commands []model.ClaimCommand) ClaimCommandsDoc {
	return ClaimCommandsDoc{Schema: VerifySchema, Contract: model.ContractVersion, Command: "verify approve", Commands: commands}
}

// claimCommand is one claim with a command, and all that was read for its
// digest: what was digested is what a run places.
type claimCommand struct {
	claim   project.Claimed
	rule    model.Rule
	pairs   []proof.Pair
	files   []model.File
	program string
	binary  string
	digest  model.Digest
	why     string
}

// joinsPins is l with the pins of its packages, under book.
type joinsPins func(l project.Loaded, book model.Book) (project.Loaded, error)

// pinsOnDisk joins the pins of the packages the working tree holds.
func pinsOnDisk(ctx context.Context, p port.Ports, ask ProjectAsk) joinsPins {
	return func(l project.Loaded, book model.Book) (project.Loaded, error) {
		_, joined, err := verifyUnits(ctx, p, l, ask, book)
		return joined, err
	}
}

// claimCommands is each claim of the project at start that has a command, with
// everything its digest covers, read once.
func claimCommands(ctx context.Context, p port.Ports, of claimsOf, join joinsPins) (project.Loaded, []claimCommand, error) {
	l, err := loadAtLock(ctx, p, of.start, of.pinFile, of.ask)
	if err != nil {
		return project.Loaded{}, nil, err
	}
	book, err := bookAtLock(ctx, p, l, of.ask)
	if err != nil {
		return project.Loaded{}, nil, err
	}
	// the claims are judged as check judges them
	if l, err = join(l, book); err != nil {
		return project.Loaded{}, nil, err
	}
	out, err := claimCommandsOf(ctx, p, l, book, of.ask, of.say)
	return l, out, err
}

// claimCommandsOf is claimCommands of a project already loaded, under its
// book.
func claimCommandsOf(ctx context.Context, p port.Ports, l project.Loaded, book model.Book, ask ProjectAsk, say proof.Say) ([]claimCommand, error) {
	claims, err := project.Claims(l.PinPath, l.Pin.Changes, book.Rules, project.TakeOf(l.Pin, book.Rules), l.Pin.Skips, dateOf(ask.Today))
	if err != nil {
		return nil, projectNotReady(err)
	}
	claims = slices.DeleteFunc(claims, func(c project.Claimed) bool { return len(c.Line.Try) == 0 })
	out := make([]claimCommand, 0, len(claims))
	rules := make([]model.Rule, 0, len(claims))
	for _, c := range claims {
		i := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == c.Rule })
		out = append(out, claimCommand{claim: c, rule: book.Rules[i]})
		if !slices.ContainsFunc(rules, func(r model.Rule) bool { return r.ID == c.Rule }) {
			rules = append(rules, book.Rules[i])
		}
	}
	pairs, err := verifyPairs(p, l, say, rules)
	if err != nil {
		return nil, fmt.Errorf("load the proof pairs: %w", err)
	}
	for i := range out {
		c := &out[i]
		for _, pair := range pairs.Pairs {
			if pair.Rule == c.rule.ID {
				c.pairs = append(c.pairs, pair)
			}
		}
		if err := c.read(ctx, p, l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// read reads the claim's files and finds its program, and takes the digest of
// the whole. A program that is not found, or may not be run, is why there is
// no digest.
func (c *claimCommand) read(ctx context.Context, p port.Ports, l project.Loaded) error {
	for _, name := range c.claim.Line.Files {
		data, err := p.Tree.ReadWithin(l.Root, path.Join(l.Folder, name), proof.MostExample, port.AnyName)
		if err != nil {
			return projectNotReady(fmt.Errorf("the file %s of a claim cannot be read: %w", model.Shown(name), err))
		}
		c.files = append(c.files, model.File{Path: name, Data: data})
	}
	found, err := p.Steps.ClaimProgram(ctx, l.Root, c.claim.Line.Try[0])
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.why = "its program is in no folder of the PATH"
		return nil
	case errors.Is(err, port.ErrRefused):
		c.why = err.Error()
		return nil
	case err != nil:
		return err
	}
	c.program, c.binary = found.Path, found.Digest
	c.digest, err = c.digestIn(l)
	return err
}

// digestIn is the digest of the command: a canonical document of named fields,
// so no two of them can run into each other, holding the project's folder,
// the rule and its statement, each example pair and where it is placed, the claim's by, try, in and
// files by path and content, and the program's path.
func (c *claimCommand) digestIn(l project.Loaded) (model.Digest, error) {
	k := c.claim.Line
	text := func(all []string) canon.Array {
		out := canon.Array{}
		for _, s := range all {
			out = append(out, canon.String(s))
		}
		return out
	}
	files := canon.Array{}
	for _, f := range c.files {
		files = append(files, canon.Object{"path": canon.String(f.Path), "content": canon.String(digest.Prefixed(f.Data))})
	}
	pairs := canon.Array{}
	for _, p := range c.pairs {
		pairs = append(pairs, canon.Object{
			"number": canon.Int(p.Number), "digest": canon.String(p.Digest),
			"at": canon.String(claimExampleAt(c.rule, p.Number)),
		})
	}
	b, err := canon.Encode(canon.Object{
		"kind": canon.String(commandKind), "project": canon.String(l.Root), "folder": canon.String(l.Folder),
		"rule": canon.String(c.rule.ID), "statement": canon.String(c.rule.Statement),
		"tool": canon.String(k.By.Tool), "tool_rule": canon.String(k.By.Rule),
		"try": text(k.Try), "in": text(k.In), "files": files, "pairs": pairs,
		"program": canon.String(c.program),
	}, canon.Canonical)
	if err != nil {
		return "", fmt.Errorf("the command of %s could not be digested: %w", model.Shown(string(c.rule.ID)), err)
	}
	return model.Digest(model.CommandPrefix + digest.Prefixed(b)), nil
}

// shown is the command as it is shown for a yes. Where the names list hides
// any part of it, the part is masked and there is no digest.
func (c *claimCommand) shown(l project.Loaded, names *format.Names) model.ClaimCommand {
	hid := false
	say := func(s string) string {
		out := names.Mask(s)
		hid = hid || out != s
		return out
	}
	all := func(in []string) []string {
		out := make([]string, 0, len(in))
		for _, s := range in {
			out = append(out, say(s))
		}
		return out
	}
	k := c.claim.Line
	paths := make([]string, 0, len(c.files))
	for _, f := range c.files {
		paths = append(paths, f.Path)
	}
	out := model.ClaimCommand{
		Rule: model.RuleID(say(string(c.rule.ID))), Statement: say(c.rule.Statement),
		Tool: say(k.By.Tool), ToolRule: say(k.By.Rule),
		Try: all(k.Try), In: all(k.In), Files: all(paths),
		Project: say(path.Join(string(l.Root), l.Folder)),
		Program: say(c.program), Examples: len(c.pairs), Digest: c.digest, Why: say(c.why),
	}
	if hid {
		out.Digest, out.Why = "", noNameShown
	}
	return out
}

// ShowClaimCommands is each command of the project's claims, with the digest a
// yes would record and whether this machine holds it. It starts nothing and
// writes nothing.
func ShowClaimCommands(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) ([]model.ClaimCommand, error) {
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return nil, err
	}
	l, commands, err := claimCommands(ctx, p, claimsOf{start: start, pinFile: pinFile, ask: ask, say: loginsThen(names.Mask)}, pinsOnDisk(ctx, p, ask))
	if err != nil {
		return nil, maskedOut(err, names)
	}
	out := make([]model.ClaimCommand, 0, len(commands))
	for i := range commands {
		s := commands[i].shown(l, names)
		if s.Digest != "" {
			if s.Approved, err = p.Trust.Commands().Approved(ctx, s.Digest); err != nil {
				return nil, maskedOut(err, names)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// ApproveClaimCommand records this machine's yes to the command whose digest
// is given. Everything is read anew and the digest taken from those bytes, so
// a yes is to what is there now; a command the names list hides part of has no
// digest to give.
func ApproveClaimCommand(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk, given model.Digest) (model.ClaimCommand, error) {
	if given == "" {
		return model.ClaimCommand{}, ErrNoCommandDigest
	}
	shown, err := ShowClaimCommands(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.ClaimCommand{}, err
	}
	i := slices.IndexFunc(shown, func(c model.ClaimCommand) bool { return c.Digest == given })
	if i < 0 {
		return model.ClaimCommand{}, ErrCommandDigest
	}
	got := shown[i]
	err = p.Trust.Commands().Approve(ctx, model.Approval{
		Digest: given, Ref: string(got.Rule) + " " + got.Tool,
		Grants: model.Digest(strings.TrimPrefix(string(given), model.CommandPrefix)),
	})
	if err != nil {
		return model.ClaimCommand{}, err
	}
	got.Approved = true
	return got, nil
}

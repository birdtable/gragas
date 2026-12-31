package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ValidateSchema is the schema number of Validation, the document validate
// answers with under --json.
const ValidateSchema = 1

// OpenRecordError is a root whose journal holds a run that never closed. A
// run that was interrupted ends a reading command "not ready", naming journal
// recover, because what the files say may be half of a run (cli.errors.1); a
// run that holds the root lock is writing it now, and ends it "busy" (A37).
// Busy is what apply.Standing says of that run, empty for an interrupted one.
// It matches ErrNotReady.
type OpenRecordError struct {
	Run  string
	Busy string
}

func (e *OpenRecordError) Error() string {
	if e.Busy != "" {
		return e.Busy
	}
	return "a run that wrote here never closed (run " + e.Run + ")"
}

// Is makes an open record a not-ready ending.
func (e *OpenRecordError) Is(target error) bool { return target == ErrNotReady }

// RecoverLine is what to type to settle an open run.
const RecoverLine = "gragas journal recover --apply"

// WaitLine is what to do about a run writing the root now.
const WaitLine = "wait for the other run to end, then type the command again"

// OpenWord is the word a reading command ends on for an open record (an err
// IsOpenRecord): busy while a run writes the root, not ready otherwise.
func OpenWord(err error) model.Word {
	if open, ok := errors.AsType[*OpenRecordError](err); ok && open.Busy != "" {
		return model.Busy
	}
	return model.NotReady
}

// OpenNext is the line to type after OpenWord: wait for a run writing the
// root, recover an interrupted one.
func OpenNext(err error) string {
	if OpenWord(err) == model.Busy {
		return WaitLine
	}
	return RecoverLine
}

// Validate reads the rulebook at root through the ports and says what is
// wrong with it and what is only worth saying. An open run in the root's
// journal is ErrOpenRecord, before anything else is read. A format newer than
// the engine is ErrNotReady, naming both versions; findings are in the value,
// not the error. namesFile, when not empty, turns the names check on. No
// parent or import is read, so each pin is a not-fetched notice.
func Validate(ctx context.Context, p port.Ports, root model.Root, namesFile string) (model.Validation, error) {
	// no cache, so no release is read and there is no cut word to hide: no Say
	return ValidateReleased(ctx, p, root, namesFile, Releases{})
}

// ValidateReleased is Validate with the parent and the imports the rulebook
// pins read from the releases rs names, fetched when rs.Fetch says so, and
// the overlay and import contracts checked against them. A pin that cannot
// be read is a notice naming why, and one refused is a finding; neither is
// the run's error. A rulebook on a base is read over the base's release, as
// its own release would hold it; a base that can't be read is the run's error,
// for nothing can be said of lines on rules that aren't there.
func ValidateReleased(ctx context.Context, p port.Ports, root model.Root, namesFile string, rs Releases) (model.Validation, error) {
	rep, v, err := validated(ctx, p, root, namesFile, rs, func() (port.Ports, error) {
		based, _, err := onBase(ctx, p, rs, root)
		return based, err
	})
	if err == nil && !v.Refused {
		err = heldToBase(rep.Book.Identity)
	}
	// check reads files by the folder as validated gives it; here it is printed
	maskValidation(rep.names, &v)
	return v, err
}

// validated is Validate with the report it read, which check judges the
// proof grid of.
func validated(ctx context.Context, p port.Ports, root model.Root, namesFile string, rs Releases,
	loads func() (port.Ports, error),
) (BookReport, model.Validation, error) {
	if err := ctx.Err(); err != nil {
		return BookReport{}, model.Validation{}, err
	}
	if err := refuseOpenRun(ctx, p, root); err != nil {
		return BookReport{}, model.Validation{}, err
	}
	load, err := loads()
	if err != nil {
		return BookReport{}, model.Validation{}, err
	}
	rep, err := LoadBookNamed(ctx, load, root, namesFile)
	rep = rep.saying(rs.Say)
	if err != nil {
		return BookReport{}, model.Validation{}, err
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		return BookReport{}, model.Validation{}, fmt.Errorf("validate: %w", err)
	}
	_, unknown, refused, err := projectSettings(repo, memberSay(rep.names))
	if err != nil {
		return BookReport{}, model.Validation{}, fmt.Errorf("validate: %w", err)
	}
	// these come after the report was masked; their words were masked as they
	// were read
	rep.Findings = append(append(rep.Findings, unknown...), refused...)
	findings := rep.Findings
	if judges := unknownJudges(rep.Book); len(judges) > 0 {
		for i, f := range judges {
			judges[i].Entity, judges[i].Msg = textSaid(rep.names, f.Entity), textSaid(rep.names, f.Msg)
		}
		findings = append(slices.Clone(findings), judges...)
	}
	var asWritten []model.StoreFile
	if rep.tables {
		// a folder the load refused for its listing has said why already
		if asWritten, err = writtenFiles(p.Tree, root, rep.Dir); err != nil && !rep.Refused {
			return BookReport{}, model.Validation{}, maskErr(rep.names, fmt.Errorf("validate: %w", err))
		}
	}
	if written := writtenTables(rep.Dir, asWritten); len(written) > 0 {
		for i := range written {
			written[i].Msg, written[i].Entity = textSaid(rep.names, written[i].Msg), textSaid(rep.names, written[i].Entity)
		}
		findings = append(slices.Clone(findings), written...)
	}
	// a release fills every binding and stops at the first the link refuses, so an
	// author is told here in the same words
	if !rep.Refused {
		findings = append(slices.Clone(findings), filling(rep)...)
	}
	if strings.Contains(rep.Book.Identity.ExplorerURL, "#") {
		findings = append(slices.Clone(findings), model.Finding{Entity: "rulebook", File: rep.identityFile(),
			Msg: "explorer_url holds a \"#\", which a route of the explorer cannot follow: no explorer link is made"})
	}
	return rep, model.Validation{Dir: rep.Dir, Rules: len(rep.Book.Rules), Findings: findings, Notices: append(rep.Notices, replacesNothing(rep.Book.Rules)...), Held: rep.Held, Refused: rep.Refused}, nil
}

// filling are the findings on the bindings a project's places fill, their words
// masked: the first one no project could fill, else each that waits with no
// mark.
func filling(rep BookReport) []model.Finding {
	if err := checkFills(rep.Book); err != nil {
		return []model.Finding{{Entity: "rulebook", Msg: textSaid(rep.names, err.Error())}}
	}
	out := unmarked(rep.Book)
	for i := range out {
		out[i].Msg = textSaid(rep.names, out[i].Msg)
	}
	return out
}

// IsOpenRecord is whether err is a root with an open run.
func IsOpenRecord(err error) bool {
	_, ok := errors.AsType[*OpenRecordError](err)
	return ok
}

// Reason is the sentence of a not-ready error without the closing word it
// ends on: both versions of a format newer than the engine, the run that
// never closed, the line of a names list that does not compile, a parent
// not fetched at its pin.
func Reason(err error) string {
	if nr, ok := errors.AsType[*format.NotReady](err); ok {
		return nr.Error()
	}
	if open, ok := errors.AsType[*OpenRecordError](err); ok {
		return open.Error()
	}
	if words := namesWords(err); words != "" {
		return words
	}
	if parent, ok := errors.AsType[*ParentError](err); ok {
		return parent.Error()
	}
	return err.Error()
}

// Validation is validate's document under --json. A listing longer than Shown
// says so: Total is the count, and Findings holds the first Shown.
type Validation struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	// Word is the closing word: done or findings.
	Word string `json:"word"`
	// Dir is the folder of rulebook.json below the root, "" for the root.
	Dir   string `json:"dir"`
	Rules int    `json:"rules"`
	// Held is how many migrated rules the prose lint holds.
	Held int `json:"held"`
	// Total is how many findings there are, and Shown how many Findings holds.
	Total    int             `json:"total"`
	Shown    int             `json:"shown"`
	Findings []model.Finding `json:"findings"`
	Notices  []model.Notice  `json:"notices"`
	Next     string          `json:"next,omitempty"`
	// Rewrite are the table files --apply rewrites, or rewrote.
	Rewrite []string `json:"rewrite,omitempty"`
}

// ValidationDoc is v as the document, listing at most limit findings.
func ValidationDoc(v model.Validation, limit int, next string) Validation {
	shown := v.Findings[:min(limit, len(v.Findings))]
	d := Validation{Schema: ValidateSchema, Contract: model.ContractVersion, Command: "validate", Word: string(v.Word()),
		Dir: v.Dir, Rules: v.Rules, Held: v.Held, Total: len(v.Findings), Shown: len(shown), Findings: append([]model.Finding{}, shown...),
		Notices: append([]model.Notice{}, v.Notices...), Next: next}
	return d
}

// refuseOpenRun is an OpenRecordError when the root's journal holds a run that
// never closed, busy when that run holds the root lock now, nil otherwise:
// every reading command asks it first. The standing is apply.Stand's, which
// writes nothing, so the rule of busy and interrupted is the writers' own.
// A read's run that kept no file is let pass, dead or alive: a read changes no
// file, so what a command reads beside it is whole.
func refuseOpenRun(ctx context.Context, p port.Ports, root model.Root) error {
	// A listing that fails finds no read, and Stand says what failed.
	if runs, err := p.FileJournal.Runs(root); err == nil && onlyRead(runs) {
		return nil
	}
	st, err := apply.Stand(ctx, p, root)
	if err != nil {
		return fmt.Errorf("read the standing of runs: %w", err)
	}
	if len(st.Open) == 0 {
		return nil
	}
	open := &OpenRecordError{Run: st.Open[0].Run}
	if st.Held != nil {
		open.Busy = st.Says(saidCommand)
	}
	return open
}

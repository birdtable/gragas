package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Spec is one plan command's write, as the write path takes it: the command,
// the run id, the scope and the plan, render and record functions
// (architecture 5). It is internal/apply's, named here because a client
// reaches the write path through the operations and never imports it.
type Spec = apply.Spec

// Outcome is how a dry run or a write ended, internal/apply's.
type Outcome = apply.Outcome

// A Change is one plan command's write through the one write path: the plan
// it shows and the apply of the plan a person agreed to. The command's
// operation makes it, and cli/root's form runs it: the dry run, the question
// at a terminal and the apply. One Change has one Spec, so the plan shown
// and the plan applied are made by one function from one command line, and
// their digests compare (cli.commands.17).
type Change struct {
	p     port.Ports
	root  model.Root
	spec  Spec
	tries int
	// ran is the run id of the last apply.
	ran string
	// waiting is told when an apply waits long for the root lock.
	waiting  func()
	lockWait time.Duration
	// unwritten answers the tools the change binds whose preset no plugin
	// writes, as the plan of the last apply found them; nil for a change that
	// binds none.
	unwritten func() []string
	// closing, when set, is what an applied run says it left and the line to
	// run next, read from the plan made under the lock: plugin upgrade says
	// the new version is installed and not approved by this upgrade.
	closing func() (what, next string)
	// notes, when set, is what the plan made last says of the files it places,
	// for an applied run, which shows no plan.
	notes func() []string
	// ci, when set, is what the plan made last says of the project's CI.
	ci func() model.ProjectWiring
	// moved, when set, is the lines the plan made last changes the need of.
	moved func() AskedLines
	// asked, when set, is the lines the plan made last asks a person to add
	// and says in its notes.
	asked func() []model.WiringLine
	// nothingToAdd is set by a plan of init that ends on an unserved tool.
	nothingToAdd bool
	// ways are the tools whose line a build of init says (OneWayIn).
	ways *lineWays
	// none are the tools a build of init places no file for, which get no line.
	none map[string]bool
	// filled is what the workflow init prints whole is filled with.
	filled *ciFacts
	// unchanged, when set, is what a run with nothing to write still names.
	unchanged func() string
	// movesTo, when set, is the release a plan that is only shown moves to.
	movesTo func() string
	// unanswered, when set, is why the plan made last can't be applied by a
	// yes to it alone, and the way on, "" for one that can.
	unanswered func() (why string, way wayOn)
	// applying is whether the plan is made to be applied, not to be shown.
	applying bool
	// agreed is the plan a person said yes to, "" where nobody was asked
	agreed model.Digest
	// weaker is what the plan made last names as weaker than a rule.
	weaker []string
	// drafts is the drafts of own rules that plan holds.
	drafts []string
	// dropped is the lines of a replaced pin that plan names.
	dropped []string
	// question, when set, is the weaker lines to ask about and the answers.
	question *keeping
	// rooted, when set, is the files at the root to ask about and the answers.
	rooted *rootAsk
}

// Unanswered is why the plan Preview made can't be applied by a yes to it
// alone, "" for one that can, and the way on: a line to type, or with advice
// words to act on.
func (c *Change) Unanswered() (why, next string, advice bool) {
	if c.unanswered == nil {
		return "", "", false
	}
	why, way := c.unanswered()
	return why, way.hint, way.advice
}

// PresetsUnwritten are the tools the applied change binds that no installed
// plugin writes a preset for, in canon order: the record is written, their
// presets are not.
func (c *Change) PresetsUnwritten() []string {
	if c.unwritten == nil {
		return nil
	}
	return c.unwritten()
}

// Closing is what the applied run says it left beside the files written, and
// the next line to run: "" for a change that says nothing more. It is read
// after Apply, from the plan Apply made.
func (c *Change) Closing() (what, next string) {
	if c.closing == nil {
		return "", ""
	}
	return c.closing()
}

// Notes is what the plan made last says of the files it places, none for a
// change that says nothing of them.
func (c *Change) Notes() []string {
	if c.notes == nil {
		return nil
	}
	return c.notes()
}

// CI is what init says of the CI of a project whose lock the plan made last
// gives its first gragas row, by which the whole workflow installs gragas: its
// Lines, Files, Plain, Unjudged and Spoiled alone, names hidden, and all empty
// for any other change.
func (c *Change) CI() model.ProjectWiring {
	if c.ci == nil {
		return model.ProjectWiring{}
	}
	return c.ci()
}

// Moved are the lines of the project's own files that the releases of an upgrade
// differ in, by the plan made last, and none for any other change: From, To and
// what follows them alone.
func (c *Change) Moved() AskedLines {
	if c.moved == nil {
		return AskedLines{}
	}
	return c.moved()
}

// Asked is the lines the plan made last asks a person to add and says in its
// notes, none for a change that asks for none.
func (c *Change) Asked() []model.WiringLine {
	if c.asked == nil {
		return nil
	}
	return c.asked()
}

// Unchanged is what a run with nothing to write still names, as the plan made
// last found it: "" for a change that names nothing.
func (c *Change) Unchanged() string {
	if c.unchanged == nil {
		return ""
	}
	return c.unchanged()
}

// Confirm sets the name a person gave for what the change removes: the
// --confirm flag's words, or the name typed at a terminal. The apply refuses
// a name that is not the spec's (cli.commands.3).
func (c *Change) Confirm(name string) { c.spec.Confirmed = name }

// NewChange is the change s makes to root through p.
func NewChange(p port.Ports, root model.Root, s Spec) *Change {
	s.Said = saidCommand
	c := &Change{p: p, root: root, spec: s, lockWait: LockWait}
	if made := s.Plan; made != nil {
		c.spec.Plan = func(ctx context.Context) (model.Plan, error) {
			pl, err := made(ctx)
			c.weaker, c.drafts, c.dropped = weakerNamed(pl.Sections), draftsNamed(pl.Sections), droppedNamed(pl.Sections)
			if err == nil && c.applying && c.agreed == "" {
				err = unaskedChange(pl)
			}
			return pl, err
		}
	}
	return c
}

// lateScope adds to the files c may write those more names, asked each time a
// plan is made. A list that the project's lock holds is read this way: when c is
// made the lock may still be what a killed run left, which the run rolls back
// before it plans.
func (c *Change) lateScope(more func() []string) {
	c.spec.ScopeFrom = func() []string { return slices.Concat(c.spec.Scope, more()) }
}

// nothingToChange ends a change of root that has no plan: with why, the error
// that says so, or, while a run of root is open, as a reading command ends
// there. What was read may be what a killed run left, and only a change that is
// applied rolls that run back, so the way on is the line that recovers and not
// the command again.
func nothingToChange(ctx context.Context, p port.Ports, root model.Root, ask model.ChangeAsk, why error) (*Change, *model.Refusal, error) {
	out, ok := apply.Ready(ctx, p, root, apply.Check{Run: ask.Run, Command: ask.Command, Recover: RecoverLine, Said: saidCommand})
	if ok {
		return nil, nil, why
	}
	return nil, out.Refusal, out.Cause
}

// openAtPin is how nothingToChange ends over an open run of the project whose pin
// is found from start, nil with none: for a command that is refused before it
// knows the project's root. With no pin that can be read it is nil, and what
// refused the command stands.
func openAtPin(ctx context.Context, p port.Ports, ask model.ChangeAsk, namesFile, start, pinFile string) (*model.Refusal, error) {
	if l, unread := loadPin(p, namesFile, start, pinFile); unread == nil {
		_, open, err := nothingToChange(ctx, p, l.Root, ask, nil)
		return open, err
	}
	return nil, nil
}

// runOpen says whether a run of root is open, so that what was read before the
// roll-back may be what a killed run left. The change is then made all the same:
// its preview ends not ready, and applied it rolls that run back and reads again.
func runOpen(ctx context.Context, p port.Ports, root model.Root, ask model.ChangeAsk) bool {
	_, open, _ := nothingToChange(ctx, p, root, ask, nil) //nolint:errcheck // a journal that can't be read is said by the change
	return open != nil
}

// Weaker is the lines of the project's own that the plan made last names as
// weaker than a rule, as a screen says them.
func (c *Change) Weaker() []string { return c.weaker }

// Drafts is the drafts of own rules that the plan made last holds, as a screen
// says them.
func (c *Change) Drafts() []string { return c.drafts }

// Dropped is the lines of a replaced pin that the plan made last says go, as a
// screen says them.
func (c *Change) Dropped() []string { return c.dropped }

// recorded is who a plan records as making it: the command's own name, which
// the command hands in. It is never read from git: a rulebook is shared and
// published, and the runner's name and address are a person's data, which the
// names rule keeps out of it.
func recorded(who string) (string, error) {
	if who == "" {
		return "", errors.New("the change names no command to record as who made it")
	}
	return who, nil
}

// Preview is the dry run: the open-record check, then the plan, with no lock
// and no write. ok is true with the plan in the outcome, waiting for a yes.
func (c *Change) Preview(ctx context.Context) (Outcome, bool) {
	return apply.Preview(ctx, c.p, c.root, c.spec)
}

// Apply runs the write path: the lock, the plan made under it, and the
// write. agreed is the digest of the plan a person said yes to at a
// terminal, or "" under --apply. A plan that moved since it was shown ends
// refused with the new plan, and the form asks of it again; each apply files
// its journal under a run id of its own, since a run id names one run: the
// first under the spec's, each later one under the spec's with its try.
func (c *Change) Apply(ctx context.Context, agreed model.Digest) Outcome {
	c.applying, c.agreed = true, agreed
	defer func() { c.applying = false }()
	s := c.spec
	if c.tries++; c.tries > 1 {
		s.Run = fmt.Sprintf("%s-%d", s.Run, c.tries)
	}
	s.Agreed = agreed
	c.ran = s.Run
	s.TakeRoot = waitForRoot(c.lockWait, c.waiting)
	return apply.Run(ctx, c.p, c.root, s)
}

// LockWait is how long an apply waits for another run that holds the root
// lock before it ends busy: a command typed while another ends
// within the time it takes is not refused.
const LockWait = 2 * time.Second

// OnWaiting sets what an apply calls once when it has waited a while for the
// root lock, a line for the person; none by default.
func (c *Change) OnWaiting(f func()) { c.waiting = f }

// WaitFor sets how long an apply waits for the root lock; LockWait by default,
// and zero takes it at once.
func (c *Change) WaitFor(d time.Duration) { c.lockWait = d }

// waitForRoot is the take of the root lock that waits up to wait for another
// run to put it back: a quarter of wait, then waiting() once, then the rest,
// then one Take more, so a lock still held answers what Take answers and the
// busy that follows says the same words as a run that never waited. A wait
// of zero is Take.
//
// A part whose own time ran out is a part that found the lock held, whatever
// the lock answers: a Wait that begins after its deadline, as a loaded machine
// may have it, answers the context's error alone, and
// that is no failure of this run. Only the caller's ctx ending ends the take.
func waitForRoot(wait time.Duration, waiting func()) func(context.Context, port.Lock, model.Root) (model.Hold, error) {
	return func(ctx context.Context, l port.Lock, root model.Root) (model.Hold, error) {
		hold, err := l.Take(ctx, root, model.RootLock)
		if !errors.Is(err, port.ErrHeld) || wait <= 0 {
			return hold, err
		}
		notice := wait / 4
		for i, limit := range []time.Duration{notice, wait - notice} {
			if i == 1 && waiting != nil {
				waiting()
			}
			wctx, cancel := context.WithTimeout(ctx, limit)
			hold, err = l.Wait(wctx, root, model.RootLock)
			held := errors.Is(err, port.ErrHeld) || wctx.Err() != nil
			cancel()
			if err == nil || ctx.Err() != nil || !held {
				return hold, err
			}
		}
		return l.Take(ctx, root, model.RootLock)
	}
}

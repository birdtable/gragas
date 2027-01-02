package coreapi

// The placed files' check takes the tools' turns side by side. A turn writes to
// a copy of the check of its own, and the copies are put together in the tools'
// order, so the check says what it says one tool at a time.

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// toolTurn is what one tool's turn left: its copy of the check, whether all of
// the project's own lines for the tool were looked at, and the run that halts
// the check.
type toolTurn struct {
	c    *placedCheck
	all  bool
	halt error
}

// toolJob is one tool's turn, on the check it writes to: (*placedCheck).tool.
type toolJob func(c *placedCheck, ctx context.Context, tool string) (bool, error)

// turns holds the files placed for each tool of tools to what its plugin
// builds, by the tool's place in tools: none for a tool that is not held. The
// turns go side by side where the command bounds its plugin calls and programs
// (Reads), and one at a time where it does not. A turn makes one plugin call at
// a time, so no more calls than turns are ever going, and its programs take the
// command's slots, which a turn waiting for them holds none of. Reads side by
// side share one run (sharedRead), ended here. The error is that run's end.
func (c *placedCheck) turns(ctx context.Context, tools []string, job toolJob) (out []toolTurn, err error) {
	out = make([]toolTurn, len(tools))
	reading := c.ask.Plugins
	each := sideBySide
	if reading.Reads == nil {
		each = oneByOne
	} else {
		reading.shared = newSharedRead(reading.Reads.journal(ctx, reading.FileJournal), reading.Clock, reading.readAsk(), tools)
		defer func() { err = errors.Join(err, reading.shared.close(context.WithoutCancel(ctx))) }()
	}
	// every copy is made before a turn starts, from the check as it stands
	for i, tool := range tools {
		if !c.unheld[tool] {
			out[i].c = c.apart()
			out[i].c.ask.Plugins = reading
		}
	}
	each(len(tools), func(i int) {
		if t := out[i].c; t != nil {
			out[i].all, out[i].halt = job(t, ctx, tools[i])
		}
	})
	return out, nil
}

// oneByOne is sideBySide with one job at a time.
func oneByOne(n int, job func(i int)) {
	for i := range n {
		job(i)
	}
}

// apart is a copy of c for one tool's turn: what the turn adds or changes is
// the copy's own. What a turn only reads it shares with c.
func (c *placedCheck) apart() *placedCheck {
	t := *c
	t.out.Findings, t.out.Own = slices.Clip(c.out.Findings), slices.Clip(c.out.Own)
	t.out.Unread, t.out.RunShown = slices.Clip(c.out.Unread), slices.Clip(c.out.RunShown)
	// a turn adds to a row that stands (saidOf)
	t.out.NotChecked = slices.Clone(c.out.NotChecked)
	t.weak, t.missed = slices.Clip(c.weak), slices.Clip(c.missed)
	t.built, t.lines, t.ruled, t.reads = maps.Clone(c.built), maps.Clone(c.lines), maps.Clone(c.ruled), maps.Clone(c.reads)
	t.off, t.asBuilt, t.bare, t.found = maps.Clone(c.off), maps.Clone(c.asBuilt), maps.Clone(c.bare), maps.Clone(c.found)
	t.stricter, t.weakerSeen = maps.Clone(c.stricter), maps.Clone(c.weakerSeen)
	t.gaps, t.unseen, t.uncompared = maps.Clone(c.gaps), maps.Clone(c.unseen), maps.Clone(c.uncompared)
	if c.waiting != nil {
		waiting := *c.waiting
		waiting.stood = maps.Clone(c.waiting.stood)
		t.waiting = &waiting
	}
	return &t
}

// checkSize is how much a check held when the turns' copies were made of it.
type checkSize struct {
	findings, own, unread, shown, weak, missed int
	rows                                       []model.NotChecked
}

func (c *placedCheck) size() checkSize {
	return checkSize{len(c.out.Findings), len(c.out.Own), len(c.out.Unread), len(c.out.RunShown), len(c.weak), len(c.missed), slices.Clone(c.out.NotChecked)}
}

// take adds to c what the turn of t added to its copy, which was made when c
// had the size was.
func (c *placedCheck) take(t *placedCheck, was checkSize) {
	for i, row := range was.rows {
		if t.out.NotChecked[i].Msg != row.Msg {
			c.out.NotChecked[i].Msg = t.out.NotChecked[i].Msg
		}
	}
	rows := t.out.NotChecked[len(was.rows):]
	if c.waiting != nil {
		// a rule's standing line is said once, by the first tool that lacks it
		for id, line := range t.waiting.stood {
			if _, said := c.waiting.stood[id]; !said {
				c.waiting.stood[id] = line
			} else if i := slices.IndexFunc(rows, func(n model.NotChecked) bool { return n.Tool == "" && n.Msg == line }); i >= 0 {
				rows = slices.Delete(slices.Clone(rows), i, i+1)
			}
		}
	}
	c.out.NotChecked = append(c.out.NotChecked, rows...)
	// the places among the findings and the weaker lines move by what the
	// tools before this one added
	findings, weak := len(c.out.Findings)-was.findings, len(c.weak)-was.weak
	c.out.Findings = append(c.out.Findings, t.out.Findings[was.findings:]...)
	for _, w := range t.weak[was.weak:] {
		w.onFinding += findings
		c.weak = append(c.weak, w)
	}
	for _, m := range t.missed[was.missed:] {
		m.onFinding += findings
		for i := range m.lines {
			m.lines[i] += weak
		}
		c.missed = append(c.missed, m)
	}
	c.out.Own = append(c.out.Own, t.out.Own[was.own:]...)
	c.mustUnread(t.out.Unread[was.unread:])
	c.out.RunShown = append(c.out.RunShown, t.out.RunShown[was.shown:]...)
	c.built, c.lines = adopted(c.built, t.built), adopted(c.lines, t.lines)
	c.ruled, c.reads = adopted(c.ruled, t.ruled), adopted(c.reads, t.reads)
	c.off, c.asBuilt = adopted(c.off, t.off), adopted(c.asBuilt, t.asBuilt)
	c.bare, c.found = adopted(c.bare, t.bare), adopted(c.found, t.found)
	c.stricter, c.weakerSeen = adopted(c.stricter, t.stricter), adopted(c.weakerSeen, t.weakerSeen)
	c.gaps, c.unseen, c.uncompared = adopted(c.gaps, t.gaps), adopted(c.unseen, t.unseen), adopted(c.uncompared, t.uncompared)
}

// adopted is into with what from holds: into itself where it is a map, which
// others may hold too.
func adopted[M ~map[K]V, K comparable, V any](into, from M) M {
	if into == nil {
		return from
	}
	maps.Copy(into, from)
	return into
}

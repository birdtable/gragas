package root

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// screens is what the fake terminals took in a run: the standard output's and
// the standard error's, each scripted at no width and no colour.
type screens struct{ out, diag *porttest.World }

// attach gives p its two terminals. Every run in these tests is attached, so
// this is where a run with no argument list stops: a test says what it runs,
// [] for the bare command.
func attach(t *testing.T, p Process) (Process, screens) {
	t.Helper()
	if p.Args == nil {
		t.Fatal("Process.Args is nil: give the run its arguments, []string{} for the bare command")
	}
	s := screens{out: porttest.NewWorld(t), diag: porttest.NewWorld(t)}
	s.out.SeedTerminal(porttest.Term{})
	s.diag.SeedTerminal(porttest.Term{})
	// The working folder, holding no rulebook until a test seeds one.
	s.out.Seed(".", nil)
	for i, a := range p.Args {
		if a == "-C" && i+1 < len(p.Args) {
			s.out.Seed(p.Args[i+1], nil)
		}
	}
	// The run lock and the log lock record when they were taken.
	s.out.Instant(time.Unix(1_800_000_000, 0))
	// A Lock the test set is kept, over the world's own when it wraps one.
	set := p.World.Lock
	p.World = s.out.Ports()
	if w, ok := set.(lockWrapper); ok {
		w.wrap(p.World.Lock)
	}
	if set != nil {
		p.World.Lock = set
	}
	remote := p.World.Remote
	p.Remote = func(string) (port.Remote, error) { return remote, nil }
	medium := p.World.Medium
	p.Medium = func(string) (port.Medium, error) { return medium, nil }
	p.Diagnostics = s.diag.Ports().Terminal
	return p, s
}

// said is a screen as text, a block to a line, the closing word as the look
// draws it: word, sentence, then the line to type.
func said(s model.Screen) string {
	var b strings.Builder
	for _, blk := range s.Blocks() {
		switch x := blk.(type) {
		case model.Heading:
			b.WriteString(x.Text + "\n")
		case model.Reads:
			b.WriteString("reading " + x.What + "\n")
		case model.Table:
			for _, r := range x.Rows {
				b.WriteString(strings.Join(r, " ") + "\n")
			}
		case model.List:
			b.WriteString(strings.Join(x.Items, "\n") + "\n")
		case model.Copied:
			b.WriteString(strings.Join(x.Lines, "\n") + "\n")
		case model.Note:
			b.WriteString(x.Text + "\n")
		case model.DryRunFooter:
			b.WriteString("Add " + x.Flag + "\n")
		case model.Closing:
			b.WriteString(string(x.Word()) + " " + x.What() + "\n")
			for _, line := range x.Next() {
				b.WriteString(line + "\n")
			}
		}
	}
	return b.String()
}

// output is everything a person was shown on standard output: the lines said,
// then each screen.
func (s screens) output() string {
	var b strings.Builder
	for _, l := range s.out.Said {
		b.WriteString(l + "\n")
	}
	for _, sc := range s.out.Shown {
		b.WriteString(said(sc))
	}
	return b.String()
}

// closing is the word the last screen ended on, "" when none was shown.
func (s screens) closing() model.Word {
	if len(s.out.Shown) == 0 {
		return ""
	}
	bl := s.out.Shown[len(s.out.Shown)-1].Blocks()
	c, _ := bl[len(bl)-1].(model.Closing)
	return c.Word()
}

// cacheRun runs cache clear with args after it, under ctx, over a working
// folder whose journal holds a finished run old enough to remove and an open
// one: with --apply, a run that takes the run lock and records one change.
// set, when not nil, changes the run once its terminals are attached; a Lock
// it sets that wraps one is handed the world's own.
func cacheRun(ctx context.Context, t *testing.T, f *porttest.Fake, set func(*Process), args ...string) (int, screens, *strings.Builder) {
	t.Helper()
	p, out := process(t, f, append([]string{"cache", "clear"}, args...)...)
	p.Config.Settings, p.Config.StateDir = config.Defaults(), fakeState()
	p, sc := attach(t, p)
	sc.out.Instant(time.Unix(clock, 0))
	if set != nil {
		world := p.World.Lock
		set(&p)
		if w, ok := p.World.Lock.(lockWrapper); ok && p.World.Lock != world {
			w.wrap(world)
		}
	}
	j := &journalProcess{t: t, p: p, sc: sc, root: sc.out.Seed(".", map[string]string{"a.txt": "x"})}
	j.clearOld(context.WithoutCancel(ctx)) // seeding is no part of the run a cancelled ctx stops
	return Execute(ctx, j.p), sc, out
}

// execute runs p in process and returns its code and what it said on stdout.
func execute(ctx context.Context, t *testing.T, p Process) (code int, shown screens) {
	t.Helper()
	p, shown = attach(t, p)
	return Execute(ctx, p), shown
}

// executeSaid runs p in process and returns its code and everything it said,
// standard output first and then standard error.
func executeSaid(ctx context.Context, t *testing.T, p Process) (code int, said string) {
	t.Helper()
	code, sc := execute(ctx, t, p)
	return code, sc.output() + strings.Join(sc.diag.Said, "\n")
}

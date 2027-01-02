package coreapi

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

const sharedRule model.RuleID = "go.errors.9"

// turnsCheck is a check of tools with nothing placed yet, one row of the first
// tool standing already, and reads as its plugin calls' and programs' bounds.
func turnsCheck(reads *Reads, tools ...string) *placedCheck {
	c := &placedCheck{
		from:    toPlace{builds: tools},
		waiting: &ruleWaits{stood: map[model.RuleID]string{}},
		hooks:   &[]model.WiringLine{},
		rulesOf: func(string) (int, []model.RuleID) { return 0, nil },
		built:   nil,
		off:     map[string]bool{},
		asBuilt: map[string]bool{},
	}
	c.ask.Plugins.Reads = reads
	c.out.NotChecked = []model.NotChecked{{Tool: tools[0], Msg: "stood before the turns"}}
	return c
}

// leaves is a turn that writes one of each thing a turn writes.
func leaves(c *placedCheck, tool string) {
	c.differs(tool+".conf", tool+" differs", "place it again")
	c.weak = append(c.weak, weakerFound{tool: tool, onFinding: len(c.out.Findings) - 1})
	c.missed = append(c.missed, missedRule{rule: builtEntry{tool: tool}, onFinding: len(c.out.Findings), lines: []int{len(c.weak) - 1}})
	c.out.Own = append(c.out.Own, model.OwnEntry{Tool: tool, Key: "line"})
	c.out.RunShown = append(c.out.RunShown, tool+": run")
	c.asBuilt[tool+".conf"] = true
	c.unchecked(tool + " unchecked")
	c.standing(sharedRule, "the standing line")
	c.mustUnread([]model.RuleID{sharedRule, model.RuleID(tool)})
	if len(c.out.NotChecked) > 0 && c.out.NotChecked[0].Tool == tool {
		c.out.NotChecked[0].Msg += ", and said more by its turn"
	}
}

// left is what a check holds of its turns.
func left(c *placedCheck, looked bool, halt error) string {
	var weak, missed string
	for _, w := range c.weak {
		weak += fmt.Sprintf("%s@%d ", w.tool, w.onFinding)
	}
	for _, m := range c.missed {
		missed += fmt.Sprintf("%s@%d%v ", m.rule.tool, m.onFinding, m.lines)
	}
	return fmt.Sprintf("%+v\nweak %s\nmissed %s\nas built %v\nlooked %v, halt %v", c.out, weak, missed, c.asBuilt, looked, halt)
}

// oneCheck is what one check holds where each turn writes to it, one tool
// after another.
func oneCheck(t *testing.T, tools []string, job toolJob) string {
	t.Helper()
	c := turnsCheck(nil, tools...)
	looked, halt := true, error(nil)
	for _, tool := range tools {
		all, err := job(c, t.Context(), tool)
		looked, halt = looked && all, errors.Join(halt, err)
		c.second(fstest.MapFS{}, tool)
		c.above(fstest.MapFS{}, tool)
	}
	return left(c, looked, halt)
}

// checkInOrder runs the turns of tools, each ending only once the tool after
// it in ending has ended. A nil reads takes them one at a time, in the tools'
// order. With fewer processors than tools the turns end as they come, since a
// turn waiting for a later one would keep it from starting.
func checkInOrder(t *testing.T, reads *Reads, tools, ending []string, job toolJob) string {
	t.Helper()
	ended := map[string]chan struct{}{}
	for _, tool := range tools {
		ended[tool] = make(chan struct{})
	}
	forced := reads != nil && runtime.GOMAXPROCS(0) >= len(tools)
	c := turnsCheck(reads, tools...)
	looked, halt := c.eachToolBy(t.Context(), fstest.MapFS{}, func(turn *placedCheck, ctx context.Context, tool string) (bool, error) {
		all, err := job(turn, ctx, tool)
		for i, name := range ending {
			if forced && name == tool && i > 0 {
				<-ended[ending[i-1]]
			}
		}
		close(ended[tool])
		return all, err
	})
	return left(c, looked, halt)
}

// TestToolTurnsSayWhatOneToolAtATimeSays: whichever tool's turn ends first, and
// with no bounds to go side by side by, the check holds what one check holds
// that every turn writes to in turn, also where one tool's turn fails and halts.
// Risk: a check whose words, or whose judgement of a weaker line, change with
// the machine's load, or one tool's failure hiding what another found.
func TestToolTurnsSayWhatOneToolAtATimeSays(t *testing.T) {
	t.Parallel()
	tools := []string{"a", "b", "c"}
	job := func(c *placedCheck, _ context.Context, tool string) (bool, error) {
		if tool == "b" {
			c.unjudgedTool(tool, "b could not be run")
			return false, errors.New("b halts")
		}
		leaves(c, tool)
		return true, nil
	}
	want := oneCheck(t, tools, job)
	for name, c := range map[string]struct {
		reads  *Reads
		ending []string
	}{
		"ending in the tools' order": {NewReads(nil), tools},
		"ending in the other order":  {NewReads(nil), []string{"c", "b", "a"}},
		"with no bounds":             {nil, tools},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := checkInOrder(t, c.reads, tools, c.ending, job); got != want {
				t.Errorf("by turns:\n%s\none check:\n%s", got, want)
			}
		})
	}
}

// heldCount counts what is held at once, and the most it saw.
type heldCount struct {
	mu        sync.Mutex
	now, most int
}

// while counts one more over one call of work.
func (h *heldCount) while(work func()) {
	h.mu.Lock()
	h.now++
	h.most = max(h.most, h.now)
	h.mu.Unlock()
	work()
	h.mu.Lock()
	h.now--
	h.mu.Unlock()
}

// TestToolTurnsHoldTheCommandsBounds: a turn makes one plugin call at a time
// and its programs take the command's slots, those started side by side inside
// it too. So twelve tools never have more than four plugin calls or four
// programs going, and every turn ends, though each waits for its own programs.
// Risk: four turns of four calls each hold 4 GiB, or turns that wait for slots
// they hold themselves never end.
func TestToolTurnsHoldTheCommandsBounds(t *testing.T) {
	t.Parallel()
	var tools []string
	for i := range 12 {
		tools = append(tools, "tool-"+strconv.Itoa(i))
	}
	var calls, programs heldCount
	c := turnsCheck(NewReads(nil), tools...)
	looked, halt := c.eachToolBy(t.Context(), fstest.MapFS{}, func(turn *placedCheck, ctx context.Context, _ string) (bool, error) {
		calls.while(runtime.Gosched)
		runner := boundedRunner{StepRunner: countedRunner{held: &programs}, programs: turn.ask.Plugins.Reads.programs}
		errs := make([]error, 2*mostAtOnce)
		sideBySide(len(errs), func(i int) { _, errs[i] = runner.Run(ctx, 1, i, plugin.Step{}) })
		calls.while(runtime.Gosched)
		return true, errors.Join(errs...)
	})
	if !looked || halt != nil {
		t.Errorf("looked %v, halt %v", looked, halt)
	}
	if calls.most > mostAtOnce || programs.most > mostAtOnce {
		t.Errorf("%d plugin calls and %d programs at once, want at most %d of each", calls.most, programs.most, mostAtOnce)
	}
}

type countedRunner struct {
	port.StepRunner
	held *heldCount
}

func (r countedRunner) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	r.held.while(runtime.Gosched)
	return plugin.Result{}, nil
}

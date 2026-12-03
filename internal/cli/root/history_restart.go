package root

import (
	"context"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// historyRestart is `gragas history restart`: history.jsonl begins again at
// one restart entry, from a book check ends done on, so the history can go
// public with none of the old lines. A replay of its line by guard staged
// reads the commit's tree alone, and is not held to check again.
func (s *session) historyRestart(ctx context.Context) *cobra.Command {
	var (
		reason string
		d      decision
	)
	c := &cobra.Command{
		Use:   "restart",
		Short: "Begin the history again at one restart entry",
		Long: `Replace history.jsonl with one restart entry, so the
history can go public with none of its old lines. It is made
only from a rulebook gragas check ends done on. The entry
names the old history's last entry, the digests of the
rulebook's files and of ids.lock, which is kept as it is,
the engine, the reason and the decision. It carries forward
the statement digests migrate recorded.

A branch made before the restart is refused by check: make
it again from the restart, and run its commands there.

  gragas history restart --reason "the book goes public" --decision go-public
  gragas history restart --reason "the book goes public" --decision go-public --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{writes: "with --apply"},
	}
	c.RunE = func(_ *cobra.Command, args []string) error {
		asks := append([]prompted{{flag: "--reason", ask: "Why does the history begin again, on one line?", to: &reason}}, d.questions()...)
		if code, ok := s.asked(ctx, c, asks); !ok {
			return exitErr(code)
		}
		req := model.RestartHistory{Reason: reason, Why: d.why()}
		return exitErr(s.ruleChange(ctx, c, args, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
			var check *coreapi.CheckAsk
			if s.capture == nil {
				check = &coreapi.CheckAsk{Root: ask.Root, BaseRef: s.p.Config.BaseRef, NamesFile: s.p.Config.NamesFile, Replay: s.replayer(),
					OpenHistory: func() (port.History, error) { return s.p.History("check") }}
			}
			// the restart entry names the engine by its version alone, as a
			// migrate entry does: no commit, no toolchain
			ask.Engine = s.build.Version
			return coreapi.HistoryRestart(ctx, w, ask, check, req)
		}))
	}
	c.Flags().StringVar(&reason, "reason", "", reasonUsage)
	d.flags(c)
	c.Flags().BoolVar(&s.applied, "apply", false, "Write the files")
	return c
}

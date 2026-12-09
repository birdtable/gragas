package root

// The questions of the project form at a terminal (S67): init asks only what
// the files cannot tell. What is given by a flag is never asked again, and
// off a terminal nothing is asked, so the form's own check refuses the missing
// answer by the flag that gives it. Each question names its flag
// (cli.environment.14), and the kinds the files show are offered ticked.

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// askProject fills in, by asking, the answers of form that no flag gave. It
// asks nothing when nobody can answer. A question that is not answered is
// left empty, and the form's check names its flag.
func (s *session) askProject(ctx context.Context, cmd *cobra.Command, root model.Root, f *initFlags) (versionAsked bool) {
	if !s.canAsk() {
		return false
	}
	ask := func(to *string, flag, question string) {
		if *to != "" {
			return
		}
		if got, ok := s.askFor(ctx, cmd, question, flag); ok {
			*to = got
		}
	}
	ask(&f.rulebook, "--rulebook", "The short name of the rulebook this project follows")
	ask(&f.source, "--from", "Where the release is fetched from")
	if !cmd.Flags().Changed("version") {
		got, ok := s.askFor(ctx, cmd, "The release's version, as 1.0.0", "--version")
		if ok {
			f.version, versionAsked = got, true
		}
	}
	ask(&f.contentHash, "--content-hash", "The hash the release's tree must have, t2: and 64 hex digits, as its maintainer states it")
	if len(f.parts) == 0 {
		if got, ok := s.askFor(ctx, cmd, "The parts of the rulebook to follow, comma separated", "--parts"); ok {
			f.parts = splitList(got)
		}
	}
	if len(f.kinds) == 0 {
		f.kinds = s.askKinds(ctx, cmd, root)
	}
	return versionAsked
}

// askKinds asks for the kinds of the project's files, offering the kinds its
// files show: an empty answer keeps them.
func (s *session) askKinds(ctx context.Context, cmd *cobra.Command, root model.Root) []string {
	found, err := coreapi.DetectKinds(s.p.World, root)
	if err != nil {
		found = nil
	}
	question := "The kinds of your files, comma separated"
	if len(found) > 0 {
		question += "; the files show " + strings.Join(found, ", ") + ", and an empty answer keeps them"
	}
	form, err := newForm(cmd, question, "--kinds")
	if err != nil {
		s.die("%v", err)
		return found
	}
	got, err := s.p.World.Terminal.Ask(ctx, form.Prompt())
	if err != nil && !errors.Is(err, io.EOF) {
		return found
	}
	if got = strings.TrimSpace(got); got == "" {
		return found
	}
	return splitList(got)
}

// splitList is a comma-separated answer as its words, none empty.
func splitList(s string) []string {
	var out []string
	for w := range strings.SplitSeq(s, ",") {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

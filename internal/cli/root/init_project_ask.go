package root

// The questions of the project form at a terminal (S67): init asks only what
// the files cannot tell. What is given by a flag is never asked again, and
// off a terminal nothing is asked, so the form's own check refuses the missing
// answer by the flag that gives it. Each question names its flag
// (cli.environment.14).

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
)

// askProject fills in, by asking, the answers of form that no flag gave. It
// asks nothing when nobody can answer. A question that is not answered is
// left empty, and the form's check names its flag.
func (s *session) askProject(ctx context.Context, cmd *cobra.Command, f *initFlags, read readChoices) (versionAsked bool) {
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
	ask(&f.contentHash, "--content-hash", "The hash the release's tree must have, t2: and 64 hex digits; leave it empty when the tag's message states it, or to be shown the one a versions folder computes")
	if len(f.parts) == 0 {
		f.parts = s.askParts(ctx, cmd, *f, read)
	}
	if len(f.kinds) == 0 {
		f.kinds = s.askKinds(ctx, cmd)
	}
	return versionAsked
}

// askKinds asks for the kinds of the project's files, offering none ticked: the
// kinds a project's files show are the tags the rulebook's tag matchers give,
// and they are read once the project's contexts hold tags (g16.8a), where a
// pre-tick of this question attaches.
func (s *session) askKinds(ctx context.Context, cmd *cobra.Command) []string {
	got, ok := s.askFor(ctx, cmd, "The kinds of your files, comma separated", "--kinds")
	if !ok {
		return nil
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

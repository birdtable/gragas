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

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// askProject fills in, by asking, the answers of form that no flag gave. It
// asks nothing when nobody can answer. A question that is not answered is
// left empty, and the form's check names its flag. The answers come back by
// flag, as commandArgv fills them in, so the plan's lines say what was
// answered; an answer a flag or a replaced pin gave is not among them. The
// error is of a release that asks for a newer gragas: its parts and kinds are
// not asked for.
func (s *session) askProject(ctx context.Context, cmd *cobra.Command, f *initFlags, read readChoices, follow func()) (map[string][]string, error) {
	answered := map[string][]string{}
	if !s.canAsk() {
		return answered, nil
	}
	ask := func(to *string, flag, question string) {
		if got, ok := s.askFor(ctx, cmd, question, "--"+flag); ok {
			*to, answered[flag] = got, []string{got}
		}
	}
	unnamed := f.rulebook == ""
	if unnamed {
		ask(&f.rulebook, "rulebook", "The short name of the rulebook this project follows")
	}
	if f.source == "" {
		ask(&f.source, "from", "Where the release is fetched from")
	}
	if unnamed {
		follow() // only a release of a named rulebook can be read
	}
	if !cmd.Flags().Changed("version") {
		ask(&f.version, "version", "The release's version, as 1.0.0")
	}
	if f.contentHash == "" {
		ask(&f.contentHash, "content-hash", "The hash the release's tree must have, t2: and 64 hex digits; leave it empty when the tag's message states it, or to be shown the one a versions folder computes")
	}
	if read != nil && (len(f.parts) == 0 || len(f.kinds) == 0) {
		_, err := read(*f, f.kinds)
		if _, _, older := coreapi.NewerEngine(err); older {
			return answered, err
		}
	}
	if len(f.parts) == 0 {
		if f.parts = s.askParts(ctx, cmd, *f, read); len(f.parts) > 0 {
			answered["parts"] = f.parts
		}
	}
	if len(f.kinds) == 0 {
		if f.kinds = s.askKinds(ctx, cmd, *f, read); len(f.kinds) > 0 {
			answered["kinds"] = f.kinds
		}
	}
	return answered, nil
}

// askKinds asks for the kinds of the project's files, offering none ticked: the
// kinds a project's files show are the tags the rulebook's tag matchers give,
// and they are read once the project's contexts hold tags, where a
// pre-tick of this question attaches.
//
// The release's kinds are listed before the question, with those the tracked
// files show as a proposal, and a release with none is asked nothing. The tags
// of other dimensions that the files show are named with them, or alone. An
// empty answer stays empty.
//
// An answer with a kind the release does not have is said, as the plan would
// say it, and the question asked again; an empty one gives none. A release that
// cannot be read judges no answer here, and ends the plan.
func (s *session) askKinds(ctx context.Context, cmd *cobra.Command, f initFlags, read readChoices) []string {
	if read != nil {
		if got, err := read(f, nil); err == nil {
			has := got.Kinds()
			if len(has) == 0 {
				s.seeOtherTags(ctx, got)
				return nil
			}
			s.sayReport("The release's kinds: " + strings.Join(has, ", "))
			s.seeOtherTags(ctx, got)
			s.sayReport("Name every kind a package of the project has: one package narrows them with kinds: [<kind>] in its " +
				config.ProjectPath(config.ProjectManifest, "") + ", and never adds one")
		}
	}
	for {
		answer, ok := s.askFor(ctx, cmd, "The kinds of your files, comma separated", "--kinds")
		if !ok {
			return nil
		}
		kinds := splitList(answer)
		if read == nil {
			return kinds
		}
		got, err := read(f, nil)
		if err != nil {
			return kinds
		}
		unknown := got.UnknownKinds(coreapi.ProjectInit{Rulebook: f.rulebook, Version: f.version, Kinds: kinds})
		if unknown == "" {
			return kinds
		}
		s.sayReport(unknown)
	}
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

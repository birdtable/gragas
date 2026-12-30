package root

// The questions of the project form at a terminal (S67): init asks only what
// the files cannot tell. What is given by a flag is never asked again, and
// off a terminal nothing is asked, so the form's own check refuses the missing
// answer by the flag that gives it. Each question names its flag
// (cli.environment.14).

import (
	"context"
	"errors"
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
	if cmd.Flags().Changed("tags") {
		return answered, nil // the whole list is given
	}
	if read != nil && (len(f.parts) == 0 || len(f.kinds) == 0) {
		_, err := read(*f, f.kinds)
		if _, _, older := coreapi.NewerEngine(err); older {
			return answered, err
		}
	}
	asked := false
	if len(f.parts) == 0 {
		f.parts = s.askParts(ctx, cmd, *f, read)
		asked = len(f.parts) > 0
	}
	if len(f.kinds) == 0 && len(f.others) == 0 {
		given := s.askOthers(ctx, cmd, *f, read)
		f.takeTags(given)
		asked = asked || len(given) > 0
	}
	if asked {
		answered["tags"] = f.allTags()
	}
	return answered, nil
}

// askOthers asks for the tags of the project that are no part, and answers
// them as a pin writes them: those the tracked files show are suggested, an
// empty answer keeps them and none takes none. A release that declares no such
// tag is asked nothing.
//
// An answer with a tag the release does not declare is said, as the plan would
// say it, and the question asked again. A release that cannot be read judges no
// answer here, and ends the plan.
func (s *session) askOthers(ctx context.Context, cmd *cobra.Command, f initFlags, read readChoices) []string {
	var suggested []string
	var got coreapi.ProjectChoices
	unread := errors.New("no release")
	if read != nil {
		got, unread = read(f, nil)
	}
	if unread == nil {
		has := got.OtherTags()
		if len(has) == 0 {
			return nil
		}
		s.sayReport("The release's other tags: " + strings.Join(has, ", "))
		suggested, _ = s.seeOtherTags(ctx, got)
		s.sayReport("Name every tag a package of the project has: one package narrows its kinds with kinds: [<kind>] in its " +
			config.ProjectPath(config.ProjectManifest, "") + ", and never adds one")
	}
	for {
		answer, ok := s.askFor(ctx, cmd, "The other tags of your project, as kind:cli,language:go, comma separated; an empty answer keeps the suggested ones, and none takes none", "--tags")
		if !ok {
			return suggested
		}
		if answer == "none" {
			return nil
		}
		tags := splitList(answer)
		if unread != nil {
			return tags
		}
		unknown := got.UnknownTags(tags)
		if unknown == "" {
			return tags
		}
		s.sayReport(unknown)
	}
}

// splitList is the words of s, parted at commas, without the empty ones.
func splitList(s string) []string {
	var out []string
	for w := range strings.SplitSeq(s, ",") {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

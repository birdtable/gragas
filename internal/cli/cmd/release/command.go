// Package release is the release command: it plans a rulebook's release
// folder from the rulebook, the folder of the release before it and the
// owner's built inputs, and states the folder's fingerprint; with --apply it
// writes the folder to <releases>/<version>/. It reads git's HEAD only where a
// row of checkers.jsonl names its tests, and writes nothing to git: it never
// commits, tags or pushes. Its mode release tag stores a folder it wrote in
// the rulebook's repository as one commit and the annotated tag
// v<version>, and pushes nothing. Its mode release review records in
// history.jsonl that an owner read the built files of one checker.
package release

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of the commands.
const Order = 260

// Row is the one declaration of release (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "release", Then: []string{"tag", "review"}, Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Write the rulebook's release folder and print its fingerprint",
		Examples: [2]kit.Example{
			{Line: "gragas release --releases <path>", Does: "show the plan"},
			{Line: "gragas release --releases <path> --apply", Does: "write the folder"},
		},
		Writes:   []string{"<releases>/<version>/", "the version and the tested set in the rulebook, and a line of history.jsonl (release)", "the tag v<version> and its commit (release tag)", "a line of history.jsonl (release review)"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady, model.Busy},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var req model.ReleaseRequest
	c := &cobra.Command{
		Use:   "release",
		Short: "Write the rulebook's release folder and print its fingerprint",
		Long: `Plan the rulebook's release folder and state its fingerprint, the
treesum of the folder: the one name for its bytes. The plan states the
version, the changelog entry, the proof, an overlay's chain, each owner
input with its digest, and the fingerprint the folder will have. --apply writes the
folder to <releases>/<version>/; a version written already is refused.

The version is computed from the previous release, read from the
folder it was written to (--previous), never from the repository's
history. A first release takes the version the rulebook declares.

An overlay is released over the parent it pins: its release says what
the two make together, and is refused where they set one entry
differently and no tightening or exclusion says which holds. Without
--apply nothing is fetched, so a parent that was never fetched ends
the run not ready.

The folder holds rulebook.json and the rulebook's other files as it
keeps them, changelog.json (every release so far), health.json,
health-resolved.json for an overlay (the numbers over its parent),
proof.json, the rule maps, the presets, the plugins'
manifests and modules, the pairs, and the owner's inputs: the package
file at its root, each built checker under checkers/<name>/ and the Go
analyzers' source under checkers/go-analyzers/. No fingerprint file is
written: the fingerprint is printed.

A built checker is held to two things, and either refuses the release.
Each file --checkers holds for it stands in checkers/<name>/ at the same
path with the same bytes, and where that folder has a dist, each file of it
is given. And every binding that names it is proven: proof.json holds a
current cell that passes, which gragas prove --apply writes. A binding at
severity off, of a retired rule or judged by a review asks for none. A row
with from is held to neither, and nor is the row go-analyzers.

release reads git's HEAD only where a row of checkers.jsonl names its
tests, and writes nothing to git. gragas release tag <folder> then stores
the folder in the rulebook's repository as one commit and the tag
v<version>; pushing the tag is yours.

  gragas release --releases ../releases
  gragas release --releases ../releases --previous ../releases/1.3.0 \
    --checkers dist/checkers --go-analyzers analyzers --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return s.Exit(s.Release(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.Bool("apply", false, "Write the files")
	f.StringVar(&req.Releases, "releases", "", "The folder releases are written in; the release goes to <releases>/<version>/")
	f.StringVar(&req.Previous, "previous", "", "The folder the last release was written to; leave it out for a first release")
	f.StringVar(&req.Package, "package", "", "The package file, held at the folder's root")
	f.StringVar(&req.Checkers, "checkers", "", "The folder of the built checkers, one folder for each row of checkers.jsonl")
	f.StringVar(&req.GoAnalyzers, "go-analyzers", "", "The folder of the Go analyzers' source, held under checkers/go-analyzers/")
	c.AddCommand(tag(s), review(s))
	return c
}

// tag is release tag: the folder release --apply wrote, stored in the
// rulebook's repository as one commit and its annotated tag.
func tag(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "tag <folder>",
		Short: "Tag a release folder in the rulebook's repository",
		Long: `Store the release folder in the rulebook's repository as one
commit, whose tree is the folder's files and whose parent is the
commit HEAD names (none when there is no commit yet), and the
annotated tag v<version> on it. The version is the one the folder's
rulebook.json states; a folder that is not a release is refused, as a
fetch refuses it. The tag's message is

  release <name> <version>

  fingerprint: <fingerprint>

with the fingerprint recomputed from the folder, never read from a
file in it: gragas init pins the tag by it. Author, committer and
tagger are the identity git config sets; with none set the step is
not ready and names what is missing. A tag of that name already
there is refused, and it is never moved. The step changes no work
tree, branch or HEAD, runs no git hook, signs nothing and pushes
nothing: pushing the tag is yours. Without --apply it says the tag
and writes nothing.

  gragas release tag ../releases/1.4.0
  gragas release tag ../releases/1.4.0 --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{kit.Writes: "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.ReleaseTag(cmd.Context(), cmd, args[0]))
	}
	c.Flags().Bool("apply", false, "Write the files")
	return c
}

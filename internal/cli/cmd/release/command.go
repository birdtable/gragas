// Package release is the release command: it plans a rulebook's release
// folder from the rulebook, the folder of the release before it and the
// owner's built inputs, and states the folder's fingerprint; with --apply it
// writes the folder to <out>/<version>/. It makes no git call: it never
// commits, tags or pushes.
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
		Name: "release", Order: Order, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Write the rulebook's release folder and print its fingerprint",
		Examples: [2]kit.Example{
			{Line: "gragas release --out <folder> --previous <folder>/<last>", Does: "show the plan"},
			{Line: "gragas release --out <folder> --previous <folder>/<last> --apply", Does: "write the folder"},
		},
		Writes:   []string{"<out>/<version>/"},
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
version, the changelog entry, the proof, each owner input with its
digest, and the fingerprint the folder will have. --apply writes the
folder to <out>/<version>/; a version written already is refused.

The version is computed from the previous release, read from the
folder it was written to (--previous), never from the repository's
history. A first release takes the version rulebook.yaml declares.

The folder holds bundle.json, changelog.json (every release so far),
health.json, proof.json, the rule maps, the presets, the plugins'
manifests and modules, the pairs, and the owner's inputs: the package
file at its root, each built checker under checkers/<name>/ and the Go
analyzers' source under checkers/go-analyzers/. No fingerprint file is
written: the fingerprint is printed.

release makes no git call. Committing, tagging and publishing the
folder are yours.

  gragas release --out ../releases
  gragas release --out ../releases --previous ../releases/1.3.0 \
    --package dist/package.json --checker house-eslint=dist/eslint \
    --go-analyzers analyzers --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return s.Exit(s.Release(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.Bool("apply", false, "Write the folder")
	f.StringVar(&req.Out, "out", "", "The folder releases are written in; the release goes to <out>/<version>/")
	f.StringVar(&req.Previous, "previous", "", "The folder the last release was written to; leave it out for a first release")
	f.StringVar(&req.Package, "package", "", "The package file, held at the folder's root")
	f.StringArrayVar(&req.Checkers, "checker", nil, "A built checker as name=folder, held under checkers/<name>/; repeat it for each")
	f.StringVar(&req.GoAnalyzers, "go-analyzers", "", "The folder of the Go analyzers' source, held under checkers/go-analyzers/")
	return c
}

// Package fetch is the fetch command: it fetches the release a project's
// pin names into the releases cache, and keeps the copy only when its tree
// has the pin's content hash. Without --apply it reads the cache alone and
// says what it would do. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package fetch

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 455

// applyLine is the line that fetches.
const applyLine = "gragas fetch --apply"

// Row is the one declaration of fetch.
func Row() kit.Command {
	return kit.Command{
		Name: "fetch", Order: Order, Spec: true,
		Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Fetch the rulebook release the project's pin names",
		Examples: [2]kit.Example{
			{Line: "gragas fetch", Does: "say what it would fetch"},
			{Line: "gragas fetch --apply", Does: "fetch it"},
		},
		Writes:   []string{"the releases cache"},
		Exits:    []model.Word{model.Done, model.Refused, model.NotReady},
		JSONKind: "fetch",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "fetch",
		Short: "Fetch the rulebook release the project's pin names",
		Long: `Fetches the release of the rulebook the project's pin
names, by its version, into the releases cache of this
account, and keeps it only when its files have the pin's
content hash. A copy already there with that hash is left
as it is. A copy changed since it was fetched is removed
and fetched again. A release with another hash is removed
and refused. A pin with a version and no content_hash yet
is fetched to say the line to add, and nothing is kept:
fetch never writes the pin. Without --apply it reads the
cache alone, reaches no network and changes nothing.

  gragas fetch
  gragas fetch --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{kit.Writes: "with --apply"},
		RunE:        func(c *cobra.Command, _ []string) error { return s.Exit(run(c, s)) },
	}
	c.Flags().BoolVar(s.ApplyFlag(), "apply", false, "Write the files")
	return c
}

func run(c *cobra.Command, s kit.Session) int {
	if !s.Applying() {
		got, err := s.FetchPlan(c.Context())
		if err != nil {
			return ended(s, err)
		}
		return planned(s, got)
	}
	got, err := s.Fetch(c.Context())
	if err != nil {
		return ended(s, err)
	}
	return fetched(s, got)
}

// planned ends a dry run on what --apply would do.
func planned(s kit.Session, f model.Fetch) int {
	s.Data(f)
	var items []string
	switch f.State {
	case model.FetchFolder, model.FetchHeld, model.FetchPlaced:
		return s.End(kit.Ending{Word: model.Done, What: nothing(f)})
	case model.FetchMissing:
		items = []string{s.Change("fetch", release(f)+" into the releases cache")}
	case model.FetchChanged:
		items = []string{s.Change("remove", "the cached copy of "+release(f)+", whose files have the content hash "+f.Sum+" and not the pin's "+f.ContentHash),
			s.Change("fetch", release(f)+" into the releases cache again")}
	case model.FetchFirst:
		items = []string{s.Change("fetch", release(f)+" to say its content hash, and keep nothing")}
	}
	return s.End(kit.Ending{Word: model.Done, What: "nothing was fetched yet, the lines above are the plan", Next: applyLine,
		Lead: []model.Block{model.List{Items: items}, model.DryRunFooter{Flag: "--apply"}}})
}

// fetched ends a run with --apply on what it did.
func fetched(s kit.Session, f model.Fetch) int {
	s.Data(f)
	switch f.State {
	case model.FetchPlaced:
		var items []string
		if f.Again {
			items = append(items, s.Change("remove", "the cached copy of "+release(f)+", which had changed"))
		}
		items = append(items, s.Change("fetch", release(f)+" into the releases cache"))
		return s.End(kit.Ending{Word: model.Done, What: release(f) + " is fetched, and its files have the pin's content hash " + f.ContentHash,
			Lead: []model.Block{model.List{Items: items}}})
	case model.FetchFirst:
		return s.End(kit.Ending{Word: model.Done,
			What: fmt.Sprintf("%s has the content hash %s, and nothing was kept: add the line above to %s, below version, and run %s", release(f), f.Sum, f.Pin, applyLine),
			Lead: []model.Block{model.Note{Text: fmt.Sprintf("content_hash: %q", f.Sum)}}})
	case model.FetchFolder, model.FetchMissing, model.FetchHeld, model.FetchChanged:
	}
	return s.End(kit.Ending{Word: model.Done, What: nothing(f)})
}

// nothing is what a run with nothing to do says.
func nothing(f model.Fetch) string {
	if f.State == model.FetchFolder {
		return "nothing to fetch: " + f.Pin + " names a folder of the repository, not a release"
	}
	return "nothing to do: " + release(f) + " is fetched, and its files have the pin's content hash"
}

// release names the release f is about.
func release(f model.Fetch) string {
	return fmt.Sprintf("release %s of %s from %s", f.Version, f.Rulebook, f.Source)
}

// ended ends a run whose fetch did not answer: a release refused, a project
// not ready, or a read or fetch that failed. A project not ready names the
// line to type, as every refusing word must: the edit for a pin that did not
// load, else gragas version.
func ended(s kit.Session, err error) int {
	if ref, ok := coreapi.AsRefusal(err); ok {
		return s.End(kit.Ending{Word: ref.Word(), What: ref.Observed(), Next: ref.Hint()})
	}
	if said, ok := errors.AsType[kit.Said](err); ok {
		return s.End(kit.Ending{Word: model.Failed, What: said.What})
	}
	if errors.Is(err, coreapi.ErrNotReady) {
		again := "gragas fetch"
		if s.Applying() {
			again = applyLine
		}
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, again), "gragas version")})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the release could not be fetched: " + err.Error()})
}

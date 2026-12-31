// Package fetch is the fetch command: it fetches the release a project's
// pin names into the releases cache, and keeps the copy only when its tree
// has the lock's fingerprint; in a rulebook, the release its parent pin
// names, held to the pin as every command reads it. Without --apply it reads
// the cache alone and says what it would do. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package fetch

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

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
		Context: kit.InBoth, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Fetch the rulebook release a project's pin or a rulebook's parent names",
		Examples: [2]kit.Example{
			{Line: "gragas fetch", Does: "say what it would fetch"},
			{Line: "gragas fetch --apply", Does: "fetch it"},
		},
		Writes:   []string{"the releases cache", "in a project, or a rulebook that pins a parent, this machine's state file, .gragas/state.json"},
		Exits:    []model.Word{model.Done, model.Refused, model.NotReady},
		JSONKind: "fetch",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "fetch",
		Short: "Fetch the rulebook release a project's pin or a rulebook's parent names",
		Long: `Fetches the release of the rulebook the project's pin
names into the releases cache of this account: the one
the lock holds, kept only when its files have the lock's
fingerprint. A copy already there with it is left as it
is. A copy changed since it was fetched is removed and
fetched again. A release with another hash is removed and
refused, as is one whose tag states another rulebook,
version or fingerprint. Where the pin names another
version than the lock, that release is fetched too, and
kept only when its tag states its fingerprint. With no
lock nothing is fetched. A pin of several rulebooks has
each one's release fetched so, held to its own entry of
the lock, and each one's withdrawn list read. Fetch
writes no file of the project. Then it reads the rulebook's withdrawn list at the tip of its source, warns when it
withdraws the pinned release, and keeps the releases it
withdraws in this machine's state file. A list that takes
back a withdrawal kept there is refused.

In a rulebook, it fetches the release of the base that
rulebook.json names, held to base.fingerprint; with none
written it names the one the release has. Then it reads the
base's withdrawn list at the tip of its source, and warns when
it withdraws that release. A release refused is not kept.
Without --apply it reads the cache alone, reaches no network
and changes nothing.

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
	var items, same []string
	for _, one := range each(f) {
		changes := plan(s, one)
		if len(changes) == 0 {
			same = append(same, nothing(one))
		}
		items = append(items, changes...)
	}
	if len(items) == 0 {
		return s.End(kit.Ending{Word: model.Done, What: strings.Join(same, "; ")})
	}
	return s.End(kit.Ending{Word: model.Done, What: "nothing was fetched yet, the lines above are the plan", Next: applyLine,
		Lead: []model.Block{model.List{Items: items}, model.DryRunFooter{Flag: "--apply"}}})
}

// each are the releases of f: its own, and those of the pin's later rulebooks.
func each(f model.Fetch) []model.Fetch {
	return append([]model.Fetch{f}, f.Further...)
}

// plan are the changes --apply would make for the one release f, none when
// there is nothing to do.
func plan(s kit.Session, f model.Fetch) []string {
	var items []string
	switch f.State {
	case model.FetchHeld:
	case model.FetchFolder, model.FetchPlaced, model.FetchNone:
		return nil
	case model.FetchMissing:
		items = []string{s.Change("fetch", release(f)+" into the releases cache")}
	case model.FetchChanged:
		removed := "the cached copy of " + release(f) + ", whose files have the content hash " + f.Sum + " and not " + f.ContentHash
		if f.Sum == "" {
			removed = "the cached copy of " + release(f) + ", which its check refuses: " + f.Why
		}
		items = []string{s.Change("remove", removed),
			s.Change("fetch", release(f)+" into the releases cache again")}
	case model.FetchFirst:
	}
	if p := f.Pinned; p != nil && p.State == model.FetchChanged {
		items = append(items, s.Change("remove", "the cached copy of release "+p.Version+", which the pin names and which is not what its tag states"))
	}
	if p := f.Pinned; p != nil && (p.State == model.FetchMissing || p.State == model.FetchChanged) {
		items = append(items, s.Change("fetch", "release "+p.Version+", which the pin names, into the releases cache"))
	}
	return items
}

// fetched ends a run with --apply on what it did.
func fetched(s kit.Session, f model.Fetch) int {
	s.Data(f)
	var (
		items []string
		lead  []model.Block
		said  []string
	)
	for _, one := range each(f) {
		what := nothing(one)
		if one.State == model.FetchPlaced {
			if one.Again {
				items = append(items, s.Change("remove", "the cached copy of "+release(one)+", which had changed"))
			}
			items = append(items, s.Change("fetch", release(one)+" into the releases cache"))
			what = release(one) + " is fetched, and its files have the content hash " + one.ContentHash + held(one)
		}
		said = append(said, what+pinned(one))
		lead = append(lead, withdrawn(one)...)
	}
	if len(items) > 0 {
		lead = append([]model.Block{model.List{Items: items}}, lead...)
	}
	return s.End(kit.Ending{Word: model.Done, What: strings.Join(said, "; "), Lead: lead})
}

// pinned says what a run did with the release a bumped pin names.
func pinned(f model.Fetch) string {
	p := f.Pinned
	switch {
	case p == nil:
		return ""
	case p.State == model.FetchFirst:
		return ". The pin names release " + p.Version + ", whose tag states no fingerprint: it could not be held, and this run kept nothing of it"
	case p.State == model.FetchHeld:
		return ". The pin names release " + p.Version + ", which is in the cache and matches what its tag states; until upgrade takes it, only check and status read it, for its publishers' checks"
	}
	return ". The pin names release " + p.Version + ", which is fetched too and matches what its tag states; until upgrade takes it, only check and status read it, for its publishers' checks"
}

// withdrawn are the lines a run with --apply says of the withdrawn list: a
// warning when it withdraws the pin's release and one when it says the
// rulebook is archived, which names the successor, the commit it was read at and,
// for a list read from the cache, how old it is, and the line that says it
// does not speak for this machine when it does not. A live tip with no list
// says nothing of it; a kept one says it is from the cache and how old.
func withdrawn(f model.Fetch) []model.Block {
	w := f.Withdrawn
	if w == nil {
		return nil
	}
	var out []model.Block
	if r := w.Release; r != nil {
		out = append(out, model.Note{Text: fmt.Sprintf("warning: release %s of %s is withdrawn, since %s: %s", f.Version, f.Rulebook, r.Date, r.Reason)})
	}
	if a := w.Archived; a != nil {
		out = append(out, model.Note{Text: fmt.Sprintf("warning: the rulebook %s is archived, since %s, with the successor %q: it takes no further changes", f.Rulebook, a.Date, a.Successor)})
	}
	switch {
	case w.Commit == "":
	case !w.Cached:
		out = append(out, model.Note{Text: "withdrawn list as of " + w.Commit})
	case w.LastFetch == "":
		out = append(out, model.Note{Text: fmt.Sprintf("withdrawn list as of %s, from the cache: %s %s, and no fetch on this machine has reached it", w.Commit, f.Source, cmp.Or(w.Unread, "could not be reached"))})
	default:
		out = append(out, model.Note{Text: fmt.Sprintf("withdrawn list as of %s, from the cache: %s %s, and the last fetch that reached it was on %s, %s ago",
			w.Commit, f.Source, cmp.Or(w.Unread, "could not be reached"), w.LastFetch, model.Plural(w.Days, "day"))})
	}
	if w.NotChecked != "" {
		out = append(out, model.Note{Text: w.NotChecked})
	}
	return out
}

// nothing is what a run with nothing to do says.
func nothing(f model.Fetch) string {
	switch f.State {
	case model.FetchFolder:
		return "nothing to fetch: " + f.Pin + " names a folder of the repository, not a release"
	case model.FetchNone:
		return "nothing to fetch: " + f.Pin + " names no base"
	case model.FetchMissing, model.FetchHeld, model.FetchChanged, model.FetchPlaced, model.FetchFirst:
	}
	return "nothing to do: " + release(f) + " is fetched, and its files have the content hash it is held to" + held(f)
}

// held is what a base's release is held to beside its content hash.
func held(f model.Fetch) string {
	if !f.Base {
		return ""
	}
	return " and match its fingerprint"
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
		return s.End(kit.Ending{Word: ref.Word(), What: ref.Observed(), Steps: ref.Steps()})
	}
	if said, ok := errors.AsType[kit.Said](err); ok {
		return s.End(kit.Ending{Word: model.Failed, What: said.What, Steps: said.Steps})
	}
	if errors.Is(err, coreapi.ErrNotReady) {
		again := "gragas fetch"
		if s.Applying() {
			again = applyLine
		}
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, again, s.Line), coreapi.NextOf(err, ""), "gragas version")})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the release could not be fetched: " + err.Error(), Steps: model.StepsOf(err)})
}

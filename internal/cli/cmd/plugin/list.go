package plugin

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// listCmd is gragas plugin list.
func listCmd(s kit.Session) *cobra.Command {
	var field string
	c := &cobra.Command{
		Use:   "list [name[@version] --field digest]",
		Short: "List the installed plugins and whether each is approved",
		Long: `Lists the plugins the rulebook's plugin lock names, by name and then
version: the tool each serves, the digest of the bundle as it lies on disk,
and whether that digest is approved on this machine. A bundle that changed
since it was locked, or whose manifest is refused, is listed with a note and
is not approved. It reads the bundles and the approvals and changes nothing;
a lock, a bundle or a record of approvals it cannot read ends the run failed,
and is never shown as unapproved.

With a name and --field digest it prints that one bundle's digest alone on one
line, for a script to read, and refuses a name the lock does not hold, or holds
at two versions when none is given, and a bundle the listing has a note on.

  gragas plugin list
  gragas plugin list --json
  gragas plugin list lint-a --field digest`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			one := len(args) > 0 || c.Flags().Changed("field")
			if one {
				if why := oneFieldAsked(s, args, field); why != "" {
					return s.Exit(s.End(kit.Ending{Word: model.Refused, What: why, Next: "gragas plugin list"}))
				}
			}
			l, err := s.PluginList(c.Context())
			if err != nil {
				return s.Exit(s.End(kit.Ending{Word: model.Failed, What: "the plugins could not be listed: " + err.Error(), Steps: model.StepsOf(err)}))
			}
			if one {
				d, why := digestOf(l, args[0])
				if why != "" {
					return s.Exit(s.End(kit.Ending{Word: model.Refused, What: why, Next: "gragas plugin list"}))
				}
				s.Encoded([]byte(string(d) + "\n"))
				return nil
			}
			if one {
				d, why := digestOf(l, args[0])
				if why != "" {
					return s.Exit(s.End(kit.Ending{Word: model.Refused, What: why, Next: "gragas plugin list"}))
				}
				s.Encoded([]byte(string(d) + "\n"))
				return nil
			}
			approved := 0
			for _, r := range l.Rows {
				if r.Approved {
					approved++
				}
			}
			what := fmt.Sprintf("%s, %d approved", model.Plural(len(l.Rows), "plugin"), approved)
			return s.Exit(kit.EndListing(s, l, what, plugins(l)))
		},
	}
	c.Flags().StringVar(&field, "field", "", "print one field of the named plugin alone: digest")
	return c
}

// oneFieldAsked says why a request for one field of one plugin cannot be
// answered before the lock is read, or nothing.
func oneFieldAsked(s kit.Session, args []string, field string) string {
	switch {
	case len(args) == 0:
		return "--field takes the name of the plugin to print it of"
	case field == "":
		return "a plugin's name is given with --field digest"
	case field != "digest":
		return "--field takes digest and nothing else"
	case s.JSON():
		return "--field prints one value alone, so it takes no --json"
	}
	return ""
}

// digestOf is the digest of the one bundle ref names, by name or as
// name@version, or why there is no one such bundle.
func digestOf(l model.PluginsListing, ref string) (model.Digest, string) {
	var found []model.PluginRow
	var at []string
	for _, r := range l.Rows {
		if ref == r.Name || ref == r.Name+"@"+r.Version {
			found = append(found, r)
			at = append(at, r.Name+"@"+r.Version)
		}
	}
	switch len(found) {
	case 0:
		return "", ref + " is not locked here"
	case 1:
		// A note says the bundle is not the lock's or its manifest is refused:
		// its digest alone would hide that from a script.
		if note := found[0].Note; note != "" {
			return "", ref + ": " + note
		}
		return found[0].Digest, ""
	}
	return "", ref + " is locked at two versions or more, name one: " + strings.Join(at, ", ")
}

// plugins is the table above the closing word, or the one line that says there
// are none.
func plugins(l model.PluginsListing) []model.Block {
	if len(l.Rows) == 0 {
		return []model.Block{model.Note{Text: "no plugins are locked here"}}
	}
	t := model.Table{Columns: []model.Column{
		{Title: "plugin", Priority: 9}, {Title: "tool", Priority: 7}, {Title: "approved", Priority: 8},
		{Title: "digest", Priority: 3}, {Title: "note", Priority: 6},
	}}
	for _, r := range l.Rows {
		yes := "no"
		if r.Approved {
			yes = "yes"
		}
		t.Rows = append(t.Rows, []string{r.Name + "@" + r.Version, r.Tool, yes, string(r.Digest), r.Note})
	}
	return []model.Block{t}
}

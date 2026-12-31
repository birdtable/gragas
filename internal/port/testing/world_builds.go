package porttest

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// ShipsBuilds approves on this machine each plugin the release tree ships, and
// installs in the project at root one for each that answers the release's
// standin.conf as its build: a release's placed file is built by its plugin,
// which runs for no plan before it is approved.
func (w *World) ShipsBuilds(root string, tree map[string]string) {
	w.ships(root, tree, func(*StandinPlugin) {})
}

// ShipsWeaker is ShipsBuilds with plugins that compare too: line 1 of each of
// the project's own files turns the rule "a" off, weaker than the rule.
func (w *World) ShipsWeaker(root string, tree map[string]string) {
	w.ships(root, tree, func(p *StandinPlugin) {
		p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
			looser := true
			for _, f := range in.Own {
				out.Lines = append(out.Lines, plugin.CompareLine{
					File: f.Path, Line: 1, EndLine: 1, Folders: []string{}, Rule: "a", Verdict: plugin.VerdictWeaker,
					Looser: &looser, Theirs: canon.String("off"), Ours: canon.String("error"),
				})
			}
			return out, nil
		}
	})
}

func (w *World) ships(root string, tree map[string]string, more func(*StandinPlugin)) {
	files := map[model.PluginRef][]model.File{}
	for _, at := range slices.Sorted(maps.Keys(tree)) {
		if parts := strings.SplitN(at, "/", 4); len(parts) == 4 && parts[0] == "plugins" {
			ref := model.PluginRef{Name: parts[1], Version: parts[2]}
			files[ref] = append(files[ref], model.File{Path: parts[3], Data: []byte(tree[at])})
		}
	}
	for ref, shipped := range files {
		w.SeedApproval(model.Approval{Digest: pluginbundle.BundleOf(shipped).Read, Ref: ref.Name + "@" + ref.Version})
		p := NewStandinPlugin()
		p.Facts.Name, p.Facts.Version, p.Facts.Tool = ref.Name, ref.Version, ref.Name
		own := "project.json"
		p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{"standin.conf"}, Own: &own}
		p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			var text strings.Builder
			text.WriteString(*in.Inputs[0].Data.Text)
			for _, f := range in.Own {
				text.WriteString(*f.Data.Text)
			}
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: text.String(), Role: plugin.RoleBuilt}}}, nil
		}
		more(p)
		w.PluginsOf().Install(root, ref, p)
	}
}

// ShipsExtra is Ships, with plugins that compare too and find each line of the
// project's own file one that no rule explains, but for a line that is the key
// of an entry of a package asked about.
func (w *World) ShipsExtra(root string, tree map[string]string) {
	w.ships(root, tree, func(p *StandinPlugin) {
		p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
			for _, f := range in.Own {
				for i, line := range strings.Split(strings.TrimRight(*f.Data.Text, "\n"), "\n") {
					if slices.ContainsFunc(in.Packages, func(k plugin.BuildPackage) bool {
						return slices.ContainsFunc(k.Entries, func(e plugin.BuildEntry) bool { return e.Key == line })
					}) {
						continue
					}
					out.Lines = append(out.Lines, plugin.CompareLine{
						File: f.Path, Line: i + 1, EndLine: i + 1, Folders: []string{}, Verdict: plugin.VerdictExtra, Theirs: canon.String(line),
					})
				}
			}
			return out, nil
		}
	})
}

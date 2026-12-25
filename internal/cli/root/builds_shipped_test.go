package root

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// buildsShipped approves on this machine each plugin the release tree ships,
// and installs in j's project one for each that answers the release's
// standin.conf as its build: a release's placed file is built by its plugin,
// which runs for no plan before it is approved.
func buildsShipped(j *journalProcess, tree map[string]string) {
	files := map[model.PluginRef][]model.File{}
	for _, at := range slices.Sorted(maps.Keys(tree)) {
		if parts := strings.SplitN(at, "/", 4); len(parts) == 4 && parts[0] == "plugins" {
			ref := model.PluginRef{Name: parts[1], Version: parts[2]}
			files[ref] = append(files[ref], model.File{Path: parts[3], Data: []byte(tree[at])})
		}
	}
	for ref, shipped := range files {
		j.sc.out.SeedApproval(model.Approval{Digest: pluginbundle.BundleOf(shipped).Read, Ref: ref.Name + "@" + ref.Version})
		p := porttest.NewStandinPlugin()
		p.Facts.Name, p.Facts.Version, p.Facts.Tool = ref.Name, ref.Version, ref.Name
		own := "project.json"
		p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{"standin.conf"}, Own: &own}
		p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			text := *in.Inputs[0].Data.Text
			for _, f := range in.Own {
				text += *f.Data.Text
			}
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: text, Role: plugin.RoleBuilt}}}, nil
		}
		j.sc.out.PluginsOf().Install(string(j.root), ref, p)
	}
}

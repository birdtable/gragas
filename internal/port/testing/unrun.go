package porttest

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// UnrunBook is a world with a rulebook at root and one installed plugin,
// standin 1.0.0 of the tool lint-a, whose module does not compile for why at
// the first build asked of it. A build of a binding of lint-a meets it.
func UnrunBook(tb Reporter, why error) (w *World, root model.Root) {
	w = NewWorld(tb)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
	root = w.Seed("/book", map[string]string{
		"rulebook.yaml": "format: 3\nname: example\nversion: 1.0.0\nkind: base\nlicences:\n  rules: CC-BY-4.0\nlanguage: en\nowners: [team-a]\n" +
			"governance:\n  contribution: open\n  decision_required: false\n  trial_releases: 1\n  review_days: 30\n",
		"structure.yaml": "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n",
	})
	p := NewStandinPlugin()
	p.Facts.Name, p.Facts.Version, p.Facts.Tool = "standin", "1.0.0", "lint-a"
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}}
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{}, fmt.Errorf("the plugin standin 1.0.0 could not be opened: %w: %w", port.ErrNotCompiled, why)
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	return w, root
}

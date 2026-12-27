package coreapi

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABuiltToolIsReadFromItsConfigFilesAlone: of the files a build may write,
// the ones the tool reads its config from are compared, and no other is asked
// about. Planted failure: every built name is taken, so a file the build had no
// reason to write leaves the tool not compared; a tool none of whose built files
// is a config file is read from none.
func TestABuiltToolIsReadFromItsConfigFilesAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		built []string
		asked []string
		why   string
	}{
		"the other file absent":  {[]string{"tsconfig.json"}, []string{"tsconfig.json"}, ""},
		"the other file present": {[]string{"tsconfig.json", "standin.shown.json"}, []string{"tsconfig.json"}, ""},
		"the config absent":      {[]string{"standin.shown.json"}, nil, "the release holds no preset tsconfig.json of standin"},
		"no built config file":   {[]string{"standin.conf"}, []string{"standin.conf"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked []string
			built := []string{"tsconfig.json", "standin.shown.json"}
			if name == "no built config file" {
				built = []string{"standin.conf"}
			}
			r := toolReader{
				manifest: plugin.Tool{
					Tool:   "standin",
					Config: &plugin.ToolConfig{Files: []string{"tsconfig.json"}},
					Build:  &plugin.ManifestBuild{Names: built},
				},
				entries: func(string) (audit.EntriesCall, string, string) {
					return func(_ context.Context, in plugin.PlanRequest) (plugin.EntriesResponse, error) {
						asked = append(asked, in.Config[0].Path)
						return plugin.EntriesResponse{}, nil
					}, "1.0.0", ""
				},
			}
			presets := map[string][]byte{}
			for _, n := range c.built {
				presets[n] = []byte("{}")
			}
			got, err := r.expected(t.Context(), plugin.Target("source"), presets)
			if err != nil || got.Uncompared != c.why || !slices.Equal(asked, c.asked) {
				t.Errorf("asked %v, why %q, err %v; want %v and %q", asked, got.Uncompared, err, c.asked, c.why)
			}
		})
	}
}

package coreapi_test

import (
	"context"
	"path"
	"regexp"
	"slices"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unapprovedYet are the plugins of a machine where none is approved.
type unapprovedYet struct{ port.Plugins }

func (unapprovedYet) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, port.ErrNotApproved
}

func (unapprovedYet) OpenFrom(context.Context, port.Bundles, string, model.PluginRef) (port.Plugin, error) {
	return nil, port.ErrNotApproved
}

// TestExplainKeepsNoIndexOfAnUnsettledBook: an index built while no plugin could say which value is the stricter must
// not be the one explain reads once a plugin can.
func TestExplainKeepsNoIndexOfAnUnsettledBook(t *testing.T) {
	t.Parallel()
	for name, unapproved := range map[string]bool{"control, approved from the start": false, "approved after the first explain": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			s.movedTo(t, 1, "1.1.0", settingBoundAt(int64(5)))
			a := severalAsk(s.w)
			a.Files.Manifest = ".gragas/manifest.json"
			a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
			a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d },
				Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
			s.w.Seed("/kept", nil)
			file := "cache/explain/" + digest.Hex([]byte(s.root))
			value := regexp.MustCompile(`"key":"max-std.errors.4"[^}]*"value":(\d+)|"value":(\d+)[^}]*"key":"max-std.errors.4"`)
			read := func(at int64, p port.Ports) []string {
				t.Helper()
				s.w.Instant(time.Unix(at, 0))
				_, err := coreapi.ExplainProject(t.Context(), p, string(s.root), ".gragas/pin.json", []string{"std.errors.4"}, a)
				if err != nil {
					t.Fatal(err)
				}
				text, _ := s.w.File("/kept", file)
				s.w.SeedOutside(path.Join("/kept", file), text)
				var out []string
				for _, m := range value.FindAllStringSubmatch(text, -1) {
					out = append(out, m[1]+m[2])
				}
				return out
			}
			first := s.w.Ports()
			if unapproved {
				first.Plugins = unapprovedYet{first.Plugins}
			}
			read(1_800_000_000, first)
			if got := read(1_800_000_100, s.w.Ports()); !slices.Equal(got, []string{"5", "5"}) {
				t.Errorf("with the plugins approved the index has %v, want 5 at both", got)
			}
		})
	}
}

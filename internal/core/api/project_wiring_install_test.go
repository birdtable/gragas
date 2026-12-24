package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnInstallLineNamesAModuleNotAnAddress: before an @ the pin's source is
// filled as a module path, and a release that names none gets words and no
// line to paste.
func TestAnInstallLineNamesAModuleNotAnAddress(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, source, version, want string }{
		{"an https address", "https://example.test/acme/book.git", "1.5.0", "line<go get -tool example.test/acme/book@v1.5.0>"},
		{"an ssh address", "ssh://git@example.test:2222/acme/book", "0.3.0", "line<go get -tool example.test/acme/book@v0.3.0>"},
		{"a later major version", "https://example.test/acme/book", "3.0.0", "install vet from release 3.0.0 at https://example.test/acme/book by hand: from major version 2"},
		{"a path", "../releases/book", "1.5.0", "at ../releases/book by hand: where the release is fetched from names no module"},
		{"a word with a space", "https://example.test/a book", "1.5.0", "by hand: what the release fills in is no word"},
		{"no release read", "", "", "install vet by hand: gragas read no release"},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("proj", map[string]string{})
		p := wiringPlugin("vet", &plugin.Wiring{Install: []string{"go", "get", "-tool", "{source}@v{version}"}})
		w.PluginsOf().Install(string(root), model.PluginRef{Name: "vet", Version: "1.0.0"}, p)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), releasedBy(t, w, coreapi.ProjectWiringAsk{
			Root: root, Tools: []string{"vet"}, Line: markedLine, Source: c.source, Version: c.version,
		}))
		if err != nil {
			t.Fatal(err)
		}
		var text string
		for _, l := range got.Lines {
			if l.Kind == model.WiringInstall {
				text = l.Text
			}
		}
		if !strings.Contains(text, c.want) {
			t.Errorf("source %q: install line = %q, want it to hold %q", c.source, text, c.want)
		}
	}
}

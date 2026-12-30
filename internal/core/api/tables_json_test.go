package coreapi_test

import (
	"maps"
	"os"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/ordered"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestATableInYAMLIsRefusedByName: each table the program ships is read as
// JSON alone. The same table in YAML is refused, naming the file that is read.
// Risk: a table in another form is read, or passed over in silence.
func TestATableInYAMLIsRefusedByName(t *testing.T) {
	t.Parallel()
	shipped := map[string]string{}
	for _, file := range []string{coreapi.CIWordsFile, coreapi.ReadersFile, coreapi.TiersFile, coreapi.SystemsTableFile} {
		data, err := os.ReadFile("../../host/assets/" + file)
		if err != nil {
			t.Fatal(err)
		}
		shipped[file] = string(data)
	}
	for file := range shipped {
		v, err := ordered.ParseStrict([]byte(shipped[file]))
		if err != nil {
			t.Fatal(err)
		}
		w := porttest.NewWorld(t)
		files := map[string]string{}
		maps.Copy(files, shipped)
		files[file] = ordered.YAML(v)
		w.SeedAssets(files)
		a := w.Ports().Assets
		var said string
		switch file {
		case coreapi.CIWordsFile:
			said = coreapi.LoadCIWords(a).Missing()
		case coreapi.ReadersFile:
			said = coreapi.LoadReaders(a).Refused
		default:
			said = coreapi.LoadTiers(a).Refused
		}
		if !strings.HasPrefix(said, file+": ") || !strings.Contains(said, "it is no JSON") {
			t.Errorf("%s in YAML: %q", file, said)
		}
	}
}

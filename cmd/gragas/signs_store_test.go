package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheSignsOfARulebookAreThoseOfEveryDimension: against real DuckDB, a file
// present and a dependency are signs on any dimension the rulebook declares,
// and a path is one for a part and a kind alone, so a tag of another dimension
// whose matchers are all paths has none, and no finding can name it.
// Planted failure: the query reads a path on every dimension.
func TestTheSignsOfARulebookAreThoseOfEveryDimension(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	for name, text := range map[string]string{
		"rulebook.json": `{"contract":1,"language":"en","kind":"base","name":"b","version":"1.0.0","rule_file_dimensions":["part"],"statement_words":0,"reasoning_words":0,"contribution":"closed","checker_second_reviewer":false,"decision_required":false,"trial_releases":1,"review_days":1,"licence_rules":"MIT"}
`,
		"dimensions.jsonl": `{"dimension_id":"part","description":"d"}
{"dimension_id":"kind","description":"d"}
{"dimension_id":"library","description":"d"}
{"dimension_id":"files","description":"d"}
`,
		"tags.jsonl": `{"tag_id":"go","dimension_id":"part","description":"d"}
{"tag_id":"kind.cli","dimension_id":"kind","description":"d"}
{"tag_id":"charts","dimension_id":"library","description":"d"}
{"tag_id":"tests","dimension_id":"files","description":"d"}
`,
		"tag_matchers.jsonl": `{"tag_id":"go","matcher_kind":"path","pattern":"**/*.go"}
{"tag_id":"kind.cli","matcher_kind":"path","pattern":"**/main.go"}
{"tag_id":"charts","matcher_kind":"file_present","pattern":"**/charts.json"}
{"tag_id":"charts","matcher_kind":"dependency","name":"chartist"}
{"tag_id":"charts","matcher_kind":"declared","name":"charts"}
{"tag_id":"tests","matcher_kind":"path","pattern":"**/*_test.go"}
`,
	} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, full, []byte(text))
	}
	p := testWorld(t, nil, config.Config{})
	rep, err := coreapi.LoadBook(t.Context(), p, opened(t, p, dir))
	if err != nil {
		t.Fatal(err)
	}
	want := []model.Sign{
		{Dimension: "kind", Tag: "cli", Pattern: "**/main.go"},
		{Dimension: "library", Tag: "charts", Pattern: "**/charts.json"},
		{Dimension: "library", Tag: "charts", Dependency: "chartist"},
		{Dimension: "part", Tag: "go", Pattern: "**/*.go"},
	}
	if !slices.Equal(rep.Book.Signs, want) {
		t.Errorf("the signs = %+v, want %+v; findings %v", rep.Book.Signs, want, rep.Findings)
	}
}

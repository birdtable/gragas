package format

import (
	"errors"
	"strings"
	"testing"
)

// tablesFile stands for the rulebook table's file, which the caller takes from
// the contract context; this context does not name it.
const tablesFile = "rulebook.jsonl"

// TestFindTablesFindsTheFolderByTheOneFileName: the folder is the one that holds
// the file, the shallowest wins, and no row is read to find it.
func TestFindTablesFindsTheFolderByTheOneFileName(t *testing.T) {
	t.Parallel()
	deep := "internal/host/assets/fixture/"
	w, root := world(t, map[string]string{
		"rules/" + tablesFile:         "not a row\n",
		deep + "base/" + tablesFile:   "{}\n",
		"rules/" + IdentityFile:       identityYAML,
		"other/rulebook.jsonl.bak":    "",
		"testdata/rb/" + tablesFile:   "{}\n",
		".hidden/rb/" + tablesFile:    "{}\n",
		"_private/rb/" + tablesFile:   "{}\n",
		"rules/more/" + "rules.jsonl": "{}\n",
	})
	dir, err := FindTables(w.Ports().Tree, root, tablesFile)
	if err != nil || dir != "rules" {
		t.Fatalf("FindTables = %q, %v; want rules", dir, err)
	}
}

// TestFindTablesAnswersNoBookAndTwoBooks: none is ErrNoBook, and two at the
// shallowest depth are ErrTwoBooks naming both. A rulebook.yaml is no store
// book.
func TestFindTablesAnswersNoBookAndTwoBooks(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{"rulebook/" + IdentityFile: identityYAML})
	if _, err := FindTables(w.Ports().Tree, root, tablesFile); !errors.Is(err, ErrNoBook) {
		t.Fatalf("a YAML rulebook: err = %v; want ErrNoBook", err)
	}
	w, root = world(t, map[string]string{"a/" + tablesFile: "{}\n", "b/" + tablesFile: "{}\n", "a/x/y/" + tablesFile: "{}\n"})
	_, err := FindTables(w.Ports().Tree, root, tablesFile)
	if !errors.Is(err, ErrTwoBooks) || !strings.Contains(err.Error(), "a/"+tablesFile) || !strings.Contains(err.Error(), "b/"+tablesFile) {
		t.Fatalf("two folders: err = %v; want ErrTwoBooks naming both", err)
	}
}

// TestFindTablesRefusesAFileThatIsNoName: an empty name or a path finds nothing.
func TestFindTablesRefusesAFileThatIsNoName(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{tablesFile: "{}\n"})
	for _, file := range []string{"", "a/" + tablesFile} {
		if dir, err := FindTables(w.Ports().Tree, root, file); err == nil {
			t.Errorf("FindTables(%q) = %q, nil; want a refusal", file, dir)
		}
	}
}

// TestFindTablesHoldsRulebookJSONToTheSameDepth: the shallower book wins in
// either form, and both forms in one folder are two books.
func TestFindTablesHoldsRulebookJSONToTheSameDepth(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{RulebookFile: "{}\n", "examples/x/" + tablesFile: "{}\n"})
	if dir, err := FindTables(w.Ports().Tree, root, tablesFile); err != nil || dir != "" {
		t.Fatalf("FindTables = %q, %v; want the root's rulebook.json", dir, err)
	}
	w, root = world(t, map[string]string{RulebookFile: "{}\n", tablesFile: "{}\n"})
	if _, err := FindTables(w.Ports().Tree, root, tablesFile); !errors.Is(err, ErrTwoBooks) {
		t.Fatalf("both forms in one folder: err = %v; want ErrTwoBooks", err)
	}
}

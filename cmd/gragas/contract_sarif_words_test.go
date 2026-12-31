package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/exit"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// A finding of contract validate --sarif quotes a word of the document: under a
// names list its message holds no listed name, and with none it says the word.
// Risk: the SARIF document is uploaded, and it says a listed name.
func TestContractValidateSARIFHidesAListedNameInItsMessages(t *testing.T) {
	t.Parallel()
	changelog, err := os.ReadFile(path.Join(minimalDocs, "changelog.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ with, want string }{
		"a key":   {`"releases": [], "` + listedName + `": 1,`, "('%s' was unexpected)"},
		"a value": {`"releases": "` + listedName + `",`, "at releases: '%s' is not of type"},
	} {
		text := strings.Replace(string(changelog), `"releases": [],`, tc.with, 1)
		if text == string(changelog) {
			t.Fatalf("%s: the plant did not change the changelog", name)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if said, want := sarifMessages(t, text, listedName+"\n"), fmt.Sprintf(tc.want, "<name>"); !strings.Contains(said, want) {
				t.Errorf("under a list the messages are %q, want %q in them", said, want)
			}
			if said, want := sarifMessages(t, text, ""), fmt.Sprintf(tc.want, listedName); !strings.Contains(said, want) {
				t.Errorf("with no list the messages are %q, want %q in them", said, want)
			}
		})
	}
}

// sarifMessages is the messages of what contract validate --sarif finds in a
// document of this text, under a names list of these lines, "" for no list. The
// whole of stdout is held to the list too.
func sarifMessages(t *testing.T, text, names string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	writeIn(t, dir, "doc.json", text)
	cfg := lockConfig(t)
	if names != "" {
		lists := testenv.TempDir(t)
		writeIn(t, lists, "names", names)
		cfg.NamesFile = filepath.Join(lists, "names")
	}
	stores := runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}
	code, out, diag := ranApart(t.Context(), t, cfg, dir, stores, "contract", "validate", "doc.json", "--sarif")
	if code != exit.Findings {
		t.Fatalf("exit %d, want %d; stdout:\n%s\nstderr:\n%s", code, exit.Findings, out, diag)
	}
	if names != "" && strings.Contains(out+diag, strings.TrimSpace(names)) {
		t.Errorf("the run says the listed name:\n%s\n%s", out, diag)
	}
	var doc struct {
		Runs []struct {
			Results []struct{ Message struct{ Text string } }
		}
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Runs) != 1 {
		t.Fatalf("stdout is not one SARIF document (%v):\n%s", err, out)
	}
	var said []string
	for _, r := range doc.Runs[0].Results {
		said = append(said, r.Message.Text)
	}
	return strings.Join(said, "\n")
}

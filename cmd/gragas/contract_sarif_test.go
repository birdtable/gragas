package main

import (
	"encoding/json"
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

// TestContractValidateSARIFPlacesItsDocumentInTheProject: the whole command
// ends on findings with one SARIF document on stdout, whose every result is at
// the checked file: relative to the repository however the file was typed, by
// its last name alone outside it, with a listed name hidden and the rest
// percent-encoded. No folder above the project is said.
//
// Risk: the flag its help names is refused, or the place is the path as typed.
// Planted: validate without the flag, the place left as typed, and the names
// list not held to it.
func TestContractValidateSARIFPlacesItsDocumentInTheProject(t *testing.T) {
	t.Parallel()
	minimal, err := os.ReadFile(path.Join(minimalDocs, "changelog.json"))
	if err != nil {
		t.Fatal(err)
	}
	faulty := strings.Replace(string(minimal), `"releases": [],`, `"releases": [], "trusted": true,`, 1)
	if faulty == string(minimal) {
		t.Fatal("the changelog has no releases member to plant beside")
	}
	const above = "folderabove"
	top := filepath.Join(testenv.TempDir(t), above)
	writeIn(t, top, "project/.git/HEAD", "ref: refs/heads/main\n")
	for _, name := range []string{"project/sub/a b.json", "project/docs/b.json", "project/bli vet/c.json", "else/out doc.json", "else/bli vet.json"} {
		writeIn(t, top, name, faulty)
	}
	writeIn(t, top, "project/good.json", string(minimal))
	cfg := lockConfig(t)
	cfg.NamesFile = filepath.Join(testenv.TempDir(t), "names")
	if err := os.WriteFile(cfg.NamesFile, []byte("bli vet\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := func(name string) string { return filepath.Join(top, filepath.FromSlash(name)) }
	for name, tc := range map[string]struct {
		in, file, want string
		code           int
	}{
		"a plain name":                       {"project/sub", "a b.json", "sub/a%20b.json", exit.Findings},
		"a path that leads up and stays":     {"project/sub", filepath.Join("..", "docs", "b.json"), "docs/b.json", exit.Findings},
		"an absolute path inside":            {"project/sub", at("project/docs/b.json"), "docs/b.json", exit.Findings},
		"an absolute path outside":           {"project/sub", at("else/out doc.json"), "out%20doc.json", exit.Findings},
		"a path that leads out":              {"project/sub", filepath.Join("..", "..", "else", "out doc.json"), "out%20doc.json", exit.Findings},
		"a plain name with no repository":    {"else", "out doc.json", "out%20doc.json", exit.Findings},
		"an absolute path and no repository": {"else", at("project/docs/b.json"), "b.json", exit.Findings},
		"a listed folder inside":             {"project", at("project/bli vet/c.json"), "%3Cname%3E/c.json", exit.Findings},
		"a listed last name outside":         {"project", at("else/bli vet.json"), "%3Cname%3E.json", exit.Findings},
		"a document with no finding":         {"project", "good.json", "", exit.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stores := runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}
			code, out, diag := ranApart(t.Context(), t, cfg, at(tc.in), stores, "contract", "validate", tc.file, "--sarif")
			if code != tc.code {
				t.Fatalf("exit %d, want %d; stdout:\n%s\nstderr:\n%s", code, tc.code, out, diag)
			}
			var doc struct {
				Runs []struct {
					Results []struct {
						Locations []struct {
							PhysicalLocation struct {
								ArtifactLocation struct{ URI string }
							}
						}
					}
				}
			}
			if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Runs) != 1 {
				t.Fatalf("stdout is not one SARIF document (%v):\n%s", err, out)
			}
			results := doc.Runs[0].Results
			if (len(results) > 0) != (tc.want != "") {
				t.Errorf("%d results, want some only for a document with findings", len(results))
			}
			for _, r := range results {
				if len(r.Locations) != 1 || r.Locations[0].PhysicalLocation.ArtifactLocation.URI != tc.want {
					t.Errorf("the result is at %+v, want %q", r.Locations, tc.want)
				}
			}
			if strings.Contains(out, above) || strings.Contains(out, "bli") {
				t.Errorf("the document says a folder above the project, or a listed name:\n%s", out)
			}
		})
	}
}

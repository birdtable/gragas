package layers_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// joinBase is a base with every slot the table fills and two a project may
// change.
const joinBase = `rules:
  # slot flags begin
  files: ["$all"]
  # slot flags end
  deny:
    # slot layer-rows begin
    # default comment
    # slot layer-rows end
    # slot shared-imports begin
    # slot shared-imports end
    # slot owner begin
    files: ["$all", "!**/old/**"]
    # slot owner end
  forbid:
    # slot shared-calls begin
    # slot shared-calls end
  exclusions:
    rules:
      # slot exclusions-generated begin
      # slot exclusions-generated end
`

const joinProject = `flags: |
  files: ["$all", "!**/cli/**"]

  more: 1
owner: |
  files: ["$all", {{programs}}]
layer-rows: |
  # rows below are rendered
`

// TestTheProjectTextTakesTheSlotsPlaceAndTheBaseKeepsTheRest: a named slot is
// the project's text at the slot's indent, an unnamed one keeps the base's
// default, the slot lines are not written, and the table's blocks stand in
// their markers. Risk: a project override that is dropped or a default that is
// lost.
func TestTheProjectTextTakesTheSlotsPlaceAndTheBaseKeepsTheRest(t *testing.T) {
	t.Parallel()
	tb := parse(t, small)
	got, err := tb.Join([]byte(joinBase), []byte(joinProject))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"  files: [\"$all\", \"!**/cli/**\"]\n",
		"    # rows below are rendered\n    " + layers.BeginMark + "\n",
		"    files: [\"$all\", \"!**/internal/host/x/**\"]\n",
		layers.ProgramsBeginMark,
		"    " + layers.ImportsBeginMark + "\n    " + layers.ImportsEndMark + "\n",
		"    " + layers.CallsBeginMark + "\n    " + layers.CallsEndMark + "\n",
		layers.OwnersBeginMark,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the lint file lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "# slot") || strings.Contains(s, "default comment") || strings.Contains(s, "!**/old/**") {
		t.Errorf("a slot line or a replaced default is left:\n%s", s)
	}
	if !strings.Contains(s, "\"!**/cli/**\"]\n\n  more: 1\n") {
		t.Errorf("a blank line in the project text was indented or dropped:\n%s", s)
	}
	kept, err := tb.Join([]byte(joinBase), []byte("{}\n"))
	if err != nil || !strings.Contains(string(kept), "    # default comment\n") || !strings.Contains(string(kept), "!**/old/**") || !strings.Contains(string(kept), "  files: [\"$all\"]\n") {
		t.Errorf("an unnamed slot lost its default: %v\n%s", err, kept)
	}
	again, err := tb.Join([]byte(joinBase), []byte(joinProject))
	if err != nil || string(again) != s {
		t.Errorf("a second join differs: %v", err)
	}
}

// TestTheBasesLayerRowsStandByteForByteBeforeTheMarkers: where the project
// names no layer-rows, the base's own lines stay as they are, whatever their
// indent, with the programs' token not written out, and the table's block
// follows them at the slot's indent; a named one with no text takes them out.
// Risk: a base's line that is dropped, moved or indented anew.
func TestTheBasesLayerRowsStandByteForByteBeforeTheMarkers(t *testing.T) {
	t.Parallel()
	tb := parse(t, small)
	block := "    " + layers.BeginMark + "\n"
	for name, lines := range map[string]string{
		"none": "", "less indent": "  # less\n# none\n", "more indent": "      # more\n", "a tab, a blank line and spaces at the end": "\t# tab\n\n    # end  \n",
		"the programs' token": "    # {{programs}}\n",
	} {
		base := strings.Replace(joinBase, "    # default comment\n", lines, 1)
		got, err := tb.Join([]byte(base), []byte("{}\n"))
		if want := "  deny:\n" + lines + block; err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s: %v, the lint file lacks\n%s\nin\n%s", name, err, want, got)
		}
		got, err = tb.Join([]byte(base), []byte("layer-rows: \"\"\n"))
		if want := "  deny:\n" + block; err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s, named with no text: %v, the lint file lacks\n%s\nin\n%s", name, err, want, got)
		}
	}
}

// TestABaseAndAProjectThatDoNotFitAreRefused: each way they can fail to fit is
// ErrSlots and says which slot.
func TestABaseAndAProjectThatDoNotFitAreRefused(t *testing.T) {
	t.Parallel()
	tb := parse(t, small)
	for _, tc := range []struct {
		name, base, project, says string
	}{
		{"a slot the base lacks", joinBase, joinProject + "nowhere: |\n  x\n", `override "nowhere"`},
		{"a slot never ended", strings.Replace(joinBase, "  # slot flags end\n", "", 1), "{}\n", `slot "flags": a slot is never ended`},
		{"a slot twice", joinBase + "  # slot flags begin\n  # slot flags end\n", "{}\n", `slot "flags": a slot name stands twice`},
		{"an end with no begin", "  # slot extra end\n" + joinBase, "{}\n", `line 1, slot "extra": no open slot has that name`},
		{"text for the generated exclusions", joinBase, "exclusions-generated: |\n  x\n", "takes no text"},
		{"no layer-rows slot", strings.Replace(joinBase, "layer-rows", "rows", 2), "{}\n", `override "layer-rows"`},
		{"no exclusions slot", strings.ReplaceAll(joinBase, "exclusions-generated", "other"), "{}\n", `override "exclusions-generated"`},
		{"text for the shared calls", joinBase, "shared-calls: |\n  x\n", "takes no text"},
		{"text for the shared imports", joinBase, "shared-imports: |\n  x\n", "takes no text"},
		{"no shared-calls slot", strings.ReplaceAll(joinBase, "shared-calls", "other-calls"), "{}\n", `override "shared-calls"`},
		{"no shared-imports slot", strings.ReplaceAll(joinBase, "shared-imports", "other-imports"), "{}\n", `override "shared-imports"`},
		{"a project that is no mapping", joinBase, "- a\n- b\n", "not a mapping"},
		{"a slot that is no text", joinBase, "flags: [a]\n", "slot flags is not text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := tb.Join([]byte(tc.base), []byte(tc.project))
			if !errors.Is(err, layers.ErrSlots) || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("Join = %v, want ErrSlots saying %q", err, tc.says)
			}
		})
	}
}

// TestTheProgramGlobsNameTheAdapterOrItsOneFile: a program row with a file
// spares that file alone, one without spares the package, and a file that is
// no plain .go file is refused. Risk: the os/exec exclusion wider than the
// table says.
func TestTheProgramGlobsNameTheAdapterOrItsOneFile(t *testing.T) {
	t.Parallel()
	if got, want := parse(t, small).ProgramGlobs(), `"!**/internal/host/x/**"`; got != want {
		t.Errorf("ProgramGlobs = %s, want %s", got, want)
	}
	withFile := strings.Replace(small, "{program: xtool, adapter: internal/host/x}", "{program: xtool, adapter: internal/host/x, file: host_x.go}", 1)
	if got, want := parse(t, withFile).ProgramGlobs(), `"!**/internal/host/x/host_x.go"`; got != want {
		t.Errorf("ProgramGlobs with a file = %s, want %s", got, want)
	}
	twice := strings.Replace(small, "  - {program: xtool, adapter: internal/host/x}\n", "  - {program: xtool, adapter: internal/host/x}\n  - {program: ytool, adapter: internal/host/x}\n", 1)
	if twice == small {
		t.Fatal("the plant added no program")
	}
	if got, want := parse(t, twice).ProgramGlobs(), `"!**/internal/host/x/**"`; got != want {
		t.Errorf("two programs on one adapter: ProgramGlobs = %s, want one glob, %s", got, want)
	}
	for _, bad := range []string{"../x.go", "a/b.go", "x.txt", "x_test.go", "*.go", "a?.go", "[a].go", "a\"b.go", ".hidden.go", "a{b,c}.go", "a,b.go", "A.go", ".go"} {
		plant := strings.Replace(small, "{program: xtool, adapter: internal/host/x}", "{program: xtool, adapter: internal/host/x, file: '"+bad+"'}", 1)
		if _, err := layers.Parse([]byte(plant)); !errors.Is(err, layers.ErrTable) {
			t.Errorf("file %q: Parse = %v, want ErrTable", bad, err)
		}
	}
}

// TestTheLintFileHasNoSlotLines: gragas's own lint file, joined from the
// preset and lint/project.yml, holds no slot line. Risk: a slot the join left
// unfilled.
func TestTheLintFileHasNoSlotLines(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..")
	lint, err := os.ReadFile(filepath.Join(root, ".golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.SplitSeq(string(lint), "\n") {
		if tr := strings.TrimSpace(l); strings.HasPrefix(tr, "# slot ") {
			t.Errorf(".golangci.yml holds a slot line: %q", l)
		}
	}
}

// TestTheLintFileOpensWithItsOwnMark: the lint file's first line says
// gragas-dev layers wrote it from layers.yaml, never the preset's mark that
// the base opens with, which says gragas made it from the rulebook; a base
// with no mark gains the line too. Risk: a lint file that tells its reader a
// rulebook made it, when the table did.
func TestTheLintFileOpensWithItsOwnMark(t *testing.T) {
	t.Parallel()
	tb := parse(t, small)
	for name, base := range map[string]string{
		"the preset's mark": "# Generated by gragas from the rulebook. Regenerate it, never change it by hand.\n" + joinBase,
		"no mark":           joinBase,
	} {
		got, err := tb.Join([]byte(base), []byte(joinProject))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.HasPrefix(string(got), layers.LintMark) || strings.Contains(string(got), "from the rulebook") {
			t.Errorf("%s: the lint file opens %q, want %q alone", name, strings.SplitAfter(string(got), "\n")[0], layers.LintMark)
		}
	}
}

// TestTheProjectsLintersEnableFollowTheGeneratedList: the lines under
// linters-enable stand after the base's generated list, at its indent, and the
// key needs no slot in the base. Risk: a linter the pinned book does not yet
// enable is dropped from the project's own lint, or refused as a stray slot.
func TestTheProjectsLintersEnableFollowTheGeneratedList(t *testing.T) {
	t.Parallel()
	tb := parse(t, small)
	base := "linters:\n  enable:\n    # generated:linters:begin\n    - a # r.1\n    # generated:linters:end\n" + joinBase
	got, err := tb.Join([]byte(base), []byte(joinProject+"linters-enable: |\n  - b # r.2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "    - a # r.1\n    - b # r.2\n    # generated:linters:end\n"; !strings.Contains(string(got), want) {
		t.Errorf("the joined file lacks\n%s\nin\n%s", want, got)
	}
}

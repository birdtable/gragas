package audit_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestAFileNamesAnOperatingSystemByItsNameOrBuildLineAndNothingElse plants the
// file names and build lines the check tells apart (arch.ports.24), each name
// form go build reads with and without _test.
// Planted failure: the check misses a GOOS, a _GOOS_GOARCH name or a term,
// passes a build line a block comment holding "package" comes before, takes a
// GOARCH alone for a system, or reads a word of the body, a feature tag or a
// build line after the package clause.
func TestAFileNamesAnOperatingSystemByItsNameOrBuildLineAndNothingElse(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, body string
		want       bool
	}{
		{"x_windows.go", "package x\n", true},
		{"x_linux_test.go", "package x\n", true},
		{"x_freebsd.go", "package x\n", true},
		{"x_openbsd.go", "package x\n", true},
		{"x_openbsd_test.go", "package x\n", true},
		{"x_wasip1.go", "package x\n", true},
		{"x_other.go", "package x\n", true},
		{"x_unix_test.go", "package x\n", true},
		{"x_linux_amd64.go", "package x\n", true},
		{"x_linux_amd64_test.go", "package x\n", true},
		{"x_windows_arm64_test.go", "package x\n", true},
		{"x_js_wasm.go", "package x\n", true},
		{"x_linux.pb.go", "package x\n", true},
		{"zz_windows.gen_test.go", "package x\n", true},
		{"x.linux.go", "package x\n", false},
		{"x_wasm.go", "package x\n", true},
		{"x_amd64.go", "package x\n", false},
		{"x_arm64_test.go", "package x\n", false},
		{"x_amd64_linux.go", "package x\n", true},
		{"x.go", "//go:build !windows\n\npackage x\n", true},
		{"x.go", "//go:build cgo && (linux || darwin)\n\npackage x\n", true},
		{"x.go", "// +build openbsd\n\npackage x\n", true},
		{"x.go", "/*\npackage doc\n*/\n//go:build linux\n\npackage x\n", true},
		{"x.go", "// Package x says package.\n//go:build linux\n\npackage x\n", true},
		{"x.go", "//go:build integration\n\npackage x\n", false},
		{"x.go", "package x\n\n// on linux it is quick\n", false},
		{"windows.go", "package x\n", false},
		{"linux_test.go", "package x\n", false},
		{"x.go", "package x\n\n//go:build linux\n", false},
	} {
		got, err := audit.NamesAnOS(c.name, []byte(c.body))
		if err != nil || got != c.want {
			t.Errorf("NamesAnOS(%q, %q) = %v, %v, want %v", c.name, c.body, got, err, c.want)
		}
	}
}

// TestAFileWithNoPackageClauseIsAFindingNotAPass: a file go/parser cannot read
// as far as its package clause, or whose //go:build line go build refuses, is
// an error of NamesAnOS and a finding of the check that names its path; the
// walk goes on, so the other files are still found, and a row waives it.
// Planted failure: such a file names no system, or it ends the walk as a
// not-checked that leaves every other file unread.
func TestAFileWithNoPackageClauseIsAFindingNotAPass(t *testing.T) {
	t.Parallel()
	for _, body := range []string{"", "//go:build linux\n", "/* package x\n", "//go:build linux &&\n\npackage x\n"} {
		if got, err := audit.NamesAnOS("x.go", []byte(body)); err == nil {
			t.Errorf("NamesAnOS(%q) = %v and no error, want an error", body, got)
		}
	}
	repo := osRepo(osHostConfig)
	repo["internal/tools/junk.go"] = &fstest.MapFile{Data: []byte("//go:build ignore\n\nnot go at all\n")}
	r := audit.Check(t.Context(), osInput(repo, nil))
	if len(r.NotChecked) != 0 || len(r.Findings) != 1 {
		t.Fatalf("a file with no package clause: %+v, want one finding and no not-checked", r)
	}
	for _, want := range []string{"internal/tools/junk.go does not parse", "internal/report/size_linux.go"} {
		if !strings.Contains(r.Findings[0].Missing, want) {
			t.Errorf("the finding does not say %q: %s", want, r.Findings[0].Missing)
		}
	}
	r = audit.Check(t.Context(), osInput(repo, map[string]bool{
		"internal/tools/junk.go": true, "internal/report/size_linux.go": true, "internal/journeys/pty_test.go": true,
	}))
	if len(r.Findings) != 0 {
		t.Errorf("a row waives a file that does not parse, got %+v", r.Findings)
	}
}

// osRepo is a repository whose golangci config spares internal/host in its
// os-host row, and one file alone, with an operating-system file inside the
// layer, one outside it, one the row spares alone, one in testdata, and two
// go build never reads (a name that starts with _ or a dot, the first broken).
func osRepo(config string) fstest.MapFS {
	repo := fstest.MapFS{
		"internal/host/link/link_windows.go":   {Data: []byte("package link\n")},
		"internal/report/size_linux.go":        {Data: []byte("package report\n")},
		"internal/report/size.go":              {Data: []byte("package report\n")},
		"internal/journeys/pty_test.go":        {Data: []byte("//go:build linux || darwin\n\npackage journeys\n")},
		"internal/report/testdata/x_darwin.go": {Data: []byte("package x\n")},
		"internal/report/_scratch_linux.go":    {Data: []byte("/* not built\n")},
		".hidden_windows.go":                   {Data: []byte("package x\n")},
	}
	if config != "" {
		repo[".golangci.yml"] = &fstest.MapFile{Data: []byte(config)}
	}
	return repo
}

const osHostConfig = "version: \"2\"\nlinters:\n  settings:\n    depguard:\n      rules:\n        os-host:\n" +
	"          files: [\"$all\", \"!**/internal/host/**\", \"!**/internal/journeys/pty_test.go\"]\n"

func osInput(repo fstest.MapFS, exempt map[string]bool) audit.Input {
	return audit.Input{
		Repo: repo,
		Sources: []audit.Source{{
			Tool: "gragas", Files: []string{".golangci.yml"}, Kind: audit.KindOSFiles,
			Host: "linters.settings.depguard.rules.os-host.files",
		}},
		Bindings: []audit.Binding{{Rule: "arch.ports.24", Tool: "gragas", Key: audit.KindOSFiles}},
		// A row for the rule waives no file it does not name.
		Exempt: func(string, string) (string, bool) { return "2099-01-01", true },
		ExemptAt: func(_, file string) (string, bool) {
			return "2099-01-01", exempt[file]
		},
	}
}

// TestTheOsFilesOutsideTheHostLayerAreAFindingAndARowWaivesItsOwn: the files
// outside the folders the os-host row spares are one finding that names
// them; one the row spares alone is outside the layer; a row of the
// exemptions file waives the file it names and no other; inside the layer
// and in testdata nothing is read; and with no config every such file is a
// finding.
// Planted failure: the check reads the layer from a file the row spares, a
// rule-wide row waives a file it does not name, or testdata or a file go build skips is read.
func TestTheOsFilesOutsideTheHostLayerAreAFindingAndARowWaivesItsOwn(t *testing.T) {
	t.Parallel()
	res := audit.Check(t.Context(), osInput(osRepo(osHostConfig), nil))
	if len(res.Findings) != 1 || len(res.Exempt) != 0 {
		t.Fatalf("want one finding and no exempt, got %+v", res)
	}
	got := res.Findings[0].String()
	for _, want := range []string{"arch.ports.24", "internal/journeys/pty_test.go, internal/report/size_linux.go", "the host layer is internal/host"} {
		if !strings.Contains(got, want) {
			t.Errorf("the finding does not say %q: %s", want, got)
		}
	}
	for _, not := range []string{"link_windows.go", "x_darwin.go", "size.go,"} {
		if strings.Contains(got, not) {
			t.Errorf("the finding names %q: %s", not, got)
		}
	}

	res = audit.Check(t.Context(), osInput(osRepo(osHostConfig), map[string]bool{"internal/journeys/pty_test.go": true}))
	if len(res.Findings) != 1 || strings.Contains(res.Findings[0].Missing, "pty_test.go") || !strings.Contains(res.Findings[0].Missing, "size_linux.go") {
		t.Errorf("a row waives its own file and no other, got %+v", res.Findings)
	}

	res = audit.Check(t.Context(), osInput(osRepo(osHostConfig), map[string]bool{"internal/journeys/pty_test.go": true, "internal/report/size_linux.go": true}))
	if len(res.Findings) != 0 {
		t.Errorf("every file has its row, got %+v", res.Findings)
	}

	res = audit.Check(t.Context(), osInput(osRepo(""), nil))
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0].Missing, "link_windows.go") || !strings.Contains(res.Findings[0].Missing, "names no host layer") {
		t.Errorf("with no config there is no host layer, got %+v", res.Findings)
	}
}

// TestAUnitWhoseExemptionLiftsTheRuleIsNotReadByOsFiles: a file of a unit
// whose exemption lifts arch.ports.24 is no finding, while a unit the rule's
// scope leaves out is read as the repository always was.
// Planted failure: the os-files reader reads a lifted unit's files, or skips
// a unit that is merely out of scope.
func TestAUnitWhoseExemptionLiftsTheRuleIsNotReadByOsFiles(t *testing.T) {
	t.Parallel()
	in := osInput(osRepo(osHostConfig), nil)
	in.UnitOf = func(_, file string) audit.Unit {
		switch {
		case strings.HasPrefix(file, "internal/report/"):
			return audit.UnitLifted
		case strings.HasPrefix(file, "internal/journeys/"):
			return audit.UnitOutside
		}
		return audit.UnitJudged
	}
	res := audit.Check(t.Context(), in)
	if len(res.Findings) != 1 {
		t.Fatalf("want one finding, got %+v", res)
	}
	if got := res.Findings[0].Missing; strings.Contains(got, "size_linux.go") || !strings.Contains(got, "pty_test.go") {
		t.Errorf("a lifted unit's file is named, or an out-of-scope one is not: %s", got)
	}
}

// TestASparedSlotWithoutItsKindIsAnOsFilesFinding: with slots on the source, a
// slot that spares a folder in a project no unit of which declares the slot
// kind is a finding that names the slot; with the kind declared, or every
// slot at "$all", it is none.
// Planted failure: a spared slot passes without the kind, the kind's project
// is held to "$all", or an absent slot counts as spared.
func TestASparedSlotWithoutItsKindIsAnOsFilesFinding(t *testing.T) {
	t.Parallel()
	const host, pkgs = "linters.settings.depguard.rules.os-host.files", "linters.settings.depguard.rules.no-os-packages.files"
	withSlots := func(config string, kinds ...string) audit.Input {
		repo := osRepo(config)
		delete(repo, "internal/report/size_linux.go")
		delete(repo, "internal/journeys/pty_test.go")
		delete(repo, "internal/host/link/link_windows.go") // a repository at "$all" has no host layer for it
		in := osInput(repo, nil)
		in.Sources[0].Slots, in.Sources[0].SlotKind = []string{host, pkgs}, "platform-library"
		in.Kinds = kinds
		return in
	}
	res := audit.Check(t.Context(), withSlots(osHostConfig, "cli"))
	if len(res.Findings) != 1 {
		t.Fatalf("a spared os-host with no platform-library: want one finding, got %+v", res)
	}
	got := res.Findings[0].Missing
	if !strings.Contains(got, host+" spares files") || strings.Contains(got, pkgs) || !strings.Contains(got, "platform-library") {
		t.Errorf("the finding does not name the spared slot alone and the kind: %s", got)
	}
	if res := audit.Check(t.Context(), withSlots(osHostConfig, "cli", "platform-library")); len(res.Findings) != 0 {
		t.Errorf("a platform library spares its slots, got %+v", res.Findings)
	}
	all := "version: \"2\"\nlinters:\n  settings:\n    depguard:\n      rules:\n        os-host:\n          files: [\"$all\"]\n"
	if res := audit.Check(t.Context(), withSlots(all)); len(res.Findings) != 0 {
		t.Errorf("a slot at \"$all\" and one not set spare nothing, got %+v", res.Findings)
	}
}

// slotScenario is a project whose pin declares cli and whose package pkg/sysx
// declares platform-library, with config at .golangci.yml, for a Source of
// kind: KindsAt gives each file the kinds of its deepest unit.
func slotScenario(kind, config string) audit.Input {
	body := []byte("package x\n")
	repo := fstest.MapFS{
		".golangci.yml":                      {Data: []byte(config)},
		"pkg/sysx/sysx.go":                   {Data: body},
		"pkg/sysx/internal/raw/raw.go":       {Data: body},
		"internal/report/size.go":            {Data: body},
		"internal/report/size_linux.go":      {Data: body},
		"cmd/tool/main.go":                   {Data: []byte("package main\n")},
		"pkg/sysx/cmd/tool/main.go":          {Data: []byte("package main\n")},
		"testdata/internal/fixture_linux.go": {Data: body},
	}
	in := osInput(repo, nil)
	in.Sources[0].Kind = kind
	in.Bindings[0].Key = kind
	in.Sources[0].Slots = []string{"linters.settings.depguard.rules.os-host.files", "linters.settings.depguard.rules.no-os-packages.files"}
	in.Sources[0].SlotKind = "platform-library"
	in.Kinds = []string{"cli", "platform-library"}
	in.KindsAt = func(file string) []string {
		if strings.HasPrefix(file, "pkg/sysx/") {
			return []string{"platform-library"}
		}
		return []string{"cli"}
	}
	return in
}

// TestAFolderASlotSparesOutsideAUnitOfItsKindIsAFinding: one package declares
// platform-library and the pin another kind; each slot that spares a folder
// at any depth, or a file, is a finding naming the folder or file where it
// matched a Go file of a unit without the kind, and not where the kind's own
// unit holds it; an entry of a form the check cannot place is a finding that
// names it; os-files and os-boundary each say so.
// Planted failure: the slot passes because some unit declares the kind, the
// folder is named at the kind's own unit, a file entry or an unread entry
// passes, or a folder go build skips is read.
func TestAFolderASlotSparesOutsideAUnitOfItsKindIsAFinding(t *testing.T) {
	t.Parallel()
	const host, pkgs = "linters.settings.depguard.rules.os-host.files", "linters.settings.depguard.rules.no-os-packages.files"
	rules := "version: \"2\"\nlinters:\n  settings:\n    depguard:\n      rules:\n"
	both := rules +
		"        os-host:\n          files: [\"$all\", \"!**/internal/**\"]\n" +
		"        no-os-packages:\n          files: [\"$all\", \"!**/internal/**\", \"!**/cmd/tool/main.go\", \"!internal/**\"]\n"
	for _, kind := range []string{audit.KindOSFiles, audit.KindOSBoundary} {
		res := audit.Check(t.Context(), slotScenario(kind, both))
		if len(res.Findings) != 1 {
			t.Fatalf("%s: a slot spares internal in the cli pin: want one finding, got %+v", kind, res)
		}
		got := res.Findings[0].Missing
		for _, want := range []string{
			host + " spares internal, of a unit that does not declare the kind platform-library",
			pkgs + " spares cmd/tool/main.go, internal, of a unit that does not declare the kind platform-library",
			pkgs + " spares !internal/**, which this check cannot place in a unit",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the finding does not say %q: %s", kind, want, got)
			}
		}
		if strings.Contains(got, "pkg/sysx") || strings.Contains(got, "testdata") {
			t.Errorf("%s: a folder of the kind's own unit, or one go build skips, is named: %s", kind, got)
		}
	}
	own := rules +
		"        os-host:\n          files: [\"$all\", \"!**/pkg/sysx/**\"]\n" +
		"        no-os-packages:\n          files: [\"$all\", \"!**/pkg/sysx/**\"]\n"
	for _, kind := range []string{audit.KindOSFiles, audit.KindOSBoundary} {
		in := slotScenario(kind, own)
		delete(in.Repo.(fstest.MapFS), "internal/report/size_linux.go")
		if res := audit.Check(t.Context(), in); len(res.Findings) != 0 {
			t.Errorf("%s: a slot that spares only the kind's own unit, got %+v", kind, res.Findings)
		}
	}
}

// TestASlotThatNarrowsItsBanToWhatItListsIsAFinding: depguard reads each
// entry of files as a glob its rule applies to, so an entry that is neither
// "$all" nor a spare "!..." narrows the ban to what it names, and a list
// without "$all" bans only what it lists; each is a finding that names the
// entry or the slot, in os-files and os-boundary.
// Planted failure: a positive entry is skipped as harmless, or a list of
// spares alone, with no "$all", passes.
func TestASlotThatNarrowsItsBanToWhatItListsIsAFinding(t *testing.T) {
	t.Parallel()
	const host, pkgs = "linters.settings.depguard.rules.os-host.files", "linters.settings.depguard.rules.no-os-packages.files"
	rules := "version: \"2\"\nlinters:\n  settings:\n    depguard:\n      rules:\n"
	for _, c := range []struct {
		config string
		want   []string
	}{
		{rules + "        os-host:\n          files: [\"$all\", \"**/pkg/sysx/**\"]\n" +
			"        no-os-packages:\n          files: [\"$all\", \"$test\"]\n",
			[]string{host + " spares **/pkg/sysx/**, which this check cannot place in a unit",
				pkgs + " spares $test, which this check cannot place in a unit"}},
		{rules + "        os-host:\n          files: [\"**/pkg/sysx/**\"]\n" +
			"        no-os-packages:\n          files: [\"!**/pkg/sysx/**\"]\n",
			[]string{host + ` leaves out "$all", so it bans only what it lists and spares every other file`,
				host + " spares **/pkg/sysx/**, which this check cannot place in a unit",
				pkgs + ` leaves out "$all", so it bans only what it lists and spares every other file`}},
	} {
		for _, kind := range []string{audit.KindOSFiles, audit.KindOSBoundary} {
			in := slotScenario(kind, c.config)
			delete(in.Repo.(fstest.MapFS), "internal/report/size_linux.go")
			res := audit.Check(t.Context(), in)
			if len(res.Findings) != 1 {
				t.Fatalf("%s: a slot that narrows its ban: want one finding, got %+v", kind, res)
			}
			for _, want := range c.want {
				if !strings.Contains(res.Findings[0].Missing, want) {
					t.Errorf("%s: the finding does not say %q: %s", kind, want, res.Findings[0].Missing)
				}
			}
		}
	}
}

// TestASlotSparedFromTheRootIsAFinding: a folder written from the repository's
// root, as |base-path fills it, is one this check cannot place in a unit, so
// it is said and never passed over.
// Planted failure: the form is read as a folder of the kind's own unit, or
// skipped.
func TestASlotSparedFromTheRootIsAFinding(t *testing.T) {
	t.Parallel()
	const host = "linters.settings.depguard.rules.os-host.files"
	config := "version: \"2\"\nlinters:\n  settings:\n    depguard:\n      rules:\n        os-host:\n          files: [\"$all\", \"!${base-path}/pkg/sysx/**\"]\n"
	in := slotScenario(audit.KindOSFiles, config)
	delete(in.Repo.(fstest.MapFS), "internal/report/size_linux.go")
	res := audit.Check(t.Context(), in)
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0].Missing, host+" spares !${base-path}/pkg/sysx/**, which this check cannot place in a unit") {
		t.Errorf("got %+v", res)
	}
}

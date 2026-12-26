package audit_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

// boundaryRepo is a repository of packages, each a case of the
// platform-library rule: lib/term defines size for linux and darwin alone,
// lib/only is built for linux alone, lib/bsd for no system of the list,
// lib/api exports syscall's types, lib/fd and internal/fd declare FD as int
// and uintptr, cmd/tool is a main that exports a syscall type, lib/t has a
// test file alone, and lib/bad does not parse.
func boundaryRepo() fstest.MapFS {
	fd := map[string]string{
		"fd_unix.go":    "//go:build !windows\n\npackage fd\n\n// FD is a descriptor.\ntype FD int\n\n// Close closes it.\nfunc (f FD) Close() error { return nil }\n",
		"fd_windows.go": "package fd\n\n// FD is a handle.\ntype FD uintptr\n\n// Close closes it.\nfunc (f FD) Close() error { return nil }\n",
	}
	repo := fstest.MapFS{
		"lib/term/size.go":            {Data: []byte("package term\n\n// Size is the terminal's size.\nfunc Size() (int, int) { return size() }\n")},
		"lib/term/size_linux.go":      {Data: []byte("package term\n\nfunc size() (int, int) { return 80, 24 }\n")},
		"lib/term/size_darwin.go":     {Data: []byte("package term\n\nfunc size() (int, int) { return 80, 24 }\n")},
		"lib/only/only_linux.go":      {Data: []byte("package only\n\n// F is linux's.\nfunc F() {}\n")},
		"lib/bsd/x_freebsd.go":        {Data: []byte("package bsd\n\n// F is freebsd's.\nfunc F() {}\n")},
		"lib/t/t_linux_test.go":       {Data: []byte("package t\n\nfunc onlyLinux() {}\n")},
		"lib/bad/bad.go":              {Data: []byte("package bad\n\nfunc (\n")},
		"lib/term/size_linux_test.go": {Data: []byte("package term\n\nfunc linuxOnly() {}\n")},
		"lib/api/api.go": {Data: []byte("package api\n\nimport sc \"syscall\"\n\n// Raw is a signal.\nfunc Raw() sc.Signal { return 0 }\n\n" +
			"// Conn holds a handle.\ntype Conn struct {\n\tFd sc.Handle\n\tfd sc.Handle\n}\n\n" +
			"// Quiet hides its handle.\ntype Quiet struct{ fd sc.Handle }\n\nvar _ sc.Signal\n")},
		"cmd/tool/main.go": {Data: []byte("package main\n\nimport \"syscall\"\n\n// Raw is a signal.\nfunc Raw() syscall.Signal { return 0 }\n\nfunc main() {}\n")},
	}
	for name, body := range fd {
		repo["lib/fd/"+name] = &fstest.MapFile{Data: []byte(body)}
		repo["internal/fd/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return repo
}

func boundaryInput(repo fstest.MapFS, exempt map[string]bool) audit.Input {
	return audit.Input{
		Repo: repo,
		Sources: []audit.Source{{
			Tool: "gragas", Files: []string{".golangci.yml"}, Kind: audit.KindOSBoundary,
			Host: "linters.settings.depguard.rules.os-host.files",
		}},
		Bindings: []audit.Binding{{Rule: "arch.ports.25", Tool: "gragas", Key: audit.KindOSBoundary}},
		Exempt:   func(string) (string, bool) { return "2099-01-01", true },
		ExemptAt: func(_, file string) (string, bool) {
			return "2099-01-01", exempt[file]
		},
	}
}

// boundaryMissing is the one finding's Missing of in, failing the test when
// there is not exactly one.
func boundaryMissing(t *testing.T, in audit.Input) string {
	t.Helper()
	res := audit.Check(t.Context(), in)
	if len(res.Findings) != 1 {
		t.Fatalf("want one finding, got %+v", res)
	}
	return res.Findings[0].Missing
}

// TestAPlatformLibraryDefinesWhatDiffersForEachSystemBehindOneAPI: each way a
// package leaves a system of the list without its definition, or exports
// what differs by system, is a part of the one finding, and nothing else is:
// a package built for none of the list, an internal or main package's API, a
// test file, and a struct's unexported field are not.
// Planted failure: a sibling, compile, syscall-type or differing-type case
// passes; or an internal, main, test-only or other-system package, an
// unexported field, or a method of one signature in both files is reported.
func TestAPlatformLibraryDefinesWhatDiffersForEachSystemBehindOneAPI(t *testing.T) {
	t.Parallel()
	got := boundaryMissing(t, boundaryInput(boundaryRepo(), nil))
	for _, want := range []string{
		"lib/term/size_darwin.go names a system, and its package has no definition of size for windows",
		"lib/term/size_linux.go names a system, and its package has no definition of size for windows",
		"the package of lib/only has no file built for darwin, windows, so it does not compile there",
		"lib/api/api.go exports Raw, Conn whose types name syscall or golang.org/x/sys",
		"FD has a type that differs by system in lib/fd/fd_unix.go, lib/fd/fd_windows.go",
		"lib/bad/bad.go does not parse",
		"a platform library holds what differs between systems",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the finding does not say %q: %s", want, got)
		}
	}
	for _, not := range []string{"lib/bsd", "internal/fd", "cmd/tool", "lib/t/", "linuxOnly", "Quiet", "FD.Close", "Size"} {
		if strings.Contains(got, not) {
			t.Errorf("the finding names %q: %s", not, got)
		}
	}
}

// TestASiblingForEachSystemOrOneFallbackClearsTheFinding: a file for windows,
// or one fallback built for the systems the others are not, defines size for
// every system of the list.
// Planted failure: a fallback by a negated build line is not read as built
// for windows, or a file built for one system is read for another.
func TestASiblingForEachSystemOrOneFallbackClearsTheFinding(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"size_windows.go": "package term\n\nfunc size() (int, int) { return 80, 24 }\n",
		"size_other.go":   "//go:build !linux && !darwin\n\npackage term\n\nfunc size() (int, int) { return 80, 24 }\n",
	} {
		repo := fstest.MapFS{
			"lib/term/size.go":        boundaryRepo()["lib/term/size.go"],
			"lib/term/size_linux.go":  boundaryRepo()["lib/term/size_linux.go"],
			"lib/term/size_darwin.go": boundaryRepo()["lib/term/size_darwin.go"],
			"lib/term/" + name:        {Data: []byte(body)},
		}
		if res := audit.Check(t.Context(), boundaryInput(repo, nil)); len(res.Findings) != 0 || len(res.NotChecked) != 0 {
			t.Errorf("with %s every system has size, got %+v", name, res)
		}
	}
}

// TestARowOrALiftedUnitWaivesItsOwnBoundaryItem: a row of the exemptions file
// waives the item of the file it names, and a package's item only when it
// names each of its files; a unit whose exemption lifts the rule, or that the
// rule's scope leaves out, is not reported.
// Planted failure: a row waives a file it does not name, a package's item
// falls with one of its files' rows, or an out-of-scope unit is judged.
func TestARowOrALiftedUnitWaivesItsOwnBoundaryItem(t *testing.T) {
	t.Parallel()
	got := boundaryMissing(t, boundaryInput(boundaryRepo(), map[string]bool{
		"lib/term/size_darwin.go": true, "lib/only/only_linux.go": true, "lib/fd/fd_unix.go": true, "lib/bad/bad.go": true,
	}))
	if strings.Contains(got, "size_darwin.go names") || strings.Contains(got, "lib/only") || strings.Contains(got, "bad.go") {
		t.Errorf("a row does not waive its own file's item: %s", got)
	}
	if !strings.Contains(got, "size_linux.go names") || !strings.Contains(got, "FD has a type that differs") {
		t.Errorf("a row waives what names a file it does not name: %s", got)
	}

	in := boundaryInput(boundaryRepo(), nil)
	in.UnitOf = func(_, file string) audit.Unit {
		switch {
		case strings.HasPrefix(file, "lib/api/"), strings.HasPrefix(file, "lib/bad/"):
			return audit.UnitLifted
		case strings.HasPrefix(file, "lib/fd/"), strings.HasPrefix(file, "lib/only/"):
			return audit.UnitOutside
		}
		return audit.UnitJudged
	}
	got = boundaryMissing(t, in)
	for _, not := range []string{"lib/api", "lib/bad", "lib/fd", "lib/only"} {
		if strings.Contains(got, not) {
			t.Errorf("a unit that does not judge the rule is reported, %q: %s", not, got)
		}
	}
	if !strings.Contains(got, "size_linux.go names") {
		t.Errorf("a judged unit is not reported: %s", got)
	}

	// A rule scoped by files judges some of an item's files and not others.
	in.UnitOf = func(_, file string) audit.Unit {
		if file == "lib/fd/fd_unix.go" {
			return audit.UnitOutside
		}
		return audit.UnitJudged
	}
	if got = boundaryMissing(t, in); !strings.Contains(got, "FD has a type that differs") {
		t.Errorf("an item is dropped by its first file, though a later one is judged: %s", got)
	}
}

// TestAPlatformLibraryWhoseSlotIsAtItsDefaultIsABoundaryFinding: with the
// kind declared, a slot left at "$all" or not set is a finding that names
// it; with every slot spared it is none. With the kind not declared, a slot
// that spares a folder is a finding that names it, and none is spared, none.
// Planted failure: a declared kind passes with a slot at "$all", an unset
// slot counts as spared, the default finding fires without the kind, or a
// folder spared without the kind passes.
func TestAPlatformLibraryWhoseSlotIsAtItsDefaultIsABoundaryFinding(t *testing.T) {
	t.Parallel()
	const host, pkgs = "linters.settings.depguard.rules.os-host.files", "linters.settings.depguard.rules.no-os-packages.files"
	clean := func(config string, kinds ...string) audit.Input {
		repo := fstest.MapFS{
			"pkg/term/size.go":   boundaryRepo()["lib/term/size.go"],
			"pkg/term/size_x.go": {Data: []byte("package term\n\nfunc size() (int, int) { return 80, 24 }\n")},
			".golangci.yml":      {Data: []byte(config)},
		}
		in := boundaryInput(repo, nil)
		in.Sources[0].Slots, in.Sources[0].SlotKind = []string{host, pkgs}, "platform-library"
		in.Kinds = kinds
		return in
	}
	rules := "version: \"2\"\nlinters:\n  settings:\n    depguard:\n      rules:\n"
	hostOnly := rules + "        os-host:\n          files: [\"$all\", \"!**/pkg/term/**\"]\n"
	both := hostOnly + "        no-os-packages:\n          files: [\"$all\", \"!**/pkg/term/**\"]\n"

	got := boundaryMissing(t, clean(hostOnly, "platform-library"))
	if !strings.Contains(got, "a unit declares the kind platform-library, and "+pkgs+" is still [\"$all\"]") || strings.Contains(got, host) {
		t.Errorf("the finding does not name the unset slot alone: %s", got)
	}
	if res := audit.Check(t.Context(), clean(both, "platform-library")); len(res.Findings) != 0 {
		t.Errorf("every slot is spared, got %+v", res.Findings)
	}
	got = boundaryMissing(t, clean(hostOnly, "cli"))
	if !strings.Contains(got, host+" spares pkg/term, of a unit that does not declare the kind platform-library") || strings.Contains(got, pkgs) {
		t.Errorf("a slot that spares a folder of a cli unit is not named alone: %s", got)
	}
	if res := audit.Check(t.Context(), clean(rules, "cli")); len(res.Findings) != 0 {
		t.Errorf("no unit declares the kind, and no slot is spared, got %+v", res.Findings)
	}
}

// TestAFileThatImportsCIsBuiltForNoSystem: with cgo off go build leaves out a
// file that imports "C", so a package whose file for darwin imports it does
// not compile on darwin, and what that file defines is defined for no system.
// Planted failure: a file that imports "C" is read as built where its name
// holds.
func TestAFileThatImportsCIsBuiltForNoSystem(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"lib/c/c_linux.go":   {Data: []byte("package c\n\nfunc size() int { return 1 }\n")},
		"lib/c/c_windows.go": {Data: []byte("package c\n\nfunc size() int { return 1 }\n")},
		"lib/c/c_darwin.go":  {Data: []byte("package c\n\n// int size(void) { return 1; }\nimport \"C\"\n\nfunc size() int { return int(C.size()) }\n")},
		".golangci.yml":      {Data: []byte("version: \"2\"\n")},
	}
	got := boundaryMissing(t, boundaryInput(repo, nil))
	if !strings.Contains(got, "the package of lib/c has no file built for darwin, so it does not compile there") {
		t.Errorf("a darwin file that imports \"C\" is read as built for darwin: %s", got)
	}
}

// TestALibraryExportsNoSyscallTypeFromAFileBuiltWithCgo: an importer builds
// with cgo on by default, so a file that imports "C", or is built only with
// the cgo tag, still exports what it declares, and a syscall type there is a
// finding; what such a file defines is still no system's sibling.
// Planted failure: the export check reads only the files built with cgo off.
func TestALibraryExportsNoSyscallTypeFromAFileBuiltWithCgo(t *testing.T) {
	t.Parallel()
	size := []byte("package c\n\nfunc size() int { return 1 }\n")
	repo := fstest.MapFS{
		"lib/c/c_linux.go":    {Data: size},
		"lib/c/c_windows.go":  {Data: size},
		"lib/c/c_darwin.go":   {Data: size},
		"lib/c/raw_darwin.go": {Data: []byte("package c\n\nimport \"C\"\nimport \"syscall\"\n\n// Raw is a signal.\nfunc Raw() syscall.Signal { return 0 }\n")},
		"lib/c/tagged.go":     {Data: []byte("//go:build cgo\n\npackage c\n\nimport \"syscall\"\n\n// Fd is a handle.\nvar Fd syscall.Handle\n")},
		".golangci.yml":       {Data: []byte("version: \"2\"\n")},
	}
	got := boundaryMissing(t, boundaryInput(repo, nil))
	for _, want := range []string{
		"lib/c/raw_darwin.go exports Raw whose type names syscall",
		"lib/c/tagged.go exports Fd whose type names syscall",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the finding does not say %q: %s", want, got)
		}
	}
	if strings.Contains(got, "no definition") || strings.Contains(got, "compile") {
		t.Errorf("a file built only with cgo is read as a sibling: %s", got)
	}
}

// TestALibraryExportsNoSyscallTypeThroughATypeOfItsOwnOrADotImport: an
// alias, an embedded type, a field or an exported method of a type of the
// package carries syscall or golang.org/x/sys to what exports it, through
// any number of such types and across the package's files; a dot import
// leaves no name to tell its exports by; and a //go:build line go build
// refuses is a file that does not parse. Each is a part of the finding, and
// a type that carries nothing, or an unexported one used only inside, is not.
// Planted failure: a type is followed one step or in its own file alone, a
// method or embedded type is not followed, a dot import passes, or a file
// named for a system is read past a broken build line.
func TestALibraryExportsNoSyscallTypeThroughATypeOfItsOwnOrADotImport(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"lib/st/alias.go": {Data: []byte("package st\n\nimport \"syscall\"\n\ntype stat = syscall.Stat_t\n\n" +
			"// Stat is a file's status.\nfunc Stat(p string) (*stat, error) { return nil, nil }\n")},
		"lib/st/embed.go": {Data: []byte("package st\n\n// File is an open file.\ntype File struct{ inner }\n\n" +
			"// Open opens a file.\nfunc Open(p string) File { return File{} }\n")},
		"lib/st/inner.go": {Data: []byte("package st\n\nimport \"syscall\"\n\ntype inner struct{ handle }\n\n" +
			"type handle struct{}\n\n// Raw is the handle's signal.\nfunc (handle) Raw() syscall.Signal { return 0 }\n\n" +
			"type quiet struct{ n int }\n\n// Count is a count.\nfunc Count() quiet { return quiet{} }\n")},
		"lib/dot/dot.go": {Data: []byte("package dot\n\nimport . \"golang.org/x/sys/unix\"\n\n" +
			"// Stat is a file's status.\nfunc Stat(p string) (*Stat_t, error) { return nil, nil }\n")},
		"lib/brk/x_linux.go": {Data: []byte("//go:build linux &&\n\npackage brk\n")},
		".golangci.yml":      {Data: []byte("version: \"2\"\n")},
	}
	got := boundaryMissing(t, boundaryInput(repo, nil))
	for _, want := range []string{
		"lib/st/alias.go exports Stat whose type carries syscall or golang.org/x/sys through a type of its package",
		"lib/st/embed.go exports File, Open whose types carry syscall or golang.org/x/sys through a type of its package",
		"lib/dot/dot.go imports syscall or golang.org/x/sys with a dot",
		"lib/brk/x_linux.go does not parse",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the finding does not say %q: %s", want, got)
		}
	}
	for _, not := range []string{"Count", "lib/st/inner.go"} {
		if strings.Contains(got, not) {
			t.Errorf("a type that carries nothing, or a file that exports nothing, is reported (%q): %s", not, got)
		}
	}
}

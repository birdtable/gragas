package internal

// The operating-system boundary of the shared preset (arch.ports.24): the
// preset shows an operating-system package, a read of runtime.GOOS and
// runtime.GOARCH red outside the host layer and green inside it. This
// repository's own files are held in tree_os_files_test.go.

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hostLayerSlot is the os-host row's files line as the preset keeps it, and
// the text a project that has a host layer puts in its place.
const (
	hostLayerSlot = "files: [\"$all\"]\n          # per-project: leave \"$all\": a product has no host layer. Only a project whose pin\n          # declares the kind platform-library spares its folders as \"!**/<folder>/**\". A file\n          # that has not moved yet carries a row of the project's exemptions file, which only falls.\n          # slot os-host end"
	hostLayerOwn  = "files: [\"$all\", \"!**/host/**\"]\n          # slot os-host end"
)

// osHostPlants is a module of the plants of the operating-system boundary: a
// package outside the host layer, and one inside it, for each way to name a
// system. The three operating-system modules are stand-ins that a replace
// directive points at, so the plants build with no network.
func osHostPlants(preset string) map[string]string {
	stub := func(path, pkg string) map[string]string {
		dir := "stub/" + strings.ReplaceAll(path, "/", "_")
		return map[string]string{
			dir + "/go.mod": "module " + path + "\n\ngo 1.23.0\n",
			dir + "/p.go":   "// Package " + pkg + " is a stand-in.\npackage " + pkg + "\n\n// Name is a stand-in.\nconst Name = \"x\"\n",
		}
	}
	files := map[string]string{
		".golangci.yml": preset,
		"go.mod": "module example.com/planted\n\ngo 1.23.0\n\n" +
			"require (\n\tgithub.com/gofrs/flock v0.0.0\n\tgithub.com/shirou/gopsutil v0.0.0\n\tgolang.org/x/sys v0.0.0\n)\n\n" +
			"replace (\n\tgithub.com/gofrs/flock => ./stub/github.com_gofrs_flock\n\tgithub.com/shirou/gopsutil => ./stub/github.com_shirou_gopsutil\n\tgolang.org/x/sys => ./stub/golang.org_x_sys\n)\n",
	}
	for path, pkg := range map[string]string{"golang.org/x/sys": "sys", "github.com/gofrs/flock": "flock", "github.com/shirou/gopsutil": "gopsutil"} {
		maps.Copy(files, stub(path, pkg))
	}
	use := func(pkg, imp, name string) string {
		return "// Package " + pkg + " is a plant of the operating-system boundary.\npackage " + pkg + "\n\nimport \"" + imp + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return " + name + ".Name }\n"
	}
	for _, where := range []string{"outside", "host/inside"} {
		pkg := filepath.Base(where)
		files[where+"/"+"sys/x.go"] = use(pkg+"sys", "golang.org/x/sys", "sys")
		files[where+"/flock/x.go"] = use(pkg+"flock", "github.com/gofrs/flock", "flock")
		files[where+"/psutil/x.go"] = use(pkg+"psutil", "github.com/shirou/gopsutil", "gopsutil")
		files[where+"/goos/x.go"] = "// Package " + pkg + "goos is a plant of the operating-system boundary.\npackage " + pkg + "goos\n\nimport \"runtime\"\n\n// Is reads the system.\nfunc Is() string { return runtime.GOOS + runtime.GOARCH }\n"
	}
	files["plain/x.go"] = "// Package plain is a control: it names no system.\npackage plain\n\n// Is names none.\nfunc Is() string { return \"none\" }\n"
	return files
}

// TestThePresetShowsAnOperatingSystemPackageOutsideTheHostLayerRed runs the
// pinned golangci-lint with presets/golangci-lint/golangci.yml, a project's host layer
// set in the os-host slot and in an exclusion of forbidigo, over a module of
// plants: x/sys, flock, gopsutil and runtime.GOOS and runtime.GOARCH are
// reported in each package outside the layer, and in none inside it, and the
// package that names no system is reported by nothing.
// Planted failure: the preset drops the os-host row or the forbidigo pattern,
// or its files line spares the plants outside the layer.
func TestThePresetShowsAnOperatingSystemPackageOutsideTheHostLayerRed(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(root, "presets", "golangci-lint", "golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), hostLayerSlot) {
		t.Fatalf("the preset's os-host row does not read\n%s", hostLayerSlot)
	}
	preset := strings.Replace(string(raw), hostLayerSlot, hostLayerOwn, 1) +
		"      - path: ^host/\n        linters: [forbidigo]\n        text: \"arch\\\\.ports\\\\.24:\"\n"
	bin := pinnedLint(t)
	dir := writeModule(t, osHostPlants(preset))
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=depguard,forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the plants are not reported:\n%s", out)
	}
	for _, want := range []string{
		"outside/sys/x.go", "outside/flock/x.go", "outside/psutil/x.go", "outside/goos/x.go",
		"(depguard)", "(forbidigo)", "arch.ports.24",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the lint does not say %q:\n%s", want, out)
		}
	}
	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "no-os-packages") {
			continue // the whole-package row refuses x/sys in the host layer too
		}
		for _, spared := range []string{"host/inside/", "plain/"} {
			if strings.HasPrefix(line, spared) {
				t.Errorf("a control is reported: %s", line)
			}
		}
	}
}

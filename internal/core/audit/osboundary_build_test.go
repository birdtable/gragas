package audit

import (
	"go/build/constraint"
	"testing"
)

// TestAFileIsBuiltForASystemAsGoBuildReadsItsNameAndLine: a file's name and
// build line give the systems it is built for as go build does, with cgo
// off, unix true on each unix, a name's unix, other or wasm no system, and a
// file that imports "C" built for none; a file whose //go:build line go build
// refuses is not read, whatever its name, and a +build line that does not
// parse is skipped.
// Planted failure: a name is matched past its first element or before
// _test, unix is read as a system in a name or as false on darwin, an
// unknown tag such as cgo is read as true, a file that imports "C" is
// built where its name and line hold, or a file named for a system is read
// past a //go:build line that does not parse.
func TestAFileIsBuiltForASystemAsGoBuildReadsItsNameAndLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line string
		cgo        bool
		goos       string
		goarch     string
		want       bool
	}{
		{"x_linux.go", "", false, "linux", "amd64", true},
		{"x_linux.go", "", false, "darwin", "amd64", false},
		{"linux.go", "", false, "darwin", "amd64", true},
		{"x_linux_arm64.go", "", false, "linux", "amd64", false},
		{"x_linux_arm64.go", "", false, "linux", "arm64", true},
		{"x_arm64.go", "", false, "windows", "amd64", false},
		{"x_windows_test.go", "", false, "darwin", "arm64", false},
		{"x_unix.go", "", false, "windows", "amd64", true},
		{"x_other.go", "", false, "windows", "amd64", true},
		{"x_wasm.go", "", false, "linux", "amd64", false},
		{"x.go", "//go:build unix", false, "darwin", "arm64", true},
		{"x.go", "//go:build unix", false, "windows", "amd64", false},
		{"x.go", "//go:build !linux && !darwin", false, "windows", "arm64", true},
		{"x.go", "//go:build cgo", false, "linux", "amd64", false},
		{"x.go", "//go:build go1.21 && gc", false, "linux", "amd64", true},
		{"x.go", "// +build linux darwin", false, "darwin", "amd64", true},
		{"x_linux.go", "//go:build darwin", false, "darwin", "amd64", false},
		{"x_darwin.go", "", true, "darwin", "arm64", false},
		{"x.go", "//go:build unix", true, "linux", "amd64", false},
		{"x.go", "", true, "windows", "amd64", false},
	} {
		var expr constraint.Expr
		if c.line != "" {
			e, err := constraint.Parse(c.line)
			if err != nil {
				t.Fatalf("%s: %v", c.line, err)
			}
			expr = e
		}
		if got := builtFor(c.name, expr, c.cgo, c.goos, c.goarch); got != c.want {
			t.Errorf("builtFor(%s, %q, cgo %v, %s/%s) = %v, want %v", c.name, c.line, c.cgo, c.goos, c.goarch, got, c.want)
		}
	}
	for _, c := range []struct {
		name, line string
		read       bool
	}{
		{"x_linux.go", "//go:build linux &&", false},
		{"x.go", "//go:build (darwin", false},
		{"x_linux.go", "// +build linux,(", true},
		{"x_linux.go", "//go:build linux", true},
	} {
		if _, read := readBoundaryFile("lib/x/"+c.name, []byte(c.line+"\n\npackage x\n")); read != c.read {
			t.Errorf("readBoundaryFile(%s, %q) read %v, want %v: a //go:build line go build refuses is a file that does not parse", c.name, c.line, read, c.read)
		}
	}
}

// TestAFileIsBuiltWithCgoOnAsGoBuildReadsItsNameAndLine: with cgo on, the cgo
// tag holds and its negation does not, and a name still decides.
// Planted failure: the cgo tag is read as false with cgo on, or as true with
// it off.
func TestAFileIsBuiltWithCgoOnAsGoBuildReadsItsNameAndLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line string
		on         bool
		want       bool
	}{
		{"x.go", "//go:build cgo", true, true},
		{"x.go", "//go:build cgo", false, false},
		{"x.go", "//go:build !cgo", true, false},
		{"x.go", "//go:build !cgo", false, true},
		{"x_darwin.go", "", true, true},
		{"x_linux.go", "//go:build cgo", true, false},
	} {
		var expr constraint.Expr
		if c.line != "" {
			e, err := constraint.Parse(c.line)
			if err != nil {
				t.Fatalf("%s: %v", c.line, err)
			}
			expr = e
		}
		if got := buildsFor(c.name, expr, c.on, "darwin", "arm64"); got != c.want {
			t.Errorf("buildsFor(%s, %q, cgo on %v, darwin/arm64) = %v, want %v", c.name, c.line, c.on, got, c.want)
		}
	}
}

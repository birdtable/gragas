package audit

import (
	"go/build/constraint"
	"testing"
)

// TestAFileIsBuiltForASystemAsGoBuildReadsItsNameAndLine: a file's name and
// build line give the systems it is built for as go build does, with cgo
// off, unix true on each unix, a name's unix, other or wasm no system, and a
// file that imports "C" built for none.
// Planted failure: a name is matched past its first element or before
// _test, unix is read as a system in a name or as false on darwin, an
// unknown tag such as cgo is read as true, or a file that imports "C" is
// built where its name and line hold.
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
}

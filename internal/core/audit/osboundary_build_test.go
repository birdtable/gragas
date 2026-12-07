package audit

import (
	"go/build/constraint"
	"testing"
)

// TestAFileIsBuiltForASystemAsGoBuildReadsItsNameAndLine: a file's name and
// build line give the systems it is built for as go build does, with cgo
// off, unix true on each unix, and a name's unix, other or wasm no system.
// Planted failure: a name is matched past its first element or before
// _test, unix is read as a system in a name or as false on darwin, or an
// unknown tag such as cgo is read as true.
func TestAFileIsBuiltForASystemAsGoBuildReadsItsNameAndLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line, goos, goarch string
		want                     bool
	}{
		{"x_linux.go", "", "linux", "amd64", true},
		{"x_linux.go", "", "darwin", "amd64", false},
		{"linux.go", "", "darwin", "amd64", true},
		{"x_linux_arm64.go", "", "linux", "amd64", false},
		{"x_linux_arm64.go", "", "linux", "arm64", true},
		{"x_arm64.go", "", "windows", "amd64", false},
		{"x_windows_test.go", "", "darwin", "arm64", false},
		{"x_unix.go", "", "windows", "amd64", true},
		{"x_other.go", "", "windows", "amd64", true},
		{"x_wasm.go", "", "linux", "amd64", false},
		{"x.go", "//go:build unix", "darwin", "arm64", true},
		{"x.go", "//go:build unix", "windows", "amd64", false},
		{"x.go", "//go:build !linux && !darwin", "windows", "arm64", true},
		{"x.go", "//go:build cgo", "linux", "amd64", false},
		{"x.go", "//go:build go1.21 && gc", "linux", "amd64", true},
		{"x.go", "// +build linux darwin", "darwin", "amd64", true},
		{"x_linux.go", "//go:build darwin", "darwin", "amd64", false},
	} {
		var expr constraint.Expr
		if c.line != "" {
			e, err := constraint.Parse(c.line)
			if err != nil {
				t.Fatalf("%s: %v", c.line, err)
			}
			expr = e
		}
		if got := builtFor(c.name, expr, c.goos, c.goarch); got != c.want {
			t.Errorf("builtFor(%s, %q, %s/%s) = %v, want %v", c.name, c.line, c.goos, c.goarch, got, c.want)
		}
	}
}

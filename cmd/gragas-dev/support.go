package main

// host is the system the toolchain builds for here, as go env says it.
type host struct{ goos, goarch string }

func (h host) platform() string { return h.goos + "/" + h.goarch }

// skipDir is whether a folder is no package of the table: tooling, build
// output, fixtures.
func skipDir(name string) bool {
	switch name {
	case ".git", ".tools", "node_modules", "bin", "dist", "times", "testdata", "vendor":
		return true
	}
	return false
}

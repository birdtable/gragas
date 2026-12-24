package coreapi

import (
	"testing"
	"testing/fstest"
)

// FuzzPackageManagerOf: whatever a package.json holds, the answer names one of
// the four managers or none, and where it says why it names none.
func FuzzPackageManagerOf(f *testing.F) {
	f.Add([]byte(`{"packageManager":"pnpm@9.0.0","workspaces":["a"]}`))
	f.Add([]byte(`{"packageManager":"other@1"}`))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, data []byte) {
		m := PackageManagerOf(fstest.MapFS{"package.json": {Data: data}})
		switch m.Name {
		case "", managerNPM, managerPNPM, managerYarn, managerBun:
		default:
			t.Errorf("a manager of no known name: %q", m.Name)
		}
		if m.Why != "" && m.Name != "" {
			t.Errorf("why none, and yet %q", m.Name)
		}
	})
}

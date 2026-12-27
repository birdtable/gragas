package plugin

import (
	"bytes"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// firstValued is a command whose one table is written with a first value,
// 0x40 0x00, then its type, its limits and the value, here a null.
func firstValued(t *testing.T, l limits) []byte {
	t.Helper()
	plain := tabled(l).bytes()
	was := section(4, 1, append([]byte{funcref}, memLimits(l)...))
	entry := append([]byte{0x40, 0x00, funcref}, memLimits(l)...)
	is := section(4, 1, append(entry, 0xd0, funcref, opEnd))
	if !bytes.Contains(plain, was) {
		t.Fatal("the module has no table section to rewrite")
	}
	return bytes.Replace(plain, was, is, 1)
}

// TestATableWithAFirstValueIsRefusedAtOpen: a table is read as its type and
// its limits, so one written any other way is refused.
func TestATableWithAFirstValueIsRefusedAtOpen(t *testing.T) {
	t.Parallel()
	for name, l := range map[string]limits{
		"a least one past the limit": {least: TableLimit + 1, most: -1},
		"a small least":              {least: 1, most: -1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := compilingBytes(t, RuntimeConfig(), firstValued(t, l)); !errors.Is(err, port.ErrModule) {
				t.Errorf("a table with a first value, %s = %v; want port.ErrModule", name, err)
			}
		})
	}
}

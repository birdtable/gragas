package pluginbundle_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/pluginbundle"
)

// lockWith is a lock of one entry, lint-a at version.
func lockWith(version string) []byte {
	return []byte(`{"contract": 4, "plugins": [{"name": "lint-a", "version": "` + version +
		`", "source": "file:lint-a", "digest": "sha256:` + strings.Repeat("a", 64) + `"}]}` + "\n")
}

// TestALockReadsAVersionWithNoLeadingZero: each part 0 or a whole number
// that does not start with 0 is read.
func TestALockReadsAVersionWithNoLeadingZero(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"0.0.0", "0.10.0", "10.20.300", "1.0.9"} {
		got, err := pluginbundle.DecodePluginLock(lockWith(v))
		if err != nil || len(got) != 1 || got[0].Ref.Version != v {
			t.Errorf("DecodePluginLock of %s = %+v, %v, want the one entry", v, got, err)
		}
	}
}

// TestVersionFormedIsSemverAndVersionShapedTakesALeadingZero: a version
// with a leading zero in any part is shaped but not formed, so no caller
// takes it as one semver orders. Planted failure: VersionFormed answering
// the shaped form, as it did.
func TestVersionFormedIsSemverAndVersionShapedTakesALeadingZero(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		version        string
		formed, shaped bool
	}{
		{"0.0.0", true, true},
		{"1.0.9", true, true},
		{"10.20.300", true, true},
		{"02.0.0", false, true},
		{"2.00.0", false, true},
		{"2.0.01", false, true},
		{"00.0.0", false, true},
		{"2.0", false, false},
		{"v2.0.0", false, false},
		{"2.0.0-rc.1", false, false},
	} {
		if got := pluginbundle.VersionFormed(row.version); got != row.formed {
			t.Errorf("VersionFormed(%q) = %v, want %v", row.version, got, row.formed)
		}
		if got := pluginbundle.VersionShaped(row.version); got != row.shaped {
			t.Errorf("VersionShaped(%q) = %v, want %v", row.version, got, row.shaped)
		}
	}
}

// TestALockEntryWithALeadingZeroIsRefusedByNameWithItsFix: a lock written in
// the form before this one, a part with a leading zero, is refused whole,
// naming the plugin, its version and its folder, and saying how to put it
// right; semver could not order it.
func TestALockEntryWithALeadingZeroIsRefusedByNameWithItsFix(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"02.0.0", "2.00.0", "2.0.01", "00.0.0"} {
		got, err := pluginbundle.DecodePluginLock(lockWith(v))
		if !errors.Is(err, fs.ErrInvalid) || got != nil {
			t.Errorf("DecodePluginLock of %s = %+v, %v, want refused as invalid", v, got, err)
			continue
		}
		for _, want := range []string{
			`plugin lint-a's version "` + v + `" has a leading zero`,
			"plugins/lint-a/" + v,
			"gragas plugin add <folder>",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("DecodePluginLock of %s = %v, want it to say %q", v, err, want)
			}
		}
	}
}

// TestALockEntryThatIsNoVersionIsRefusedAsBefore: a version that is not three
// whole numbers keeps its own refusal; the leading-zero fix is not offered.
func TestALockEntryThatIsNoVersionIsRefusedAsBefore(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"2.0", "v2.0.0", "2.0.0-rc.1", "-1.0.0"} {
		_, err := pluginbundle.DecodePluginLock(lockWith(v))
		if !errors.Is(err, fs.ErrInvalid) || err == nil || !strings.Contains(err.Error(), "/plugins/0/version does not match") || strings.Contains(err.Error(), "leading zero") {
			t.Errorf("DecodePluginLock of %s = %v, want it refused as no version", v, err)
		}
	}
}

// TestALockOfAnotherContractIsRefusedNamingBoth: a lock whose contract is not
// 4 is refused as invalid, saying the contract it holds and the one this
// gragas reads, and its way out, before its entries are read. Planted failures:
// a lock of contract 3 let through; the lock of a later contract read as 4.
func TestALockOfAnotherContractIsRefusedNamingBoth(t *testing.T) {
	t.Parallel()
	const again = "then add each plugin again"
	for _, k := range []struct{ name, contract, out string }{
		{"the first contract", "1", again},
		{"the contract before this one", "3", again},
		{"a contract later than this gragas", "5", "read it with a gragas that does"},
	} {
		c, out := k.contract, k.out
		lock := `{"contract": ` + c + `, "plugins": [{"name": "lint-a", "version": "1.0.0", "source": "file:lint-a", "digest": "sha256:` + strings.Repeat("a", 64) + `"}]}` + "\n"
		got, err := pluginbundle.DecodePluginLock([]byte(lock))
		if !errors.Is(err, fs.ErrInvalid) || got != nil || !strings.Contains(err.Error(), "its contract is "+c+", and this gragas reads 4; ") || !strings.Contains(err.Error(), out) {
			t.Errorf("DecodePluginLock of contract %s = %+v, %v, want refused saying its contract is %s and this gragas reads 4", c, got, err, c)
		}
	}
}

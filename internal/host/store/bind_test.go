package store

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/trust"
)

// TestALoadsPrivateFolderMayLieOnADiskTheMountsName is a Bind plant: it needs
// a disk mounted nosuid, which only a user namespace gives without root
// (trusttest.BindRun, which skips and says why where there is none). With the
// temp folder on that disk, a Load from the files is refused with no mounts,
// as the disk's; with it named that Load passes, and so do one that opens a
// copy and one that builds it. Risk: a person names the disk as the refusal
// says, and each command that loads a rulebook is refused still. Planted:
// either call of trust.FreshFolder handed none, and WithCache dropping the
// Cache's.
func TestALoadsPrivateFolderMayLieOnADiskTheMountsName(t *testing.T) {
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2") // the copy, built while the temp folder is an ordinary one
	c.Report = func(msg string) { t.Errorf("the copy: %s", msg) }
	trusttest.BindRun(t, trusttest.Nosuid, func(entry, dir string) {
		for _, name := range configtest.TempNames(t) {
			t.Setenv(name, dir)
		}
		_, err := New(fileOf(), nil).Load(t.Context(), testTables(), nil, nil, threeRows("p2"))
		if u, ok := errors.AsType[*trust.Unsafe](err); !ok || !u.Unjudged {
			t.Errorf("a load with the temp folder on a nosuid disk, no mounts named: %v; want the disk's refusal", err)
		}
		rb, err := New(fileOf(), []string{entry}).Load(t.Context(), testTables(), nil, nil, threeRows("p2"))
		if err != nil {
			t.Fatalf("the same load with %s named: %v; want it to pass", entry, err)
		}
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
		c.Mounts = []string{entry}
		before := builds.Load()
		loadWith(t, c, "p2")
		if n := builds.Load() - before; n != 0 {
			t.Errorf("a ready copy with %s named was built again %d times; want it opened", entry, n)
		}
		loadWith(t, c, "p3")
		if n := builds.Load() - before; n != 1 {
			t.Errorf("another rulebook with %s named was built %d times; want its copy built once", entry, n)
		}
	})
}

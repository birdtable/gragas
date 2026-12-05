package gatetest

import (
	"os"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMain runs the package's tests isolated, as every package's are: that
// isolation keeps pinned.ReleasesVar, and a package with none hands its tests
// an Inherited without it, so Of would read the clone's folder where the run
// placed the release in the one the variable names.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

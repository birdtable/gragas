package pluginbundle

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// An earlier contract is told apart from a later one, and both stay
// port.ErrContract.
func TestAnEarlierContractIsToldApart(t *testing.T) {
	t.Parallel()
	for data, older := range map[string]bool{`{"contract": 1}`: true, `{"contract": 999}`: false} {
		_, err := readManifest("standin 1.0.0", []byte(data))
		old, ok := errors.AsType[interface {
			error
			OlderThanReads() string
		}](err)
		if !errors.Is(err, port.ErrContract) || ok != older || (ok && old.OlderThanReads() != "standin 1.0.0") {
			t.Errorf("%s: %v, told as older %v, want %v", data, err, ok, older)
		}
	}
}

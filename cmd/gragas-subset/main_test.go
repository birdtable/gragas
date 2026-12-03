package main

import (
	"errors"
	"os"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/port"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// TestTheSubsetFillsEveryRequiredPortOfTheOldForm: the adapters the subset
// wires leave none of the five empty (arch.ports.17).
// TestTheSubsetsAssetsAnswerUnavailableAndNothingElse: Read and List both say
// the platform cannot serve it, never an empty list or a page.
func TestTheSubsetsAssetsAnswerUnavailableAndNothingElse(t *testing.T) {
	t.Parallel()
	var a port.Assets = unavailable{}
	if b, err := a.Read("explorer/index.html"); b != nil || !errors.Is(err, port.ErrUnavailable) {
		t.Errorf("Read = %q, %v, want ErrUnavailable", b, err)
	}
	if l, err := a.List(""); l != nil || !errors.Is(err, port.ErrUnavailable) {
		t.Errorf("List = %v, %v, want ErrUnavailable", l, err)
	}
}

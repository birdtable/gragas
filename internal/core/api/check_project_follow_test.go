package coreapi_test

import (
	"errors"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// linkedTree answers Within: a path of links is a link to where the map says, and "out" leads out of the root.
type linkedTree struct {
	port.Tree
	links map[string]string
}

func (l linkedTree) Within(_ model.Root, abs string) (string, error) {
	p := abs[len("/repo/"):]
	switch to, ok := l.links[p]; {
	case !ok:
		return p, nil
	case to == "out":
		return "", port.ErrOutside
	default:
		return "", &model.LinkedError{To: to, Err: port.ErrLinked}
	}
}

// TestLinksAreFollowedWhileTheyStayInside: a chain of links ends where it leads, one that leaves the root is refused,
// and a loop ends.
//
// Risk: a rule file outside the project is read as the project's.
func TestLinksAreFollowedWhileTheyStayInside(t *testing.T) {
	t.Parallel()
	follow := coreapi.FollowIn(linkedTree{links: map[string]string{"a": "b", "b": "c", "x": "out", "l": "m", "m": "l"}}, "/repo")
	if to, err := follow("a"); to != "c" || err != nil {
		t.Errorf("a leads to %q, %v", to, err)
	}
	if _, err := follow("x"); !errors.Is(err, port.ErrOutside) {
		t.Errorf("x: %v, want outside the root", err)
	}
	if _, err := follow("l"); err == nil {
		t.Error("a loop was followed to an end")
	}
}

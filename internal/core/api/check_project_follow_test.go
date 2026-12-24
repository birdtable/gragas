package coreapi_test

import (
	"errors"
	"strconv"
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
	if abs == "/repo" {
		return "", errors.New("the root itself is no file")
	}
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

// TestTheRootItselfIsReadUnfollowed: "." and a link to the root are the root,
// which the host answers no name for.
//
// Risk: a project whose rule folder is the root has its rules unread.
func TestTheRootItselfIsReadUnfollowed(t *testing.T) {
	t.Parallel()
	follow := coreapi.FollowIn(linkedTree{links: map[string]string{"up": "."}}, "/repo")
	for _, dir := range []string{".", "up"} {
		if to, err := follow(dir); to != "." || err != nil {
			t.Errorf("%s leads to %q, %v", dir, to, err)
		}
	}
}

// TestAChainOfLinksHasABound: 40 names are asked for at most, so a chain of 39
// links is followed to its folder and one of 40 is called a loop.
//
// boundary: maxLinksFollowed
func TestAChainOfLinksHasABound(t *testing.T) {
	t.Parallel()
	for links, followed := range map[int]bool{39: true, 40: false} {
		chain := map[string]string{}
		for i := range links {
			chain[strconv.Itoa(i)] = strconv.Itoa(i + 1)
		}
		to, err := coreapi.FollowIn(linkedTree{links: chain}, "/repo")("0")
		if followed != (err == nil) || followed && to != strconv.Itoa(links) {
			t.Errorf("%d links lead to %q, %v", links, to, err)
		}
	}
}

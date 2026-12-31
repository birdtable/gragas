package project_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const (
	keyOne = "1111111111111111111111111111111111111111111111111111111111111111"
	keyTwo = "2222222222222222222222222222222222222222222222222222222222222222"
)

func answerFile(c *cacheWorld, key string) string {
	return cacheRel("answers", project.RootDigest(c.l.Root)+"-"+key)
}

// kept is a world with one answer kept under keyOne, believed as it stands.
func kept(t *testing.T) *cacheWorld {
	t.Helper()
	c := newCacheWorld(t)
	if !c.cache("1.0.0").KeepAnswer(c.l.Root, keyOne, []byte(`{"a":"é \n"}`+"\n")) {
		t.Fatal("the answer was not kept")
	}
	if got, ok := c.cache("1.0.0").Answer(c.l.Root, keyOne); !ok || string(got) != `{"a":"é \n"}`+"\n" {
		t.Fatalf("the control: the kept answer = %q, %v", got, ok)
	}
	return c
}

func TestAPlantedAnswerIsNotBelieved(t *testing.T) {
	t.Parallel()
	c := kept(t)
	f := answerFile(c, keyOne)
	c.store.files[f] = []byte(strings.Replace(string(c.store.files[f]), "é", "e", 1))
	if got, ok := c.cache("1.0.0").Answer(c.l.Root, keyOne); ok {
		t.Errorf("a changed file answered %q", got)
	}
	c = kept(t)
	f = answerFile(c, keyOne)
	c.store.files[f] = c.store.files[f][:len(c.store.files[f])-7]
	c.seal(t, f)
	if got, ok := c.cache("1.0.0").Answer(c.l.Root, keyOne); ok {
		t.Errorf("a cut file answered %q", got)
	}
}

func TestAGoodAnswerUnderAnotherKeysNameIsNotBelieved(t *testing.T) {
	t.Parallel()
	c := kept(t)
	other := answerFile(c, keyTwo)
	c.store.files[other] = c.store.files[answerFile(c, keyOne)]
	c.seal(t, other)
	if got, ok := c.cache("1.0.0").Answer(c.l.Root, keyTwo); ok {
		t.Errorf("another key's file answered %q", got)
	}
}

func TestAnAnswerIsKeptNowhereWithoutItsDigest(t *testing.T) {
	t.Parallel()
	c := kept(t)
	cache := c.cache("1.0.0")
	cache.Seals = readOnlySeals{cache.Seals}
	if _, ok := cache.Answer(c.l.Root, keyOne); ok {
		t.Error("an answer was read by a state folder that takes no digest")
	}
	if cache.KeepAnswer(c.l.Root, keyTwo, []byte("{}")); c.store.files[answerFile(c, keyTwo)] != nil {
		t.Error("an answer was written whose digest is not kept")
	}
}

// TestAnAnswerOverTheLimitIsNotKept: the limit is of the body as it is
// written, where each quote of an answer takes two bytes. One past it would be
// written, never read, and removed by the trim of every check.
func TestAnAnswerOverTheLimitIsNotKept(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	for name, answer := range map[string]string{
		"over it as it stands":    strings.Repeat("a", project.AnswerLimit+1),
		"over it once it is text": strings.Repeat(`"`, project.AnswerLimit/2+1),
	} {
		if c.cache("1.0.0").KeepAnswer(c.l.Root, keyOne, []byte(answer)) || c.store.files[answerFile(c, keyOne)] != nil {
			t.Errorf("%s: an answer of %d bytes was kept", name, len(answer))
		}
	}
}

// TestTheKeysOfAProjectsAnswersAreItsOwn: the keys are those of the root's own
// files, and a machine with no cache folder yet has none.
// Planted failure: answerFiles taking every file of the folder.
func TestTheKeysOfAProjectsAnswersAreItsOwn(t *testing.T) {
	t.Parallel()
	if got := newCacheWorld(t).cache("1.0.0").AnswerKeys("/none"); len(got) != 0 {
		t.Errorf("with nothing kept, the keys %q", got)
	}
	c := kept(t)
	if !c.cache("1.0.0").KeepAnswer("/another", keyTwo, []byte("{}")) {
		t.Fatal("the other project's answer was not kept")
	}
	if got := c.cache("1.0.0").AnswerKeys(c.l.Root); len(got) != 1 || got[0] != keyOne {
		t.Errorf("the keys %q, want %s alone", got, keyOne)
	}
}

func TestTheOldestAnswersGoPastTheBounds(t *testing.T) {
	t.Parallel()
	for name, bound := range map[string]struct{ files, size int }{"files": {1, 100}, "bytes": {9, 3}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCacheWorld(t)
			builds := 0
			c.explain(t, "1.0.0", &builds)
			c.cache("1.0.0").KeepAnswer(c.l.Root, keyOne, []byte("{}"))
			c.clock.at = c.clock.at.Add(time.Second)
			c.cache("1.0.0").KeepAnswer(c.l.Root, keyTwo, []byte("{}"))
			if err := c.cache("1.0.0").TrimAnswers(c.l.Root, bound.files, bound.size); err != nil {
				t.Fatal(err)
			}
			if c.store.files[answerFile(c, keyOne)] != nil || c.store.files[answerFile(c, keyTwo)] == nil {
				t.Error("want the older answer gone and the newer kept")
			}
			if _, err := c.w.Ports().Seals.Sealed(answerFile(c, keyOne)); err == nil {
				t.Error("the removed answer's digest is still kept")
			}
			if _, ok := c.cache("1.0.0").Answer(c.l.Root, keyTwo); !ok {
				t.Error("the answer left is not believed")
			}
			if _, warm := c.explain(t, "1.0.0", &builds); !warm {
				t.Error("the trim took the explain index's digest")
			}
		})
	}
}

func TestAClearTakesAnAnswerWrittenAMomentAgo(t *testing.T) {
	t.Parallel()
	c := kept(t)
	builds := 0
	c.explain(t, "1.0.0", &builds)
	n, err := c.cache("1.0.0").Sweep(3600)
	if err != nil || n != 1 || c.store.files[answerFile(c, keyOne)] != nil {
		t.Errorf("Sweep = %d, %v; want the one answer removed", n, err)
	}
	if _, warm := c.explain(t, "1.0.0", &builds); !warm {
		t.Error("the sweep took the digest of a file it left")
	}
}

// readOnlySeals is a state folder that can be read and not written.
type readOnlySeals struct{ port.Seals }

func (readOnlySeals) Seal(string, model.Digest) error { return errors.New("read-only") }

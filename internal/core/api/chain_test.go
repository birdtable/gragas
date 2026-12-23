package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// chainWorld is completed's overlay with bundle as its parent's release, its
// identity held to pin ("" for that release's own content hash), and the
// release kept in the releases cache as a fetch held to the release's own
// hash keeps it.
func chainWorld(t *testing.T, bundle, pin string) (*porttest.World, model.Root) {
	t.Helper()
	tag, hash := parentRelease(bundle)
	if pin == "" {
		pin = hash
	}
	w := porttest.NewWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/exclusions.schema.json", "v2/document-bundle.schema.json", "v2/document-trials.schema.json")...)
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("book", map[string]string{
		"rulebook.yaml": overlayIdentity(pin), "structure.yaml": ruleStructure,
		"language/go/rules/errors.yaml": bookRules, "language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	w.Seed(releasesCache, nil)
	w.SeedRelease(parentSource, parentTag, tag)
	if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, release.Want{Source: parentSource, Version: "0.9.0", ContentHash: hash}, nil); err != nil {
		t.Fatal(err)
	}
	return w, root
}

// grandparent is the stand-in as a release that extends a rulebook of its
// own: a third layer.
func grandparent(t *testing.T) string {
	t.Helper()
	const at = "\"identity\": {\n    \"format\": 1,"
	b := standIn(t)
	if !strings.Contains(b, at) {
		t.Fatalf("the stand-in's identity no longer opens with %q", at)
	}
	return strings.Replace(b, at, "\"identity\": {\n    \"extends\": {\n      \"content_hash\": \"sha256:"+strings.Repeat("a", 64)+
		"\",\n      \"rulebook\": \"fixture-grand\",\n      \"version\": \"2.0.0\"\n    },\n    \"format\": 1,", 1)
}

// offline is a Remote with the network off: it reads the releases cache, and
// a call that would reach a source fails the test.
type offline struct {
	port.Remote
	t *testing.T
}

func (o offline) Fetch(_ context.Context, from, tag string) (model.Root, error) {
	o.t.Errorf("fetched %s %s with the network off", from, tag)
	return "", errors.New("the network is off")
}

func (o offline) TipFile(_ context.Context, from, p string) (model.TipFile, error) {
	o.t.Errorf("read %s of %s with the network off", p, from)
	return model.TipFile{}, errors.New("the network is off")
}

// networkOff is the world's ports with the network off.
func networkOff(t *testing.T, w *porttest.World) port.Ports {
	t.Helper()
	p := w.Ports()
	p.Remote = offline{Remote: p.Remote, t: t}
	return p
}

// TestAParentWithoutThePinsHashIsRefusedByResolveNamingTheField: a release in
// the cache whose content hash is not the one rulebook.yaml holds is refused
// (hash-mismatch) naming extends.content_hash, a refusal and not a parent
// to fetch again, and nothing of it is resolved. A hash that is empty (a lightweight tag states none), or in
// no form, is refused as well, naming the field, before any release is read. Risk:
// a resolve that lists the rules of a parent its maintainer never gave the
// hash of, or one that sends the person to fetch what fetching cannot mend.
func TestAParentWithoutThePinsHashIsRefusedByResolveNamingTheField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := chainWorld(t, standIn(t)+"\n", standInHash(t))
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	r, err := coreapi.ResolveChain(ctx, networkOff(t, w), root, ask)
	if !coreapi.RefusedRelease(err) || !errors.Is(err, coreapi.ErrNotReady) {
		t.Fatalf("resolved %+v, err = %v; want the release refused", r, err)
	}
	for _, want := range []string{"refused (" + string(release.HashMismatch) + ")", "rulebook.yaml: extends.content_hash gives " + standInHash(t)} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v; want it to say %q", err, want)
		}
	}
	if len(r.Resolved.Layers) != 0 {
		t.Errorf("a refused parent resolved to layers %v", r.Resolved.Layers)
	}
	for name, c := range map[string]struct {
		hash  string
		cause release.Cause
	}{
		"empty":               {`""`, release.HashEmpty},
		"another algorithm":   {"md5:" + strings.Repeat("a", 64), release.HashForm},
		"the old sha256 form": {"sha256:" + strings.Repeat("a", 64), release.HashForm},
	} {
		w, root := chainWorld(t, standIn(t), c.hash)
		r, err := coreapi.ResolveChain(ctx, networkOff(t, w), root, ask)
		if !coreapi.RefusedRelease(err) {
			t.Errorf("%s: err = %v; want the release refused", name, err)
			continue
		}
		for _, want := range []string{"refused (" + string(c.cause) + ")", "rulebook.yaml: extends.content_hash is "} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: err = %v; want it to say %q", name, err, want)
			}
		}
		if len(r.Resolved.Layers) != 0 {
			t.Errorf("%s: a refused parent resolved to layers %v", name, r.Resolved.Layers)
		}
	}
}

// TestAParentThatExtendsAnotherEndsNotReadyNamingIt: a chain is two layers.
// A parent release that pins a parent of its own ends not ready naming both
// pins, and is not resolved as if it were a base; it is no refusal, since the
// release holds to its hash. Risk: a third layer's rules silently missing
// from the effective rulebook.
func TestAParentThatExtendsAnotherEndsNotReadyNamingIt(t *testing.T) {
	t.Parallel()
	w, root := chainWorld(t, grandparent(t), "")
	r, err := coreapi.ResolveChain(context.Background(), networkOff(t, w), root, coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema})
	if _, ok := errors.AsType[*coreapi.ParentError](err); !ok || !errors.Is(err, coreapi.ErrNotReady) || coreapi.RefusedRelease(err) {
		t.Fatalf("resolved %+v, err = %v; want not ready", r, err)
	}
	if want := "a chain past two layers is not resolved yet: the parent fixture-parent 0.9.0 extends fixture-grand 2.0.0"; !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v; want it to say %q", err, want)
	}
}

// TestAParentRuleInTheOverlaysPartIsAnErrorOfTheChain: a parent release that
// holds a rule in the part the overlay writes its rules in does not resolve,
// and the error names both layers. Risk: two layers' rules mixed under one
// prefix and listed as one chain.
func TestAParentRuleInTheOverlaysPartIsAnErrorOfTheChain(t *testing.T) {
	t.Parallel()
	b := standIn(t)
	if !strings.Contains(b, `"id": "std.errors.2"`) {
		t.Fatal("the stand-in no longer holds std.errors.2")
	}
	w, root := chainWorld(t, strings.Replace(b, `"id": "std.errors.2"`, `"id": "go.errors.2"`, 1), "")
	_, err := coreapi.ResolveChain(context.Background(), networkOff(t, w), root, coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema})
	if want := "layer house: rule go.errors.1 is in the part go, which layer fixture-parent holds"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v; want it to say %q", err, want)
	}
}

// TestResolveAndCheckReadTheSameWithTheNetworkOff (done-when 4): with the
// parent in the cache, resolve and the book load check makes give the same
// document with the network off as with it on, and neither reaches a source;
// with the cache empty, resolve ends not ready and still fetches nothing.
// Risk: a read-only command that reaches the network, so its answer depends
// on what a source says that day.
func TestResolveAndCheckReadTheSameWithTheNetworkOff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := chainWorld(t, standIn(t), "")
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	rs := coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	var docs [2][2]string
	for i, p := range []port.Ports{w.Ports(), networkOff(t, w)} {
		r, err := coreapi.ResolveChain(ctx, p, root, ask)
		if err != nil {
			t.Fatal(err)
		}
		v, err := coreapi.ValidateReleased(ctx, p, root, "", rs)
		if err != nil {
			t.Fatal(err)
		}
		for j, x := range []any{coreapi.ResolveDocument(r), v} {
			b, err := json.Marshal(x)
			if err != nil {
				t.Fatal(err)
			}
			docs[i][j] = string(b)
		}
	}
	if docs[0] != docs[1] {
		t.Errorf("the network on:\n%s\nthe network off:\n%s", docs[0], docs[1])
	}
	if !strings.Contains(docs[1][0], `"fixture-parent","house"`) {
		t.Errorf("resolve with the network off: %s; want the two layers", docs[1][0])
	}

	empty, eroot := completed(t)
	_, err := coreapi.ResolveChain(ctx, networkOff(t, empty), eroot, coreapi.ChainAsk{Cache: releasesCache, Contracts: empty.Ports().Schema})
	if !errors.Is(err, coreapi.ErrNotReady) || coreapi.RefusedRelease(err) || !strings.Contains(err.Error(), "this command fetches nothing") {
		t.Errorf("an empty cache with the network off: err = %v; want not ready naming the pin", err)
	}
	if cachedParent(t, empty) {
		t.Error("resolve fetched the parent")
	}
}

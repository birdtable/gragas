package project_test

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const cacheAbs = "/cache"

// cacheStore is the cache folder: Replace and Remove write it, ReadOwned
// reads it at its absolute path, and a folder another account can write
// refuses every read.
type cacheStore struct {
	port.Writer
	files    map[string][]byte
	notOwned bool
}

func (s *cacheStore) Replace(_ model.Root, p string, data []byte) error {
	s.files[p] = slices.Clone(data)
	return nil
}

func (s *cacheStore) ReplaceFrom(_ model.Root, p string, src io.Reader) error {
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	s.files[p] = data
	return nil
}

func (s *cacheStore) Remove(_ model.Root, p string) error {
	if _, ok := s.files[p]; !ok {
		return fs.ErrNotExist
	}
	delete(s.files, p)
	return nil
}

func (s *cacheStore) ReadOwned(abs string) ([]byte, error) {
	if s.notOwned {
		return nil, fmt.Errorf("%s: %w", abs, port.ErrNotOwned)
	}
	data, ok := s.files[strings.TrimPrefix(abs, cacheAbs+"/")]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

// countingTree is the project's tree, naming each file it is asked to read;
// it lists the cache folder from the store.
type countingTree struct {
	port.Tree
	store *cacheStore
	read  []string
}

func (c *countingTree) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	if root != model.Root(cacheAbs) {
		return c.Tree.List(root, dir, scope)
	}
	var out []model.Entry
	for p := range c.store.files {
		if strings.HasPrefix(p, dir+"/") {
			out = append(out, model.Entry{Path: p})
		}
	}
	slices.SortFunc(out, func(a, b model.Entry) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (c *countingTree) Read(root model.Root, p string) ([]byte, error) {
	c.read = append(c.read, p)
	return c.Tree.Read(root, p)
}

// cacheRel is the cache file of a kind for a root digest, as the settings
// place it (config.CachePath, which a context may not import).
func cacheRel(kind, rootDigest string) string { return kind + "/" + rootDigest }

type fixedClock struct{ at time.Time }

func (c *fixedClock) Now() time.Time { return c.at }

// cacheWorld is a project with a lock, two manifests and a rulebook, and an
// empty cache folder.
type cacheWorld struct {
	w     *porttest.World
	files map[string]string
	tree  *countingTree
	store *cacheStore
	clock *fixedClock
	l     project.Loaded
}

func newCacheWorld(t testing.TB) *cacheWorld {
	t.Helper()
	w := porttest.NewWorld(t)
	files := map[string]string{
		".gragas/lock.json":       "lock: 1\n",
		"a/.gragas/manifest.json": "a: 1\n",
		"b/.gragas/manifest.json": "b: 1\n",
		"rulebook/rules.yaml":     "rules: []\n",
	}
	root := w.Seed(repoDir, files)
	store := &cacheStore{files: map[string][]byte{}}
	return &cacheWorld{
		w:     w,
		files: files,
		tree:  &countingTree{Tree: w.Ports().Tree, store: store},
		store: store,
		clock: &fixedClock{at: time.Unix(1_800_000_000, 0)},
		l:     project.Loaded{Root: root, Rulebook: root, Pin: model.Pin{Version: "2.0.0"}, Sum: model.TreeSum{Fingerprint: "t2:" + strings.Repeat("a", 64)}},
	}
}

func (c *cacheWorld) cache(version string) project.Cache {
	return project.Cache{
		Tree: c.tree, Owned: c.store, Writer: c.store, Folder: model.Root(cacheAbs),
		Rel: cacheRel, Abs: func(rel string) string { return path.Join(cacheAbs, rel) },
		Version: version, Clock: c.clock, Seals: c.w.Ports().Seals,
	}
}

// seal keeps the digest of the cache file f as it is now, as if gragas had
// written it so: what is left to refuse it is its own form.
func (c *cacheWorld) seal(t *testing.T, f string) {
	t.Helper()
	if err := c.w.Ports().Seals.Seal(f, model.Digest(digest.Prefixed(c.store.files[f]))); err != nil {
		t.Fatal(err)
	}
}

// build is the index a cold explain makes, reading the rulebook and the
// manifests, and how many times it ran.
func (c *cacheWorld) build(n *int) func() (project.Index, error) {
	return func() (project.Index, error) {
		*n++
		if _, err := c.tree.Read(c.l.Root, "rulebook/rules.yaml"); err != nil {
			return project.Index{}, err
		}
		idx := project.Index{Rows: []project.IndexRow{{ID: "go.errors.1", Aliases: []string{"E1"}, Entries: []string{"vet"}, Statement: "wrap", Standing: "in force", Scope: []string{"**/*.go"}}}}
		// an entry, its layer and decision named by the book this
		// index is built for: a copy kept under another book would name a stale one.
		idx.Preset = []project.IndexBinding{{Rule: "go.errors.1", Tool: "vet", Target: "config", Key: "k", Value: true,
			Layer: "layer-" + c.l.Sum.Fingerprint, Decision: "decision-" + c.l.Sum.Fingerprint}}
		for _, m := range []string{"a/.gragas/manifest.json", "b/.gragas/manifest.json"} {
			data, err := c.tree.Read(c.l.Root, m)
			if err != nil {
				return project.Index{}, err
			}
			idx.Manifests = append(idx.Manifests, project.ManifestDigest{Path: m, Digest: hexOf(data)})
		}
		return idx, nil
	}
}

func hexOf(b []byte) string { return digest.Hex(b) }

// book is the key of the world's pinned release.
func (c *cacheWorld) book(t testing.TB) string {
	t.Helper()
	key, ok := project.BookKey(c.l)
	if !ok {
		t.Fatal("the world's book has no key")
	}
	return key
}

// change makes the file at p of the project hold content.
func (c *cacheWorld) change(p, content string) {
	c.files[p] = content
	c.w.Seed(repoDir, c.files)
}

func (c *cacheWorld) explain(t *testing.T, version string, builds *int) (project.Index, bool) {
	t.Helper()
	idx, warm, err := c.cache(version).Explain(c.l, ".gragas/lock.json", c.book(t), c.build(builds))
	if err != nil {
		t.Fatalf("Explain = %v", err)
	}
	return idx, warm
}

func (c *cacheWorld) explainFile() string {
	return cacheRel("explain", project.RootDigest(c.l.Root))
}

// TestAWarmExplainReadsOnlyTheLockAndManifests: the second explain uses the
// kept index, reading the lock and the two manifests it names and nothing
// else, no rulebook file, and makes no build, so starts no child.
func TestAWarmExplainReadsOnlyTheLockAndManifests(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds := 0
	cold, warm := c.explain(t, "1.0.0", &builds)
	if warm || builds != 1 {
		t.Fatalf("first explain: warm %v, builds %d, want a cold build", warm, builds)
	}
	c.tree.read = nil
	got, warm := c.explain(t, "1.0.0", &builds)
	if !warm || builds != 1 {
		t.Fatalf("second explain: warm %v, builds %d, want the kept index", warm, builds)
	}
	want := []string{".gragas/lock.json", "a/.gragas/manifest.json", "b/.gragas/manifest.json"}
	if !slices.Equal(c.tree.read, want) {
		t.Errorf("a warm explain read %q, want only %q", c.tree.read, want)
	}
	if fmt.Sprint(got) != fmt.Sprint(cold) {
		t.Errorf("the kept index = %v, want what was built, %v", got, cold)
	}
}

// TestTheIndexIsRebuiltWhenItsKeyChanges is a property: over seeded runs of
// changes to the lock, a manifest, the book (another release's content hash)
// and the gragas version, or none, an
// explain is warm exactly when nothing changed since the index was written.
func TestTheIndexIsRebuiltWhenItsKeyChanges(t *testing.T) {
	t.Parallel()
	for seed := range uint64(300) {
		g := configtest.NewDraw(seed)
		c := newCacheWorld(t)
		version := "1.0.0"
		builds := 0
		c.explain(t, version, &builds)
		for step := range 6 {
			changed := true
			switch g.Uint64() % 6 {
			case 0:
				c.change(".gragas/lock.json", fmt.Sprintf("lock: %d-%d\n", seed, step))
			case 1:
				m := []string{"a", "b"}[g.Uint64()%2] + "/.gragas/manifest.json"
				c.change(m, fmt.Sprintf("m: %d-%d\n", seed, step))
			case 2:
				version = fmt.Sprintf("1.0.%d", step+1)
			case 3:
				c.l.Sum.Fingerprint = fmt.Sprintf("t2:%064x", seed*10+uint64(step)+1)
			case 4: // another file of the book changed: it is inside its content hash
				c.l.Sum.Fingerprint = fmt.Sprintf("t2:%064x", seed*10+uint64(step)+500_000)
			default:
				changed = false
			}
			before := builds
			idx, warm, err := c.cache(version).Explain(c.l, ".gragas/lock.json", c.book(t), c.build(&builds))
			if err != nil {
				t.Fatalf("seed %d step %d: Explain = %v", seed, step, err)
			}
			if warm == changed || (builds > before) != changed {
				t.Fatalf("seed %d step %d: changed %v, warm %v, builds %d -> %d", seed, step, changed, warm, before, builds)
			}
			if len(idx.Preset) != 1 || idx.Preset[0].Layer != "layer-"+c.l.Sum.Fingerprint || idx.Preset[0].Decision != "decision-"+c.l.Sum.Fingerprint {
				t.Fatalf("seed %d step %d: the entry served is %+v, not the current book's", seed, step, idx.Preset)
			}
		}
	}
}

// TestACacheFileThatCannotBeTrustedIsRebuilt plants a kept index cut short,
// with another digest, of another format, kind or version, or in a folder
// another account can write, each with its digest kept as if gragas had
// written it: each is rebuilt, and never half used.
func TestACacheFileThatCannotBeTrustedIsRebuilt(t *testing.T) {
	t.Parallel()
	plants := map[string]func(c *cacheWorld, data []byte) []byte{
		"cut short":     func(_ *cacheWorld, d []byte) []byte { return d[:len(d)-7] },
		"no first line": func(_ *cacheWorld, d []byte) []byte { return d[:20] },
		"empty":         func(_ *cacheWorld, _ []byte) []byte { return nil },
		"not its digest": func(_ *cacheWorld, d []byte) []byte {
			return []byte(strings.Replace(string(d), "go.errors.1", "go.errors.2", 1))
		},
		"another format":  func(_ *cacheWorld, d []byte) []byte { return field(d, 2, "1") },
		"another kind":    func(_ *cacheWorld, d []byte) []byte { return field(d, 1, "config") },
		"another version": func(_ *cacheWorld, d []byte) []byte { return field(d, 3, "0.9.0") },
		"no time":         func(_ *cacheWorld, d []byte) []byte { return field(d, 4, "0") },
		"not owned": func(c *cacheWorld, d []byte) []byte {
			c.store.notOwned = true
			return d
		},
	}
	for name, plant := range plants {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCacheWorld(t)
			builds := 0
			c.explain(t, "1.0.0", &builds)
			f := c.explainFile()
			c.store.files[f] = plant(c, c.store.files[f])
			c.seal(t, f)
			idx, warm := c.explain(t, "1.0.0", &builds)
			if warm || builds != 2 || len(idx.Rows) != 1 || idx.Rows[0].ID != "go.errors.1" {
				t.Errorf("explain over a planted file: warm %v, builds %d, rows %v; want a rebuild", warm, builds, idx.Rows)
			}
		})
	}
}

// field is data with the nth field of its first line set to v.
func field(data []byte, n int, v string) []byte {
	head, rest, _ := strings.Cut(string(data), "\n")
	f := strings.Split(head, " ")
	f[n] = v
	return []byte(strings.Join(f, " ") + "\n" + rest)
}

// TestTheConfigCacheKeepsEachSet: a set is read once and then kept, and a
// second set of the same root is kept beside the first.
func TestTheConfigCacheKeepsEachSet(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	reads := 0
	read := func(name string) func() ([]plugin.Entry, error) {
		return func() ([]plugin.Entry, error) {
			reads++
			return []plugin.Entry{{Key: name, On: true, Value: canon.String(name)}}, nil
		}
	}
	files := []project.ConfigFile{{Tool: "vet", Path: "a/.gragas/manifest.json"}}
	one, err := project.ConfigSetDigest(c.tree, c.l, "vet", "1", files)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := project.ConfigSetDigest(c.tree, c.l, "vet", "2", files)
	if one == two {
		t.Fatalf("the tool's version does not change the set's digest")
	}
	steps := []struct {
		set  string
		warm bool
		want string
	}{{one, false, "one"}, {one, true, "one"}, {two, false, "two"}, {one, true, "one"}, {two, true, "two"}}
	for i, s := range steps {
		got, warm, err := c.cache("1.0.0").Config(c.l, s.set, read(s.want))
		if err != nil || warm != s.warm || len(got) != 1 || got[0].Key != s.want {
			t.Errorf("step %d: Config = %v, warm %v, %v; want %s, warm %v", i, got, warm, err, s.want, s.warm)
		}
	}
	if reads != 2 {
		t.Errorf("the tools were read %d times, want 2", reads)
	}
}

// TestSweepRemovesFilesPastKeep: a file older than keep and one that cannot
// be trusted are removed; a fresh one stays.
func TestSweepRemovesFilesPastKeep(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds := 0
	c.explain(t, "1.0.0", &builds)
	cfg := cacheRel("config", project.RootDigest(c.l.Root))
	c.store.files[cfg] = []byte("garbage")
	cache := c.cache("1.0.0")
	if stale, err := cache.Stale(3600); err != nil || !slices.Equal(stale, []string{cfg}) {
		t.Fatalf("Stale now = %q, %v; want the untrusted file alone", stale, err)
	}
	n, err := cache.Sweep(3600)
	if err != nil || n != 1 {
		t.Fatalf("Sweep now = %d, %v; want the untrusted file alone removed", n, err)
	}
	c.clock.at = c.clock.at.Add(2 * time.Hour)
	if n, err = cache.Sweep(3600); err != nil || n != 1 {
		t.Fatalf("Sweep past keep = %d, %v; want 1", n, err)
	}
	if len(c.store.files) != 0 {
		t.Errorf("left %v", c.store.files)
	}
}

// TestAVersionThatIsNotOneWordIsRefusedAtWrite: a version with a space or a
// line break would make a first line no read parses, so every index would be
// rebuilt and every clear would remove it; the write refuses it loudly and
// keeps nothing.
func TestAVersionThatIsNotOneWordIsRefusedAtWrite(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"v0.1.0 go1.27.4", "(devel) (81254d2) go1.27.4", "1.0.0\n", ""} {
		c := newCacheWorld(t)
		builds := 0
		_, _, err := c.cache(v).Explain(c.l, ".gragas/lock.json", c.book(t), c.build(&builds))
		if err == nil || !strings.Contains(err.Error(), "no one word") {
			t.Errorf("version %q: Explain = %v, want the write refused", v, err)
		}
		if len(c.store.files) != 0 {
			t.Errorf("version %q: a file was kept: %v", v, c.store.files)
		}
	}
}

// TestTheBookKeyOfAReleaseIsItsVersionAndHash: a pinned release is keyed by
// its version and content hash, and another hash is another key; a folder
// book has no key.
func TestTheBookKeyOfAReleaseIsItsVersionAndHash(t *testing.T) {
	t.Parallel()
	l := project.Loaded{Pin: model.Pin{Version: "1.2.0"}, Sum: model.TreeSum{Fingerprint: "t2:" + strings.Repeat("a", 64)}}
	key, ok := project.BookKey(l)
	if !ok || key != "release 1.2.0 t2:"+strings.Repeat("a", 64) {
		t.Errorf("BookKey of a release = %q, %v", key, ok)
	}
	l.Sum.Fingerprint = "t2:" + strings.Repeat("b", 64)
	if other, _ := project.BookKey(l); other == key {
		t.Errorf("another content hash kept the key %q", key)
	}
	if none, ok := project.BookKey(project.Loaded{}); ok || none != "" {
		t.Errorf("BookKey of a folder book = %q, %v, want no key", none, ok)
	}
}

// TestAFolderBookIsBuiltOnEachNeedAndNeverKept: a book with no key is built
// on every explain, and the cache is neither read nor written, so a hand edit
// of a statement, which leaves no history line, is never answered stale.
func TestAFolderBookIsBuiltOnEachNeedAndNeverKept(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds := 0
	for range 2 {
		if _, warm, err := c.cache("1.0.0").Explain(c.l, ".gragas/lock.json", "", c.build(&builds)); err != nil || warm {
			t.Fatalf("Explain of a folder book = warm %v, %v", warm, err)
		}
	}
	if builds != 2 || len(c.store.files) != 0 {
		t.Errorf("a folder book: %d builds, kept %d files; want 2 builds and none kept", builds, len(c.store.files))
	}
}

// TestAnIndexOfAPrivatePinIsNotKeptForAnother: the key of a pin that says
// private differs from the key of one that does not, in either order.
//
// Risk: a kept index serves a private rulebook's texts to a project not marked
// private, or holds them back from a marked one. Planted: the key of the release
// alone.
func TestAnIndexOfAPrivatePinIsNotKeptForAnother(t *testing.T) {
	t.Parallel()
	l := project.Loaded{}
	l.Pin.Version, l.Sum.Fingerprint = "1.0.0", "t2:abc"
	plain, _ := project.BookKey(l)
	l.Pin.Private = true
	marked, ok := project.BookKey(l)
	if !ok || marked == plain {
		t.Errorf("keys %q and %q, want them to differ", plain, marked)
	}
}

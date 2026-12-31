package project

// The explain index and the effective-config cache (architecture §12, S26):
// what a warm explain reads in place of the rulebook and the tools. Each is
// one file per project root in the engine's cache folder, named by the root's
// digest, never under the project.
//
// This store can be rebuilt: from the rulebook, the lock and the manifests
// (the index), or from the tools' own config (the config cache). Only explain,
// tools and check write it, and cache clear removes it (store.seams.6). A file is
// replaced whole, so a reader sees the old one or the new one, and it is read
// only through the owned read: a cache folder another account can change is
// refused, never read. Any file that cannot be trusted whole (unreadable,
// cut short, of another format or gragas version, or whose digest is not its
// own) is rebuilt and never half used.
//
// Whoever can write the cache folder can make a file that fits its own first
// line, so each file is held to a digest kept outside it too: the Seals port
// keeps, in the state folder and under the file's kind and root, the digest
// of the whole file as gragas wrote it. A file with no such digest, or
// another, is rebuilt without a word. Where the digest cannot be kept, the
// file is not either, and the command ends as it would.
//
// It is sequential: one call reads one file and writes at most one
// (go.concurrency.7). A hold is the caller's: two runs that rebuild at once
// each replace the digest and then the file, each whole: the later wins, or
// the two are of different runs and the next need rebuilds.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// CacheFormat is the layout of the files this build writes. A file of any
// other format, or written by another gragas version, is rebuilt.
const CacheFormat = 5

// The two kinds of file, as the first line of each names it.
const (
	kindExplain = "explain"
	kindConfig  = "config"
)

// Cache is where the explain index and the config cache are kept and how
// they are read and written.
type Cache struct {
	// Tree reads the project's files: the lock, the manifests and the
	// config files whose digests key the cache.
	Tree port.Tree
	// Owned reads a cache file, at the absolute path Abs gives.
	Owned port.Owned
	// Writer replaces and removes a cache file in Folder.
	Writer port.Writer
	// Folder is the cache folder as Tree opened it.
	Folder model.Root
	// Rel is the cache file of a kind (explain or config) for a root digest,
	// relative to Folder, "" for none: config.CachePath.
	Rel func(kind, rootDigest string) string
	// Abs is where a Rel path is on the machine: config.Config.CacheFile.
	Abs func(rel string) string
	// Version is the gragas version that reads and writes the files.
	Version string
	// Clock dates a file when it is written.
	Clock port.Clock
	// Seals keeps the digest each file is held to, outside Folder.
	Seals port.Seals
}

// ManifestDigest is a package manifest the index was built from and the
// digest of its bytes then.
type ManifestDigest struct {
	// Path is relative to the repository's root, slash-separated.
	Path   string
	Digest string
}

// IndexRow is what the index holds of one rule.
type IndexRow struct {
	ID        string
	Aliases   []string
	Entries   []string
	Statement string
	Standing  string
	Scope     []string
	// ScopeParts and ScopeKinds are the parts and kinds the rule's scope
	// names, and Exemptions the exceptions it carries: what a path is judged
	// against to say whether the rule applies to it.
	ScopeParts, ScopeKinds, ScopeTags []string
	Exemptions                        []IndexExemption
	// Subjects are the rule's tags of the subject dimension, which a line of
	// take or skip may name.
	Subjects []string
}

// IndexExemption is one exemption of a rule: the paths, kinds and tags it
// lifts the rule for.
type IndexExemption struct {
	Paths, Kinds, Tags []string
}

// Index is the explain index of one root: the lock digest, the book's key
// (BookKey) and the manifests it was built from, and its rows. Lock is "" for
// a project with no lock.
type Index struct {
	Lock      string
	Book      string
	Manifests []ManifestDigest
	Rows      []IndexRow
	// Preset is the book's resolved chain, each entry with its provenance,
	// which link.Observe reads (index_preset.go).
	Preset []IndexBinding
	// ByHand are the tools whose presets are written by hand, which decides
	// which entries of Preset join.
	ByHand []string
	// Implies is what each tag of the book implies, which widens what a path
	// declares.
	Implies Implications
	// DocsURL and ExplorerURL are the book identity's base addresses of a
	// rule's page and explorer, "" for none: a link is made only from one.
	DocsURL, ExplorerURL string
	// Others are those addresses of each later rulebook of a pin of several,
	// by its name; none for a pin of one.
	Others map[string]Site
}

// Site is a rulebook's base addresses of a rule's page and explorer.
type Site struct{ DocsURL, ExplorerURL string }

// Own is the addresses of the rulebook that writes the rule, and the id it
// writes it under.
func (idx Index) Own(id model.RuleID) (Site, model.RuleID) {
	if name, own, later := id.Booked(); later {
		if other, held := idx.Others[name]; held {
			return other, own
		}
	}
	return Site{DocsURL: idx.DocsURL, ExplorerURL: idx.ExplorerURL}, id
}

// RootDigest is the name a root's cache files have: the digest of its path,
// so no file in the cache folder carries a project's name.
func RootDigest(root model.Root) string { return digest.Hex([]byte(root)) }

// BookKey is what the index keeps of the rulebook l reads, so another book
// rebuilds it: a pinned release's version and content hash, which the cached
// copy is held to as it is opened, and whether the pin says private. A folder of the repository has no key, and
// false: any of its files may be edited by hand with no line in its history
// (S59), and only reading every file would show it, which is the cost the
// index is kept to save. A folder book is built on each need and never kept.
func BookKey(l Loaded) (string, bool) {
	// a project's own rules change with no lock or pin, so no index of them is kept
	if l.Pin.Version == "" || l.Own != "" {
		return "", false
	}
	var key strings.Builder
	key.WriteString("release " + l.Pin.Version + " " + l.Sum.Fingerprint)
	if l.Pin.Private {
		// the index keeps a private rulebook's texts for such a pin alone
		key.WriteString(" private")
	}
	// a pair is one more former number of a rule in the index
	for _, pair := range l.Pin.Same {
		key.WriteString(" same " + pair.Old + "=" + pair.New)
	}
	return key.String(), true
}

// Explain answers the explain index of l: the kept one when its lock digest,
// its book key (BookKey, given as book) and every manifest digest it names
// still hold, read without the rulebook's rules, a listing or a child;
// otherwise the one build makes, which replaces the kept file whole. A book
// with no key, "", is built and neither read from the cache nor kept. lock is
// the lock's path relative to the folder that holds .gragas/, "" for none.
// warm says whether the kept index was used.
func (c Cache) Explain(l Loaded, lock, book string, build func() (Index, error)) (idx Index, warm bool, err error) {
	if book == "" {
		idx, err = build()
		return idx, false, err
	}
	rel := c.Rel(kindExplain, RootDigest(l.Root))
	if rel == "" {
		return Index{}, false, errors.New("the explain index has no place: the cache folder is not set")
	}
	lockDigest, err := c.digestOf(l, lock)
	if err != nil {
		return Index{}, false, err
	}
	if body, _, ok := c.read(rel, kindExplain); ok {
		if kept, ok := decodeIndex(body); ok && kept.Book == book && c.holds(l, kept, lockDigest) {
			return kept, true, nil
		}
	}
	idx, err = build()
	if err != nil {
		return Index{}, false, err
	}
	idx.Lock, idx.Book = lockDigest, book
	body, err := encodeIndex(idx)
	if err != nil {
		return Index{}, false, err
	}
	if err := c.write(rel, kindExplain, body); err != nil {
		return Index{}, false, err
	}
	return idx, false, nil
}

// holds is whether kept was built from the lock whose digest is lock and the
// manifests it names as they are now.
func (c Cache) holds(l Loaded, kept Index, lock string) bool {
	if kept.Lock != lock {
		return false
	}
	for _, m := range kept.Manifests {
		data, err := c.Tree.Read(l.Root, m.Path)
		if err != nil || digest.Hex(data) != m.Digest {
			return false
		}
	}
	return true
}

// digestOf is the digest of the file name beside l's pin, "" when name is ""
// or no file is there.
func (c Cache) digestOf(l Loaded, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	data, err := c.Tree.Read(l.Root, path.Join(l.Folder, name))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("%s cannot be read: %w", path.Join(l.Folder, name), err)
	}
	return digest.Hex(data), nil
}

// ConfigSetDigest is the key of a config set's effective config in the cache:
// the digest of the tool, its version and each file of the set, by its path
// and bytes, in the order given.
func ConfigSetDigest(tree port.Tree, l Loaded, tool, version string, files []ConfigFile) (string, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s\x00%s\x00", tool, version)
	for _, f := range files {
		data, err := tree.Read(l.Root, f.Path)
		if err != nil {
			return "", fmt.Errorf("%s cannot be read: %w", f.Path, err)
		}
		fmt.Fprintf(&b, "%s\x00%s\x00", f.Path, digest.Hex(data))
	}
	return digest.Hex(b.Bytes()), nil
}

// Config answers the effective config kept for the config set whose digest is
// set (ConfigSetDigest) in l, or the entries read gives, which are then kept
// beside the other sets of the root, the file replaced whole. warm says
// whether the kept entries were used.
func (c Cache) Config(l Loaded, set string, read func() ([]plugin.Entry, error)) (entries []plugin.Entry, warm bool, err error) {
	rel := c.Rel(kindConfig, RootDigest(l.Root))
	if rel == "" {
		return nil, false, errors.New("the config cache has no place: the cache folder is not set")
	}
	sets := map[string][]plugin.Entry{}
	if body, _, ok := c.read(rel, kindConfig); ok {
		if kept, ok := decodeSets(body); ok {
			if got, ok := kept[set]; ok {
				return got, true, nil
			}
			sets = kept
		}
	}
	entries, err = read()
	if err != nil {
		return nil, false, err
	}
	sets[set] = entries
	if err := c.write(rel, kindConfig, encodeSets(sets)); err != nil {
		return nil, false, err
	}
	return entries, false, nil
}

// Stale lists, of the files the kinds' folders hold, each written more than
// keepSeconds ago, each that cannot be trusted whole and every kept answer of a
// plugin, whatever its age, relative to Folder: what Sweep removes. A folder
// not there holds none.
func (c Cache) Stale(keepSeconds int64) ([]string, error) {
	stale, _, err := c.judged(keepSeconds, true)
	return stale, err
}

// judged is what Stale lists, and the sealed name of each file left. With
// clearing false a kept answer is judged by its age, as the other kinds are.
func (c Cache) judged(keepSeconds int64, clearing bool) (stale, left []string, err error) {
	cutoff := c.Clock.Now().Unix() - keepSeconds
	for _, kind := range []string{kindExplain, kindConfig, kindAnswers} {
		name := RootDigest("")
		if kind == kindAnswers {
			name = answerName("", name)
		}
		rel := c.Rel(kind, name)
		if rel == "" {
			continue
		}
		entries, err := c.Tree.List(c.Folder, path.Dir(rel), model.Every)
		if err != nil {
			return nil, nil, fmt.Errorf("the %s cache could not be listed: %w", kind, err)
		}
		for _, e := range entries {
			if e.Dir {
				continue
			}
			if _, made, ok := c.read(e.Path, kind); !ok || made <= cutoff || clearing && kind == kindAnswers {
				stale = append(stale, e.Path)
			} else {
				left = append(left, sealName(e.Path, kind))
			}
		}
	}
	return stale, left, nil
}

// Sweep removes what Stale lists, then the digest of every file no longer
// kept, and answers how many files it removed. It takes no lock: a file
// another run replaces as it, or its digest, is removed is only rebuilt on its
// next need. A digest that cannot be removed holds nothing up: it lets no file
// through but the one it was made of, and the next sweep tries again.
func (c Cache) Sweep(keepSeconds int64) (int, error) {
	stale, left, err := c.judged(keepSeconds, true)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, rel := range stale {
		if err := c.Writer.Remove(c.Folder, rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return n, fmt.Errorf("%s could not be removed: %w", rel, err)
		}
		n++
	}
	if err := c.Seals.KeepOnly(left); err != nil {
		return n, nil // a digest left lets no other file through, and the next sweep tries again
	}
	return n, nil
}

// sealName is the name the digest of the cache file rel of kind is kept
// under: its kind and the root digest it is named by, whatever the cache
// folder is called.
func sealName(rel, kind string) string { return kind + "/" + path.Base(rel) }

// read is the body of the cache file rel of kind and when it was made, when the
// file is there, owned, at its place, the one gragas wrote there by the digest
// Seals keeps of it, whole and of this format and version. Any other file is
// not ok, and is rebuilt.
func (c Cache) read(rel, kind string) (body canon.Object, made int64, ok bool) {
	if c.Rel(kind, path.Base(rel)) != rel {
		return nil, 0, false
	}
	data, err := c.Owned.ReadOwned(c.Abs(rel))
	if err != nil {
		return nil, 0, false
	}
	if d, err := c.Seals.Sealed(sealName(rel, kind)); err != nil || string(d) != digest.Prefixed(data) {
		return nil, 0, false
	}
	head, rest, found := bytes.Cut(data, []byte("\n"))
	if !found {
		return nil, 0, false
	}
	f := strings.Split(string(head), " ")
	if len(f) != 6 || f[0] != "gragas-cache" || f[1] != kind || f[2] != strconv.Itoa(CacheFormat) || f[3] != c.Version || f[5] != digest.Hex(rest) {
		return nil, 0, false
	}
	made, err = strconv.ParseInt(f[4], 10, 64)
	if err != nil || made <= 0 {
		return nil, 0, false
	}
	v, err := canon.Decode(rest)
	if err != nil {
		return nil, 0, false
	}
	body, ok = v.(canon.Object)
	return body, made, ok
}

// write replaces the cache file rel of kind with body, under a first line that
// names the kind, the format, the version, when it was made and the digest of
// the rest, once Seals keeps the digest of the whole. Where it cannot, nothing
// is written and that is no error: no read would use the file.
func (c Cache) write(rel, kind string, body canon.Object) error {
	if c.Version == "" || strings.ContainsAny(c.Version, " \t\r\n") {
		return fmt.Errorf("the %s cache is not written: the version %q is no one word of its first line", kind, c.Version)
	}
	rest, err := canon.Encode(body, canon.Line)
	if err != nil {
		return fmt.Errorf("the %s cache could not be encoded: %w", kind, err)
	}
	head := fmt.Sprintf("gragas-cache %s %d %s %d %s\n", kind, CacheFormat, c.Version, c.Clock.Now().Unix(), digest.Hex(rest))
	data := append([]byte(head), rest...)
	if err := c.Seals.Seal(sealName(rel, kind), model.Digest(digest.Prefixed(data))); err != nil {
		return nil // the kept copy alone is lost: the caller has what it built
	}
	if err := c.Writer.Replace(c.Folder, rel, data); err != nil {
		return fmt.Errorf("the %s cache could not be written: %w", kind, err)
	}
	return nil
}

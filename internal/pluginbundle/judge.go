// Package pluginbundle is the one digest of a plugin bundle and the one
// judgement of it as port.Bundles read it: host/plugin's Open and host/fs's
// add both call Judge, and neither keeps a copy. It reads bytes
// and runs nothing; whether the engine has the features the manifest needs,
// whether the engine's judge allows the manifest, whether its digest is
// approved and whether the module imports only WASI preview 1 are its
// callers' to ask.
package pluginbundle

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// contract is the one contract number the manifest's type reads.
const contract = 4

// The two files of a bundle, by their path below its folder.
const (
	// ManifestFile is the bundle's manifest.
	ManifestFile = "plugin.json"
	// ModuleFile is the bundle's module.
	ModuleFile = "plugin.wasm"
)

// MaxManifest is the most bytes a plugin.json may hold: Judge refuses one
// over it before the bundle is summed or a byte of it parsed, for both of its
// callers, as a reader's maker bounds the module.
const MaxManifest = 64 << 10

// MaxBundle is the most bytes all the files of a bundle may hold together:
// Judge refuses a bundle over it before any file is parsed, so the guarantee
// does not depend on the adapter that read or wrote it, and the reader's own
// total is held to it.
const MaxBundle = 64 << 20

// MaxFiles is the most files a bundle may hold, plugin.json and plugin.wasm
// among them: Judge refuses a bundle of more before it compares a name or
// sums a byte, so the compare of every two names stays bounded.
const MaxFiles = 1024

// Digest is the digest of a bundle's folder, the one spelling the
// reader, the lock's writer and Judge reach: each file in the order of its
// path as bytes, written as the length of its path, a colon, its path, the
// length of its bytes, a colon, the sum of its bytes (digest.Hex) and a
// newline, and the whole summed. A path and a length are each framed by a
// length or a colon, and every sum is sixty-four digits, so two sets of
// files whose bytes run together alike sum apart. It covers every file it is
// handed: the grants, in plugin.json, the module, and every other file of the
// folder, testdata/ among them. It judges no path: Judge does, before it sums.
func Digest(files []model.File) model.Digest {
	sorted := slices.Clone(files)
	slices.SortFunc(sorted, func(a, b model.File) int { return strings.Compare(a.Path, b.Path) })
	var sb strings.Builder
	for _, f := range sorted {
		sb.WriteString(strconv.Itoa(len(f.Path)))
		sb.WriteByte(':')
		sb.WriteString(f.Path)
		sb.WriteString(strconv.Itoa(len(f.Data)))
		sb.WriteByte(':')
		sb.WriteString(digest.Hex(f.Data))
		sb.WriteByte('\n')
	}
	return model.Digest(digest.Prefixed([]byte(sb.String())))
}

// JudgeManifest holds b, the bundle the lock names under ref, to what an installed
// bundle is, and answers its manifest. It trusts no digest it is handed: it
// sums the bytes itself, so a reader
// that reports a digest of other bytes is refused here, once, for every
// reader. The sum covers plugin.json, plugin.wasm and every other file of
// b, so a file added to the folder after its lock sums to another digest and
// is refused. A link, a folder and every file that is not regular are the
// reader's to refuse, since b holds bytes alone (port.Bundles). It asks in
// this order, and the first that fails ends it:
//
//  1. the lock's digest is formed (model.Digest.Formed), else
//     port.ErrDigest;
//  2. every bound before the sum: the bundle holds no more than MaxFiles
//     files and MaxBundle bytes, and plugin.json no more than MaxManifest
//     bytes, else
//     port.ErrDigest and port.ErrManifest;
//  3. every path of the bundle is relative and slash-separated, with no
//     empty, "." or ".." step and no backslash (fs.ValidPath), and no two
//     clash: one path twice, a file and a folder of one name, or two
//     names that are one (model.SameName), as a second plugin.json in
//     another case is, else port.ErrDigest;
//  4. the digest of its files, summed here, is the reader's and the lock's,
//     else port.ErrDigest: a reader whose digest is not of its bytes and a
//     bundle changed since it was locked are refused before any byte of it
//     is parsed;
//  5. plugin.json is there, else port.ErrManifest, and plugin.wasm is, else
//     port.ErrModule; a file of no bytes is not there, since neither file
//     of a bundle can be empty;
//  6. plugin.json is one strict JSON object (canon.Decode: no key written twice, no
//     number past what a binary64 holds), else port.ErrManifest;
//  7. its contract, where it is a whole number, is the engine's, else
//     port.ErrContract;
//  8. it reads as the manifest's type, which refuses a key it does not know
//     and every other thing its schema does not allow, else port.ErrManifest;
//  9. its name and version are the ref's, else port.ErrManifest;
//  10. its wasm is the module's digest, else port.ErrDigest.
//
// Every refusal matches its sentinel with errors.Is and says what differs.
// The text it quotes from the lock or the bundle is written by plugin.Shown,
// so no refusal paints the screen it reaches.
func JudgeManifest(ref model.PluginRef, b model.PluginBundle) (plugin.Manifest, error) {
	who := plugin.Shown(ref.Name) + " " + plugin.Shown(ref.Version)
	if !b.Locked.Formed() {
		return plugin.Manifest{}, fmt.Errorf("%w: the lock of %s holds %s, which is not a digest", port.ErrDigest, who, shownOr(string(b.Locked), "nothing"))
	}
	files, err := filesOf(who, b)
	if err != nil {
		return plugin.Manifest{}, err
	}
	sum := Digest(files)
	if b.Read != sum {
		return plugin.Manifest{}, fmt.Errorf("%w: the reader says the bundle of %s sums to %s, and its bytes sum to %s", port.ErrDigest, who, shownOr(string(b.Read), "nothing"), sum)
	}
	if sum != b.Locked {
		return plugin.Manifest{}, fmt.Errorf("%w: %s reads as %s, and its lock holds %s", port.ErrDigest, who, sum, b.Locked)
	}
	if len(b.Manifest) == 0 {
		return plugin.Manifest{}, fmt.Errorf("%w: the bundle of %s holds no %s, or an empty one", port.ErrManifest, who, ManifestFile)
	}
	if len(b.Module) == 0 {
		return plugin.Manifest{}, fmt.Errorf("%w: the bundle of %s holds no %s, or an empty one", port.ErrModule, who, ModuleFile)
	}
	m, err := readManifest(who, b.Manifest)
	if err != nil {
		return plugin.Manifest{}, err
	}
	if m.Name() != ref.Name || m.Version() != ref.Version {
		return plugin.Manifest{}, fmt.Errorf("%w: %s names %s %s, and the lock installs it as %s", port.ErrManifest, ManifestFile, plugin.Shown(m.Name()), plugin.Shown(m.Version()), who)
	}
	if got := digest.Prefixed(b.Module); m.Wasm() != got {
		return plugin.Manifest{}, fmt.Errorf("%w: %s of %s names the module's digest as %s, and the module's is %s", port.ErrDigest, ManifestFile, who, plugin.Shown(m.Wasm()), got)
	}
	return m, nil
}

// ReadManifest is the manifest data holds, read as steps 6 to 8 of JudgeManifest
// read one, for a manifest that lies outside a bundle, as a release ships it
// beside the module: who names it in a refusal. One over MaxManifest is refused
// before a byte is parsed. It judges no digest, name or version: what holds the
// bytes is its caller's to ask.
func ReadManifest(who string, data []byte) (plugin.Manifest, error) {
	who = plugin.Shown(who)
	if len(data) > MaxManifest {
		return plugin.Manifest{}, overManifest(who, len(data))
	}
	return readManifest(who, data)
}

func overManifest(who string, n int) error {
	return fmt.Errorf("%w: %s of %s is %d bytes, over the %d a manifest may hold", port.ErrManifest, ManifestFile, who, n, MaxManifest)
}

// readManifest is steps 6 to 8 of JudgeManifest.
func readManifest(who string, data []byte) (plugin.Manifest, error) {
	o, err := readObject(data)
	if err != nil {
		return plugin.Manifest{}, quoting(fmt.Errorf("%w: %s of %s %w", port.ErrManifest, ManifestFile, who, err), func(mask func(string) string) string {
			return fmt.Sprintf("%v: %s of %s %s", port.ErrManifest, ManifestFile, whose(who, mask), beneath(err, mask))
		})
	}
	if n, ok := o["contract"].(canon.Int); ok && n != contract {
		return plugin.Manifest{}, fmt.Errorf("%w: %s of %s is of contract %d, and this gragas reads contract %d", port.ErrContract, ManifestFile, who, n, contract)
	}
	var m plugin.Manifest
	if err := m.FromCanon(o); err != nil {
		err = ofForm(err)
		return plugin.Manifest{}, quoting(fmt.Errorf("%w: %s of %s: %w", port.ErrManifest, ManifestFile, who, err), func(mask func(string) string) string {
			return fmt.Sprintf("%v: %s of %s: %s", port.ErrManifest, ManifestFile, whose(who, mask), beneath(err, mask))
		})
	}
	if err := ownSaid(m.Tool); err != nil {
		return plugin.Manifest{}, fmt.Errorf("%w: %s of %s: %w", port.ErrManifest, ManifestFile, who, err)
	}
	return m, nil
}

// ownSaid holds build.own to extends, which no schema says: a tool that cannot
// extend has a project's own lines through the file build.own names, or in the
// configs its manifest names, which its plugin then compares; one that extends
// keeps them in its own config. A plugin without build places
// nothing, and is held to neither. With a build or without, one that names its
// configs and compares them reads their entries too: check asks for both.
func ownSaid(t *plugin.Tool) error {
	if t == nil {
		return nil
	}
	switch name := plugin.Shown(t.Name); {
	case t.Config != nil && slices.Contains(t.Provides, plugin.OpCompare) && !slices.Contains(t.Provides, plugin.OpEntries):
		return fmt.Errorf("the plugin %s names its configs and provides compare, and does not provide entries: provide entries, by which check reads the settings of a config, or take the configs out", name)
	case t.Build == nil:
		return nil
	case !t.Extends && t.Build.Own == nil && (t.Config == nil || !slices.Contains(t.Provides, plugin.OpCompare)):
		return fmt.Errorf("the plugin %s says extends false and has no build.own: name in it the file that holds a project's own lines, or name the plugin's configs and provide compare", name)
	case t.Extends && t.Build.Own != nil:
		return fmt.Errorf("the plugin %s says extends true and has a build.own: take it out, since a project's own lines stand in its own config", name)
	}
	return nil
}

// Judge is JudgeManifest for what runs or proves a tool: it answers the tool
// manifest of b, and refuses the bundle of a harness plugin, which runs no
// program and serves no tool, with port.ErrManifest and ErrHarness.
func Judge(ref model.PluginRef, b model.PluginBundle) (plugin.Tool, error) {
	m, err := JudgeManifest(ref, b)
	if err != nil {
		return plugin.Tool{}, err
	}
	if m.Tool == nil {
		return plugin.Tool{}, fmt.Errorf("%w: %s of %s %s is of %w, which runs no program and serves no tool", port.ErrManifest, ManifestFile, plugin.Shown(ref.Name), plugin.Shown(ref.Version), ErrHarness)
	}
	return *m.Tool, nil
}

// filesOf is every file of b, its two and the others, once each bound and
// path of the bundle holds (steps 2 and 3 of Judge), before a byte is summed.
func filesOf(who string, b model.PluginBundle) ([]model.File, error) {
	if n := 2 + len(b.Other); n > MaxFiles {
		return nil, fmt.Errorf("%w: the bundle of %s holds %d files, over the %d a bundle may hold", port.ErrDigest, who, n, MaxFiles)
	}
	if len(b.Manifest) > MaxManifest {
		return nil, overManifest(who, len(b.Manifest))
	}
	var total int
	total += len(b.Manifest) + len(b.Module)
	for _, f := range b.Other {
		total += len(f.Data)
	}
	if total > MaxBundle {
		return nil, fmt.Errorf("%w: the bundle of %s holds %d bytes, over the %d a bundle may hold", port.ErrDigest, who, total, MaxBundle)
	}
	files := append([]model.File{{Path: ManifestFile, Data: b.Manifest}, {Path: ModuleFile, Data: b.Module}}, b.Other...)
	for i, f := range files {
		if !cleanPath(f.Path) {
			return nil, quoting(port.ErrDigest, func(mask func(string) string) string {
				return fmt.Sprintf("%v: the bundle of %s holds %s, which is not a clean path below its folder", port.ErrDigest, whose(who, mask), shownOr(eachStep(f.Path, mask), "a file of no path"))
			})
		}
		for _, g := range files[:i] {
			if clash(f.Path, g.Path) {
				return nil, quoting(port.ErrDigest, func(mask func(string) string) string {
					return fmt.Sprintf("%v: the bundle of %s holds %s and %s, which one folder cannot both hold", port.ErrDigest, whose(who, mask), plugin.Shown(eachStep(g.Path, mask)), plugin.Shown(eachStep(f.Path, mask)))
				})
			}
		}
	}
	return files, nil
}

// cleanPath says whether p names a file below a folder: relative and
// slash-separated, with no empty, "." or ".." step (fs.ValidPath), not the
// folder itself, and with no backslash, which one system reads as a step.
func cleanPath(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.Contains(p, `\`)
}

// clash says whether a and b cannot both be files of one folder: they are
// one path, or one names as a file a folder the other is in, or at the first
// step where they differ the two names are one (model.SameName), as on a
// system whose names differ only in case, so "A/x" and "a/y" clash.
func clash(a, b string) bool {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := range min(len(as), len(bs)) {
		if as[i] != bs[i] {
			return model.SameName(as[i], bs[i])
		}
	}
	return true
}

// shownOr is s as plugin.Shown writes it, or none where s is empty.
func shownOr(s, none string) string {
	if s == "" {
		return none
	}
	return plugin.Shown(s)
}

// readObject is data read as one strict JSON object, in canon's values: a key
// written twice, a number past what a binary64 holds, bytes that are not UTF-8
// and anything after the object are refused (canon.Decode).
func readObject(data []byte) (canon.Object, error) {
	v, err := canon.Decode(data)
	if err != nil {
		return nil, quoting(nil, func(mask func(string) string) string {
			return "is not one JSON document: " + plugin.Shown(notJSON(err, data, mask))
		})
	}
	o, ok := v.(canon.Object)
	if !ok {
		return nil, errors.New("is not an object")
	}
	return o, nil
}

package model

import "slices"

// LockRecord is the lock of a project in its final form: what the release
// resolved to and the digests that hold it, read from and written to
// .gragas/lock.json. It names every field it holds; a lock with a member it
// does not name is refused when read, so a field added in a file is never
// dropped quietly. It holds no digest of the bundle: the release is held by
// the digest of each of its rule files. It holds no yes: each yes is a line of
// the project's history, .gragas/history.jsonl.
type LockRecord struct {
	// Format is the number of the lock's form. A gragas reads one form and
	// refuses a lock of any other, a lower one too.
	Format int `json:"format"`
	// Rulebooks are the releases the lock holds, one for each entry of the
	// pin's rulebooks, in the pin's order.
	Rulebooks []LockRulebook `json:"rulebooks"`
	// Tools are the tool files installed for the release, each with its
	// digest, in byte order of the path.
	Tools []LockFile `json:"tools"`
	// Written are the files gragas wrote into the project through a plugin,
	// in byte order of the path.
	Written []WrittenFile `json:"written"`
	// Gragas is the gragas release the printed CI lines fetch, with the sum of
	// each of its archives, or empty in every part where none was read: a
	// development build has no release.
	Gragas LockGragas `json:"gragas"`
	// Waits are the rules an upgrade found new, stricter or looser and no
	// person has raised, a row an entry, in order of rule, tool, target and
	// key. A lock where nothing waits has no such member.
	Waits []LockWait `json:"waits,omitempty"`
	// Asked are the values of the pin's change that a release moved and no
	// person has answered, in order of tool, key and was. A lock with no open
	// question has no such member.
	Asked []LockAsked `json:"asked,omitempty"`
}

// LockRulebook is one release the lock holds.
type LockRulebook struct {
	// Release is the rulebook's short name.
	Release string `json:"release"`
	// Version is the release, a semantic version written whole with no v.
	Version string `json:"version"`
	// Source is the rulebook's source as the pin named it, in a lock of
	// several rulebooks, and empty in a lock of one. A rulebook taken out of
	// the pin is read from it.
	Source string `json:"source,omitempty"`
	// Commit is the commit the release's tag names, in full lower-case hex,
	// as it was when the release was fetched, or empty for a release read
	// from a folder, which has no tag.
	Commit string `json:"commit"`
	// Fingerprint is the release's fingerprint, the sum of its tree, which
	// every read of it is held to, and an upgrade's --content-hash to that
	// release.
	Fingerprint string `json:"fingerprint"`
	// Package is the place of the installed package that holds the release, a
	// slash path below the project's root, or empty when none is named. It says
	// where to look and nothing of what is there: the files are held to
	// Fingerprint, never to the package's own word.
	Package string `json:"package"`
	// Files are the digest of each rule file of the release, by its path
	// within the release, in byte order of the path, as computed when the
	// release was fetched. A file read later is held to its digest.
	Files []LockFile `json:"files"`
	// Plugins are the plugin entries the release resolved, in byte order of
	// the name.
	Plugins []LockPlugin `json:"plugins"`
	// Provenance is the last move of the project to another release, nil where
	// the lock holds none. It is there to be read: nothing is decided by it.
	Provenance *LockProvenance `json:"provenance,omitzero"`
}

// LockAsked is one setting whose question is open.
type LockAsked struct {
	Tool string `json:"tool,omitempty"`
	Key  string `json:"key,omitempty"`
	// Rule is the rule of a question about its words, which has no tool and
	// no key, and whose Was is what the rulebook said of it, as JSON.
	Rule string `json:"rule,omitempty"`
	// Was is the value the pin's line says it replaced, as canonical JSON: the
	// release's value of an earlier release.
	Was string `json:"was"`
}

// LockProvenance is the last upgrade or switch of a project: from what to what,
// on what day, and what matched the rules of one to the other's.
type LockProvenance struct {
	// From is the release left, and To the one the lock holds.
	From LockRelease `json:"from"`
	To   LockRelease `json:"to"`
	// On is the day of the yes, YYYY-MM-DD.
	On string `json:"on"`
	// Map is the rulebook that published the rule map a switch read, one of the
	// two, or "preset diff" for a switch with none. It is empty for an upgrade,
	// which stays in one rulebook and reads no map.
	Map string `json:"map"`
}

// LockRelease is a release as the lock names one.
type LockRelease struct {
	// Release is the rulebook's short name.
	Release string `json:"release"`
	// Version is a semantic version written whole with no v.
	Version string `json:"version"`
}

// LockWait is one entry of a rule that waits.
type LockWait struct {
	Rule RuleID `json:"rule"`
	// Tool, Target and Key name the entry.
	Tool   string     `json:"tool"`
	Target TargetType `json:"target"`
	Key    string     `json:"key"`
	// Since is the day the rule began to wait.
	Since string `json:"since"`
	// Held is what is in force until the rule is raised, or nil for a rule
	// that was not in force: it waits at the level the pin says for such.
	Held *LockSetting `json:"held,omitempty"`
	// Waiting is what the release holds, in force once the rule is raised.
	Waiting LockSetting `json:"waiting"`
	// Looser says that Waiting reports less than Held.
	Looser bool `json:"looser,omitzero"`
	// Changed says that nothing could compare the two, so that Waiting may
	// report less than Held, or more.
	Changed bool `json:"changed,omitzero"`
}

// LockSetting is how an entry is held: its severity, and the value and the
// options it has.
type LockSetting struct {
	Severity Severity `json:"severity"`
	// Value and Options are left out only where the entry has none: false, 0
	// and [] are values.
	Value   any            `json:"value,omitzero"`
	Options map[string]any `json:"options,omitzero"`
	// Filled are the bindings behind an entry whose options the project's
	// places fill, as their release writes them: each build fills them anew, so
	// that Options follows a place the pin moves.
	Filled []LockFill `json:"filled,omitempty"`
}

// LockFill is one binding of an entry that places fill.
type LockFill struct {
	Rule    RuleID         `json:"rule"`
	Options map[string]any `json:"options,omitzero"`
	Fills   any            `json:"fills,omitempty"`
}

// ChecksumsLimit is the most bytes a release's checksums.txt may hold.
const ChecksumsLimit = 64 << 10

// LockGragas is one release of gragas, held by the sums its checksums.txt
// stated when the lock was written. A sum is no signature: it holds every later
// run to that day.
type LockGragas struct {
	// Version is the release, x.y.z with no v.
	Version string `json:"version"`
	// Sums are the sums of its archives.
	Sums GragasSums `json:"sums"`
}

// GragasSums are the sha256 of the four archives of a release, each 64
// lower-case hex digits, by the system the archive is for.
type GragasSums struct {
	DarwinArm64  string `json:"darwin_arm64"`
	LinuxAmd64   string `json:"linux_amd64"`
	LinuxArm64   string `json:"linux_arm64"`
	WindowsAmd64 string `json:"windows_amd64"`
}

// WrittenFile is one file gragas wrote into a project through a plugin: what
// it holds as its own there.
type WrittenFile struct {
	// Path is the file's slash-separated path in the project.
	Path string `json:"path"`
	// Digest is the digest of the bytes written.
	Digest Digest `json:"digest"`
	// Plugin is the plugin's name.
	Plugin string `json:"plugin"`
}

// LockFile is a file the lock holds by digest.
type LockFile struct {
	// Path is the file's slash-separated path.
	Path string `json:"path"`
	// Digest is the file's digest, as the digest package writes one.
	Digest string `json:"digest"`
}

// LockPlugin is a plugin entry of the lock.
type LockPlugin struct {
	// Name is the plugin's name.
	Name string `json:"name"`
	// Version is the plugin's version, a semantic version with no v.
	Version string `json:"version"`
	// Digest is the digest of the plugin's bundle, the one its approval is
	// recorded for. It names what must run; only the trust record says a
	// person said yes.
	Digest string `json:"digest"`
}

// AskedRows are the open questions about a value, as the lock lists them, or
// none when there is no lock.
func (l *LockRecord) AskedRows() []LockAsked {
	if l == nil {
		return nil
	}
	return l.Asked
}

// First is the release of the pin's first entry, or a zero one when the lock
// holds none.
func (l LockRecord) First() LockRulebook {
	if len(l.Rulebooks) == 0 {
		return LockRulebook{}
	}
	return l.Rulebooks[0]
}

// LockedBooks are the releases the lock holds, or none when there is no lock.
func (l *LockRecord) LockedBooks() []LockRulebook {
	if l == nil {
		return nil
	}
	return l.Rulebooks
}

// NoRelease is whether there is a lock and it holds no release.
func (l *LockRecord) NoRelease() bool {
	return l != nil && len(l.Rulebooks) == 0
}

// OfEntry is the lock as the pin's entry i, of the rulebook release, reads it:
// with that release alone, or none where the lock does not hold it. The first
// entry's is the lock's first. It is none when there is no lock.
func (l *LockRecord) OfEntry(i int, release string) *LockRecord {
	if l == nil {
		return nil
	}
	of := *l
	at := 0
	if i > 0 {
		at = slices.IndexFunc(l.Rulebooks, func(r LockRulebook) bool { return r.Release == release })
	}
	of.Rulebooks = nil
	if at >= 0 && at < len(l.Rulebooks) {
		of.Rulebooks = []LockRulebook{l.Rulebooks[at]}
	}
	return &of
}

// Head is First to be written to: a lock with no release is given one.
func (l *LockRecord) Head() *LockRulebook {
	if len(l.Rulebooks) == 0 {
		l.Rulebooks = []LockRulebook{{}}
	}
	return &l.Rulebooks[0]
}

// ReleaseVersion is the release the lock holds, or "" when there is no lock.
func (l *LockRecord) ReleaseVersion() string {
	if l == nil {
		return ""
	}
	return l.First().Version
}

// ReleaseFingerprint is the fingerprint the lock holds its release to, or ""
// when there is no lock.
func (l *LockRecord) ReleaseFingerprint() string {
	if l == nil {
		return ""
	}
	return l.First().Fingerprint
}

// PlacedFiles are the files gragas placed, as the lock lists them, or none when
// there is no lock.
func (l *LockRecord) PlacedFiles() []LockFile {
	if l == nil {
		return nil
	}
	return l.Tools
}

// WrittenFiles are the files gragas wrote through a plugin, as the lock lists
// them, or none when there is no lock.
func (l *LockRecord) WrittenFiles() []WrittenFile {
	if l == nil {
		return nil
	}
	return l.Written
}

// WaitRows are the rows of the rules that wait, as the lock lists them, or
// none when there is no lock.
func (l *LockRecord) WaitRows() []LockWait {
	if l == nil {
		return nil
	}
	return l.Waits
}

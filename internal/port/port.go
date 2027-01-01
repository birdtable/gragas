// Package port is the contract between gragas's core and the world outside
// it (arch.ports.1, arch.ports.10): every effect a run asks for, a file read
// or replaced, a line journalled, a tag read, a tool run, the time, a
// question asked, is a method of an interface here, and one package under
// internal/host fills it. There are twenty-one ports: the sixteen declared in
// this file, which include Owned, FileNames, Trust, Steps and Bundles (Tool
// went, its finds and runs being Steps'), Plugins, declared in plugin.go,
// FileJournal, declared in filejournal.go, Dependencies, declared in
// dependencies.go, Store, declared in store.go, and Seals, declared in
// seals.go. Each is one subject, narrow, in the core's verbs, and named by a
// singular noun but where it is a set. A method says nothing about how an
// adapter does it, and no field or name here is one platform's (arch.ports.5).
//
// The package holds the interfaces, the one set main fills and the typed
// failures a caller branches on, and nothing that runs. The values that
// cross a port are types in internal/model. Ports is filled by hand in
// cmd/gragas (arch.ports.11); internal/port/testing is the fake.
//
// Every context is held to the same reading of an error: a missing file
// matches fs.ErrNotExist, a path that leaves its root matches ErrOutside, a
// host path Within or Written is handed that is not clean matches
// ErrNotClean, one whose last part is a link matches ErrLinked, a file
// ReadWithin of SoleName finds with more than one name matches ErrManyNames, a
// lock that is held matches ErrHeld, a folder written by its path that
// another account owns matches ErrNotOwner, and a port its platform cannot
// serve matches ErrUnavailable. Anything else is the adapter's own failure and
// says what failed in words a person can read.
package port

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// ErrHeld is what Lock.Take's error matches when another process holds the
// lock. The error itself says which process, and since when.
var ErrHeld = errors.New("the lock is held")

// ErrOutside is what an error matches when a path names something outside its
// root, by climbing, by an absolute path or through a link. Nothing outside a
// root is ever read or written.
var ErrOutside = errors.New("the path leaves its root")

// ErrNotClean is what Tree.Within's and Tree.Written's error matches when the
// host path it is given is not clean, with a part that is one dot or two, or
// a separator doubled or at the end. Such a path is never placed, since a
// link before a .. may lead the kernel to one file and a tool that cleans the
// spelling to another.
var ErrNotClean = errors.New("the path is not clean")

// ErrLinked is what Tree.Within's error matches when the last part of the
// host path it is given is a link, and the error names the file the link
// leads to. Such a path is never placed, since a tool that writes the file in
// place writes the one the link leads to, and a tool that writes a new file
// and renames it over replaces the link itself.
// It is also what History.Blob's and Blobs' error matches when the revision
// has a symbolic link at the path or at a step before it, which is never a
// path the revision lacks; that error is an fs.PathError whose Path is the
// link's own.
var ErrLinked = errors.New("the path's last part is a link")

// ErrManyNames is what Tree.ReadWithin's error matches, with SoleName, when
// the file at the path has more than one name, by hard links. Such a file is changed under
// every name it has, so a judge that read it by one name would let an edit
// through the others go unjudged.
var ErrManyNames = errors.New("the file has more than one name")

// ErrNoRev is what History's error matches when the revision asked for does
// not exist: a repository with no commit has no HEAD, and one with no merge
// in progress no MERGE_HEAD. It is never a path the revision lacks, which
// matches fs.ErrNotExist.
var ErrNoRev = errors.New("the revision does not exist")

// ErrPastCap is what History.Blob and Blobs answer, matching this, for a file
// larger than one read hands back.
var ErrPastCap = errors.New("the file is larger than one read hands back")

// ErrNoBase is what History.Base's error matches when two revisions have no
// one merge base: none in common, or more than one, as after a criss-cross
// merge, where none is picked.
var ErrNoBase = errors.New("no one merge base")

// ErrNotFetched is what Medium.Held's error matches when the releases
// cache holds no copy of the tag asked for: the release was never fetched.
var ErrNotFetched = errors.New("the release has not been fetched")

// ErrOldList is what Medium.Withdrawn's error matches when the source holds
// its withdrawn list as withdrawn.yaml, which is not read, and holds no
// withdrawn.json: what it withdraws is not known.
var ErrOldList = errors.New("the source holds withdrawn.yaml, which is not read, and no withdrawn.json")

// ErrNoPlainList is what Medium.Withdrawn's error matches when the source holds
// something else than a file it can read as withdrawn.json: a link, a folder or
// a submodule. What it withdraws is not known.
var ErrNoPlainList = errors.New("the source's withdrawn.json is a link, a folder or a submodule, which is not read")

// ErrOtherFiles is what Medium.Fill's error matches when the files handed to it
// have another fingerprint than the one asked for: nothing was placed.
var ErrOtherFiles = errors.New("the files have another fingerprint")

// ErrSourceForm is what an error of Medium's Release, Held and Versions
// matches when the source is in no form this machine fetches a release from.
var ErrSourceForm = errors.New("the source is in no form a release is fetched from")

// ErrListingLate is what an error of Medium's Versions matches when the
// source's host had not listed its tags by the run's deadline. A silent host
// and a slow one end the same way.
var ErrListingLate = errors.New("the source's host did not list its versions in time")

// ErrSourceUnread is what an error of Medium's Release, Held and Versions
// matches when the source is a path that could not be looked at, so whether
// it is a versions folder is not known.
var ErrSourceUnread = errors.New("the source could not be read")

// ErrCacheUnread is what an error of Medium's Held matches when the releases
// cache holds the tag asked for and it could not be read. It never matches
// ErrNotFetched: a run that goes on without a release never fetched does not
// go on without this one. A fetch reads the source again.
var ErrCacheUnread = errors.New("the releases cache could not be read")

// ErrNotOwner is what Writer.Replace's and Lock.Take's error matches when the
// folder they write in by its path, the root or the state folder, is owned by
// another account than the one this process runs as, root included: its
// owner could swap a folder on that path while the write goes, and carry it
// out of the folder. Nothing was written. The error says which folder and
// whose it is.
var ErrNotOwner = errors.New("another account owns the folder")

// ErrUnavailable is what every method of a port answers, matching this, when
// the platform cannot serve that port, such as no sandbox. It is the
// only way a port is absent. The Ports field is still filled, so no code
// tests a port for nil (arch.ports.5).
var ErrUnavailable = errors.New("this platform cannot serve that")

// ErrRefused is what a run's error matches, a step's through Steps or a
// folder Sandbox would not prepare, when what was asked does not fit, and so
// nothing was started.
var ErrRefused = errors.New("it is refused")

// ErrNotHeld is what a step's run matches, beside ErrRefused, when the
// step is held to a memory limit that this system can neither hold the run's
// tree to while it runs nor read the run's peak against after it: Linux with
// no cgroup delegated to the program. Nothing was
// started, and no setting of the tool's fixes it: the host's does.
var ErrNotHeld = errors.New("this system can neither hold nor read the run's memory")

// ErrMayBeTheBlock is matched by a failure that says model.MayBeTheBlock
// already, so that nothing above says it a second time.
var ErrMayBeTheBlock = errors.New(model.MayBeTheBlock)

// ErrNotOwned is a file outside the roots that the owned read refuses:
// another account owns it or can write it, or it is not a regular file this
// account may read whole.
var ErrNotOwned = errors.New("another account owns the file or can write it")

// ErrCarried is what each method of Trust, FileJournal, Lock and Seals answers,
// matching this, when the state folder it keeps its records in lies inside a folder
// whose files another person may have written: the working folder, the
// repository around it, the root the call names, or gragas's cache folder,
// where every rulebook a run fetches is kept. An approval, a journal or a kept
// copy there would come with the clone to every machine it is cloned to, or be
// the rulebook author's, and an open run planted there would be rolled back
// into the root by the next run that writes, so nothing is read, made or taken
// there. The FileJournal, the Lock and the Seals judge only a state folder a
// variable moved: the account's own, under the home the system records, no clone and no
// rulebook chooses.
var ErrCarried = errors.New("the state folder lies in a folder this run works in or fetches rulebooks into")

// The reasons of an owned read's refusal, each matched beside ErrNotOwned by
// a refusal for it, so a reader that must not print the refusal's own words,
// which name the path, says which it was and its fix from words of its own.
// A refusal for none of them, a file replaced at each try of
// its check among them, matches ErrNotOwned alone.
var (
	// ErrOwnedByOther is a file an account but this one or root owns.
	ErrOwnedByOther = errors.New("another account owns the file")
	// ErrOwnedWritable is a file its group or another account can write.
	ErrOwnedWritable = errors.New("another account can write the file")
	// ErrOwnedLink is a link at the path, which the owned read never follows.
	ErrOwnedLink = errors.New("the file is a link")
	// ErrOwnedNotRegular is a folder, a pipe or a device at the path.
	ErrOwnedNotRegular = errors.New("the file is not a regular file")
	// ErrOwnedTooLong is a file over the most the owned read reads, 1 MiB,
	// refused whole.
	ErrOwnedTooLong = errors.New("the file holds more than the owned read reads")
	// ErrOwnedMount is a file on a disk whose owners are not judged.
	ErrOwnedMount = errors.New("the file is on a disk whose owners are not judged")
	// ErrOwnedMountEntry is a mount the file is read through that is refused
	// as an entry, before the file is opened.
	ErrOwnedMountEntry = errors.New("a mount the file is read through is refused")
	// ErrOwnedFolderAbove is a file below a folder on its way that another
	// account can change, or a link on the way to one, the file there or not.
	ErrOwnedFolderAbove = errors.New("another account can change a folder above the file")
)

// Tree reads a root's files, read-only. A root is opened once and then named
// by its model.Root.
type Tree interface {
	// Open opens the folder at dir, absolute or relative to the working
	// folder, as a root, confined so that nothing outside it is reachable. It
	// answers the same root each time for the same folder. An empty dir is the
	// working folder. A path that is not a folder is an error matching
	// fs.ErrNotExist or an adapter failure.
	Open(dir string) (model.Root, error)
	// Locate opens the nearest folder at or above start, an absolute
	// folder, that holds a file named marker, walking up once. When none
	// holds it, the error matches fs.ErrNotExist.
	Locate(start, marker string) (model.Root, error)
	// Read answers the whole content of the file at path, slash-separated and
	// relative to root. A missing file matches fs.ErrNotExist, a path that
	// leaves the root ErrOutside, and a folder is an error. An empty file is
	// a nil or empty slice, never an error.
	Read(root model.Root, path string) ([]byte, error)
	// ReadWithin answers the whole content of the file at path as Read does,
	// when the file holds at most max bytes, by the names names allows. It
	// reads no more than max+1 bytes from the handle it opened, so the bytes
	// answered are those of the file it opened, and a file that grew past its
	// bound after its size was taken is never read whole. A file with more than
	// max bytes matches pluginbundle.ErrOverBound and answers no bytes.
	//
	// With SoleName, the file is read only when path is its one name: the
	// names are counted through the handle it then reads by, and a file with
	// more than one name, by hard links, matches ErrManyNames and answers no
	// bytes. A count the system will not give is an error, never a sole name,
	// and a name made after the count is not seen. With AnyName, the file is
	// read by any of its names, as a package manager's store links them.
	//
	// With LinkedName, a link at any step of path, the last included, is
	// followed too, while where it leads stays inside root, and the file it
	// leads to is read by any of its names. A link that leads out, or back to
	// itself, matches ErrOutside and answers no bytes, and one whose target is
	// missing matches fs.ErrNotExist. It is for reading alone: nothing is ever
	// written through a link.
	//
	// A max outside [0, MaxInt64) is no bound, and a names that is none of the
	// three is no rule: each is refused, with no bytes, before the file is opened, never
	// read as unbounded, and max+1 never overflows.
	ReadWithin(root model.Root, path string, max int64, names Names) ([]byte, error)
	// Stat answers the entry at path, slash-separated and relative to root,
	// as Read reads it: a size in bytes, never nil. A missing path matches
	// fs.ErrNotExist, and an empty path is the root itself.
	Stat(root model.Root, path string) (model.Entry, error)
	// List answers the files below dir, "" being the root, one entry per file
	// and per folder, sorted by path, in the scope asked. A folder with
	// nothing in it is an empty list, never an error, and so is a folder that
	// is not there when each of its parents is a folder or is not there
	// either: such a missing dir is no fs.ErrNotExist. That holds below a root
	// that is there: before an empty list is answered, the root is seen to be
	// the folder still at its name, and one that is gone or replaced is a
	// *fs.PathError of ".", whatever dir is. A dir through a file, or one
	// that names a file, is a *fs.PathError that says it is not a folder. A
	// list is whole or an error: one an entry went away under is done again
	// from the start, three times in all and with no wait, and then is a
	// *fs.PathError that names the entry; so is a dir that was there and goes
	// away meanwhile. None of these errors is a fs.ErrNotExist. It opens no
	// file, so no entry's Exec is set; Stat answers whether a file is runnable.
	// A link below dir is one entry, Special and no folder, whatever it
	// leads to, with nothing listed behind it, and its size is the
	// system's own. A dir that is a link to a folder inside the root, or goes
	// through one, lists that folder, each entry named by the path asked; one
	// that leads out or round is an error that matches ErrOutside.
	List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error)
	// Within answers where the file at abs, an absolute path as the host spells
	// it, lies in root: slash-separated and relative to root, once every link
	// in abs is followed as far as the path exists. An abs that is not clean
	// as the host spells a path matches ErrNotClean and is placed nowhere. A
	// path that lies outside root matches ErrOutside, and so does one that
	// lies inside through a link that leads out. A path whose last part is a
	// link that leads inside matches ErrLinked, in a *model.LinkedError that
	// names where it leads, and is placed nowhere. A relative or empty abs is an error. It reads no file.
	Within(root model.Root, abs string) (string, error)
	// Written answers where the file at abs lies in root as abs spells it:
	// slash-separated and relative to root, the part of abs the host reads as
	// root taken as root, and every part below it kept as written, no link
	// followed. A host that answers Within in the disk's own spelling answers
	// here the edit's. An abs that is not clean matches ErrNotClean, as for
	// Within. A path no part of which is root matches ErrOutside; a relative or
	// empty abs is an error.
	Written(root model.Root, abs string) (string, error)
	// OpenIn opens the folder at dir, slash-separated and relative to root,
	// as a root of its own, and answers the same root each time for the same
	// folder. An empty dir is root itself. A dir that leaves root, by .. or
	// through a link that leads out, matches ErrOutside; a link that stays
	// inside is followed. A missing dir matches fs.ErrNotExist, and a file is
	// an error. It is the one way a root is opened from a path a file names:
	// no host path is built.
	OpenIn(root model.Root, dir string) (model.Root, error)
	// FS answers the files of root as the standard read-only fs.FS, the view
	// a check that walks a tree takes, each file by its slash-separated path
	// relative to root and read as its whole content. Its listing is what
	// List shows with model.Every. A file is opened as Read opens one: a
	// link at any step of its path, inside root or leading out, is refused,
	// and so is a path with .., as the old check's reads refuse them.
	// A root that was not opened, or whose folder is gone, is
	// an error, never an empty view.
	FS(root model.Root) (fs.FS, error)
}

// Names says by which names Tree.ReadWithin reads a file. The zero value is
// SoleName, the strictest. A value that is none of them is refused by every
// adapter, which compares it to them itself: the port holds no method.
type Names uint8

const (
	// SoleName reads a file only by its one name, and refuses one with more.
	SoleName Names = iota
	// AnyName reads a file by any of its names.
	AnyName
	// LinkedName reads a file by any of its names, and through each link on its
	// path that stays inside the root, as a package manager lays a package out.
	LinkedName
)

// Owned reads the one kind of file that lies outside every root: a file the
// settings name by an absolute path, read whole, only when this account or
// root owns it and no one else can write it. It is one subject, not
// Tree's: Tree answers for the files of a root it opened, and Owned for a
// path no root holds, which the trust walk judges before a byte is read.
type Owned interface {
	// ReadOwned answers the whole content of the file at path, an absolute,
	// clean path the settings name and outside every root, when this account
	// or root owns the file and neither its group nor others can write it,
	// and no folder on the way to it is one another account can change.
	// A missing file matches fs.ErrNotExist. A file another account owns or
	// can write, or one below a folder another account can change, there or
	// not, is refused: the error matches ErrNotOwned and says why and
	// how to fix it through Refusal() (why string, fix []string): fix is the
	// lines to type, one a step, empty when there is none. The error also
	// matches the ErrOwned error of its reason, where it has one. A relative
	// or empty path is refused, and an empty file is an empty slice.
	ReadOwned(path string) ([]byte, error)
}

// FileNames answers what a system does with a file's name and a path's root:
// the key a disk that folds names gives a name, or a refusal for a name no
// system can hold, and whether a path is absolute here. It reads no disk and
// takes no root, so every host and the fake answer alike. go-files'
// confine.Portable fills Portable, and nothing else does.
type FileNames interface {
	// Portable answers whether name, one part of a slash-separated path, means
	// one file, and the same one, on every system there is, and its key: the
	// form two names share when a folder that folds case or a canonical normal
	// form reads them as one. A path is asked a part at a time: "/" is refused
	// in a name. An empty name, ".", "..", a name no system takes (a character
	// Windows reserves, an end in a dot or a space, a device name, an 8.3
	// short name, a code point HFS+ ignores), and .git in any case are
	// refused: the error matches fs.ErrInvalid and says why in the host's
	// words, which no code matches on. It looks at nothing on disk and takes
	// no root, so every host and the fake answer alike.
	Portable(name string) (key string, err error)
	// Absolute answers whether p, a path slash-separated as a file writes one,
	// is absolute on this system once each slash is the host's separator: it
	// names a place from the system's own root, never from a working folder.
	// It is the one judge of that: core reads no system's form of a path, so
	// a root spelt with a volume and one spelt with a slash are alike to it,
	// and each is absolute where the host says so. It reads no disk and opens
	// no root. An empty p is not absolute. It never fails: a p it cannot
	// read as a path from the system's root is not absolute.
	Absolute(p string) bool
}

// Trust is the approvals of this machine: the plugins a person said yes to,
// each by its bundle's digest as the lock names it, kept outside every
// repository, so a clone carries none. It holds the
// digest it is handed and never computes one. It fails closed: whenever an
// error is answered, the answer is no, and a record that cannot be read whole
// and trusted is never a yes.
type Trust interface {
	// Commands answers the Trust of the commands claims name: a record of its
	// own, read and written as this one is, whose digests Digest.CommandFormed
	// takes, so an approved command approves no plugin and a plugin's yes no
	// command. It takes nothing in its text form or any other, is never nil,
	// and never fails: an error is its methods'.
	Commands() Trust
	// Proofs answers the Trust of what claims' commands proved: a third
	// record, read and written as Commands' is and of the same form of digest,
	// so a proof is a yes to nothing. It takes nothing in its text form or
	// any other, is never nil, and never fails: an error is its methods'.
	Proofs() Trust
	// Approved answers whether the bundle whose digest is d, "sha256:" and
	// sixty-four lower-case hexadecimal digits, was approved on this machine,
	// digest for digest: one whose module or grant changed has another digest,
	// and is not. No record, on a machine that never approved one, is false
	// and no error, as an empty record is: it is not a refusal.
	// A record another account owns or can write is refused as the owned read
	// refuses it, matching ErrNotOwned; a record kept in a folder a clone
	// carries matches ErrCarried; a record that is not whole JSON of its
	// form, or of a newer version, is refused. Each answers false with its
	// error, never true. A d not in the digest's form is an error. ctx ending
	// first is its own error.
	Approved(ctx context.Context, d model.Digest) (bool, error)
	// Approve records a, its digest, reference and grants' digest as they
	// were shown at the yes, and the time in seconds, UTC, by the Clock. It
	// waits for another writer of the record until ctx ends, so two at once
	// both hold, and replaces the record whole, so a write cut short leaves
	// the old one. Approving a digest again replaces its entry. An a whose
	// digests are not in the digest's form, or with an empty Ref, is refused
	// and writes nothing; so is a record Approved would refuse, which is
	// never written over, and one kept in a folder a clone carries (ErrCarried).
	Approve(ctx context.Context, a model.Approval) error
	// Revoke removes the approval of the bundle whose digest is d, in the
	// digest's text form Approved takes, waiting
	// and replacing as Approve does. A d that is not approved, and no record
	// at all, is not an error and writes nothing. A record Approved would
	// refuse is refused and stays as it is, and so does one kept in a folder a
	// clone carries (ErrCarried). ctx ending first is its own error.
	Revoke(ctx context.Context, d model.Digest) error
	// Prior answers the newest approval, by the time recorded, whose reference
	// names the plugin name (the text of Ref before its "@", or all of it), with
	// the grants it was shown with by id, sorted (model.Approval.Held, nil for
	// one recorded before they were kept). It reads no digest and says nothing of
	// whether the bundle in hand is approved: it is the earlier yes a later one
	// is compared with. No record, and none for name, match
	// fs.ErrNotExist, a first approval; a record the other methods refuse is
	// refused alike, matching ErrNotOwned, ErrCarried or the record error, and
	// answers no approval. ctx ending first is its own error.
	Prior(ctx context.Context, name string) (model.Approval, error)
}

// Steps runs what a plugin's plan asks run or read, and only what its
// manifest grants. The plugin runs nothing itself: every program
// a step names is a grant's, found by the grant's id as the host finds a
// tool, never by what the project says the tool is.
type Steps interface {
	// ClaimProgram finds the program a claim's command names, a plain file
	// name, by the pinned search of the PATH and the trust walk that a tool's
	// program is found by, and starts nothing. Path is where it really lies,
	// every link followed, an absolute path, and Digest that file's digest; an
	// empty name is in no folder. One in no folder of the PATH matches
	// fs.ErrNotExist; one that lies at or below root, or a script whose first
	// line names an interpreter that lies there or is reached through it,
	// matches ErrRefused.
	ClaimProgram(ctx context.Context, root model.Root, name string) (model.Found, error)
	// TryCommand runs a claim's command in its scratch folder, at the
	// sandboxed level or not at all, and answers its output in bytes; a
	// command that prints nothing is not an error. A run ended by the
	// deadline, a limit or
	// the output cap is an error, and one a signal ended has the code -1.
	TryCommand(ctx context.Context, c model.TryCommand) (model.Output, error)
	// Bind answers the runner of one read's steps under s: its manifest, the
	// root the grants' programs are found for, the prepared scratch folder
	// and the level it reached, the engine's floor, and the note each step is
	// journalled by before it starts. Before it answers it finds the program
	// of the grant whose id is the manifest's tool and reads its version, so
	// the version is known before any plugin call. Asking a version starts
	// the program, so the ask is journalled by the Note first, as a
	// VersionAsk of round 0 and step 0, and so is the first find of any
	// other grant, at the step that names it; a note that fails starts
	// nothing and is the error Bind, or the step, ends in. A scope with a nil Note,
	// a root or scratch folder that is not absolute and clean, or a level
	// that is neither isolated nor sandboxed, or a scratch folder whose
	// deadline is below 1 s or whose memory limit is below 0 (one the Sandbox
	// port never prepares), is refused and matches ErrRefused, nothing looked
	// at. A manifest with no grant whose id is its
	// tool matches ErrGrant. A tool that is not on this machine at a
	// version its grant serves matches ErrStepNotReady; one that prints
	// another version than the tools file pins it at is refused, matching
	// ErrRefused. ctx ending first is its own error.
	//
	// A manifest that starts no program (plugin.Tool.NoProgram) has no grant to
	// find: nothing is asked or journalled, the scope's Installed is held to
	// tool_versions, and one with no version, or outside, matches
	// ErrStepNotReady. Every run step under it matches ErrGrant.
	//
	// Every step of the runner is held to the folder that stood at the scratch
	// folder's path at Bind: a step that finds another folder there, by a
	// link or otherwise, is refused, matching ErrRefused, and touches nothing.
	Bind(ctx context.Context, s plugin.Scope) (StepRunner, error)
	// SweepCaches removes every folder the runner keeps a grant's caches in
	// from one step to the next (each an absolute folder below the tools
	// cache), and all each holds, a folder a program left read-only among
	// them, and answers how many folders it removed. A link is removed,
	// never followed, and nothing is removed but what stands at a name the
	// runner gives such a folder. The folder they are kept in is judged as a
	// step judges it, and a link at its name, or one it does not trust, is
	// refused before anything is removed. No tools cache, set or there, or
	// no folder in it, is 0 and no error; one that cannot be removed is an
	// error, and the ones before it stay removed. No lock keeps a step off
	// them, so a step that runs while it sweeps may lose its cache and fail.
	SweepCaches() (int, error)
	// CachesLeft answers how many folders SweepCaches would remove now (each
	// an absolute folder below the tools cache), by the same rule and
	// judgement, and writes nothing: the count a clear's plan shows. No
	// tools cache, set or there, is 0 and no error; a cache SweepCaches
	// would refuse is refused here the same way.
	CachesLeft() (int, error)
}

// Writer replaces files inside a root, and removes one, where no run of the
// file journal is wanted: a cache or a release folder. A root's
// files a command changes are written through the FileJournal.
type Writer interface {
	// Replace makes the file at path, slash-separated and relative to root,
	// hold data, making its folder when it is missing. A reader sees the old
	// file or the new one, never half of either; the mode and owner of an old
	// file are kept. A nil data is an empty file. A path that leaves the
	// root is refused and matches ErrOutside; a root another account owns
	// is refused and matches ErrNotOwner; a failed write leaves the old
	// file whole.
	Replace(root model.Root, path string, data []byte) error
	// ReplaceFrom is Replace with the file's bytes read from src until
	// io.EOF, so a file of any size is put in place without being held in
	// memory whole. A src that gives no bytes makes an empty file; a nil src
	// is refused. An error from src is returned matching it by errors.Is and
	// leaves the old file whole, as every failed write does. The path, the
	// root and the refusals are Replace's.
	ReplaceFrom(root model.Root, path string, src io.Reader) error
	// Remove takes away the one regular file at path, slash-separated and
	// relative to root. A file that is not there is no error, so a sweep can
	// be run again. A folder, a link or anything that is not a file is
	// refused and stays; a link is never followed. A path that leaves the
	// root is refused and matches ErrOutside. The folder that held the file
	// stays.
	Remove(root model.Root, path string) error
	// LetGo lets go of the folder at dir and of every folder below it that
	// is held open as a root, for whoever wrote there and is about to remove
	// dir: none of those roots is usable after it. dir is a folder's path on
	// the disk, absolute or relative to the working folder; a folder never opened is nil, and a root that will not close
	// is an error, joined with any other's.
	LetGo(dir string) error
}

// Lock keeps two runs that write from writing at once. A run takes the run
// lock first, the root lock next and the log lock last, never out of that
// order. Taking a lock while this run holds one later in the order is an
// error of its own, not ErrHeld: the order is the caller's to keep.
type Lock interface {
	// Take takes the lock which on root, without waiting past ctx, and
	// records the holder's start time in seconds, UTC. When another process
	// holds it, the error matches ErrHeld, names the start time, in seconds,
	// the holder recorded, or says it recorded none, and the hold is the zero value, which no
	// Release accepts. The error's WithoutFolder() error is the same without the root's name. ctx ending first is its own error. A lock kept in a
	// folder another account owns is refused and matches ErrNotOwner. The
	// log lock is one for the account (model.LogLock): held for any root, a
	// Take of it for any other matches ErrHeld. The run lock and the root
	// lock of one root are apart: either is taken while the other is held. A
	// lock kept in a
	// folder a clone carries is refused before anything is made or taken
	// there, and matches ErrCarried.
	Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error)
	// Wait takes the lock as Take does, with the same checks and the same
	// order, and waits for another process that holds it until ctx ends.
	// The hold and its start time are Take's, in seconds, UTC,
	// and a failed Wait answers the zero hold. When ctx has ended before Wait
	// begins, the error is ctx's alone, as Take's is: no lock is looked at,
	// so none is called held. When ctx ends while Wait waits on another
	// holder, the error matches ErrHeld, names the holder's start time as
	// Take's does, and matches ctx's error too. A
	// lock this run already holds is never waited for: only its own Release
	// could free it, so Wait answers ErrHeld at once.
	Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error)
	// Release puts back the lock Take answered, the hold with its Since in seconds, so the next
	// Take of it succeeds.
	// A hold that is not held, or the zero model.Hold, is an error and
	// changes nothing; a lock is never released twice without an error.
	Release(h model.Hold) error
}

// History reads a repository's own history, read-only. A rev is a tag, a
// commit or a branch name; "" is the index.
//
// Every History of this module that reads git also answers Bases(ctx context.Context,
// root model.Root, a, b string) ([]string, error): the full object name of
// every merge base of revs a and b, sorted, as git merge-base --all names
// them, one where Base answers one, more than one after a criss-cross
// merge, and none, an empty list, for histories with no common commit; a
// rev that does not exist is an error matching ErrNoRev. It is a capability
// a caller tests for by type assertion, kept off the interface, which holds
// ten methods (go.style.1). the gate asks it of a merge
// whose sides have no one merge base, and judge no such merge without it.
//
// Every History of this module also answers LinkTexts(ctx context.Context,
// root model.Root, rev string) (map[string]string, error): the text of each
// symbolic link of rev, by path, which is the path the link names, as the
// repository holds it, never followed. No link is an empty map, and a rev
// that does not exist is an error matching ErrNoRev. It is a capability as
// Bases is: the names check asks it of a repository with a tracked link.
//
// Every History of this module also answers Excluded(ctx context.Context,
// root model.Root, folder string, patterns []byte, fold bool) ([]string,
// error): the
// files of the index below folder, "" for the root, that patterns leave out,
// matched as git matches an ignore file that stands in folder, letters of
// either case alike with fold and by exact case without it. Paths are from the root, sorted, a symbolic link among
// them and no submodule; no other ignore file has a say, and nothing is
// written to the repository. None left out is an empty list. A capability as
// Bases is: check asks it of a project whose tool reads ignore files.
//
// Every such History also answers ExcludedEach(ctx context.Context, root
// model.Root, folder string, texts [][]byte, fold bool) ([]model.Match,
// error): what Excluded answers for each of texts, in their order, the files
// listed once; a text that cannot be written as asked is Unwritable, and an
// error is for every text.
//
// Every History of this module also answers HeadTree(ctx context.Context,
// root model.Root) (model.HeadTree, error): the commit and the tree of HEAD,
// how many changes of tracked files stand beside it, and the untracked files
// git does not ignore. A root below the top of its repository, a HEAD that
// names no commit or that moves while it is read, and a filter the
// repository's own configuration defines are errors, and nothing is answered
// with one. No program the repository names runs and nothing is written. It
// is a capability as Bases is: a recorded run is held to the tree it answers,
// and no such run is judged without it.
//
// Every History of this module also answers WorkPaths(ctx context.Context,
// root model.Root) ([]string, error): the path from root of every file below
// it that the index holds or that is untracked and not ignored, sorted. root
// may be a folder of its repository and HEAD may name no commit. No
// configuration of the account's has a say. It is a capability as Bases is:
// what asks it takes every file for present without an answer.
//
// Every History of this module also answers HooksHere(ctx context.Context,
// root model.Root, names []string) (model.HooksHere, error): what the folder
// this clone's git takes hooks from holds under each of names. root is the top
// of a work tree. The account's configuration has its say where there is a
// home to read it from, and the machine's never; NoAccount says which. No hook
// runs and nothing is written. The answer holds no path of that folder; an
// error may quote git's own words, and a caller shows none of them. It is a
// capability as Bases is.
type History interface {
	// Base answers the full object name of the merge base of revs a and b.
	// Histories with no common commit, or with more than one merge base, are
	// an error matching ErrNoBase; a rev that does not exist one matching
	// ErrNoRev.
	Base(ctx context.Context, root model.Root, a, b string) (string, error)
	// Files answers the files of the tree at rev, one entry per file, sorted
	// by path, none as an empty list. A symbolic link the tree tracks is an
	// entry with Link set; Blob never reads one. A listing of the index, the
	// rev "", also holds each submodule as an entry with Submodule set, which
	// a caller that wants files drops; a tree's listing leaves them out. Each
	// entry's Object is the name git gives its content: a file that differs
	// between two revs has two, and one that does not has one. A rev that does
	// not exist is an error matching ErrNoRev.
	Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error)
	// WorkObjects answers, for each of paths in the order given, the Object
	// Files would give the file if the work tree's bytes at that path were
	// staged as they are: hashed with no filter, so no attribute, no
	// end-of-line conversion and no program the repository names runs, and
	// nothing is written. A path that is not a regular file of the work tree
	// reached through no link, one that is absent, a link or a folder, or
	// one whose name begins with a double quote, answers "", as does a path
	// that is not clean, relative and slash-separated. One read of the work
	// tree for the lot; no path is an empty list. A read that fails is an
	// error, and no name is answered with it.
	WorkObjects(ctx context.Context, root model.Root, paths []string) ([]string, error)
	// Blob answers the whole content of the file at path, relative to root,
	// as it is at rev, in bytes. A path the rev lacks matches fs.ErrNotExist,
	// one at which it has a symbolic link, or below one, ErrLinked and never
	// fs.ErrNotExist,
	// a rev that does not exist ErrNoRev, and an empty file is an empty slice.
	// A file past what one read hands back matches ErrPastCap, with none of it.
	Blob(ctx context.Context, root model.Root, rev, path string) ([]byte, error)
	// Blobs answers the whole content of each of paths at rev, in the order
	// given, as Blob would answer each one alone: one read of the repository
	// for the lot, not one for each file. The first path that
	// Blob would refuse is the answer's error, and nothing is returned with it;
	// no path is an empty list.
	Blobs(ctx context.Context, root model.Root, rev string, paths []string) ([][]byte, error)
	// Tags answers every tag of the repository, sorted by name; none is an
	// empty list, not an error. A repository that cannot be read is an error.
	Tags(ctx context.Context, root model.Root) ([]model.Tag, error)
	// Messages answers the message of each commit reachable from head and
	// not from base, through every parent of a merge, once each, sorted by
	// commit; none is an empty list. Each is whole, as the commit's object
	// stores it, byte for byte. A commit whose message holds a NUL, or whose
	// header names an encoding other than UTF-8, is an error naming it,
	// never a re-coded or shorter text.
	// base and head are each the full object name of a commit, of the
	// repository's own length; a ref name, a short name or anything else is
	// refused before anything is read. A range past what can be read whole
	// is an error, never a part of the list.
	Messages(ctx context.Context, root model.Root, base, head string) ([]model.Message, error)
	// Who answers the name and address, as text of one line each, the repository
	// commits as.
	// A repository with none configured is an error, never an empty identity.
	Who(ctx context.Context, root model.Root) (model.Identity, error)
	// Merging answers the full object names of the commits the merge in
	// progress in root's worktree brings in, in order as the repository's
	// own merge state records them; none, an empty list, when no merge is in
	// progress. A ref of any name is never read for it: a tag or a branch
	// named as the merge state is is no merge. A merge state that cannot be
	// read, or names what is not a commit, is an error.
	Merging(ctx context.Context, root model.Root) ([]string, error)
	// Commits answers the commits reachable from rev to and not from rev
	// from, each by its full object name with its parents', every commit
	// after its parents (in order); none is an empty list. A rev that does
	// not exist is an error matching
	// ErrNoRev, and a history that does not hold every parent, as a shallow
	// clone's, is an error.
	Commits(ctx context.Context, root model.Root, from, to string) ([]model.Commit, error)
}

// Remote reads releases from elsewhere and makes the two writes a release
// makes. It is a different subject from History, served by the same adapter
// package since one external program serves both.
type Remote interface {
	// TipFile reads the file at path, a slash path relative to the top of
	// the repository at from, at the tip of from's default branch, the
	// commit from's HEAD names as from advertises it, and never at a tag. It
	// answers the file's bytes and the full object name of that commit. The
	// read is confined to that one path of that commit, held in the
	// releases cache: nothing is checked out, and no work tree is made. A
	// path that is empty, absolute, climbs, names .git, or is not a regular
	// file at that commit is an error, the last matching fs.ErrNotExist; a
	// from Medium.Release would refuse is refused the same way. When from cannot be
	// reached, the file is read at the last tip the cache kept for from, and
	// answered marked Cached, naming that commit; with no tip kept, the error
	// matches ErrNotFetched. A path the kept tip holds no file at is the error
	// matching fs.ErrNotExist beside an answer marked Cached, naming that
	// commit, with no bytes, so a caller never takes a kept tip for a live
	// one; online, that error is answered with nothing. A refusal is answered
	// as it is, never with the cache's.
	TipFile(ctx context.Context, from, path string) (model.TipFile, error)
	// Sum answers go-files' treesum digest of the tree at root, a folder
	// Medium.Release or Medium.Held answered, or a Sandbox.Prepare's Root, as treesum gives it ("t2:" and 64 lowercase
	// hex digits): every folder, file and link but .git, by path, in path
	// order, a file by the sha256 of its bytes. An empty tree has a sum of its
	// own. A tree treesum refuses, or one past the adapter's caps, is an error.
	Sum(ctx context.Context, root model.Root) (string, error)
	// SumFiles answers, from one walk of the tree at root, the fingerprint Sum
	// answers and the sha256 of the bytes of each file that fingerprint covers,
	// 64 lowercase hex digits by the file's path, so a caller that goes on to use
	// the files holds each to it with no second walk. It answers root as it
	// was given, and no files for an empty tree. What Sum refuses is an error.
	SumFiles(ctx context.Context, root model.Root) (model.TreeSum, error)
	// Discard removes from the releases cache the folder at root, an absolute
	// folder Medium.Release or Medium.Held answered, and everything in it, so
	// a later Release places the version's files afresh and Held answers
	// ErrNotFetched until then. A root Release placed that is no longer there
	// is nil. The copy a cache filled from an installed package is removed the
	// same way. A root outside the releases cache, or one in it that is
	// neither, is refused by name, matching ErrOutside, and nothing is removed.
	Discard(ctx context.Context, root model.Root) error
	// TagFolder stores folder, an absolute folder that may lie outside root's
	// work tree, in the repository at root: one commit whose tree is every
	// file under folder, whose one parent is the commit HEAD names (none when
	// there is no commit yet), whose author and committer are the identity
	// the repository commits as, and whose message is message; and the
	// annotated tag name on that commit, holding message, by the same
	// identity. It answers what it made. It changes no work tree, index,
	// branch or HEAD, runs no hook, signs nothing and pushes nothing: the tag
	// is the one ref it writes. A tag of that name already there is an error
	// matching fs.ErrExist, and it is not moved; with no identity set it is
	// an error naming what is missing, and nothing is made. An empty message
	// is an error, and so is a file under folder that the tree written lacks:
	// no commit and no tag is made then.
	TagFolder(ctx context.Context, root model.Root, folder, name, message string) (model.FolderTag, error)
}

// Readers is what a release is read through: the Medium that answers it and
// the Remote that sums and discards the copy placed.
type Readers struct {
	Medium Medium
	Remote Remote
	// For is the Medium that one release of a project is read through, whose
	// Held also looks for the copy the project's own installed package can
	// fill, and fills it. Nil is Medium for each release.
	For func(at model.ProjectRelease) Medium
}

// Medium is where a rulebook's releases are kept, and answers three things of
// a source: which versions it holds, one release, and its withdrawn list.
// There are two: a git repository, whose versions are its tags, and a
// versions folder, <path>/<version>/ for each version with withdrawn.json
// beside them. fetch, init, upgrade and status read a release through it and
// never through git (internal/host/git is the git medium's alone for these
// answers).
type Medium interface {
	// Versions answers the versions the source at from holds, each
	// major.minor.patch with no v, sorted by number; none is an empty list.
	// A folder that holds a subfolder named no version leaves it out and says
	// so in notes, one line each. A git source's versions are its tags named v
	// and major.minor.patch, and a tag named otherwise is left out and noted
	// as a folder is, at a URL or a path alike. A from that is no absolute
	// path and no https:// or ssh:// URL is an error, and so is a source that
	// is neither a versions folder nor a git repository, or that cannot be
	// read or reached; no versions and no notes come with an error.
	Versions(ctx context.Context, from string) (versions []string, notes []string, err error)
	// Release brings the version of the source at from into the releases
	// cache and answers what it placed: its absolute folder and what the
	// source says of it. An empty from or a version that is no major.minor.patch is an
	// error; a version the source does not hold, or a source that cannot be
	// reached, is an error and nothing already in the cache changes.
	Release(ctx context.Context, from, version string) (model.Placed, error)
	// Held answers what Release answered, an absolute folder and what the
	// source says, for the version of from, from the releases cache: it never reaches a URL and never writes. A from that is a
	// path is looked at, and one that cannot be is an error matching
	// ErrSourceUnread. A version the cache holds no copy of is an error matching
	// ErrNotFetched, and one whose tag it holds and cannot read is an error
	// matching ErrCacheUnread.
	Held(ctx context.Context, from, version string) (model.Placed, error)
	// Filled answers the absolute folder of the copy Fill placed for hash, a
	// release's fingerprint ("t2:" and 64 lowercase hex digits), reading the
	// releases cache alone. No such copy is an error matching ErrNotFetched,
	// and a hash in another form is an error. The copy is not held to hash
	// again: the caller sums it, as it sums a fetched one.
	Filled(ctx context.Context, hash string) (model.Root, error)
	// Fill writes the files that files hands to put, each at a slash path
	// inside the release, as the copy of hash, and answers its absolute folder.
	// The copy is placed only when its fingerprint is hash: an error of files,
	// another fingerprint, which matches ErrOtherFiles, a path that leaves the
	// copy and more than a release may hold are each an error that places nothing. A copy already placed for
	// hash is kept. No source is reached.
	Fill(ctx context.Context, hash string, files func(put func(path string, data []byte) error) error) (model.Root, error)
	// Tag asks the source at from what the tag of version says, the commit and
	// the message of the one tag object, as Release would answer them: for a
	// release whose files come from elsewhere, an installed package. The commit
	// is its full object name. The ask reads and writes nothing in the releases
	// cache and leaves no folder behind. A versions folder has no tag and
	// answers Folder alone. A version the source does not hold, and a source
	// that cannot be reached within a fetch's time, are each an error with no
	// answer.
	Tag(ctx context.Context, from, version string) (model.TagInfo, error)
	// Withdrawn answers the file withdrawn.json of the source: at the tip of
	// a git source's default branch, beside the versions of a folder. It is
	// read unsigned. A source with no such file answers no bytes and the
	// error matching fs.ErrNotExist, or, where it holds withdrawn.yaml, the
	// one matching ErrOldList. Something at that name that is no plain file is
	// the error matching ErrNoPlainList; a folder's link to a plain file in the
	// folder is read. A source that cannot be reached answers the last copy the
	// cache kept, marked Cached.
	Withdrawn(ctx context.Context, from string) (model.TipFile, error)
}

// Sandbox prepares a folder for a run at a named level.
type Sandbox interface {
	// Prepare makes a scratch folder holding the fixtures and the config
	// set of p, with a scrubbed environment and p's limits in seconds and
	// mebibytes, and answers the absolute folder and the level it reached,
	// which may be lower than asked. No fixtures is an empty folder. A level
	// the platform cannot reach matches ErrUnavailable and makes no folder.
	Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error)
	// Floor is the level below which no program of a tool runs, as the
	// settings say: model.Sandboxed with the sandbox setting netblock, and
	// model.Isolated otherwise. It says nothing of whether this machine can
	// reach it, which Prepare answers. A caller that chooses a level raises it
	// to this one before it reads it, so a result says the level it ran at.
	// The level is in its text form, there is no empty one, and it never fails.
	Floor() model.Level
	// Release removes a scratch folder Prepare answered, an absolute folder, and every file in
	// it. A folder that is already gone is not an error; one that cannot be
	// removed is, and the zero model.Scratch is refused.
	Release(s model.Scratch) error
	// Works answers nil when this machine can reach the sandboxed level, its
	// start check passed, whatever the settings say, and otherwise an error,
	// which matches ErrUnavailable where the platform has no such level. It
	// turns nothing on: a Prepare is held to the settings after it as before,
	// and the scratch folder it made, an absolute one like Prepare's, is removed.
	Works(ctx context.Context) error
	// Sweep removes every scratch folder Prepare made that no run holds (each
	// an absolute folder), and every file in it, and answers how many folders it
	// removed and the folders it left because a run holds them. Each folder
	// Prepare answers is held from Prepare to its Release by a run of any
	// root, in this process or another, and Sweep never waits for one: a
	// held folder stays, and a folder a stopped run left is removed. Nothing
	// but a folder Prepare could have made is removed, and a link is never
	// followed. A folder that nothing says is held or not, as one whose lock
	// file is gone, stays and is not counted. No folder, or none made yet, is 0
	// and no error; a folder that cannot be removed is an error, and it keeps no
	// other from being removed.
	Sweep() (removed int, inUse []string, err error)
	// Left answers how many folders Sweep would remove now (each an absolute
	// folder Prepare could have made), by the same rule, and removes nothing:
	// the count a clear's plan shows. It needs no lock, so a run may make or
	// remove one before a Sweep. No folder, or none made yet, is 0 and no
	// error; a base Sweep would refuse is refused here the same way.
	Left() (int, error)
}

// Schema checks a document against a JSON Schema. The schemas are bytes main
// hands the adapter once, at start.
type Schema interface {
	// Check validates doc, one JSON document, against the schema named name,
	// such as "rule.schema.json". It answers the problems sorted by place,
	// at most ten, and nil when the document is valid. A name that was not
	// compiled is one problem, never a panic; a doc that is not JSON is an
	// error. A problem says a word of doc as say does, given it as it was
	// read, before it is escaped or cut; nil says the words as they are.
	Check(name string, doc []byte, say func(string) string) ([]model.Problem, error)
}

// Clock tells the time. It is the only port that does, and the only place a
// clock is read (ts.type-safety.11 holds the same on the TypeScript side).
type Clock interface {
	// Now answers the present instant in UTC. It never fails and never
	// answers the zero time.
	Now() time.Time
}

// Assets holds the files embedded in the program: the handbook, the schemas,
// the adapter data, the profiles, the fixture rulebook, the explorer.
type Assets interface {
	// Read answers the whole content of the embedded file at path,
	// slash-separated and relative to the embedded folder. A path that is
	// not embedded matches fs.ErrNotExist; an empty file is an empty slice.
	Read(path string) ([]byte, error)
	// List answers the paths of the embedded files below dir, "" being the
	// whole folder, sorted. A dir with none is an empty list, and a dir that
	// leaves the folder is an error.
	List(dir string) ([]string, error)
}

// Terminal is the person's terminal, and the guard's standard input.
type Terminal interface {
	// Width answers the terminal's width in columns, or 0 when output is not
	// a terminal. It never fails.
	Width() int
	// Colors answers the colour depth in bits, 0 when there is no colour. It
	// never fails.
	Colors() int
	// Ask writes question and reads one line of answer, without its
	// newline; an empty line is an empty answer, not an error. At the end of
	// input it answers an error matching io.EOF. ctx ending first is its own
	// error.
	Ask(ctx context.Context, question string) (string, error)
	// Say writes one line, text without a newline, with control sequences it
	// did not write stripped. An empty text is an empty line. A write that
	// fails is an error.
	Say(text string) error
	// Show draws screen, block by block, in the look of the terminal: colour
	// where the output is a terminal that paints, plain text where it is not,
	// in the columns Width gives. Text in a block that the program did not write
	// is shown with its control sequences removed. A screen that
	// model.NewScreen did not build, one with no block, is an error, and a
	// write that fails is an error.
	Show(screen model.Screen) error
	// Banner writes the wordmark and the version, or one plain line where there
	// is no room, no colour or no one to see it. A write that fails is an error.
	Banner(version string) error
	// Line reads one line of standard input, without its newline; an empty
	// line is an empty string, not an error. At the end of input it answers an
	// error matching io.EOF, and ctx ending first is its own error.
	Line(ctx context.Context) (string, error)
	// CanAsk answers whether a question could be answered here, in one line: a person at a
	// terminal. It answers false, never an error, where no one is there. Where
	// it is false nothing is asked, and the caller prints what it would have
	// printed before menus existed.
	CanAsk() bool
	// Pick offers choices, in order, under title and answers the Value of the one
	// picked, one line each. It never fails. flag is what answers the pick without a terminal, shown under the title
	// so a person learns the shorter way (cli.environment.14). outcome says how
	// the menu ended, and value is empty for every outcome but
	// model.PickAnswered.
	Pick(title string, choices []model.Choice, flag string) (value string, outcome model.PickOutcome)
}

// Ports is every port gragas reaches the world through, filled once by
// cmd/gragas and handed down. A field tagged required is one every platform
// fills with a working adapter. A field tagged optional is one a platform
// may fill with an adapter whose every method answers ErrUnavailable: it is
// still filled, so no code tests a port for nil, and a port is never a stub
// that pretends to work (arch.ports.5, arch.ports.17).
type Ports struct {
	Tree    Tree    `port:"required"`
	Writer  Writer  `port:"required"`
	Lock    Lock    `port:"required"`
	History History `port:"required"`
	Remote  Remote  `port:"required"`
	// Medium is the storage medium a release is read through, git or a
	// folder, served by the same adapter package as Remote.
	Medium   Medium   `port:"required"`
	Sandbox  Sandbox  `port:"optional"`
	Schema   Schema   `port:"required"`
	Clock    Clock    `port:"required"`
	Assets   Assets   `port:"required"`
	Terminal Terminal `port:"required"`
	Owned    Owned    `port:"required"`
	// FileNames is the thirteenth port: its one
	// method takes no root, so it is not the Tree's.
	FileNames FileNames `port:"required"`
	// Trust is the fourteenth port: the approvals of
	// this machine, kept in the state folder and never in a root.
	Trust Trust `port:"required"`
	// Steps is the fifteenth port: the one place a
	// plugin's steps are run, under its manifest's grants.
	Steps Steps `port:"required"`
	// Bundles is the sixteenth port: the installed bundles of a root as they lie on disk,
	// which plugin list reads through the core.
	Bundles Bundles `port:"required"`
	// Plugins is the seventeenth port: the
	// installed plugins, declared in plugin.go, which host/plugin fills over
	// the Bundles above.
	Plugins Plugins `port:"required"`
	// FileJournal is the eighteenth port: the writes of a root's files as runs
	// that end whole, declared in filejournal.go: every command that changes
	// a root's files writes through it.
	FileJournal FileJournal `port:"required"`
	// Dependencies is the twentieth port: the dependencies a root's
	// manifests name, declared in dependencies.go. A platform that has no
	// adapter for it fills it with one that answers ErrUnavailable.
	Dependencies Dependencies `port:"optional"`
	// Store is the twenty-first port: the published tables and rule files, handed
	// to it as values and bytes and loaded into a store the core asks, declared
	// in store.go. It reads no folder and takes no path. Required: cmd/gragas
	// fills it, and gragas validate asks it through coreapi.ValidateTables
	// without a test for its absence.
	Store Store `port:"required"`
	// Seals is the digests of the files kept in the cache folder, themselves
	// kept in the state folder, declared in seals.go.
	Seals Seals `port:"required"`
}

// Bundles is the installed bundles of one root as they lie on disk: the lock's
// list, and each bundle's files and digests as read. host/plugin's opener is
// handed one at construction and makes every refusal on what it reads; host/fs
// fills it. Nothing here judges a bundle: a changed module, a manifest the
// engine refuses, a manifest whose name, version or wasm digest is not the
// folder's or the module's, and a digest that is not the lock's are all read as
// they are, and Open refuses them.
//
// What a reader refuses is what it cannot read as the bundle's own bytes, since
// the opener cannot tell those from the bytes: a link, symbolic or a second
// name of a file; a file that is not regular; a name a disk reads as another;
// anything outside root; and a module over the size bound its maker sets. Each
// is an error that names the file and matches no sentinel here.
type Bundles interface {
	// List is the plugins the lock of root names, in the order of their name
	// and then their version as bytes; a root with no lock, or a lock that
	// names none, is a nil list and no error. A lock it cannot read whole is
	// an error that names it.
	List(ctx context.Context, root string) ([]model.PluginRef, error)
	// Read is the bundle the lock of root names under ref: the lock's digest,
	// the bytes of plugin.json and plugin.wasm and of every other regular file
	// of its folder, each whole, the others by path, and the digest of the
	// bundle, pluginbundle.Digest of those very files, from the one read that
	// answers them, never from a second read of the folder. A ref the lock does not
	// name matches ErrNotInstalled, and so does one whose folder is absent; a
	// file it cannot read, or refuses as above, is an error that names it. A
	// cancelled or expired ctx ends it with the context's own error, which
	// matches no sentinel here.
	Read(ctx context.Context, root string, ref model.PluginRef) (model.PluginBundle, error)
}

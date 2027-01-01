package model

// The values that cross a port (A4, arch.ports.10). They are data: no method
// here reads a disk, a clock or a process. Every field says its unit.

// Root names one root the engine reads or writes: a rulebook's repository, a
// project, the engine's own state folder, or a folder an adapter placed. It is
// absolute and slash-separated, and is only ever a value an adapter answered
// with (Tree.Open, Tree.Locate, Medium.Release, Medium.Held, Sandbox.Prepare);
// a path built by hand is not a root.
type Root string

// Digest is a digest as canon writes it: "sha256:" and sixty-four lower-case
// hexadecimal digits. The empty Digest is no digest; the zero value of a
// field of this type says the digest was not taken.
type Digest string

// Start is d as a message names it: its algorithm and its first twelve digits.
// Of a text that is no digest in form it says no part, only that it is none;
// the empty Digest is "".
func (d Digest) Start() string {
	switch {
	case d == "":
		return ""
	case !d.Formed():
		return "(not a digest)"
	}
	return string(d[:len("sha256:")+12])
}

// Entry is one file or folder of a root, as a listing sees it.
type Entry struct {
	// Path is relative to the root, slash-separated, never with a leading
	// slash and never climbing.
	Path string
	// Size is the file's length in bytes; 0 for a folder.
	Size int64
	// Dir is true for a folder.
	Dir bool
	// Exec is true when the system would run the file: a regular file it
	// finds runnable. It is false for a link. Tree.Stat and History.Files
	// answer it; Tree.List never does, and leaves it false.
	Exec bool
	// Link is true for a symbolic link that a repository tracks, read from
	// git's own mode field (120000), never by a stat of the work tree; its
	// Size is the length of the path it names. Only History.Files sets it.
	Link bool
	// Special is true for a file that is neither a folder nor a regular file,
	// as the disk lists it: a named pipe, a socket, a device, or a symbolic
	// link. Its content is not a file's, and opening one may wait on another
	// program, so a reader of entries refuses it before the open.
	// Only the Tree port's listing sets it.
	Special bool
	// Object is git's object name of the file at the listing's rev, as git
	// prints it: two entries with the same Object hold the same bytes. It is
	// "" where the listing is not git's. Only History.Files sets it.
	Object string
	// Submodule is true for a submodule the index holds, read from git's own
	// mode field (160000): no file, its Size 0 and its Object the commit it
	// names. Only History.Files of the index sets it.
	Submodule bool
}

// File is one file's path and whole content, for a port that is handed files:
// the fixtures a sandbox places, the schemas a schema port is given.
type File struct {
	// Path is relative to the folder it is placed in, slash-separated.
	Path string
	// Data is the content; nil and empty are the same empty file.
	Data []byte
}

// Scope says which files of a root a listing names.
type Scope string

// The three scopes of a listing.
const (
	// Tracked is the files the root's history holds.
	Tracked Scope = "tracked"
	// Untracked is the files on disk its history does not hold.
	Untracked Scope = "untracked"
	// Every is both.
	Every Scope = "every"
)

// Problem is one way a document fails a schema: the line of the place in the
// document that failed (0 when unknown) and a sentence saying how.
type Problem struct {
	Line int
	Msg  string
}

// Lock names one of the three locks a run takes. The order is Run, then Root,
// then Log, never the reverse.
type Lock string

// The three locks.
const (
	// RunLock keeps two runs that write off one root: the recorder takes it
	// without waiting when a run that writes begins, and holds it to the
	// run's end. It is one for each root, so runs in two roots never wait on
	// each other, and it is apart from the root lock, which the run takes
	// under it.
	RunLock Lock = "run"
	// RootLock keeps two writers off one root.
	RootLock Lock = "root"
	// LogLock keeps the lines two runs add to the run log apart. The run
	// log is one for the account, whatever root a run is of, so the log lock
	// is one lock for every root: the root a Take names is the taker's, and
	// a run of any other root that holds it holds it for this one too. A run
	// waits for it, and holds it around the lines it is writing, one but after
	// a wait that failed, and no longer.
	LogLock Lock = "log"
)

// Hold is a lock that was taken, for Lock.Release to put back.
type Hold struct {
	Root  Root
	Which Lock
	// Since is when the holder took it, in seconds since the Unix epoch, UTC.
	Since int64
}

// Level is how isolated a prepared run is.
type Level string

// The two levels (architecture 4.2).
const (
	// Isolated is a scratch folder with a scrubbed environment and limits.
	Isolated Level = "isolated"
	// Sandboxed is the same behind the block of go-proc's sandbox package,
	// denying network and file access beyond the folder.
	Sandboxed Level = "sandboxed"
)

// Scratch is a prepared folder and the level it reached.
type Scratch struct {
	// Dir is the absolute folder, slash-separated.
	Dir string
	// Made is the folder Prepare made, where Dir is a folder of it that a
	// step starts in: a step at the sandboxed level reads Made and writes Dir.
	// It is "" where Dir is the made folder.
	Made string
	// Root names Dir for an adapter that opens and closes the folder itself,
	// as Remote.Sum does. The Tree never opened it, so nothing holds the
	// folder open when it is released.
	Root Root
	// Level is the level reached, which may be lower than the one asked.
	Level Level
	// Seconds is the deadline a run in the folder is held to: the one
	// Prepare was asked for, or the adapter's own bound in place of a 0. It
	// is never 0.
	Seconds int
	// MemoryMiB is the memory limit a run in the folder is held to, the one
	// Prepare was asked for; 0 is no limit, since gragas sets none of its
	// own.
	MemoryMiB int
	// Linked is the folder linked into Dir (Prepare's Resolve.Dir),
	// absolute and slash-separated, "" for none: a step at the sandboxed
	// level is granted it read-only, as the link reaches it.
	Linked string
	// LinkedAbove are the folders Prepare.Above linked.
	LinkedAbove []string
}

// Prepare is what a sandbox is asked to set up.
type Prepare struct {
	// Level is the level asked for.
	Level Level
	// Fixtures are placed at their declared paths in the folder.
	Fixtures []File
	// Config is the config set, mirrored into the folder.
	Config []File
	// Seconds is the deadline of the run, in whole seconds; 0 is the
	// adapter's own bound, never none.
	Seconds int
	// MemoryMiB is the memory limit in mebibytes; 0 is no limit, never a
	// bound of the adapter's own. Below 0 is refused.
	MemoryMiB int
	// Resolve is the folder the tool finds its plugins in, linked into the
	// folder; the zero Link links none.
	Resolve Link
	// Above are more folders linked as Resolve is: the ones the folders above
	// hold, where the folder is laid out as the project is.
	Above []Link
	// Claim says the folder is for a claim's command, which no setting lets
	// run below the block.
	Claim bool
}

// Link is a folder outside a scratch folder that a run reaches by a link
// inside it: the adapter's resolve-from folder (architecture 4.1). It is
// linked, never copied. Only the sandboxed level stops a tool writing
// through it.
type Link struct {
	// Path is where the link is placed, relative to the scratch folder and
	// slash-separated: the adapter's resolve_from.
	Path string
	// Dir is the folder it links to, absolute and slash-separated (a
	// drive's folder is written C:/dir), which
	// must be a folder and not itself a link.
	Dir string
}

// Output is what a tool printed.
type Output struct {
	// Code is the tool's exit code.
	Code int
	// Stdout is what it printed, cut at the adapter's cap.
	Stdout []byte
	// Stderr is what it printed to its error stream, cut at the same cap;
	// nil for nothing. A plugin step's result carries it.
	Stderr []byte
	// Cut is true when Stdout or Stderr was cut at the cap.
	Cut bool
	// JudgedAfter is true when the run was held to a memory limit that this
	// system could not hold while it ran, so its peak was judged against the
	// limit after the run alone: nothing stopped it on the way.
	JudgedAfter bool
}

// Found is a tool that was located.
type Found struct {
	// Path is the absolute path of the executable.
	Path string
	// Script, when set, is the script Path runs: Path is then the interpreter
	// (node) and the script is put first in argv.
	Script string
	// Version is the version the tool reports.
	Version string
	// Step is the step of the locate order that held it: settings,
	// adapter or tools-file.
	Step string
	// Digest is the digest of the file at Path as it was read, set by
	// Steps.ClaimProgram alone.
	Digest string
}

// Identity is the name and address a repository commits as.
type Identity struct {
	Name, Email string
}

// Tag is a tag of a repository and the commit it names.
type Tag struct {
	// Name is the tag's name.
	Name string
	// Commit is the full object name of the commit, forty or sixty-four
	// lower-case hexadecimal digits.
	Commit string
}

// Commit is a commit of a repository and the commits it was made on.
type Commit struct {
	// ID is the commit's full object name, forty or sixty-four lower-case
	// hexadecimal digits.
	ID string
	// Parents are the full object names of its parents, in the commit's
	// order: none for a first commit, two or more for a merge.
	Parents []string
}

// Message is one commit's message, as its object stores it.
type Message struct {
	// Commit is the full object name of the commit, forty or sixty-four
	// lower-case hexadecimal digits.
	Commit string
	// Text is the whole message, byte for byte as the commit's object holds
	// it after its header, under a header that names no encoding or UTF-8:
	// its newlines, its blank lines, a line that reads like a header, and a
	// byte not valid in UTF-8 are all kept. It holds no NUL.
	Text string
}

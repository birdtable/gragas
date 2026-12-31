package model

import "errors"

// FetchSchema is the version of the fetch document.
const FetchSchema = 1

// FetchState is where the release a project's pin names stands against the
// releases cache, as fetch found it or left it.
type FetchState string

// The states of a fetch. A dry run ends on Folder, Missing, Held, Changed,
// First or None; a run with --apply on Folder, Held, Placed, First or None.
const (
	// FetchFolder is a pin whose source is a folder of the repository: there
	// is no release to fetch.
	FetchFolder FetchState = "folder"
	// FetchMissing is a release the cache holds no copy of: a dry run would
	// fetch it.
	FetchMissing FetchState = "missing"
	// FetchHeld is a cached copy whose tree has the hash it is held to: there
	// is nothing to do.
	FetchHeld FetchState = "held"
	// FetchChanged is a cached copy whose tree has another hash than the one
	// it is held to: a dry run would remove it and fetch the release again.
	FetchChanged FetchState = "changed"
	// FetchPlaced is a release fetched by this run, whose tree has the hash it
	// is held to, and kept.
	FetchPlaced FetchState = "placed"
	// FetchFirst is a release nothing vouches for, and Sum is its tree's hash.
	// A copy fetched for it is removed again; a cached copy of the release a
	// bumped pin names stays.
	FetchFirst FetchState = "first"
	// FetchNone is a rulebook that extends no parent: there is no release to
	// fetch.
	FetchNone FetchState = "none"
)

// FetchHeldTo is what fetch compared the Sum of a release with no hash to be
// held to with, before it answered it.
type FetchHeldTo string

// What such a Sum is held to.
const (
	// FetchHeldToTag is a Sum that is the fingerprint the release's tag states.
	FetchHeldToTag FetchHeldTo = "tag"
	// FetchHeldToNothing is a Sum compared with nothing: no tag states the
	// release's fingerprint.
	FetchHeldToNothing FetchHeldTo = "nothing"
)

// Fetch is what fetch found or did for the release a project's pin names,
// or, in a rulebook, the parent its rulebook.json pins.
type Fetch struct {
	Schema int `json:"schema"`
	// Pin is the pin's path, slash-separated and relative to the repository.
	Pin string `json:"pin"`
	// Rulebook, Version and Source are the pin's: Version and Source are ""
	// for a pin of a folder.
	Rulebook string `json:"rulebook"`
	Version  string `json:"version,omitempty"`
	Source   string `json:"source,omitempty"`
	// State is where the release stands.
	State FetchState `json:"state"`
	// ContentHash is the hash the release is held to: the lock's fingerprint,
	// or a parent's content_hash; "" for a folder.
	ContentHash string `json:"content_hash,omitempty"`
	// Sum is the hash of the copy's tree, when one was summed.
	Sum string `json:"sum,omitempty"`
	// HeldTo is what the Sum of a release with no hash to be held to was
	// compared with, "" for any other state and for a dry run.
	HeldTo FetchHeldTo `json:"held_to,omitempty"`
	// Why is what the release's own check saw of a cached copy it refused,
	// when no tree was summed: a dry run in a rulebook would remove the copy
	// and fetch the release again.
	Why string `json:"why,omitempty"`
	// Base says the release is the base a rulebook names, and Pin its
	// rulebook.json.
	Base bool `json:"base,omitempty"`
	// Again is whether a cached copy that had changed was removed before the
	// release was fetched afresh.
	Again bool `json:"again,omitempty"`
	// Pinned is the release the pin names where the lock holds another, nil
	// otherwise. Until upgrade takes it, only check and status read it, for its
	// publishers' checks.
	Pinned *FetchPinned `json:"pinned,omitempty"`
	// Withdrawn is the rulebook's withdrawn list as a run with --apply read
	// it; nil for a dry run, which reaches no network, and for a folder's pin.
	Withdrawn *FetchWithdrawn `json:"withdrawn,omitempty"`
	// Further are the releases of a pin's later rulebooks, in the pin's
	// order, each as this one is; none for a pin of one.
	Further []Fetch `json:"further,omitempty"`
}

// FetchPinned is where the release a bumped pin names stands.
type FetchPinned struct {
	Version string     `json:"version"`
	State   FetchState `json:"state"`
	Sum     string     `json:"sum,omitempty"`
}

// FetchWithdrawn is the withdrawn list as fetch read it, at the tip of the
// release's source (S11, S66).
type FetchWithdrawn struct {
	// Commit is the commit the list was read at, "" when the tip holds none
	// or it was not read. Display only: "withdrawn list as of <commit>".
	Commit string `json:"commit,omitempty"`
	// Cached is whether the source could not be reached, so the list is the
	// one at the last tip the cache kept.
	Cached bool `json:"cached,omitempty"`
	// Unread is, beside Cached, why the source was not read, as
	// TipFile.Unread. Display only.
	Unread string `json:"-"`
	// LastFetch is the day the list was last read from the source itself,
	// YYYY-MM-DD: today for a list read live, the state file's for a cached
	// one, "" when never.
	LastFetch string `json:"last_fetch,omitempty"`
	// Days is how many days old a cached list is, counted from LastFetch.
	Days int `json:"days,omitempty"`
	// NotChecked is the line that says the list does not speak for this
	// machine, "withdrawn: not checked on this machine: " and why, "" when it
	// does: a cached list older than the withdrawn-age setting, or none read.
	NotChecked string `json:"not_checked,omitempty"`
	// Release is the pin's release as the list withdraws it, nil when the
	// list does not.
	Release *FetchWithdrawal `json:"release,omitempty"`
	// Archived is the rulebook's archive as the list names it, nil when it
	// names none. Display only: its successor is never followed.
	Archived *StateArchive `json:"archived,omitempty"`
}

// FetchWithdrawal is a release the withdrawn list withdraws: the
// maintainer's reason and the day. Display only.
type FetchWithdrawal struct {
	Reason string `json:"reason"`
	Date   string `json:"date"`
}

// ErrFetchLate is what an error of a Medium's fetch matches when the
// source's host had not sent what was fetched, a release, a tag's message or
// the branch tip, by the run's deadline.
var ErrFetchLate = errors.New("the source's host did not finish sending what was fetched in time")

// FetchLateNext is err with the next step after it where err matches
// ErrFetchLate, and err itself otherwise.
func FetchLateNext(err error) error {
	if !errors.Is(err, ErrFetchLate) {
		return err
	}
	return lateFetch{err}
}

// lateFetch is a late fetch's error with the next step after it.
type lateFetch struct{ error }

func (e lateFetch) Error() string {
	return e.error.Error() + "; run the same command again, and if it ends the same way, see that this machine reaches the source without a proxy, since gragas uses none"
}

func (e lateFetch) Unwrap() error { return e.error }

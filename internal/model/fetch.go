package model

// FetchSchema is the version of the fetch document.
const FetchSchema = 1

// FetchState is where the release a project's pin names stands against the
// releases cache, as fetch found it or left it.
type FetchState string

// The states of a fetch. A dry run ends on Folder, Missing, Held, Changed or
// First; a run with --apply on Folder, Held, Placed or First.
const (
	// FetchFolder is a pin whose source is a folder of the repository: there
	// is no release to fetch.
	FetchFolder FetchState = "folder"
	// FetchMissing is a release the cache holds no copy of: a dry run would
	// fetch it.
	FetchMissing FetchState = "missing"
	// FetchHeld is a cached copy whose tree has the pin's content hash: there
	// is nothing to do.
	FetchHeld FetchState = "held"
	// FetchChanged is a cached copy whose tree has another hash than the
	// pin's: a dry run would remove it and fetch the release again.
	FetchChanged FetchState = "changed"
	// FetchPlaced is a release fetched by this run, whose tree has the pin's
	// content hash, and kept.
	FetchPlaced FetchState = "placed"
	// FetchFirst is a pin with a version and no content hash. With --apply
	// the release was fetched, summed and removed again, and Sum is the hash
	// to write in the pin; a dry run says it would do that.
	FetchFirst FetchState = "first"
)

// Fetch is what fetch found or did for the release a project's pin names.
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
	// ContentHash is the pin's content hash, "" for a first pin or a folder.
	ContentHash string `json:"content_hash,omitempty"`
	// Sum is the hash of the copy's tree, when one was summed.
	Sum string `json:"sum,omitempty"`
	// Again is whether a cached copy that had changed was removed before the
	// release was fetched afresh.
	Again bool `json:"again,omitempty"`
}

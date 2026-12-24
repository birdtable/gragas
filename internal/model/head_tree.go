package model

// HeadTree is the commit a repository stands at, and what its work tree holds beside it.
type HeadTree struct {
	// Commit is HEAD's commit and Tree the tree it holds, each a full object name.
	Commit, Tree string
	// Changes is how many changes of tracked files git counts, staged or not: a file staged and then changed again
	// counts twice. A submodule is not read, so none of its changes counts.
	Changes int
	// Untracked is the untracked files that git does not ignore, sorted by path, never nil.
	Untracked []string
}

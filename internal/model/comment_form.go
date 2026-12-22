package model

// CommentForm is one way a tool's ignore comment is written: the kind it
// counts as, its words, what may stand before a word (After), the files it is
// read in (a glob with no slash is of the base name) and whether the tool
// reads it in any case.
type CommentForm struct {
	Kind    string
	Words   []string
	After   []string
	Files   []string
	AnyCase bool
}

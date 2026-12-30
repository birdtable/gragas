package model

// TagSuggestions is what bare tags says of a project: the tags its files show
// and its pin does not hold. A list with nothing in it is there and empty.
type TagSuggestions struct {
	Units []UnitTags `json:"units"`
	// Unseen are the tags of the pin that nothing shows, named only where
	// everything was read.
	Unseen  []UnseenTag  `json:"unseen"`
	Unread  []UnreadFile `json:"unread"`
	LeftOut []string     `json:"left_out"`
	// Signs is how many signs the pinned rulebook has: at 0 no tag can be
	// suggested, whatever the files show.
	Signs int `json:"signs"`
	// Note, where it is set, is why nothing was looked for, and is all the
	// text says.
	Note string `json:"-"`
}

// UnitTags are the tags suggested by the files of one folder, "." the root.
type UnitTags struct {
	Dir       string         `json:"dir"`
	Suggested []SuggestedTag `json:"suggested"`
}

// SuggestedTag is one tag, the file it is seen by, with the dependency where
// that file is a manifest, how many further files show it, how many rules it
// would start and the line that adds it, empty where the line cannot be said.
type SuggestedTag struct {
	Tag        string `json:"tag"`
	File       string `json:"file"`
	Dependency string `json:"dependency,omitempty"`
	More       int    `json:"more,omitempty"`
	Rules      int    `json:"rules"`
	Add        string `json:"add"`
}

// UnseenTag is a tag of the pin with no sign left, and the line that removes it.
type UnseenTag struct {
	Tag    string `json:"tag"`
	Remove string `json:"remove"`
}

// UnreadFile is a file that was not read, and why.
type UnreadFile struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

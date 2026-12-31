package model

// HooksHere is what git would start for a hook in one clone: the folder this
// clone's git takes its hooks from, as far as a check reads it. It holds no
// path of that folder, which may carry a login or a home folder.
type HooksHere struct {
	// Below is that folder as a slash path below the root asked about, ""
	// where it is not below it.
	Below string
	// Files is what the folder holds under each name asked for; a name that
	// is absent is no file there.
	Files map[string]HookThere
	// NoAccount says the account's git configuration had no say in the read.
	// The machine's never has.
	NoAccount bool
}

// HookThere is one file of that folder.
type HookThere struct {
	Bytes []byte
	// Unread is why the file's bytes are not known, "" where they are.
	Unread string
}

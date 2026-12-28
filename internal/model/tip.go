package model

// TipFile is one file a Remote read at the tip of a source's default
// branch, never at a tag, as Remote.TipFile answers it: the bytes, the
// commit they were read at, and whether that commit is the last tip the
// cache kept because the source could not be reached. It comes from a
// repository the engine does not control (section 4.3).
type TipFile struct {
	// Bytes is the file's whole content at Commit. Decides: the entries the
	// caller parses from it, the only part of it that decides (arch.ports.19);
	// any prose in it is display only.
	Bytes []byte
	// Commit is the full object name of the commit Bytes were read at, forty
	// or sixty-four lower-case hexadecimal digits. Display only: the answer
	// names it, as "withdrawn list as of <commit>".
	Commit string
	// Cached is whether the source could not be reached, so Bytes and
	// Commit are read at the last tip the cache kept rather than the tip now;
	// it is also set, with Commit and no Bytes, beside the fs.ErrNotExist of a
	// path that kept tip holds no file at.
	// Decides: whether the answer says the file is as of Commit and not live.
	Cached bool
	// Unread is, beside Cached, the words that say why the source was not
	// read where it is not that it could not be reached, and else "". Display
	// only.
	Unread string
}

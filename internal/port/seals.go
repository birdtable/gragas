package port

import "github.com/birdtable/gragas/internal/model"

// Seals keeps the digest of each file gragas keeps in its cache folder, in
// this account's state folder and never beside the file: whoever can write the
// cache folder can make a file there that fits every line in it, and cannot
// make the digest kept here fit it. A digest is kept under the file's own
// name, so a genuine file of one project never stands in for another's.
//
// A name is slash-separated and relative to the cache folder, as fs.ValidPath
// has one, never the folder itself; any other name matches fs.ErrInvalid. A
// state folder that lies in a folder a clone carries matches ErrCarried on
// every method, and nothing is read or made there.
type Seals interface {
	// Seal keeps d, "sha256:" and sixty-four lower-case hexadecimal digits, as
	// the digest of the whole content of the file at the slash-separated name,
	// in place of the one kept before it. It makes the state folder where it is missing. A d in another form matches
	// fs.ErrInvalid. A state folder that cannot be written, or that another
	// account owns or can write, is an error, and the digest kept before, or
	// none, still stands.
	Seal(name string, d model.Digest) error
	// Sealed answers the digest kept for the file at the slash-separated name,
	// in the form Seal takes.
	// None kept, on a machine with no state folder too, matches fs.ErrNotExist.
	// One another account owns or can write matches ErrNotOwned, and one that
	// is not a digest whole is an error: no digest comes with either.
	Sealed(name string) (model.Digest, error)
	// KeepOnly forgets every digest but those of the files names lists, each
	// slash-separated as Seal takes one, in any order; nil forgets them all. A name with
	// no digest is passed over, and a machine with no state folder has none to
	// forget: neither is an error, and nothing is made. A digest that cannot be
	// removed is an error, and those before it are gone.
	KeepOnly(names []string) error
}

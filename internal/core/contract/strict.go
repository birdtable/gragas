package contract

import (
	"errors"
	"github.com/birdtable/gragas/internal/canon"
)

// strict reads obj, a document of kind k, into into by its generated
// FromCanon, which matches a key to a field by its exact name and refuses a
// key no field has.
func strict(k Kind, obj canon.Object, into interface{ FromCanon(canon.Value) error }, say func(string) string) error {
	if err := into.FromCanon(obj); err != nil {
		// the cause is the said text, so that what unwraps it says no more
		why, said := "its fields are not the model's, and "+keyNotShown, keyNotShown
		if !holdsUnsaid(obj, say) {
			said = say(err.Error())
			why = "its fields are not the model's: " + clip(said)
		}
		return &Refused{Kind: k, Why: why, Err: errors.New(said)}
	}
	return nil
}

// textOf is the text p points at, "" for none.
func textOf[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

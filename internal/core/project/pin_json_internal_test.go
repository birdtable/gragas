package project

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestABlankTextIsNoPin: a text of no value is refused where a pin is spliced,
// and null is a value.
// Risk: a pin read as nothing is written over.
// Planted failure: pinJSON with no word on a blank text.
func TestABlankTextIsNoPin(t *testing.T) {
	t.Parallel()
	for name, was := range map[string]string{"empty": "", "blanks": " \t\r\n\n"} {
		if err := readsAsJSON([]byte(was)); err == nil || !strings.HasPrefix(err.Error(), "read the pin: ") {
			t.Errorf("%s: readsAsJSON = %v, want it refused", name, err)
		}
		out, err := AddSkip([]byte(was), model.Skip{Rule: "a.b.1"})
		if out != nil || err == nil || !strings.HasPrefix(err.Error(), "read the pin: ") {
			t.Errorf("%s: AddSkip = %q, %v, want it refused", name, out, err)
		}
	}
	if err := readsAsJSON([]byte("null\n")); err != nil {
		t.Errorf("null: %v", err)
	}
}

// TestAPinThatDoesNotReadSaysNoLogin: a member's name that holds a login is in
// no refusal of the reader's, written twice or on the way to what is wrong,
// under a names mask or with none; a plain name written twice is said.
// Risk: the login of a pin on the screen and in a build's log.
// Planted failure: pinJSON answering the reader's own error.
func TestAPinThatDoesNotReadSaysNoLogin(t *testing.T) {
	t.Parallel()
	const login = "https://bob:zq1x@example.test/r"
	for name, doc := range map[string]string{
		"written twice":       "{\"" + login + "\":1,\n\"" + login + "\":2}\n",
		"on the way":          "{\"" + login + "\":{\"a\":[1,\n}}}\n",
		"on the way, no JSON": "{\"" + login + "\":\nx}\n",
		"cut off":             "{\"" + login + "\":\n{\"a\":1",
		"a name cut off":      "{\n\"" + login,
	} {
		_, _, plain := pinJSON([]byte(doc))
		_, read := pinReader{file: "pin.json"}.object([]byte(doc))
		_, added := AddSkip([]byte(doc), model.Skip{Rule: "a.b.1"})
		for what, err := range map[string]error{
			"pinJSON": plain, "the reader": read, "AddSkip": added,
			"PinWritable": PinWritable("pin.json", []byte(doc)), "readsAsJSON": readsAsJSON([]byte(doc)),
		} {
			if err == nil || strings.Contains(err.Error(), "bob") || strings.Contains(err.Error(), "zq1x") {
				t.Errorf("%s: %s = %v, want a refusal with no login", name, what, err)
			}
		}
		if read != nil && !strings.HasPrefix(read.Error(), "pin.json:2: ") {
			t.Errorf("%s: %v, want it at line 2", name, read)
		}
		f := finding("pin.json", 1, "says %v", readError{plain})
		f.Mask(func(s string) string { return strings.ReplaceAll(s, "@example", "<name>") })
		if strings.Contains(f.Msg, "zq1x") {
			t.Errorf("%s: masked it says %q", name, f.Msg)
		}
	}
	err := PinWritable("pin.json", []byte("{\"skip\":[],\n\"skip\":[]}\n"))
	if err == nil || !strings.Contains(err.Error(), "names a member twice (the key \"skip\" is written again, first at line 1)") {
		t.Errorf("a plain name written twice: %v", err)
	}
	_, _, twice := pinJSON([]byte("{\"zorbquux\":1,\"zorbquux\":2}"))
	f := finding("pin.json", 1, "says %v", readError{twice})
	f.Mask(func(s string) string { return strings.ReplaceAll(s, "zorbquux", "<name>") })
	if f.Msg != "says the member <name> is refused" {
		t.Errorf("a listed name written twice: %q", f.Msg)
	}
}

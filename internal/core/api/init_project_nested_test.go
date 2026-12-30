package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestInitSaysThatItHeldNoNestedPinToAMergeBase: init takes a folder with a pin
// as a project of its own and asks no merge base whether that pin is new, and
// both the plan and the applied run say so.
// Risk: check judges a folder by the outer pin, and init left it out with no word.
func TestInitSaysThatItHeldNoNestedPinToAMergeBase(t *testing.T) {
	t.Parallel()
	for name, nested := range map[string]bool{"a pin below": true, "none below": false} {
		w, root, f := projectInitWorld(t, followed(t))
		f.Files = packages().Files
		if nested {
			w.Seed(string(root), map[string]string{nestedPinFile: nestedPin})
		}
		c := newProjectInit(t, w, root, f, true)
		isIt := func(l string) bool { return strings.Contains(l, "is new since the merge base was not checked") }
		names := func(l string) bool {
			return strings.HasPrefix(l, "whether the pin of x is new") && strings.Contains(l, "gragas check")
		}
		out, _ := c.Preview(t.Context())
		planned := slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
			return slices.ContainsFunc(s.Lines, isIt) || s.Shown != nil && slices.ContainsFunc(s.Shown.Lines, isIt)
		})
		if len(out.Plan.Sections) == 0 || planned != nested {
			t.Errorf("%s: the plan says it: %v, want %v (%q, %v)", name, planned, nested, out.Word, out.Cause)
		}
		if nested && !slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
			return slices.ContainsFunc(s.Lines, names) && s.Shown != nil && slices.ContainsFunc(s.Shown.Lines, names)
		}) {
			t.Errorf("%s: the plan does not name x and gragas check: %+v", name, out.Plan.Sections)
		}
		done := c.Apply(t.Context(), "")
		if done.Word != model.Done || slices.ContainsFunc(c.Notes(), isIt) != nested || slices.ContainsFunc(c.Notes(), names) != nested {
			t.Errorf("%s: applied %q (%v) with the notes %q, want one on x: %v", name, done.Word, done.Cause, c.Notes(), nested)
		}
	}
}

// TestInitNamesAFolderWhosePinItCannotRead: a folder below whose pin makes no
// project is named with why, in the plan and by the applied run.
// Risk: init reads the folder as its own and says nothing of the pin there.
func TestInitNamesAFolderWhosePinItCannotRead(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	f.Files = packages().Files
	w.Seed(string(root), map[string]string{nestedPinFile: "{"})
	c := newProjectInit(t, w, root, f, true)
	names := func(l string) bool {
		return strings.HasPrefix(l, "x: ") && strings.Contains(l, "it is no project of its own")
	}
	out, _ := c.Preview(t.Context())
	if !slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
		return slices.ContainsFunc(s.Lines, names) && s.Shown != nil && slices.ContainsFunc(s.Shown.Lines, names)
	}) {
		t.Errorf("the plan does not name x and its pin: %q, %v, %+v", out.Word, out.Cause, out.Plan.Sections)
	}
	if done := c.Apply(t.Context(), ""); done.Word != model.Done || !slices.ContainsFunc(c.Notes(), names) {
		t.Errorf("applied %q (%v) with the notes %q, want one that names x and its pin", done.Word, done.Cause, c.Notes())
	}
}

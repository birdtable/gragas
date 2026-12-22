package proof

import "testing"

// TestASupportingFileCountsOnlyWhereTheSideNamesIt: the engine holds a side to
// every file of it by name, so a go.mod the plugin names beside a .go file
// counts, and a .txt it cannot show as read refuses the side.
func TestASupportingFileCountsOnlyWhereTheSideNamesIt(t *testing.T) {
	t.Parallel()
	side := Side{SaysRead: true, Read: []string{"a.go", "go.mod"}}
	if err := unread(side, []string{"a.go", "go.mod"}); err != nil {
		t.Errorf("unread = %v, want nil with the go.mod named", err)
	}
	if err := unread(side, []string{"a.go", "go.mod", "notes.txt"}); err == nil {
		t.Error("unread = nil, want the side refused for notes.txt")
	}
}

package project

import (
	"bytes"
	"fmt"
	"path"
	"strings"
	"unicode"
)

// crlfCheckout is the step that checks file out again, as a command where its
// name can stand in one: bare where it is plain, in double quotes where they
// hold it in every shell, else said in words.
func crlfCheckout(file string) string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/", r)
	}
	switch {
	case strings.IndexFunc(file, func(r rune) bool { return !plain(r) }) < 0:
		return "and git checkout -- " + file
	case strings.ContainsAny(file, "\"$`\\%!") || strings.IndexFunc(file, unicode.IsControl) >= 0:
		return "and check that file out again"
	}
	return `and git checkout -- "` + file + `"`
}

// crlfFault says why a record whose lines end in CR LF is refused, and how
// its committed bytes are had again, "" when no line of data ends so. It
// quotes nothing of data. The file has to go first: git does not write anew a
// file it takes to be unchanged.
func crlfFault(file string, data []byte) string {
	if !bytes.Contains(data, []byte("\r\n")) {
		return ""
	}
	return fmt.Sprintf("ends its lines in CR LF, as git writes them where core.autocrlf is true, and gragas reads this file by its bytes: "+
		"delete it, which drops any change to it not yet committed, then run git config core.autocrlf false %s; so that git keeps it so, %s/.gitattributes holds the line /%s text eol=lf; other files in %s may need the same", crlfCheckout(file), path.Dir(file), path.Base(file), path.Dir(file))
}

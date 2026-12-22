package audit

import (
	"bytes"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// A form that is read in every file is a secret scanner's, which does not read
// a file whose first bytes say it is of an application: an archive, a program,
// a document or a font. What follows is those first bytes, as the file-type
// table the scanner asks gives them. A kind this misses is counted, never the
// other way round.

// PassedHead is the most of a file the table looks at.
const PassedHead = 32774

// magic is bytes a file of one kind holds at an offset, in a file of more than
// over bytes.
type magic struct {
	at, over int
	bytes    string
}

func magics() []magic {
	return []magic{
		{0, 7, "\x00asm\x01\x00\x00\x00"},
		{0, 0, "\x1f\x8b\x08"},
		{0, 0, "BZh"},
		{0, 0, "7z\xbc\xaf\x27\x1c"},
		{0, 0, "\xfd7zXZ\x00"},
		{0, 0, "(\xb5/\xfd"},
		{0, 0, "%PDF"},
		{0, 0, "%!"},
		{0, 0, "MZ"},
		{0, 0, `{\rtf`},
		{0, 0, "SQLi"},
		{0, 0, "NES\x1a"},
		{0, 0, "Cr24"},
		{0, 0, "!<arch>"},
		{0, 0, "LZIP"},
		{0, 6, "Rar!\x1a\x07\x00"},
		{0, 6, "Rar!\x1a\x07\x01"},
		{0, 0, "CWS"},
		{0, 0, "FWS"},
		{0, 0, "MSCF"},
		{0, 0, "ISc("},
		{0, 0, "\x1f\xa0"},
		{0, 0, "\x1f\x9d"},
		{0, 96, "\xed\xab\xee\xdb"},
		{0, 52, "\x7fELF"},
		{128, 131, "DICM"},
		{257, 261, "ustar"},
		{32769, 32773, "CD001"},
		{0, 0, "\xfe\xed\xfa\xcf"},
		{0, 0, "\xfe\xed\xfa\xce"},
		{0, 0, "\xbe\xba\xfe\xca"},
		{0, 0, "\xcf\xfa\xed\xfe"},
		{0, 0, "\xce\xfa\xed\xfe"},
		{0, 0, "\xca\xfe\xba\xbe"},
		{0, 7, "wOFF\x00\x01\x00\x00"},
		{0, 7, "wOF2\x00\x01\x00\x00"},
		{0, 4, "\x00\x01\x00\x00\x00"},
		{0, 4, "OTTO\x00"},
	}
}

// ofAnApplication says whether head, the first bytes of a file, is of a kind a
// secret scanner does not read.
func ofAnApplication(head []byte) bool {
	holds := func(m magic) bool {
		return len(head) > m.over && len(head) >= m.at+len(m.bytes) && string(head[m.at:m.at+len(m.bytes)]) == m.bytes
	}
	return slices.ContainsFunc(magics(), holds) || isZip(head) || isDex(head) || isDey(head) || isEOT(head) || isOffice(head)
}

func isZip(b []byte) bool {
	return len(b) > 3 && b[0] == 'P' && b[1] == 'K' && bytes.IndexByte([]byte{3, 5, 7}, b[2]) >= 0 && bytes.IndexByte([]byte{4, 6, 8}, b[3]) >= 0
}

func isDex(b []byte) bool { return len(b) > 36 && string(b[:4]) == "dex\n" && b[36] == 0x70 }

func isDey(b []byte) bool { return len(b) > 100 && string(b[:4]) == "dey\n" && isDex(b[40:100]) }

func isEOT(b []byte) bool {
	return len(b) > 35 && string(b[34:36]) == "LP" &&
		slices.Contains([]string{"\x02\x00\x01", "\x01\x00\x00", "\x02\x00\x02"}, string(b[8:11]))
}

// isOffice is an older office document: a short one by its first four bytes,
// a longer one by those of its second sector too.
func isOffice(b []byte) bool {
	if len(b) <= 3 || string(b[:4]) != "\xd0\xcf\x11\xe0" {
		return false
	}
	return len(b) <= 513 || slices.Contains([]string{"\xec\xa5", "\x09\x08", "\xa0\x46"}, string(b[512:514]))
}

// PassedOver says whether the ignore comments of a form read in every file are
// not counted in the file at p, whose text begins with head, because its
// scanner does not read such a file.
func PassedOver(tools []Counting, p, head string) bool {
	return ofAnApplication([]byte(head[:min(len(head), PassedHead)])) && slices.ContainsFunc(tools, func(c Counting) bool {
		return slices.ContainsFunc(c.Forms, func(f model.CommentForm) bool { return slices.Contains(f.Files, "*") && ReadsForm(f, p) })
	})
}

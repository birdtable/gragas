package model

// Handbook is the answer of handbook: the chapters the program carries, or the
// one that was asked for.
type Handbook struct {
	Schema   int               `json:"schema"`
	Contract string            `json:"contract"`
	Chapters []HandbookChapter `json:"chapters"`
}

// HandbookChapter is one chapter. Text is given for a chapter asked for by name.
type HandbookChapter struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
}

// HandbookSchema is the schema number of Handbook.
const HandbookSchema = 1

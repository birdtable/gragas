package coreapi_test

import (
	"encoding/json/v2"
	"regexp"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/ordered"
)

// bareDate is a day written without quotes, which YAML reads as a time.
var bareDate = regexp.MustCompile(`([ \[{])(\d{4}-\d\d-\d\d)([ ,}\]\n])`)

// jsonLine is doc, a project file written as YAML so a test reads well, as
// the one canonical line of JSON the file holds.
func jsonLine(doc string) string {
	parsed, err := ordered.ParseStrict([]byte(bareDate.ReplaceAllString(doc, `${1}"${2}"${3}`)))
	if err != nil {
		panic(err)
	}
	b, err := json.Marshal(ordered.Plain(parsed))
	if err != nil {
		panic(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		panic(err)
	}
	line, err := jsonl.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(line)
}

package model

import "strings"

// MostPublisherName is the most characters a publisher's name holds.
const MostPublisherName = 64

// PublisherName says whether name is one a publisher of checker code may have:
// small ASCII letters, digits, dots, underscores and hyphens, after one leading
// @ or none, not beginning with a hyphen or a dot, and at most
// MostPublisherName long with its @. A name of this form is shown as it is
// written and stands in a command as one word. A release's table and a
// project's pin are held to it alike.
func PublisherName(name string) bool {
	rest := strings.TrimPrefix(name, "@")
	if rest == "" || len(name) > MostPublisherName || rest[0] == '-' || rest[0] == '.' {
		return false
	}
	for i := range len(rest) {
		c := rest[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

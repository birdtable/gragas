package publish

// A handbook chapter is Markdown the program carries, with front matter for its
// own repository and links that an export or a terminal may not be able to follow.

import "regexp"

var (
	chapterFront = regexp.MustCompile(`(?s)\A---\n.*?\n---\n`)
	chapterLink  = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)
)

// Unfronted is a chapter without its front matter.
func Unfronted(source string) string { return chapterFront.ReplaceAllString(source, "") }

// Linked is text with each link replaced by what say makes of its words and address.
func Linked(text string, say func(words, to string) string) string {
	return chapterLink.ReplaceAllStringFunc(text, func(link string) string {
		m := chapterLink.FindStringSubmatch(link)
		return say(m[1], m[2])
	})
}

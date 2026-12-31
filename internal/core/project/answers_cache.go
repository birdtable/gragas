package project

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// kindAnswers is the folder of the plugins' answers a check keeps, one file
// each, named by the digest of its root and the digest of its key.
const kindAnswers = "answers"

// The bounds of what is kept of one root's answers: one whose file's body would
// be past AnswerLimit, the most one read takes less the first line, is not
// kept, and past either other bound the oldest go.
const (
	AnswerLimit  = 1<<20 - 4096
	AnswersFiles = 256
	AnswersBytes = 32 << 20
)

// answerName is the name of the file of the root's answer under key.
func answerName(root model.Root, key string) string { return RootDigest(root) + "-" + key }

// Answer is the answer kept for root under key, false when none is believed:
// no file, one Seals does not hold, one that says another key, or a state
// folder that no longer takes a digest.
func (c Cache) Answer(root model.Root, key string) ([]byte, bool) {
	rel := c.Rel(kindAnswers, answerName(root, key))
	if rel == "" {
		return nil, false
	}
	body, _, ok := c.read(rel, kindAnswers)
	if !ok {
		return nil, false
	}
	said, isKey := body["key"].(canon.String)
	answer, isAnswer := body["answer"].(canon.String)
	if !isKey || !isAnswer || string(said) != key {
		return nil, false
	}
	// the digest is put again as it stands: a state folder that cannot be
	// written is one nothing is read by either
	d, err := c.Seals.Sealed(sealName(rel, kindAnswers))
	if err != nil || c.Seals.Seal(sealName(rel, kindAnswers), d) != nil {
		return nil, false
	}
	return []byte(answer), true
}

// AnswerKeys is the keys of root's answers by the names of their files, with no
// file read: whether one is believed is Answer's to say. A folder that cannot
// be listed has none.
func (c Cache) AnswerKeys(root model.Root) []string {
	files, err := c.answerFiles(root)
	if err != nil {
		return nil
	}
	keys := make([]string, 0, len(files))
	for _, rel := range files {
		keys = append(keys, strings.TrimPrefix(path.Base(rel), answerName(root, "")))
	}
	return keys
}

// answerFiles is the files of root's answers, by their names.
func (c Cache) answerFiles(root model.Root) ([]string, error) {
	folder := c.Rel(kindAnswers, answerName(root, RootDigest("")))
	if folder == "" {
		return nil, nil
	}
	entries, err := c.Tree.List(c.Folder, path.Dir(folder), model.Every)
	if err != nil {
		return nil, fmt.Errorf("the %s cache could not be listed: %w", kindAnswers, err)
	}
	var files []string
	for _, e := range entries {
		if !e.Dir && strings.HasPrefix(path.Base(e.Path), answerName(root, "")) {
			files = append(files, e.Path)
		}
	}
	return files, nil
}

// KeepAnswer keeps answer for root under key, and says whether it did. One
// that cannot be kept, for any reason, is asked again the next time.
func (c Cache) KeepAnswer(root model.Root, key string, answer []byte) bool {
	rel := c.Rel(kindAnswers, answerName(root, key))
	if rel == "" || !utf8.Valid(answer) {
		return false
	}
	body := canon.Object{"key": canon.String(key), "answer": canon.String(answer)}
	// measured as it is written: an answer's quotes and newlines take two bytes
	written, err := canon.Encode(body, canon.Line)
	return err == nil && len(written) <= AnswerLimit && c.write(rel, kindAnswers, body) == nil
}

// TrimAnswers removes the oldest of root's answers until at most count of them
// are left, holding at most size bytes, and each that cannot be read; and
// forgets the digest of every file removed.
func (c Cache) TrimAnswers(root model.Root, count, size int) error {
	files, err := c.answerFiles(root)
	if err != nil {
		return err
	}
	type file struct {
		rel  string
		made int64
		size int
	}
	var kept []file
	for _, rel := range files {
		body, made, ok := c.read(rel, kindAnswers)
		answer, isAnswer := body["answer"].(canon.String)
		if !ok || !isAnswer {
			made = 0 // first to go
		}
		kept = append(kept, file{rel, made, len(answer)})
	}
	slices.SortFunc(kept, func(a, b file) int { return cmp.Or(cmp.Compare(b.made, a.made), strings.Compare(a.rel, b.rel)) })
	held, over := 0, len(kept)
	for i, f := range kept {
		held += f.size
		if f.made == 0 || i >= count || held > size {
			over = i
			break
		}
	}
	if over == len(kept) {
		return nil
	}
	for _, f := range kept[over:] {
		if err := c.Writer.Remove(c.Folder, f.rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s could not be removed: %w", f.rel, err)
		}
	}
	// every file that can still be believed keeps its digest, whatever its age
	_, left, err := c.judged(c.Clock.Now().Unix(), false)
	if err != nil {
		return err
	}
	return c.Seals.KeepOnly(left)
}

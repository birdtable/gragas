package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// readPinsFile is the text of the pins file at path (tools.yaml), refused when
// two of its rows write one tool id. It is the one place the file is read, so
// fetch and tools-check, whose line readers each take the first row of an id and
// stop at its end, share the one refusal: a second row is never read, and a
// merge that kept both sides of a conflict would otherwise leave a pin the gate
// does not use (gragas#1488).
func readPinsFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if id, first, second := repeatedToolID(data); id != "" {
		return nil, fmt.Errorf("%s writes the tool id %s twice, at line %d and line %d, and every reader takes the first row: keep one row of it", filepath.Base(path), id, first, second)
	}
	return data, nil
}

// repeatedToolID is the first id that a second "  - id: <id>" row of the text
// writes again, and the 1-based line of each row; "" when no id is written twice.
func repeatedToolID(data []byte) (id string, first, second int) {
	seen := map[string]int{}
	for n, line := range strings.Split(string(data), "\n") {
		rest, ok := strings.CutPrefix(line, "  - id: ")
		if !ok {
			continue
		}
		name := strings.TrimSpace(rest)
		if at, again := seen[name]; again {
			return name, at, n + 1
		}
		seen[name] = n + 1
	}
	return "", 0, 0
}

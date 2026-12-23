package coreapi

import "github.com/birdtable/gragas/internal/port"

// MaskWords is the run's list as it hides names in the sentences a run ends
// on, read as MaskRefusal reads it. With no list a text comes back as it is.
func MaskWords(owned port.Owned, namesFile string) (func(string) string, error) {
	names, _, unread := readBookNames(owned, namesFile)
	if unread != nil {
		return nil, unread
	}
	return names.Mask, nil
}

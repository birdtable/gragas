package model

import "strings"

// DeviceName says that Windows opens a device by the step of a path, with any
// ending. It is asked of the text alone, so a path is refused on every system
// alike.
func DeviceName(step string) bool {
	name, _, _ := strings.Cut(strings.ToLower(step), ".")
	switch name {
	case "con", "nul", "aux", "prn":
		return true
	}
	return len(name) == 4 && (name[:3] == "com" || name[:3] == "lpt") && name[3] >= '1' && name[3] <= '9'
}

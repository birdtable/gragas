package plugin

import "strings"

// PackageBelow is the npm package path names below node_modules, "" for a path
// that names none.
func PackageBelow(path string) string {
	i := strings.LastIndex("/"+path, "/node_modules/")
	if i < 0 {
		return ""
	}
	parts := strings.Split(path[i+len("node_modules/"):], "/")
	switch {
	case strings.HasPrefix(parts[0], "@") && len(parts) > 1:
		return parts[0] + "/" + parts[1]
	case strings.HasPrefix(parts[0], "."):
		return ""
	}
	return parts[0]
}

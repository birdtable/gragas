package root

// --config names the settings file, and the settings decide how the run
// looks before the tree parses its flags (the banner, the colour), so main
// reads it first, through ConfigFile, and the tree parses it again with the
// rest.

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// ConfigFile is the settings file --config names in args, as an absolute
// path, or "" when it names none. The tree's own parser reads the line, so a
// flag's value is never taken for the flag, and nothing after -- is read. A
// line the tree cannot parse names none here, and the run then ends on the
// usage error. A relative path is from the working folder, since a person
// typed it there. An address that may hold a login (coreapi.ShownArgs) is
// answered as typed: made a path, it would be a clean one, and shown. flags
// gives the tree the output flags, as Process.Flags does: without them a line
// that has one cannot be parsed.
func ConfigFile(ctx context.Context, args []string, flags func(tree *cobra.Command)) string {
	tree := (&session{p: Process{Flags: flags}}).newRoot(ctx)
	c, rest, err := tree.Find(args)
	if err != nil || c == nil {
		c, rest = tree, args
	}
	// The help flag is the tree's only once it runs: before that the parser
	// knows no --help and no -h and ends on the first it meets, and the file
	// that says how the help is drawn went unread.
	c.InitDefaultHelpFlag()
	if c.ParseFlags(rest) != nil {
		return ""
	}
	file, err := c.Flags().GetString(strings.TrimPrefix(config.ConfigFlag, "--"))
	if err != nil || file == "" {
		return ""
	}
	// a path that holds a login is kept relative, which is refused without it
	if coreapi.ShownWord(file) != file || coreapi.HoldsLogin(file) {
		if filepath.IsAbs(file) {
			return "./" + file // no system takes this for absolute
		}
		return file
	}
	if abs, err := filepath.Abs(file); err == nil {
		return abs
	}
	return file
}

package root

import (
	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// folderFlags are the flags of c whose value is a folder or a file it reads or
// writes for a release, a review, a fixture or a recording; none for any other command.
func folderFlags(c *cobra.Command) []string {
	switch c.CommandPath() {
	case "gragas release":
		return []string{"--releases", "--previous", "--package", "--checkers", "--go-analyzers"}
	case "gragas release review":
		return []string{"--checkers", "--go-analyzers"}
	case "gragas contract fixture":
		return []string{"--out"}
	case "gragas plugin record":
		return []string{"--config", "--fixture"}
	}
	return nil
}

// folderArgs are those of args, the arguments of c, that are a folder of the
// same kind.
func folderArgs(c *cobra.Command, args []string) []string {
	switch c.CommandPath() {
	case "gragas release tag", "gragas plugin record", "gragas plugin add":
		return args
	case "gragas plugin upgrade":
		return args[:min(1, len(args))] // the source; the plugin's name holds an @
	}
	return nil
}

// keepNoLogin leaves out of the run's words, before its record is opened, a
// folder c was given that no record may hold and any other word that holds a
// login (coreapi.KeptArgs), and says the command to run again in words then.
func (r *recorder) keepNoLogin(c *cobra.Command, args []string) {
	kept, left := coreapi.KeptArgs(r.argv, folderFlags(c), folderArgs(c, args))
	if left {
		r.argv, r.again = kept, func([]string) string { return addressLeftOut }
	}
}

// noFolderUnkept ends the run as a usage error, ok false, when the folder dir
// that c was given goes in no record (coreapi.FolderUnkept): before anything is
// read, planned or written.
func (s *session) noFolderUnkept(c *cobra.Command, dir string) (code int, ok bool) {
	return s.kept(c, coreapi.FolderUnkept(dir))
}

// noFileUnkept is noFolderUnkept for the files given to flag.
func (s *session) noFileUnkept(c *cobra.Command, flag string, names []string) (code int, ok bool) {
	for _, name := range names {
		if code, ok := s.kept(c, coreapi.FileUnkept(flag, name)); !ok {
			return code, false
		}
	}
	return 0, true
}

// kept ends the run as a usage error, ok false, when why says one.
func (s *session) kept(c *cobra.Command, why string) (code int, ok bool) {
	if why == "" {
		return 0, true
	}
	return s.end(ending{word: model.Usage, what: why, next: helpLine(c)}), false
}

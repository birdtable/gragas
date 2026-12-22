// Package query is the query command: it answers one SELECT from the tables of
// a rulebook, or, in a project, from those of the rulebook its pin names and
// from the project's own packages and files. It reads nothing itself: it asks
// the session, which asks the core, and draws what comes back.
package query

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 232

// The flags of query.
const (
	fileFlag  = "file"
	filesFlag = "files-from"
	paramFlag = "param"
	hookFlag  = "hook"
)

// typed are the flags as they were typed. They are bound and not asked for by
// name: cobra answers a list it is asked for by reading its own print of it,
// where one empty value is none, and an empty path has to be refused.
type typed struct {
	files, params []string
	hook          bool
}

// stdin is the one value --files-from takes: the paths come from there.
const stdin = "-"

// Row is the one declaration of query (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "query", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Answer one question about the rules, asked in SQL",
		Examples: [2]kit.Example{
			{Line: `gragas query "SELECT rule_id FROM rules"`, Does: "list the rules"},
			{Line: `gragas query "SELECT * FROM rules" --json`, Does: "as one JSON document"},
		},
		Exits:    []model.Word{model.Done, model.Refused, model.NotReady},
		JSONKind: "query",
	}
}

// long is the help text of the command.
const long = `Answers one SELECT from the rules, each table of the rulebook a table
of the query. In a project, where a pin and no rulebook is, it reads the
rulebook the pin names, as the lock holds it, and the project's own
packages, files and their tags beside it.

A value from outside goes in by name and is never part of the query's
text. The paths of --file, and of standard input with --files-from -,
one to a line, are the list $files, typed from the working folder. Each
--param name=value is $name, as text.

It runs one SELECT and nothing else: a query that writes, reads a file or
the network, loads an extension or changes a setting is refused, and so
is one that takes too long or answers too much. The rulebook has to be
kept as tables: a pinned release that holds its rules only as a built
bundle is not ready. It reads and changes nothing.

Where the rulebook asks for a tag that a package does not declare, such
as its kind, which rules apply to it is not known: a query about that
package is refused, or answered with the number of rules that could not
be decided, as the rulebook says. A query is about the packages of its
--file paths, also when its text reads others. With no path, one that
reads the tags is about every package, also when its WHERE names one.

  gragas query "SELECT rule_id, statement FROM rules"
  gragas query "SELECT path FROM files WHERE list_contains($files, path)" --file a/x.go
  gragas query "SELECT rule_id FROM rules WHERE strength = $s" --param s=must`

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var in typed
	c := &cobra.Command{
		Use: "query <select>", Short: Row().Summary, Long: long, Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return s.Exit(run(c, s, args[0], in)) },
	}
	c.Flags().StringArrayVar(&in.files, fileFlag, nil, "A path the query reads in $files (repeatable)")
	c.Flags().String(filesFlag, "", "Read more paths for $files from standard input, one to a line: -")
	c.Flags().StringArrayVar(&in.params, paramFlag, nil, "A value the query reads by name, as name=value (repeatable)")
	c.Flags().BoolVar(&in.hook, hookFlag, false, "In a hook: print the same, and exit 0 when the question could be read but not answered in full")
	return c
}

// run answers the query and is the code the run ends with. In a hook that is
// 0 when the end only informs: the code End answers is compared first, so a
// run that could not say how it ended keeps its own.
func run(c *cobra.Command, s kit.Session, sql string, in typed) int {
	ctx, pinned := c.Context(), false
	stopped := func(err error) int {
		code := notAnswered(s, err, pinned)
		if in.hook && code == exit.NotReady && coreapi.QueryInforms(err) {
			return exit.Done
		}
		return code
	}
	q, err := asked(c, s, sql, in)
	if err != nil {
		return stopped(err)
	}
	book, err := s.HoldsRulebook(ctx)
	if err != nil {
		return stopped(err)
	}
	if !book {
		if pinned, err = s.HoldsPin(ctx); err != nil {
			return stopped(err)
		}
	}
	// a folder with neither is asked in the rulebook form, which says so
	var a model.QueryAnswer
	if pinned {
		a, err = s.QueryProject(ctx, q)
	} else {
		a, err = s.Query(ctx, q)
	}
	if err != nil {
		return stopped(err)
	}
	if a.Refused != "" {
		if s.JSON() {
			s.Document(coreapi.QueryDocument(a))
		}
		code := s.End(kit.Ending{Word: model.Refused, What: a.Refused, Next: coreapi.QueryHelp})
		if in.hook && code == exit.Refused {
			return exit.Done
		}
		return code
	}
	return kit.EndListing(s, coreapi.QueryDocument(a), model.Plural(len(a.Rows.Rows), "row"), lead(a))
}

// asked is the query as the arguments give it. Standard input is read last,
// once nothing else of the line is wrong.
func asked(c *cobra.Command, s kit.Session, sql string, in typed) (model.QueryAsk, error) {
	q := model.QueryAsk{SQL: sql, Files: in.files}
	var err error
	if q.Params, err = coreapi.QueryParams(in.params); err != nil {
		return q, fmt.Errorf("read --%s: %w", paramFlag, err)
	}
	if !c.Flags().Changed(filesFlag) {
		return q, nil
	}
	from, err := c.Flags().GetString(filesFlag)
	if err != nil {
		return q, fmt.Errorf("read --%s: %w", filesFlag, err)
	}
	if from != stdin {
		return q, &coreapi.QueryUsage{Msg: fmt.Sprintf("--files-from takes - alone, for standard input, and not %q", from)}
	}
	more, err := s.QueryPaths(c.Context())
	if err != nil {
		return q, fmt.Errorf("read --%s: %w", filesFlag, err)
	}
	q.Files = append(append([]string{}, q.Files...), more...)
	return q, nil
}

// notAnswered ends the run on a query that has no answer: one typed wrong, one
// that is refused, or a folder whose rules cannot be read.
func notAnswered(s kit.Session, err error, pinned bool) int {
	var usage *coreapi.QueryUsage
	var refused *coreapi.QueryRefused
	switch {
	case errors.As(err, &usage):
		return s.End(kit.Ending{Word: model.Usage, What: usage.Msg, Next: coreapi.QueryHelp})
	case errors.As(err, &refused):
		return s.End(kit.Ending{Word: model.Refused, What: refused.Msg, Next: coreapi.QueryHelp})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: coreapi.QueryNext(err, pinned, s.Line)})
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error() + ". query reads a rulebook's tables", Next: "gragas init"})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the query could not be run: " + err.Error(), Steps: model.StepsOf(err)})
}

// lead is the answer above the closing word: the rows, and what they leave
// open. A short width drops the columns from the right.
func lead(a model.QueryAnswer) []model.Block {
	var out []model.Block
	if len(a.Rows.Rows) == 0 {
		out = append(out, model.Note{Text: "no row answers the query"})
	} else {
		var t model.Table
		for i, name := range a.Rows.Columns {
			t.Columns = append(t.Columns, model.Column{Title: name, Priority: len(a.Rows.Columns) - i})
		}
		for _, r := range a.Rows.Rows {
			row := make([]string, len(r))
			for i, c := range r {
				row[i] = text(c)
			}
			t.Rows = append(t.Rows, row)
		}
		out = append(out, t)
	}
	for _, n := range coreapi.QueryNotes(a) {
		out = append(out, model.Note{Text: n})
	}
	return out
}

// text is a cell as the screen shows it.
func text(c any) string {
	switch c := c.(type) {
	case nil:
		return "null"
	case string:
		return c
	case float64:
		return strconv.FormatFloat(c, 'g', -1, 64)
	}
	return fmt.Sprint(c)
}

// Package query is the query command: it answers one SELECT from the tables of
// a rulebook, or, in a project, from those of the rulebook its pin names and
// from the project's own packages and files. It reads nothing itself: it asks
// the session, which asks the core, and draws what comes back.
package query

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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
	guardFlag = "size-guard"
	copyFlag  = "copy-threshold"
	fromFlag  = "offset"
	allFlag   = "all"
)

// typed are the flags as they were typed. They are bound and not asked for by
// name: cobra answers a list it is asked for by reading its own print of it,
// where one empty value is none, and an empty path has to be refused.
type typed struct {
	files, params []string
	hook          bool
	guard, offset int
	copyRows      int
	all           bool
	// the words of a hook: where the path is in its event, and where the
	// answer goes in the document printed
	fileAt, answerWith []string
	answerAt           string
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
			{Line: `gragas query --file main.go`, Does: "list the rules for a file"},
		},
		Exits:    []model.Word{model.Done, model.Refused, model.NotReady},
		JSONKind: "query",
	}
}

// long is the help text of the command.
const long = `Answers one SELECT from the rules, each table of the rulebook a table
of the query. With --file or --files-from and no SELECT it answers the
rules in force for those files of a project, under each scope that held;
--all adds the proposed rules. In a project, where a pin and no rulebook is, it reads the
rulebook the pin names, as the lock holds it, and the project's own
packages, files and their tags beside it.

A value from outside goes in by name and is never part of the query's
text. The paths of --file, and of standard input with --files-from -,
one to a line, are the list $files, typed from the working folder. Each
--param name=value is $name, as text.

In a hook, --file-at takes the file's path from the JSON event on standard
input, and --answer-at prints the answer in one JSON document, at keys
written as a.b. No value of the event is printed but the path the answer is
about.

It runs one SELECT and nothing else: a query that writes, reads a file or
the network, loads an extension or changes a setting is refused, and so
is one that takes too long or answers too much.

An answer over the size guard is cut at a row: the run says how many rows
are left out and the command that gives the next ones. The guard is the
setting size_guard_tokens, or --size-guard for one call. The next command
runs the query again, so give it an ORDER BY for pages that meet.

A rulebook of many rows is kept as a copy in the cache, which the next run
reads faster. The setting copy_threshold_rows says from how many rows, or
--copy-threshold for one call. In CI no copy is read or kept.

The rulebook has to be
kept as tables: a pinned release that holds its rules only as a built
bundle is not ready. It reads and changes nothing.

In place of a SELECT, a saved query gragas ships is run by its name.
--param gives the values it reads. The
query find takes words and answers the five rules that apply here and
match them best.

Where the rulebook asks for a tag that the project does not declare, such
as its kind, which rules apply is not known: a query that reads the tags
of packages or files is refused, or answered with the number of rules
that could not be decided, as the rulebook says. A saved query is judged
by its SQL in the same way. The rules for files ask it of the packages
that hold those files, and no other.

  gragas query "SELECT rule_id, statement FROM rules"
  gragas query --file a/x.go --file a/y.go
  gragas query "SELECT path FROM files WHERE list_contains($files, path)" --file a/x.go
  gragas query "SELECT rule_id FROM rules WHERE strength = $s" --param s=must
  gragas query find --param words="auth integration"`

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var in typed
	c := &cobra.Command{
		Use: "query [select or name]", Short: Row().Summary, Long: long, Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return s.Exit(run(c, s, args, in)) },
	}
	c.Flags().StringArrayVar(&in.files, fileFlag, nil, "A path the query reads in $files (repeatable)")
	c.Flags().String(filesFlag, "", "Read more paths for $files from standard input, one to a line: -")
	c.Flags().StringArrayVar(&in.params, paramFlag, nil, "A value the query reads by name, as name=value (repeatable)")
	c.Flags().BoolVar(&in.hook, hookFlag, false, "In a hook: exit 0 always, and say what only a fault explains in one line on standard error")
	c.Flags().IntVar(&in.guard, guardFlag, 0, "The size guard of this answer, in tokens")
	c.Flags().IntVar(&in.copyRows, copyFlag, 0, "The rows from which this run reads the rulebook from a kept copy")
	c.Flags().IntVar(&in.offset, fromFlag, 0, "Leave out this many rows of the answer, from the top")
	c.Flags().String(kit.RulebookFlag, "", kit.RulebookUsage)
	c.Flags().BoolVar(&in.all, allFlag, false, "With no SELECT, the proposed rules too")
	c.Flags().StringArrayVar(&in.fileAt, fileAtFlag, nil, "Read one JSON event from standard input and take the file's path at this key, as a.b")
	c.Flags().StringVar(&in.answerAt, answerAtFlag, "", "Print the answer as one JSON document with its text at this key")
	c.Flags().StringArrayVar(&in.answerWith, answerWithFlag, nil, "A constant string in that document, as key=word (repeatable)")
	return c
}

// printing sets on q what the answer of a question of files, and of a hook,
// takes from how it is printed.
func printing(c *cobra.Command, s kit.Session, sql string, in typed, w hookWords, q *model.QueryAsk) {
	if sql == "" {
		q.Rules, q.All, q.JSON = true, in.all, s.JSON()
		q.Next = func(offset int) string { return nextLine(c, s, sql, in, offset) }
	}
	if in.hook {
		q.Printed = func(a model.QueryAnswer) string { return hookPrinted(c, s, sql, in, w, a) }
	}
}

// run answers the query and is the code the run ends with. In a hook that is
// always 0: an end that only informs is said as a person is told it, and any
// other goes in one line off standard output.
func run(c *cobra.Command, s kit.Session, args []string, in typed) int {
	ctx, pinned := c.Context(), false
	stopped := func(err error) int { return unanswered(s, in, err, pinned) }
	rules := len(args) == 0
	sql := ""
	if !rules {
		sql = args[0]
	}
	answer, err := hookForm(c, s, in)
	if err != nil {
		return stopped(err)
	}
	if len(in.fileAt) > 0 {
		if in.files, err = eventFiles(ctx, s, answer.fileAt); err != nil {
			return stopped(err)
		}
		// a file outside the working folder is nothing to say
		if in.files == nil {
			return exit.Done
		}
	}
	if err := form(c, rules, in); err != nil {
		return stopped(err)
	}
	q, err := asked(c, s, sql, in)
	if err != nil {
		return stopped(err)
	}
	printing(c, s, sql, in, answer, &q)
	book, err := s.HoldsRulebook(ctx)
	if err != nil {
		return stopped(err)
	}
	if !book {
		if pinned, err = s.HoldsPin(ctx); err != nil {
			return stopped(err)
		}
	}
	if err := tried(c, s, pinned); err != nil {
		return stopped(err)
	}
	// a folder with neither is asked in the rulebook form, which says so
	a, err := asking(s, pinned)(ctx, q)
	if err != nil {
		return stopped(err)
	}
	switch {
	case a.Refused != "":
		// in a hook it is one line, as every end of one that names its event is
		if in.hook && len(in.fileAt) > 0 {
			s.Quiet()
		}
		return refused(s, in, a)
	case len(in.fileAt) > 0 || in.answerAt != "":
		return hookAnswered(s, answer, a,
			func() string { return hookText(c, s, sql, in, a) },
			func() int { return plain(c, s, sql, in, a) })
	}
	return plain(c, s, sql, in, a)
}

// unanswered ends the run on a query that came to nothing, which in a hook is
// 0. An end that does not only inform, or any about the event's file, goes off
// standard output there.
func unanswered(s kit.Session, in typed, err error, pinned bool) int {
	if in.hook && (len(in.fileAt) > 0 || !coreapi.QueryInforms(err)) {
		s.Quiet()
		err = hookSaid(in, err)
	}
	code := notAnswered(s, err, pinned)
	if in.hook {
		return exit.Done
	}
	return code
}

// tried tells s of --try-rulebook, which only a run below a pin takes.
func tried(c *cobra.Command, s kit.Session, pinned bool) error {
	folder, err := c.Flags().GetString(kit.RulebookFlag)
	switch {
	case err != nil:
		return fmt.Errorf("read --%s: %w", kit.RulebookFlag, err)
	case folder == "":
		return nil
	case !pinned:
		return errors.New(kit.RulebookOutside)
	}
	s.TryRulebook(folder)
	return nil
}

// asking is the question to put: the project's pinned release, or else the
// rulebook's folder, and a folder with neither is asked in that form, which
// says so.
func asking(s kit.Session, pinned bool) func(context.Context, model.QueryAsk) (model.QueryAnswer, error) {
	if pinned {
		return s.QueryProject
	}
	return s.Query
}

// eventFiles is the file the hook's event names, nil where it stands outside
// the working folder.
func eventFiles(ctx context.Context, s kit.Session, key []string) ([]string, error) {
	path, err := s.HookPath(ctx, key)
	if errors.Is(err, coreapi.ErrHookOutside) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return []string{path}, nil
}

// refused ends the run on a query that is not answered, which in a hook only
// informs.
func refused(s kit.Session, in typed, a model.QueryAnswer) int {
	if s.JSON() {
		s.Document(coreapi.QueryDocument(a))
	}
	end := kit.Ending{Word: model.Refused, What: a.Refused, Next: coreapi.QueryHelp}
	if !s.JSON() {
		end.Lead = found(a)
	}
	code := s.End(end)
	if in.hook {
		return exit.Done
	}
	return code
}

// answered ends the run on an answer. A cut one says which rows are here, how
// many are left out, and the command that gives the next ones.
func answered(c *cobra.Command, s kit.Session, sql string, in typed, a model.QueryAnswer) int {
	doc, n := coreapi.QueryDocument(a), len(a.Rows.Rows)
	if a.Rules != nil {
		return grouped(s, doc, a)
	}
	cut := a.Cut
	if cut == nil {
		return kit.EndListing(s, doc, model.Plural(n, "row"), lead(a))
	}
	what, next := cutWords(c, s, sql, in, a)
	end := kit.Ending{Word: model.Done, What: what, Lead: lead(a), Next: next}
	if next != "" {
		doc.Cut.Next = next
	}
	if s.JSON() {
		s.Document(doc)
		end.Lead = nil
	}
	return s.End(end)
}

// cutWords are the words of a cut answer: which rows are here, how many are
// left out, and the command that gives the next ones, "" where none is left.
func cutWords(c *cobra.Command, s kit.Session, sql string, in typed, a model.QueryAnswer) (what, next string) {
	cut, n := a.Cut, len(a.Rows.Rows)
	left := cut.Total - cut.From - n
	what = fmt.Sprintf("rows %d to %d of %s", cut.From+1, cut.From+n, model.Plural(cut.Total, "row"))
	if n == 0 {
		what = fmt.Sprintf("no row past %d of %s", cut.From, model.Plural(cut.Total, "row"))
	}
	if left <= 0 {
		return what, ""
	}
	what += fmt.Sprintf("; %d left out: the answer is about %d tokens, over the %d-token guard", left, cut.Tokens, cut.Limit)
	next = sameFrom(cut.From + n)
	if !cut.NextHidden {
		next = nextLine(c, s, sql, in, cut.From+n)
	}
	return what, next
}

// grouped ends the run on the rules for some files. The answer says itself
// where it is cut and what gives the next rows.
func grouped(s kit.Session, doc model.QueryDoc, a model.QueryAnswer) int {
	what := fmt.Sprintf("%s in %s", model.Plural(a.Rules.Rows, "rule"), model.Plural(a.Rules.Groups, "group"))
	end := kit.Ending{Word: model.Done, What: what, Lead: besides(a)}
	if s.JSON() {
		s.Document(doc)
		end.Lead = nil
		return s.End(end)
	}
	// the listing starts with what a tried run says, so it is said before the
	// rules and not with what follows them
	for _, b := range kit.TriedQuery(a.Unreleased, a.LockedRead) {
		if n, ok := b.(model.Note); ok {
			s.Say(n.Text)
		}
	}
	if a.Unreleased != nil {
		s.Say("")
	}
	for line := range strings.Lines(string(a.Rules.Text)) {
		s.Say(strings.TrimSuffix(line, "\n"))
	}
	return s.End(end)
}

// nextLine is the command that gives the rows from offset on, or words for it
// where no line can be written.
func nextLine(c *cobra.Command, s kit.Session, sql string, in typed, offset int) string {
	line, err := s.Line(again(c, s, sql, in, offset))
	if err != nil {
		return fmt.Sprintf("%s (%s)", sameFrom(offset), err)
	}
	return line
}

func sameFrom(offset int) string {
	return fmt.Sprintf("the same command with --%s %d", fromFlag, offset)
}

// form refuses the flags of one form of the command given with the other.
func form(c *cobra.Command, rules bool, in typed) error {
	switch {
	case !rules && in.all:
		return &model.QueryUsage{Msg: "--all goes with no SELECT: a SELECT says itself which rules it reads"}
	case !rules:
		return nil
	case len(in.files) == 0 && !c.Flags().Changed(filesFlag):
		return &model.QueryUsage{Msg: "give a SELECT, or the files to list the rules of with --file or --files-from"}
	case len(in.params) != 0:
		return &model.QueryUsage{Msg: "--param names a value of a SELECT, and none is given"}
	}
	return nil
}

// again is this run's command, from offset on.
func again(c *cobra.Command, s kit.Session, sql string, in typed, offset int) []string {
	argv := []string{"gragas", "query"}
	if sql != "" {
		argv = append(argv, sql)
	}
	if in.all {
		argv = append(argv, "--"+allFlag)
	}
	for _, f := range in.files {
		argv = append(argv, "--"+fileFlag, f)
	}
	if c.Flags().Changed(filesFlag) {
		argv = append(argv, "--"+filesFlag, stdin)
	}
	for _, p := range in.params {
		argv = append(argv, "--"+paramFlag, p)
	}
	if c.Flags().Changed(guardFlag) {
		argv = append(argv, "--"+guardFlag, strconv.Itoa(in.guard))
	}
	if c.Flags().Changed(copyFlag) {
		argv = append(argv, "--"+copyFlag, strconv.Itoa(in.copyRows))
	}
	// without it the next rows would be the pinned release's, at an offset
	// counted in the folder's
	if folder, err := c.Flags().GetString(kit.RulebookFlag); err == nil && folder != "" {
		argv = append(argv, "--"+kit.RulebookFlag, folder)
	}
	argv = append(argv, "--"+fromFlag, strconv.Itoa(offset))
	if in.hook {
		argv = append(argv, "--"+hookFlag)
	}
	if s.JSON() {
		argv = append(argv, "--json")
	}
	return argv
}

// settingFlags are the settings the line gives for this call, by their names;
// nil where it gives none.
func settingFlags(c *cobra.Command, in typed) (map[string]int, error) {
	var out map[string]int
	for _, f := range []struct {
		flag, setting, of string
		value             int
	}{
		{guardFlag, model.SettingSizeGuard, "tokens", in.guard},
		{copyFlag, model.SettingCopyThreshold, "rows", in.copyRows},
	} {
		if !c.Flags().Changed(f.flag) {
			continue
		}
		if f.value < 1 {
			return nil, &model.QueryUsage{Msg: fmt.Sprintf("--%s takes a number of %s, 1 or more, and not %d", f.flag, f.of, f.value)}
		}
		if out == nil {
			out = map[string]int{}
		}
		out[f.setting] = f.value
	}
	return out, nil
}

// asked is the query as the arguments give it. Standard input is read last,
// once nothing else of the line is wrong.
func asked(c *cobra.Command, s kit.Session, sql string, in typed) (model.QueryAsk, error) {
	q := model.QueryAsk{SQL: sql, Files: slashed(in.files), Offset: in.offset}
	if in.offset < 0 {
		return q, &model.QueryUsage{Msg: fmt.Sprintf("--%s takes a number of rows, 0 or more, and not %d", fromFlag, in.offset)}
	}
	var err error
	if q.Flags, err = settingFlags(c, in); err != nil {
		return q, err
	}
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
		return q, &model.QueryUsage{Msg: "--files-from takes - alone, for standard input"}
	}
	more, err := s.QueryPaths(c.Context())
	if err != nil {
		return q, fmt.Errorf("read --%s: %w", filesFlag, err)
	}
	q.Files = append(append([]string{}, q.Files...), slashed(more)...)
	return q, nil
}

// slashed is the paths of a query with a slash for each of the system's
// separators: core reads a path by the slash alone.
func slashed(paths []string) []string {
	out := slices.Clone(paths)
	for i := range out {
		out[i] = filepath.ToSlash(out[i])
	}
	return out
}

// notAnswered ends the run on a query that has no answer: one typed wrong, one
// that is refused, or a folder whose rules cannot be read.
func notAnswered(s kit.Session, err error, pinned bool) int {
	var usage *model.QueryUsage
	var refused *model.QueryRefused
	switch {
	case errors.As(err, &usage):
		return s.End(kit.Ending{Word: model.Usage, What: usage.Msg, Next: coreapi.QueryHelp})
	case errors.As(err, &refused):
		return s.End(kit.Ending{Word: model.Refused, What: refused.Msg, Next: coreapi.QueryHelp})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: coreapi.QueryNext(err, pinned, s.Line)})
	case errors.Is(err, coreapi.ErrOldForm):
		return s.End(kit.OldForm(err))
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error() + ". query reads a rulebook's tables", Next: "gragas init"})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the query could not be run: " + err.Error(), Steps: model.StepsOf(err)})
}

// lead is the answer above the closing word: the rows, and what they leave
// open. A short width drops the columns from the right.
func lead(a model.QueryAnswer) []model.Block {
	out := kit.TriedQuery(a.Unreleased, a.LockedRead)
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
	return append(out, besides(a)...)
}

// notes are all that is said beside an answer, a tried run's two lines first:
// a hook's text starts with them.
func notes(a model.QueryAnswer) []model.Block {
	return append(kit.TriedQuery(a.Unreleased, a.LockedRead), besides(a)...)
}

// besides are what is said beside the rows or the rules: what the settings file
// holds that no setting reads, and the rules that could not be decided.
func besides(a model.QueryAnswer) []model.Block {
	out := found(a)
	for _, n := range coreapi.QueryNotes(a) {
		out = append(out, model.Note{Text: n})
	}
	return out
}

// found are the lines of what the project's settings file holds that no
// setting reads.
func found(a model.QueryAnswer) []model.Block {
	var out []model.Block
	for _, f := range a.Findings {
		out = append(out, model.Note{Text: fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Msg)})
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

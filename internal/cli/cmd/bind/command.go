// Package bind is the bind command: it records the tool entry that holds a
// rule, a plan shown first and written only with --apply. It lives in a package
// of its own below internal/cli/cmd; the root joins it from the generated
// join_gen.go.
package bind

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the command table, after rule.
const Order = 31

// Row is the one declaration of bind (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "bind", Order: Order, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built, Spec: true,
		Summary: "Bind a rule to the tool entry that holds it",
		Examples: [2]kit.Example{
			{Line: "gragas bind <id> <tool> <entry> ...", Does: "plan the binding"},
			{Line: "gragas bind <id> <tool> <entry> ... --apply", Does: "write it"},
		},
		Writes:   []string{"<layer>/<part>/rules/<concern>.jsonl", "pairs/<rule-id>/<n>/", "history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var target, severity, runPoint, pairPath, bad, good, value, noTool string
	var options []string
	var rung, pair int
	c := &cobra.Command{
		Use:   "bind <id> <tool> <entry>",
		Short: "Bind a rule to the tool entry that holds it",
		Long: `Record the tool entry that holds a rule. The tool's plugin,
added with gragas plugin add and approved with gragas plugin
approve, writes a preset of this one binding, and the entry is
looked for in what the plugin reads back from it. An unknown rule,
an entry not found there or read there as off, an entry the rule is
bound to already and a rule with no example pair are refused.

--value is the value the entry is given, as JSON or as text. A tool
that keeps each rule in a file of its own takes the rule's body there.

--no-tool says, on a review binding (--rung 6), why no tool can judge
the rule. status counts such rules apart from those that only have
no check yet. It is refused at any other rung, and on a
rule with a tool's check that is not off.

A rule with no pair takes one from --bad and --good, two files or
two folders, which bind copies below pairs/ and names on the
rule's line in the same plan.

  gragas bind <rule-id> <tool> <entry> --rung 1 --run-point commit
  gragas bind <rule-id> <tool> <entry> --rung 1 --run-point commit --apply`,
		Args:        cobra.ExactArgs(3),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if !c.Flags().Changed("rung") || runPoint == "" {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "bind needs --rung and --run-point", Next: "gragas bind --help"}))
		}
		if (bad == "") != (good == "") || (bad != "" && pair != 0) {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "--bad and --good come together, and without --pair", Next: "gragas bind --help"}))
		}
		bound := model.Binding{Tool: args[1], Key: args[2], Target: model.TargetType(target), Severity: model.Severity(severity), Rung: model.Rung(rung), RunPoint: model.RunPoint(runPoint), Pair: pair, PairPath: filepath.ToSlash(pairPath), NoTool: noTool}
		var err error
		if bound.Options, err = optionsOf(options); err != nil {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: err.Error(), Next: "gragas bind --help"}))
		}
		if c.Flags().Changed("value") {
			if bound.Value, err = valueOfWord(value); err != nil {
				return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "--value: " + err.Error(), Next: "gragas bind --help"}))
			}
		}
		return s.Exit(s.Bind(cmd.Context(), cmd, model.BindStoredRule{ID: model.RuleID(args[0]), Binding: bound, Bad: filepath.ToSlash(bad), Good: filepath.ToSlash(good)}))
	}
	c.Flags().StringVar(&target, "target", "source", "What the entry is about")
	c.Flags().StringVar(&severity, "severity", "error", "How loudly the tool reports it")
	c.Flags().IntVar(&rung, "rung", 0, "How the entry holds the rule")
	c.Flags().StringVar(&runPoint, "run-point", "", kit.RunPointUsage())
	c.Flags().StringArrayVar(&options, "option", nil, "An option of the entry as name=value; repeat it for each")
	c.Flags().StringVar(&value, "value", "", "The value of the entry, as JSON or text")
	c.Flags().StringVar(&noTool, "no-tool", "", "Why no tool can judge the rule, at --rung 6 alone")
	c.Flags().IntVar(&pair, "pair", 0, "The number of the pair that proves the binding")
	c.Flags().StringVar(&pairPath, "pair-path", "", "The path the pair stands at where it is run")
	c.Flags().StringVar(&bad, "bad", "", "A file or folder the entry reports, for a rule with no pair")
	c.Flags().StringVar(&good, "good", "", "The same code made right, for a rule with no pair")
	c.Flags().Bool("apply", false, "Write the files")
	return c
}

// optionsOf is the options of the --option words: each name=value, the value
// read as JSON where it is JSON (a number, a list) and as text where it is not.
// JSON that names a key twice, or holds a number past what is held exactly, is
// refused.
func optionsOf(words []string) (map[string]any, error) {
	if len(words) == 0 {
		return nil, nil
	}
	out := map[string]any{}
	for _, w := range words {
		name, text, found := strings.Cut(w, "=")
		if !found || name == "" {
			return nil, errors.New("an --option is not name=value, so it is not shown")
		}
		if _, twice := out[name]; twice {
			return nil, fmt.Errorf("--option %s is given twice", name)
		}
		value, err := wordValue(text)
		if err != nil {
			return nil, fmt.Errorf("--option %s: %w", name, err)
		}
		out[name] = value
	}
	return out, nil
}

// valueOfWord is the value of the --value word, read as an option's is; null
// is no value.
func valueOfWord(text string) (any, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("an empty word is no value")
	}
	value, err := wordValue(text)
	if err == nil && value == nil {
		err = errors.New("null is no value")
	}
	return value, err
}

// wordValue is text read as JSON where it is JSON and as text where it is not.
// JSON that cannot be held as written is refused, not kept as text.
func wordValue(text string) (any, error) {
	value, err := coreapi.ValueOf(text)
	if err == nil {
		return value, nil
	}
	if json.Valid([]byte(text)) {
		return nil, fmt.Errorf("the word is JSON: %w", err)
	}
	return text, nil
}

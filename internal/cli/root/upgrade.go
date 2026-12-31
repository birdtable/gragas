package root

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Upgrade moves the project around the working folder from the release its
// lock holds to a newer one, through the one form every plan ends in: the
// installed build's, the one --to gives, a moved pin's or the newest its
// source lists. Both are fetched into the releases cache, for the plan too.
// The words live in internal/cli/cmd/upgrade.
func (k kitSession) Upgrade(ctx context.Context, cmd kit.Cmd) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the upgrade command was run with %T, not a cobra command", cmd)
	}
	given := map[string]string{}
	for _, f := range []struct{ name, is string }{
		{"rulebook", "it names the rulebook of the pin that moves"},
		{"to", "it names the release to upgrade to"},
		{"content-hash", "it gives the hash the release's tree must have"},
		{"unread", "it names the rulebook taken out whose release cannot be read"},
		{"gragas-checksums", namesChecksums},
	} {
		v, err := c.Flags().GetString(f.name)
		if err != nil {
			return s.die("the upgrade command has no --%s: %v", f.name, err)
		}
		if c.Flags().Changed(f.name) && v == "" {
			return s.end(ending{word: model.Usage, what: "--" + f.name + " is empty: " + f.is, next: helpLine(c)})
		}
		given[f.name] = v
	}
	publishers, err := c.Flags().GetStringArray("publisher")
	if err != nil {
		return s.die("the upgrade command has no --publisher: %v", err)
	}
	// a typed address is a fault of the line; a file not read is not ready
	if why := coreapi.AddressTyped([]string{"--gragas-checksums", given["gragas-checksums"]}); why != "" {
		return s.end(ending{word: model.Usage, what: why, next: helpLine(c)})
	}
	checksums, err := s.checksumsFile(given["gragas-checksums"])
	if err != nil {
		return s.end(ending{word: model.NotReady, what: err.Error(), next: helpLine(c)})
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	book, err := k.HoldsRulebook(ctx)
	if err != nil {
		return s.uncheckedFolder(err)
	}
	base, at, typed, code, ok := s.subject(ctx, c, c.Flags().Args(), here)
	if !ok {
		return code
	}
	if base {
		return k.upgradeBase(ctx, c, coreapi.BaseUpgradeAsk{Root: at, Version: given["to"], ContentHash: given["content-hash"], Typed: typed})
	}
	pask := k.projectAsk(string(here))
	pask.Releases, pask.Fresh = s.releases(true, ""), freshGiven(c)
	if pask.Books, err = s.bookAnswers(c); err != nil {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	s.applied = applyGiven(c)
	if !book {
		if err := s.askCompiler(); err != nil {
			return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
		}
	}
	return s.ruleChange(ctx, c, c.Flags().Args(), func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "upgrade")
		if err != nil {
			return nil, nil, err
		}
		held := func(version, fingerprint string) (string, error) {
			skip, fill := heldFlags(version, fingerprint)
			_, line, err := s.planLines(commandArgv(c, strings.Join(append([]string{"gragas upgrade"}, c.Flags().Args()...), " "), skip, fill))
			s.heldLine = line
			return line, err
		}
		return coreapi.Upgrade(ctx, w, ask, coreapi.UpgradeAsk{Start: string(here), PinFile: pinPath, InRulebook: book, Rulebook: given["rulebook"], Version: given["to"], ContentHash: given["content-hash"], Unread: given["unread"], Checksums: checksums, Build: s.build.Version, Publishers: publishers, Project: pask, Line: s.line, HeldLine: held})
	})
}

// heldFlags parts the release a held line names into the flags the line leaves
// out, those with no value, and the flags it fills.
func heldFlags(version, fingerprint string) (skip []string, fill map[string][]string) {
	fill = map[string][]string{}
	for flag, value := range map[string]string{"to": version, "content-hash": fingerprint} {
		if value == "" {
			skip = append(skip, flag)
		} else {
			fill[flag] = []string{value}
		}
	}
	return skip, fill
}

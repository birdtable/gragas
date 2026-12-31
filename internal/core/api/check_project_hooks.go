package coreapi

import (
	"context"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// hooksHere is the capability a History answers this clone's hooks folder by.
type hooksHere interface {
	HooksHere(ctx context.Context, root model.Root, names []string) (model.HooksHere, error)
}

const hooksUnasked = "whether git starts the project's hooks in this clone was not checked: git could not say which folder it takes hooks from"

// hooksLook is what this clone's hooks are asked about from.
type hooksLook struct {
	l       project.Loaded
	ask     ProjectAsk
	repo    fs.FS
	tracked func() audit.TrackedFiles
	date    string
	rules   []model.Rule
}

// addTo is out with a finding for each hook of the project's that git does not
// start in this clone, under the rule the tier table gives for a hook's mode,
// and a row for each hook it cannot say that of. It is not asked on CI, nor
// where the pin does not follow that rule's part. Nothing here shows a path
// that is not in the project's tree: an error of git's can name one, so none is
// quoted.
func (look hooksLook) addTo(ctx context.Context, out model.ProjectCheck) model.ProjectCheck {
	l, ask, repo, tracked, date, rules := look.l, look.ask, look.repo, look.tracked, look.date, look.rules
	rule := ask.Tiers.table.Rules.HookMode
	part, _, _ := strings.Cut(rule, ".")
	if ask.CI || ask.NeedInstall || ask.OpenHistory == nil || !slices.Contains(l.Pin.Parts(), part) || !tracked().Known {
		return out
	}
	read := func(file string) ([]byte, error) { return fs.ReadFile(repo, file) }
	own, unread := audit.OwnHooks(ask.Tiers.table.Wired, tracked(), read, func(hook string) (string, string) {
		return project.LefthookHolding(read, tracked().Paths, hook)
	})
	notRun, unjudged, noAccount := []audit.HookNotRun(nil), unread, false
	if len(own) > 0 {
		asked, err := openHooks(ask)
		var here model.HooksHere
		if err == nil {
			if asked == nil {
				return out
			}
			here, err = asked.HooksHere(ctx, l.Root, hookNames(own))
		}
		if err != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: hooksUnasked})
			return out
		}
		var more []audit.HookUnjudged
		notRun, more = audit.JudgeHooks(own, here)
		unjudged, noAccount = append(unjudged, more...), here.NoAccount
	}
	exempt := underFormer(liveRowsAt(repo, date), rules)
	// the machine's settings are never read, so a finding says which it rests on
	by := "the clone's and the account's git settings"
	if noAccount {
		by = "the clone's git settings alone, since there is no home folder"
	}
	for _, n := range notRun {
		missing := "git does not start " + n.Hook + " in this clone, by " + by + ": it takes hooks from another folder, which holds no file of that name"
		if until, ok := exempt(rule, n.File); ok {
			out.Exempt = append(out.Exempt, ConfigExempt{ConfigFinding(audit.Finding{Rule: rule, Tool: "hooks", Key: n.Hook, File: n.File, Missing: missing}), until}.String())
			continue
		}
		out.Findings = append(out.Findings, ruleFinding(rule, gateFinding(model.GateHooksNotRun, n.File, n.File, 0, rule+": "+missing, n.Mend)))
	}
	for _, u := range unjudged {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether git starts the project's " + u.Hook + " in this clone was not checked: " + u.Why})
	}
	return out
}

// openHooks is the history that answers the hooks folder, nil for one that
// cannot: it is a capability.
func openHooks(ask ProjectAsk) (hooksHere, error) {
	h, err := ask.OpenHistory()
	if err != nil {
		return nil, err
	}
	if asked, capable := h.(hooksHere); capable {
		return asked, nil
	}
	return nil, nil
}

func hookNames(own []audit.OwnHook) []string {
	names := make([]string, len(own))
	for i, o := range own {
		names[i] = o.Name
	}
	return names
}

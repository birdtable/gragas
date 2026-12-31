// Written by gragas-dev gen commands from internal/cli/cmd, which task gen runs; edit no line of it.

package root

import (
	archivecmd "github.com/birdtable/gragas/internal/cli/cmd/archive"
	baselinecmd "github.com/birdtable/gragas/internal/cli/cmd/baseline"
	bindcmd "github.com/birdtable/gragas/internal/cli/cmd/bind"
	cachecmd "github.com/birdtable/gragas/internal/cli/cmd/cache"
	checkcmd "github.com/birdtable/gragas/internal/cli/cmd/check"
	contractcmd "github.com/birdtable/gragas/internal/cli/cmd/contract"
	coveragecmd "github.com/birdtable/gragas/internal/cli/cmd/coverage"
	decisioncmd "github.com/birdtable/gragas/internal/cli/cmd/decision"
	docscmd "github.com/birdtable/gragas/internal/cli/cmd/docs"
	explaincmd "github.com/birdtable/gragas/internal/cli/cmd/explain"
	explorercmd "github.com/birdtable/gragas/internal/cli/cmd/explorer"
	fetchcmd "github.com/birdtable/gragas/internal/cli/cmd/fetch"
	handbookcmd "github.com/birdtable/gragas/internal/cli/cmd/handbook"
	helpcmd "github.com/birdtable/gragas/internal/cli/cmd/help"
	initcmd "github.com/birdtable/gragas/internal/cli/cmd/init"
	journalcmd "github.com/birdtable/gragas/internal/cli/cmd/journal"
	leavecmd "github.com/birdtable/gragas/internal/cli/cmd/leave"
	plancmd "github.com/birdtable/gragas/internal/cli/cmd/plan"
	plugincmd "github.com/birdtable/gragas/internal/cli/cmd/plugin"
	presetcmd "github.com/birdtable/gragas/internal/cli/cmd/preset"
	provecmd "github.com/birdtable/gragas/internal/cli/cmd/prove"
	querycmd "github.com/birdtable/gragas/internal/cli/cmd/query"
	raisecmd "github.com/birdtable/gragas/internal/cli/cmd/raise"
	releasecmd "github.com/birdtable/gragas/internal/cli/cmd/release"
	rulecmd "github.com/birdtable/gragas/internal/cli/cmd/rule"
	schemacmd "github.com/birdtable/gragas/internal/cli/cmd/schema"
	sourcecmd "github.com/birdtable/gragas/internal/cli/cmd/source"
	statuscmd "github.com/birdtable/gragas/internal/cli/cmd/status"
	switchcmd "github.com/birdtable/gragas/internal/cli/cmd/switch"
	tagscmd "github.com/birdtable/gragas/internal/cli/cmd/tags"
	toolscmd "github.com/birdtable/gragas/internal/cli/cmd/tools"
	upgradecmd "github.com/birdtable/gragas/internal/cli/cmd/upgrade"
	validatecmd "github.com/birdtable/gragas/internal/cli/cmd/validate"
	verifycmd "github.com/birdtable/gragas/internal/cli/cmd/verify"
	versioncmd "github.com/birdtable/gragas/internal/cli/cmd/version"
	waivecmd "github.com/birdtable/gragas/internal/cli/cmd/waive"
	withdrawcmd "github.com/birdtable/gragas/internal/cli/cmd/withdraw"
)

// built are the command packages below internal/cli/cmd, by name: the row each
// declares and the cobra command it makes.
func built() []builtCommand {
	return []builtCommand{
		{Row: archivecmd.Row(), New: archivecmd.New},
		{Row: baselinecmd.Row(), New: baselinecmd.New},
		{Row: bindcmd.Row(), New: bindcmd.New},
		{Row: cachecmd.Row(), New: cachecmd.New},
		{Row: checkcmd.Row(), New: checkcmd.New},
		{Row: contractcmd.Row(), New: contractcmd.New},
		{Row: coveragecmd.Row(), New: coveragecmd.New},
		{Row: decisioncmd.Row(), New: decisioncmd.New},
		{Row: docscmd.Row(), New: docscmd.New},
		{Row: explaincmd.Row(), New: explaincmd.New},
		{Row: explorercmd.Row(), New: explorercmd.New},
		{Row: fetchcmd.Row(), New: fetchcmd.New},
		{Row: handbookcmd.Row(), New: handbookcmd.New},
		{Row: helpcmd.Row(), New: helpcmd.New},
		{Row: initcmd.Row(), New: initcmd.New},
		{Row: journalcmd.Row(), New: journalcmd.New},
		{Row: leavecmd.Row(), New: leavecmd.New},
		{Row: plancmd.Row(), New: plancmd.New},
		{Row: plugincmd.Row(), New: plugincmd.New},
		{Row: presetcmd.Row(), New: presetcmd.New},
		{Row: provecmd.Row(), New: provecmd.New},
		{Row: querycmd.Row(), New: querycmd.New},
		{Row: raisecmd.Row(), New: raisecmd.New},
		{Row: releasecmd.Row(), New: releasecmd.New},
		{Row: rulecmd.Row(), New: rulecmd.New},
		{Row: schemacmd.Row(), New: schemacmd.New},
		{Row: sourcecmd.Row(), New: sourcecmd.New},
		{Row: statuscmd.Row(), New: statuscmd.New},
		{Row: switchcmd.Row(), New: switchcmd.New},
		{Row: tagscmd.Row(), New: tagscmd.New},
		{Row: toolscmd.Row(), New: toolscmd.New},
		{Row: upgradecmd.Row(), New: upgradecmd.New},
		{Row: validatecmd.Row(), New: validatecmd.New},
		{Row: verifycmd.Row(), New: verifycmd.New},
		{Row: versioncmd.Row(), New: versioncmd.New},
		{Row: waivecmd.Row(), New: waivecmd.New},
		{Row: withdrawcmd.Row(), New: withdrawcmd.New},
	}
}

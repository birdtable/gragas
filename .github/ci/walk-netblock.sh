#!/usr/bin/env bash
# A trial, read by a person and never merged: a project from an empty folder, checked and committed without the
# setting "sandbox": "netblock", then with it, written the way init's own line says where it says one, then with
# "none". The control does the first two with main's gragas and judges nothing. The projects are
# set up by the functions of birdtable/rulebook's .github/ci, at the commit the workflow names. It approves plugins, so
# it runs on a GitHub-hosted runner alone. It may end red: the red lines are what it is for.
#
# usage, from the rulebook checkout's root: bash walk-netblock.sh <control|setup|plain|said|with|back> <web|cli|goparts>
# The variables and functions of the sourced files, and the phases called by name, are more than the shell check sees.
# shellcheck disable=SC1091,SC2034,SC2154,SC2329
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard walk-netblock.sh
. .github/ci/gragas-project.sh

phase=${1:?the phase}
project=${2:?web, cli or goparts}
work=${RUNNER_TEMP:?}/walk-netblock
# the control, main's gragas, has every file of its own
[ "$phase" != control ] || work=$work-control
root=$PWD
p=$work/project
home=$work/home-project
settings=$home/.config/gragas/settings.json

# The functions' machine() turns the block on as it writes the tools file. Here the workflow writes the setting, and
# the control writes its own, so the tools file is written once and no settings file with it.
eval "helpers_$(declare -f machine)"
machine() {
	[ ! -f "$1/.config/gragas/tools.json" ] || return 0
	helpers_machine "$1"
	rm "$1/.config/gragas/settings.json"
}

red=0
fail() {
	echo "::error::$*"
	red=1
}

# run_check <name>: check's screen and its document, each printed. Sets code.
run_check() {
	code=0
	gg "$p" check >"$work/$1.txt" 2>&1 || code=$?
	cat "$work/$1.txt"
	echo "gragas check ended $code"
	gg "$p" check --json >"$work/$1.json" 2>"$work/$1.err" || true
	cat "$work/$1.json" "$work/$1.err"
	gg "$p" tools --json >"$work/$1.tools.json" 2>"$work/$1.tools.err" || true
	cat "$work/$1.tools.json" "$work/$1.tools.err"
}

# not_run <document>: the tools check says it did not run, on one line.
not_run() {
	jq -r '[.not_checked[] | select(.tool != null and .left == null) | .tool] | unique | join(" ")' "$1"
}

# ran <run> <tool>: whether the tool ran in that run. check names no tool it ran, so: check does not say that it did
# not, and gragas tools read its config or check's own line of the versions it found holds it.
ran() {
	[ -z "$(named "$work/$1.json" "$2")" ] || return 1
	! jq -e --arg t "$2" 'any(.tools[]; .tool == $t and (.unknown // "") == "")' "$work/$1.tools.json" >/dev/null ||
		return 0
	jq -r '.not_checked[].msg | select(startswith("tool versions:") and contains(": found "))' "$work/$1.json" |
		sed 's/.*: found //' | tr ',' '\n' | awk '{print $1}' | grep -q -x -F "$2"
}

# held_as_main <plain|back>: web with no block is not ready over eslint and tsc alone, the commit is held, and the
# screen of that commit names both, the settings file and no platform that cannot.
held_as_main() {
	local tools screen
	[ "$code" = 4 ] || fail "$1: web's check ends $code, not 4"
	tools=$(not_run "$work/$1.json")
	[ "$tools" = "eslint tsc" ] || fail "$1: check names '$tools' as not run, not eslint and tsc alone"
	[ "$committed" != 0 ] || fail "$1: the commit goes through"
	screen=$(tr -s '[:space:]' ' ' <"$work/commit.out")
	local word
	for word in eslint tsc "$settings"; do
		grep -q -F -- "$word" <<<"$screen" || fail "$1: the held commit's screen does not name $word"
	done
	! grep -q -F 'cannot serve' <<<"$screen" || fail "$1: the held commit's screen says 'cannot serve'"
}

# commit <word>: one more line in the project, committed through a pre-commit hook that runs check. Sets committed.
commit_through_hook() {
	printf '# %s\n' "$1" >>"$p/.gitignore"
	committed=0
	in_project "$p" "$home" git -c user.name=walk -c user.email=walk@example.invalid commit -a -m "walk: $1" \
		>"$work/commit.out" 2>&1 || committed=$?
	cat "$work/commit.out"
	echo "git commit ended $committed"
}

# named <document> <tool>: why check says the tool was not run, "" where it says nothing of it.
named() {
	jq -r --arg t "$2" '[.not_checked[] | select(.tool == $t and .left == null) | .msg] | join(" / ")' "$1"
}

setup() {
	mkdir "$work"
	build_gragas "${GRAGAS_SHA:?the full sha of gragas}"
	rulebook_source
	source=$work/build/source
	# a build from a sha has no version stamp, and calls itself older than the release asks for.
	engine=v$(jq -er .min_engine "$work/rulebook/rulebook.json")
	stamped "$work/stamped/gragas" ""
	gragas=$work/stamped/gragas
	fetch_tools
	case $project in
	web)
		set_up "$p" react all
		name_places "$p"
		;;
	cli) set_up "$p" go all ;;
	goparts)
		set_up "$p" gates all
		# a project of the part gates names its check folders, or check ends not ready over that alone
		echo '{"check_folders":["scripts"],"checks":[],"format":1}' >"$p/.gragas/checks.json"
		mkdir -p "$p/scripts"
		echo 'go build ./...' >"$p/scripts/build.sh"
		# a script nothing calls is a finding of its own: the CI workflow set_up wrote calls it
		echo '      - run: bash scripts/build.sh' >>"$p/.github/workflows/ci.yml"
		;;
	*)
		echo "no such project: $project"
		exit 1
		;;
	esac
	committed "$p" set-up
	git -C "$p" branch -f base
	printf '#!/bin/sh\nexec env GRAGAS_BASE_REF=base "%s" check\n' "$gragas" >"$p/.git/hooks/pre-commit"
	chmod +x "$p/.git/hooks/pre-commit"
	declare -p gragas source from version hash pins lint_version PATH GOBIN >"$work/state"
}

plain() {
	[ ! -e "$settings" ] || fail "a settings file is there before this walk wrote one"
	run_check plain
	commit_through_hook plain
	if [ "$project" = web ]; then
		held_as_main plain
		return
	fi
	[ "$code" = 0 ] || fail "without the setting, the first check ends $code, not 0"
	[ "$committed" = 0 ] || fail "without the setting, the first commit does not go through"
}

# said: init's line, and the file it names, which the next step of the workflow writes. init says it only where a
# tool runs behind the block alone, as web's do: with none in cli and goparts, the file is the same settings file.
said() {
	local joined file
	cat "$work/init.screen"
	joined=$(tr -s '[:space:]' ' ' <"$work/init.screen")
	if [ "$project" != web ] && ! grep -q -F 'write "sandbox": "netblock" in' <<<"$joined"; then
		echo "init says no line of the setting: no tool of $project runs behind the block alone"
		echo "file=$settings" >>"${GITHUB_OUTPUT:?}"
		return
	fi
	grep -q -F "one that can't work there is not run, and gragas check then ends not ready" <<<"$joined" ||
		fail "init's screen does not hold the sentence on a tool that is not run"
	file=$(sed -n -E 's/.*write "sandbox": "netblock" in ([^ ]+), a JSON object that also holds "version": 1\..*/\1/p' <<<"$joined")
	[ "$file" = "$settings" ] || fail "init names the file '$file', not $settings"
	[ "$red" != 0 ] || echo "file=$file" >>"${GITHUB_OUTPUT:?}"
}

with() {
	local tool why had=0
	grep -q netblock "$settings" || fail "the setting is not written"
	run_check with
	case $code in
	0 | 4) ;;
	*) fail "with the setting, check ends $code: neither 0 nor not ready" ;;
	esac
	# a tool that ran without the setting runs with it, or is named with its reason and none or no way
	for tool in $(jq -r '.tools[].tool' "$work/plain.tools.json" | sort -u); do
		ran plain "$tool" || continue
		had=1
		why=$(named "$work/with.json" "$tool")
		if ran with "$tool"; then
			echo "TOOL $tool: ran"
		elif grep -q -E 'sandbox set to none|has no way' <<<"$why"; then
			echo "TOOL $tool: not run: $why"
		else
			fail "$tool ran without the setting, and with it neither ran nor is named with none or no way: ${why:-not named}"
		fi
	done
	[ "$had" = 1 ] || fail "no tool ran without the setting, so none can be accounted for"
	if [ "$project" = web ]; then
		for tool in eslint tsc; do
			if ran with "$tool"; then
				echo "TOOL $tool: ran"
			else
				fail "$tool does not run with the setting: $(named "$work/with.json" "$tool")"
			fi
		done
	fi
	commit_through_hook with
	if [ "$code" = 0 ] && [ "$committed" != 0 ]; then
		fail "check ends 0 with the setting, and the commit does not go through"
	fi
}

back() {
	grep -q '"none"' "$settings" || fail "the setting is not set to none"
	run_check back
	commit_through_hook back
	if [ "$project" = web ]; then
		held_as_main back
		return
	fi
	# none is no way out for a config that counts as code, as go's does: then the screen says so
	if [ "$code" != 0 ] && ! tr -s '[:space:]' ' ' <"$work/back.txt" | grep -q -F 'has no way'; then
		fail "with none, check ends $code and does not say that there is no way"
	fi
}

if [ "$phase" = setup ] || [ "$phase" = control ]; then
	# not through the || below, which would turn errexit off inside it
	setup
	if [ "$phase" = control ]; then
		run_check plain
		echo "CONTROL: gragas ${GRAGAS_SHA}, without the setting: the first check ends $code"
		mkdir -p "$(dirname "$settings")"
		printf '{"version": 1, "sandbox": "netblock"}\n' >"$settings"
		run_check with
		echo "CONTROL: gragas ${GRAGAS_SHA}, with the setting: the check ends $code"
	fi
	exit
fi
# shellcheck disable=SC1091 # written by setup on this runner
. "$work/state"
case $phase in
plain | said | with | back) "$phase" ;;
*)
	echo "no such phase: $phase"
	exit 1
	;;
esac
exit "$red"

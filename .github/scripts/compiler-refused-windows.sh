#!/usr/bin/env bash
# Holds that a plugin still runs where Windows blocks dynamic code: the host then uses the interpreter and says
# so, for that cause. The row is one test of internal/host/plugin, built as a binary of its own name and run
# alone, first as the runner is and then with BlockDynamicCode set for that name. The line that reaches the
# screen is not shown here: compiler-refused.sh shows it on Linux. internal/cli/root's row, that a project's
# check asks for the compiler, runs here too. long-runs.yml runs it.
set -euo pipefail

red() {
  echo "compiler-refused-windows: $*" >&2
  exit 1
}

# It changes a system setting, so it runs on a runner that is thrown away.
[ "${GITHUB_ACTIONS:-}" = true ] && [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ] ||
  red "it changes a system setting: GitHub's hosted runners alone"
[ "$RUNNER_OS" = Windows ] || red "it is Windows' guard, not $RUNNER_OS's"

work="$(cygpath -u "$RUNNER_TEMP")/compiler-refused"
mkdir -p "$work"
go test ./internal/cli/root -run '^TestAProjectsCheckAloneAsksForTheCompiler$' -v -count=1 2>&1 | tee "$work/wish.out"
grep -q -- '^--- PASS: TestAProjectsCheckAloneAsksForTheCompiler' "$work/wish.out" || red "the row that a project's check asks for the compiler did not run"

name=blockedcode.test.exe
go test -c -o "$work/$name" ./internal/host/plugin
cd internal/host/plugin
row=(-test.run '^TestAHostUnderBlockedDynamicCode$' -test.v -test.count=1)

# The run without the guard goes first: the guard is a setting of the program's name, and stays.
"$work/$name" "${row[@]}" 2>&1 | tee "$work/free.out"
grep -q -- '^--- PASS: TestAHostUnderBlockedDynamicCode' "$work/free.out" || red "the row did not run without the guard"

# BlockDynamicCode blocks; AuditDynamicCode only records (Set-ProcessMitigation's two words).
pwsh -NoProfile -NonInteractive -Command "
  \$ErrorActionPreference = 'Stop'
  Set-ProcessMitigation -Name $name -Enable BlockDynamicCode
  \$set = Get-ProcessMitigation -Name $name
  \$set.DynamicCode | Format-List | Out-String | Write-Host
  if (\"\$(\$set.DynamicCode.BlockDynamicCode)\" -ne 'ON') { exit 1 }
  \$audit = @(\$set.DynamicCode.PSObject.Properties | Where-Object Name -like '*Audit*')
  if (\$audit.Count -eq 0 -or @(\$audit | Where-Object { \"\$(\$_.Value)\" -eq 'ON' }).Count -ne 0) { exit 1 }
" || red "the guard does not read back as enforced for $name: BlockDynamicCode ON, and an audit setting that is there and not ON"

# The system's own words for ERROR_DYNAMIC_CODE_BLOCKED (winerror.h's 1655), with no line end: the row wants
# them in the host's cause. With none the row would read as not blocked.
words=$(pwsh -NoProfile -NonInteractive -Command "[System.ComponentModel.Win32Exception]::new(1655).Message" | tr -d '\r\n')
[ -n "$words" ] || red "the system gave no words for error 1655"

"$work/$name" "${row[@]}" "-code-blocked=$words" 2>&1 | tee "$work/guarded.out"
ran=$(grep -c 'blocked-code row: the compiler was refused' "$work/guarded.out" || true)
[ "$ran" = 1 ] || red "the guarded row's line is in its log $ran times, not once"

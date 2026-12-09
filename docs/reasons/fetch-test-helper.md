---
type: reason
status: current
as-of: 2026-12-09
---

# Test files serve and fetch through one helper

The fetch row in `gate/shared.yaml` allows `internal/repo/nettest` beside its owner to import net/http and httptest, and the row's reprieve for test files is gone.

A test that stands up a server on the loopback, a fake registry or a git smart-HTTP backend, names net/http's handler types and statuses and starts an httptest server. `nettest` names those values as aliases and holds the one `Serve` and the one `NewUnstartedServer` the tests start, so a test file imports no net/http package. The package is test support, in the gate-tests layer, imported from test files only, and it fetches nothing: a download in a product still goes through the fetch's owner.

## Rules it serves

arch.shared.8

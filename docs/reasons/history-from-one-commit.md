---
id: history-from-one-commit
type: reason
status: current
as-of: 2026-12-30
ruled-by: the maintainers
---

# The public history starts at one commit

gragas was developed in private and went public from one root commit, `693ae0808`, dated 2026-11-27, which holds the tree with its `LICENSE` and `NOTICE`. The commits made before it are not published. Earlier choices are recorded in the tree, in these records, and not left to a commit message.

What this costs: `git log`, `git blame` and `git bisect` reach no further back than that commit, and it says of no line when or why it was written.

## What was weighed instead

- Publishing the private history as it was. A public repository publishes every word of every commit: names, addresses and notes written for private reading. Once fetched they cannot be taken back, and cleaning the history after that would cost a rewrite, a forced push of everything and a request to GitHub's support.
- Rewriting the private history and publishing the result. Every commit and message would have to be read or searched, one miss would be permanent, and the rewritten commits would still match no commit that the earlier work, its reviews or its runs name.

## Rules it serves

arch.decisions.1, arch.decisions.4, docs.links.2

# @gragas/plugin-docs

The gragas explorer as one route of a React docs site: a Docusaurus-style site,
or any site whose router hands its route components a react-router 5 history.
The explorer's address lives in the page's hash, so
`/standards/explorer#/rules?part=go` is the rules list filtered to the `go`
part. A reload draws the same view, Back returns to the one before, and a link
to `#/rules/<id>` opens that rule.

The plugin depends on no docs platform. It reads a small router contract
(`DocsHistory`: the location, `push`, `replace`, `listen`) that the platform's
history already meets. React 19 is its one peer.

## On the site

In a Docusaurus site, the route is one page component:

```tsx
// src/pages/standards/explorer.tsx
import { useHistory } from "@docusaurus/router";
import { DocsExplorer } from "@gragas/plugin-docs";

export default function Explorer() {
  return <DocsExplorer src="/rulebook/" history={useHistory()} />;
}
```

A site that builds its own route table (react-router-config's shape) adds one
entry:

```ts
import { docsRoute } from "@gragas/plugin-docs";

routes.push(docsRoute({ src: "/rulebook/" })); // at /standards/explorer
```

`docsRoute({ src, path })` takes another path when the site wants one. The
journey in `test/` drives the plugin through this entry in a sample site.

## What a host copies

`gragas explorer --packaging element` writes the data the plugin reads:
`rows.json` and, under `rulebook/`, the rulebook's documents. Serve that folder
and name it, ending in a slash, in `src`; the plugin does not use the script
beside them. A `src` that points at a
release's `bundle.json` alone no longer draws the views (see `@gragas/element`).

## What it draws

Every view of the element is reachable by its address: `rules`, `rule`
(`/rules/<id>`), `relations` (`/relations/<kind>/<id>`), `rulebooks`, `tools`,
`coverage`, `standing`, `health`, `changelog`, `terms` and `attention`. `here`
is the standalone explorer's own, and the route refuses it.

The view takes the site's theme through the element's custom properties
(`--gr-text-ink`, `--gr-font-sans` and the rest; see `@gragas/element`).
A host that sets the ink (`--gr-text-ink`) sets the ground (`--gr-ground-page`)
with it.

Importing the plugin defines nothing and requests nothing. The element is
defined when the route first mounts.

## Accessibility

The site's chrome is the site's, and the explorer's content is the explorer's.
The site answers for its own navigation, landmarks and focus around the route.
The explorer answers for what it draws inside its shadow root.

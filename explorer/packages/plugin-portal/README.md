# @gragas/plugin-portal

The gragas explorer as one page of a React service portal: a Backstage-style
app, or any portal whose router gives a page react-router 6's `useLocation()`
and `useNavigate()`. The explorer's address lives in the portal's own URL below
the page's base, so `/standards/rules?part=go` is the rules list filtered to
the `go` part. A reload or a shared link opens the same view, and Back returns
to the one before.

The plugin depends on no portal framework. It reads the router's location
(`pathname` and `search`) and calls its `navigate`. React 19 is its one peer.

## In the portal

The page is one component, and the app mounts it on one route:

```tsx
// packages/app/src/components/StandardsPage.tsx
import { useLocation, useNavigate } from "react-router-dom";
import { PortalExplorer } from "@gragas/plugin-portal";

export function StandardsPage() {
  return (
    <PortalExplorer
      src="/rulebook/"
      base="/standards"
      location={useLocation()}
      navigate={useNavigate()}
    />
  );
}
```

```tsx
// packages/app/src/App.tsx, among the app's routes
<Route path="/standards/*" element={<StandardsPage />} />
```

The journeys in `test/` mount this same page in a sample portal.

## What a host copies

`gragas explorer --packaging element` writes the data the plugin reads:
`rows.json` and, under `rulebook/`, the rulebook's documents. Serve that folder
and name it, ending in a slash, in `src`; the plugin does not use the script
beside them. A `src` that points at a
release's `bundle.json` alone no longer draws the views (see `@gragas/element`).

## What it draws

Every view of the element is reachable below the base: `rules`, `rule`
(`/rules/<id>`), `relations` (`/relations/<kind>/<id>`), `rulebooks`, `tools`,
`coverage`, `standing`, `health`, `changelog`, `terms` and `attention`. `here`
is the standalone explorer's own, and the page refuses it.

The view takes the portal's theme through the element's custom properties
(`--gr-text-ink`, `--gr-font-sans` and the rest; see `@gragas/element`).
A host that sets the ink (`--gr-text-ink`) sets the ground (`--gr-ground-page`)
with it.

Importing the plugin defines nothing and requests nothing. The element is
defined when the page first mounts.

## Accessibility

The portal's chrome is the portal's, and the explorer's content is the
explorer's. The portal answers for its own navigation, landmarks and focus
around the page. The explorer answers for what it draws inside its shadow root.

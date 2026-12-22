# @gragas/element

`<gragas-explorer>`: the gragas explorer as a web component, for a host page
that wants one view of a rulebook inline, beside its own content.

```ts
import { define } from "@gragas/element";

define(); // registers <gragas-explorer>; importing the module registers nothing
```

```html
<gragas-explorer
  src="/rulebook/"
  view="coverage"
  part="go"
  full="https://docs.example/explorer"
></gragas-explorer>
```

`define(name?)` registers the element under `name` (default `gragas-explorer`)
and returns its class. A second call with a name already defined returns the
class it finds.

## What a host copies

`gragas explorer --packaging element` writes one folder: `gragas-element.js`,
the element as one script with React inside it, and beside it the data the
element reads, `rows.json` and, under `rulebook/`, the rulebook's documents. A plain page needs
nothing else: serve the folder, load the script, which defines
`<gragas-explorer>`, and set `src` to the folder's URL, ending `/`.

```html
<script type="module" src="/rulebook/gragas-element.js"></script>
<gragas-explorer src="/rulebook/"></gragas-explorer>
```

A host whose build imports this package copies the folder's data alone. A
release holds no `rows.json`, so a `src` that points at a release's
`bundle.json` alone no longer draws the views.

## Attributes

| attribute          | what it does                                                                                                                                                                                                                                                                          |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `src`              | The URL of the rulebook's folder, ending in a slash, or of its `bundle.json`. `rows.json` and the documents are read from that folder. If `src` is missing, the element shows an empty frame that names the file.                                                                     |
| `view`             | One of the eleven views: `rules`, `rule`, `relations`, `rulebooks`, `tools`, `coverage`, `standing`, `health`, `changelog`, `terms`, `attention`. Default `rules`. `here` is the standalone explorer's own and is refused, and so is any other name. A refusal shows the error state. |
| `part`             | A part's short (the slug its rules' ids start with, such as `go`). Views whose search takes a part are narrowed to it. On `coverage`, only that part's row shows.                                                                                                                     |
| `kind`, `standing` | Presets for the views whose search takes them.                                                                                                                                                                                                                                        |
| `rule`             | The rule id for `rule` and `relations`. Both need it.                                                                                                                                                                                                                                 |
| `location`         | A full place inside the explorer, such as `/rules/go.errors.1`. When set, it wins over `view` and the presets.                                                                                                                                                                        |
| `full`             | The URL of a full explorer. The wide views (`relations`, `rulebooks`, `coverage`, `changelog`) show an "open in full" link to it, at the same place.                                                                                                                                  |

## Navigation

A link inside the element does not change the page's URL. The element
dispatches `gragas-navigate`, a `CustomEvent` that bubbles, crosses the shadow
boundary and can be cancelled. Its `detail.location` is the new place.

- If the host does not cancel it, the element moves itself.
- If the host cancels it, the element stays where it is until the host sets
  `location`. This lets a host keep the place in its own router.

## Styles and theming

The element draws in an open shadow root with its own stylesheet. The host
page's styles do not reach inside, and the element's styles do not reach out.
Colours, sizes and fonts are the `--gr-*` tokens. The element follows the
system's colour scheme and paints its own ground (`--gr-ground-page`); a host
that wants it light on a dark system sets `data-theme="light"` on it. A host
themes the element by setting the tokens on the element; one that sets the ink
(`--gr-text-ink`) sets the ground with it:

```css
gragas-explorer {
  --gr-text-muted: #5b6470;
}
```

The filter sheet and a facet's list are drawn inside the element, so a host
ancestor with `transform`, `filter`, `contain` or its own stacking context
bounds them.

## Tested hosts

The element is tested on a plain host page (no framework, one hostile global
stylesheet) in Chromium and WebKit, through vitest's browser mode
(`test/element.test.tsx`). No other host page or framework has been tested.

## Accessibility

The explorer promises WCAG 2.2 AA for its standalone and iframe packagings
(S58). Inside the element, the views are the same components and keep the same
keyboard paths, control names, focus ring token, standing words and symbols,
and reduced-motion handling. The element makes no promise for its host page:
focus order, landmarks, headings and name references across the boundary
belong to the page that holds it. This is why the promise is stated only for
the hosts above.

## Inside a React host router

`Hosted` is the element drawn by React at the address a host router holds. The
docs and portal plugins are built on it. It defines the element when it mounts,
sets `location` from the router, and cancels each `gragas-navigate`, handing
the address to `onNavigate` so that the router writes its own URL.

```tsx
import { Hosted } from "@gragas/element";

<Hosted src="/rulebook/" location={address} onNavigate={go} />;
```

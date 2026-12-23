# @gragas/contract

The documents gragas writes with `--json`, as
TypeScript types and zod schemas. Both are generated from the JSON Schemas that
the engine's own Go types are generated from.

```ts
import { documents, parse } from "@gragas/contract";

const result = parse(documents.report, await response.json());
if (result.status === "ok") use(result.value);
```

`parse` never throws on a document. It returns `ok` with the value, `not-ready`
with the document's version and this package's, or `error` with the problems
found. `documents` holds the schemas of the report, changelog, SARIF, plan and
proposal. The package is an ES module, and importing it only defines
these.

## Versions

Every document names the version of the contract it was written in, as
`major.minor` in its `contract` field (a SARIF document from 2.6 in
`properties.contract`). `CONTRACT_VERSION` is the one this
package reads whole; it is not the package's own version.

- A minor only adds. A document of a newer minor is read, without the fields
  this package does not know.
- A document of any other major, newer or older, is `not-ready`.

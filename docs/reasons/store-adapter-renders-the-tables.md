---
id: store-adapter-renders-the-tables
type: reason
status: current
as-of: 2026-12-14
ruled-by: the maintainers
---

# The store adapter renders the tables and the views

In `gate/shared.yaml`, go-sql's `ddl.Render` leaves the table-references row, which the contract context owns, for a table-render row owned by `internal/host/store`. That row also bans `ddl.RenderViews`. The table-references row spares no file for `ddl.References`, test files included.

The store adapter is the one place a database is made. It is handed the published tables and the views of the contract, and it makes them in DuckDB by `ddl.Render` and `ddl.RenderViews`, so it holds no CREATE text of its own. The contract context declares the tables and never renders them, so the ban of both calls follows the code that makes them. Every other package is still refused both calls, and a hand-written CREATE stays refused by the arch test that guards it.

The store's tests check its refusal of a key that names no row against small tables of their own, which the contract context does not declare. They write that one check by hand, as they write their other check, and never call `ddl.References`: no exclusion is added for them, and the linter's exclusions do not grow. Every file outside the contract context is refused the call, and the store adapter runs the queries the contract context gives it.

## Rules it serves

arch.shared.8

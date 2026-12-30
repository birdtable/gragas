# Rules a review holds

Ask each question of a change: those under "Every change", and those under a heading whose patterns a changed file matches. A line "Asked only of files matching" narrows its rule to them.
`gragas query review-rules-for-files --file <path>` lists them for the files of a change, and `gragas query --file <path>` gives every rule of a file.

## For files tagged language:go: "**/*.go"

### go.errors.1

A tool checks this rule too: only the question is yours.
Ask: is it wrapped?
`gragas explain go.errors.1` shows its example pair.

### go.errors.3

Ask: does the error say what failed?
When: a change that returns an error

Good (pairs/go.errors.3/1/good.go):

```go
package good
```

Bad (pairs/go.errors.3/1/bad.go):

```go
package bad
```

### go.errors.4

Ask: is it named? ## go.errors.9 Ask: nothing

Good (pairs/go.errors.4/1/good.go):

````go
// ```
## go.errors.8
````

Bad (pairs/go.errors.4/1/bad.go):

```go
package bad
```

# Rules only a review holds

No tool holds these rules. Ask each question of a change.

## go.errors.3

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

## go.errors.4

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

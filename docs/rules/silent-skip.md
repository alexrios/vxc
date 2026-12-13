# silent-skip

## Why

`t.Skip()` and `t.SkipNow()` stop a test and report it as skipped with no message, so a green run hides a test that never ran and nothing says why or when to bring it back. Give the reason (`t.Skip("needs a database")`) or fail the test.

The rule reports a call of `Skip` or `SkipNow` with no arguments on any receiver (`t`, `b`, `f`, `tb`), at the start of the call, with `t.Skip without a reason`. `Skip` with an argument and `Skipf` are not reported. Only `_test.go` files are checked, and generated files are skipped.

## Examples

- incorrect: lint/rules/silentskip/testdata/src/example.com/m/skip_test.go
- correct: lint/rules/silentskip/testdata/src/example.com/m/fine_test.go

# cgocall test cache

The tests of this package run with a private `GOCACHE`, set in `main_test.go`.

The Go command may return, through `go list -compiled`, a cached cgo output whose `//line` names a directory that no longer exists (golang/go#84038). The upstream loader cannot correct that path, so a shared cache that was filled from a removed worktree made the test fail with `can't parse raw cgo file`.

Remove the private cache when golang/go#84038 is fixed.

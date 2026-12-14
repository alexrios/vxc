package linedirective

import "os"

func One() {
	_ = os.Chmod("/srv/m", 0o777)
}

func Two() {
	_ = os.Chmod("/srv/m", 0o777)
}

//line back.go:2:1
func Back() {
	_ = os.Chmod("/srv/m", 0o777) // #nosec G302
	_ = os.Chmod("/srv/m", 0o777)
}

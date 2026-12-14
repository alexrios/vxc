package linedirective

import "os"

//line generated.go:200:1
func Far() {
	_ = os.Chmod("/srv/f", 0o777)
	os.Remove("/srv/f")
}

package linedirective

import "os"

func Before() {
	_ = os.Chmod("/srv/l", 0o777)
}

//line other.go:100:5
func After() {
	_ = os.Chmod("/srv/l", 0o777)
	os.Remove("/srv/l")
}

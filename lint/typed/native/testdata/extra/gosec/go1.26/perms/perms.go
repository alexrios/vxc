package perms

import (
	"io/ioutil"
	"os"
)

func Modes() {
	_ = os.Mkdir("/srv/a", 0o777)
	_ = os.Mkdir("/srv/a", 0o755)
	_ = os.Mkdir("/srv/a", 0o700)
	_ = os.MkdirAll("/srv/a", os.ModePerm)
	_ = os.MkdirAll("/srv/a", 0750)
	_ = os.Chmod("/srv/b", 0o644)
	_ = os.Chmod("/srv/b", 0o600)
	_ = os.Chmod("/srv/b", 0o666)
	f, _ := os.OpenFile("/srv/b", os.O_CREATE, 0o640)
	_ = f
	_ = os.WriteFile("/srv/c", nil, 0o644)
	_ = os.WriteFile("/srv/c", nil, 0o600)
	_ = os.WriteFile("/srv/c", nil, 0o666)
	_ = ioutil.WriteFile("/srv/c", nil, 0o640)
	g, _ := os.Create("/srv/d")
	_ = g
	_ = os.WriteFile("/tmp/e", nil, 0o600)
	h, _ := os.Create("/tmp/e")
	_ = h
}

package audit

import (
	"io/ioutil"
	"os"
	"strconv"
)

func fails() (int, error) { return 0, nil }

func Unchecked() {
	_, _ = fails()
	n, _ := strconv.Atoi("1")
	_ = os.Remove("/srv/x")
	os.Remove("/srv/x")
	ioutil.WriteFile("/srv/y", nil, 0o600)
	_ = ioutil.WriteFile("/srv/y", nil, 0o600)
	_ = n
}

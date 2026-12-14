package nosec

import (
	"crypto/md5"
	"fmt"
	"os"
)

func Plain() {
	_ = os.Chmod("/tmp/a", 0o777) // #nosec
	_ = os.Chmod("/tmp/a", 0o777) // #nosec G302
	_ = os.Chmod("/tmp/a", 0o777) // #nosec G104
	_ = os.Chmod("/tmp/a", 0o777) // #nosec G302 -- the mode is reset later
	_ = os.Chmod("/tmp/a", 0o777) // #nosec -- no rule named
	_ = os.Chmod("/tmp/a", 0o777) // #nosec G302 G303 --
	_ = os.Chmod("/tmp/a", 0o777) // #nosec block
	_ = os.Chmod("/tmp/a", 0o777) // #mine G302
	_ = os.Chmod("/tmp/a", 0o777) // #mine
	_ = os.Chmod("/tmp/a", 0o777) //gosec:disable G302
	_ = os.Chmod("/tmp/a", 0o777) //gosec:disable
	_ = os.Chmod("/tmp/a", 0o777) //gosec:disableG302
	_ = os.Chmod("/tmp/a", 0o777) /* #nosec G302 */
	_ = os.Chmod("/tmp/a", 0o777) // nosec G302
	_ = os.Chmod("/tmp/a", 0o777) // see #nosec G302
}

// #nosec G401 G501 -- a checksum, not a signature
func Hash(b []byte) string {
	return fmt.Sprintf("%x", md5.Sum(b))
}

func Block() {
	// #nosec G302
	if err := os.Chmod("/tmp/b", 0o777); err != nil {
		fmt.Println(err)
		_ = os.WriteFile("/tmp/b", nil, 0o666)
	}
	/* #nosec */
	{
		_ = os.Chmod("/tmp/c", 0o777)
		_ = os.WriteFile("/tmp/c", nil, 0o666)
	}
}

func Lines() {
	os.Remove("/tmp/d") //#nosec G104 -- cleanup
	os.Remove("/tmp/d") // #NOSEC
	os.Remove("/tmp/d") // #nosecG104
	os.Remove("/tmp/d")
}

package testdata

import (
	"fmt"
	"io"

	"example.com/pkg"
)

func Magic() {
	err := pkg.MagicOne()
	if err != pkg.ErrMagicOne {
		fmt.Println(err)
	}
}

func NotMagic() {
	err := pkg.Read(nil)
	if err == io.EOF { //@ diag(`comparing with == will fail on wrapped errors. Use errors.Is to check for a specific error`)
		fmt.Println(err)
	}
}

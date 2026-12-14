package testdata

import (
	"fmt"
	"io"

	"example.com/pkg"
)

func CustomPackageCompare(r io.Reader) {
	err := pkg.Read(r)
	if err == io.EOF {
		fmt.Println(err)
	}
}

func CustomPackageCompareNotAllowed() {
	err := pkg.Other()
	if err == io.EOF { //@ diag(`comparing with == will fail on wrapped errors. Use errors.Is to check for a specific error`)
		fmt.Println(err)
	}
}

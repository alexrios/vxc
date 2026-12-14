package main

import (
	"crypto/md5" //@ diag("G501: Blocklisted import crypto/md5: weak cryptographic primitive")
	"fmt"
	"os"
)

func main() {
	for _, arg := range os.Args {
		fmt.Printf("%x - %s\n", md5.Sum([]byte(arg)), arg) //@ diag("G401: Use of weak cryptographic primitive")
	}
}

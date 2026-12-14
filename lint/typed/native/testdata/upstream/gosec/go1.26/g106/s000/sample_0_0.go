package main

import (
	"golang.org/x/crypto/ssh"
)

func main() {
	_ = ssh.InsecureIgnoreHostKey() //@ diag("G106: Use of ssh InsecureIgnoreHostKey should be audited")
}

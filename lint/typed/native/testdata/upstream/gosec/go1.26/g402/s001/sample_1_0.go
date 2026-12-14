// InsecureSkipVerify from variable
package main

import (
	"crypto/tls"
)

func main() {
	var conf tls.Config
	conf.InsecureSkipVerify = true //@ diag("G402: TLS InsecureSkipVerify set to true.")
}

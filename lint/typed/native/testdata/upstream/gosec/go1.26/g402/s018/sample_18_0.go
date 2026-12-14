// PreferServerCipherSuites with !true (resolves to false)
package main

import "crypto/tls"

func main() {
	_ = &tls.Config{PreferServerCipherSuites: !true} //@ diag("G402: TLS PreferServerCipherSuites set to false.")
}

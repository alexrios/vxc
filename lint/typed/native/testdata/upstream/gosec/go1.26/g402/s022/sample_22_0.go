// Explicitly insecure MinVersion (TLS 1.0) must still be flagged
package main

import "crypto/tls"

func main() {
	_ = &tls.Config{MinVersion: tls.VersionTLS10} //@ diag("G402: TLS MinVersion too low.")
}

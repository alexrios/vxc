package main

import (
	"crypto/tls"
	"crypto/x509"
)

func main() {
	_ = &tls.Config{
		VerifyPeerCertificate: func(_ [][]byte, _ [][]*x509.Certificate) error { return nil },
		VerifyConnection:      func(_ tls.ConnectionState) error { return nil },
	}
}

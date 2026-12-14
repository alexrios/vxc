package main

import (
	"crypto/tls"
	"crypto/x509"
)

func main() {
	cfg := &tls.Config{}
	cfg.VerifyPeerCertificate = func(_ [][]byte, _ [][]*x509.Certificate) error { return nil }
	cfg.SessionTicketsDisabled = true
	_ = cfg
}

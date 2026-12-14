package main

import (
	"crypto/tls"
	"crypto/x509"
)

func main() {
	_ = &tls.Config{
		GetConfigForClient: func(ch *tls.ClientHelloInfo) (*tls.Config, error) { //@ diag("G123: tls.Config uses VerifyPeerCertificate while session resumption may remain enabled and VerifyConnection is not set; resumed sessions can bypass custom certificate checks")
			_ = ch
			return &tls.Config{
				VerifyPeerCertificate: func(_ [][]byte, _ [][]*x509.Certificate) error { return nil }, //@ diag("G123: tls.Config uses VerifyPeerCertificate while session resumption may remain enabled and VerifyConnection is not set; resumed sessions can bypass custom certificate checks")
			}, nil
		},
	}
}

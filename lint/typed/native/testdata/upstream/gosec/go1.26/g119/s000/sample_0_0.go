package main

import "net/http"

func client() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header = via[len(via)-1].Header.Clone() //@ diag("G119: Unsafe redirect policy may propagate sensitive headers across origins")
			return nil
		},
	}
}

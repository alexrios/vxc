package main

import "net/http"

func client() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header.Set("Authorization", "Bearer token") //@ diag("G119: Sensitive headers should not be re-added in redirect policy callbacks")
			return nil
		},
	}
}

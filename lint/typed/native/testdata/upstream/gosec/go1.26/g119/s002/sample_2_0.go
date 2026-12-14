package main

import "net/http"

func client() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header.Add("Cookie", "a=b") //@ diag("G119: Sensitive headers should not be re-added in redirect policy callbacks")
			return nil
		},
	}
}

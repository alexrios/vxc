package main

import "net/http"

func client() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			_ = via
			req.Header.Set("X-Trace-ID", "123")
			return nil
		},
	}
}

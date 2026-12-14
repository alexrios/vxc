package main

import (
	"errors"
	"net/http"
)

func client() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			_ = req
			_ = via
			return errors.New("stop")
		},
	}
}

package main

import "net/http"

func fooHandler(w http.ResponseWriter, r *http.Request) {
	_, _ = formParser(r)
	_, _ = w.Write([]byte("foo"))
}

func formParser(r *http.Request) (string, error) {
	if err := r.ParseForm(); err != nil {
		return "", err
	}
	return r.FormValue("varName"), nil
}

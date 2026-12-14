package main

import (
	"encoding/gob"
	"net/http"
	"strings"
)

type User struct {
	Name string
	Role string
}

func handler(w http.ResponseWriter, r *http.Request) {
	data := r.FormValue("data")
	dec := gob.NewDecoder(strings.NewReader(data)) //@ diag("G709: Unsafe deserialization of untrusted data via taint analysis")
	var user User
	dec.Decode(&user) //@ diag("G104: Errors unhandled")
	_ = user
}

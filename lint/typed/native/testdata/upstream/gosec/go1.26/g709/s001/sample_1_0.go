package main

import (
	"encoding/xml"
	"net/http"
	"strings"
)

type Payload struct {
	XMLName xml.Name
	Data    string
}

func handler(w http.ResponseWriter, r *http.Request) {
	data := r.URL.Query().Get("xml")
	dec := xml.NewDecoder(strings.NewReader(data)) //@ diag("G709: Unsafe deserialization of untrusted data via taint analysis")
	var p Payload
	dec.Decode(&p) //@ diag("G104: Errors unhandled")
	_ = p
}

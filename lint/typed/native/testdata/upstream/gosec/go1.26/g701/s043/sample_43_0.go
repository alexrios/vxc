package main

import (
	"database/sql"
	"net/http"
)

type Inner struct {
	Value string
}

type Outer struct {
	Inner *Inner
}

func buildNested(val string) *Outer {
	inner := &Inner{}
	inner.Value = val
	return &Outer{Inner: inner}
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("input")
	outer := buildNested(input)
	db.Query("SELECT * FROM data WHERE value = '" + outer.Inner.Value + "'") //@ diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

package main

import (
	"database/sql"
	"net/http"
)

func combineInputs(a string, b string, c string) string {
	return a + b + c
}

func handler(db *sql.DB, r *http.Request) {
	p1 := r.FormValue("p1")
	p2 := r.FormValue("p2")
	p3 := r.FormValue("p3")
	result := combineInputs(p1, p2, p3)
	db.Query("SELECT * FROM data WHERE value = '" + result + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

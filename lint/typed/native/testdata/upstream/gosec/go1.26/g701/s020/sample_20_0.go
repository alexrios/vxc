package main

import (
	"database/sql"
	"net/http"
)

type Data struct {
	Value string
}

func handler(db *sql.DB, r *http.Request) {
	d := &Data{}
	d.Value = r.FormValue("input")
	db.Query("SELECT * FROM items WHERE name = '" + d.Value + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

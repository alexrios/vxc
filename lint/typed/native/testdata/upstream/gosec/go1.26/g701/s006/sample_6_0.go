package main

import (
	"database/sql"
	"net/http"
)

type Query struct {
	SQL string
}

func handler(db *sql.DB, r *http.Request) {
	q := &Query{SQL: r.FormValue("input")}
	ptr := q
	db.Query((*ptr).SQL) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

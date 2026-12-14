package main

import (
	"database/sql"
	"net/http"
)

type Query struct {
	SQL string
}

func handler(db *sql.DB, r *http.Request) {
	var q *Query
	if r.FormValue("type") == "admin" {
		q = &Query{SQL: r.FormValue("admin_query")}
	} else {
		q = &Query{SQL: r.FormValue("user_query")}
	}
	db.Query(q.SQL) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

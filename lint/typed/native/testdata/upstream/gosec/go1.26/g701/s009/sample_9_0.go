package main

import (
	"database/sql"
	"net/http"
)

type Query struct {
	SQL string
}

type Request struct {
	Query *Query
}

func handler(db *sql.DB, r *http.Request) {
	req := &Request{Query: &Query{SQL: r.FormValue("input")}}
	db.Query(req.Query.SQL) //@ diag("G104: Errors unhandled")
}

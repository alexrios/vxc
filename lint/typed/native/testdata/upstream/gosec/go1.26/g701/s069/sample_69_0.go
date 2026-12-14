package main

import (
	"database/sql"
	"net/http"
)

var globalQuery string

func handler(db *sql.DB, r *http.Request) {
	globalQuery = r.FormValue("query")
	executeQuery(db)
}

func executeQuery(db *sql.DB) {
	db.Query(globalQuery) //@ diag("G104: Errors unhandled")
}

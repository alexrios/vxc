package main

import (
	"database/sql"
	"net/http"
)

var (
	globalFilter string
	globalTable  string
)

func handler(db *sql.DB, r *http.Request) {
	globalFilter = r.FormValue("filter")
	globalTable = "users"
	executeGlobalQuery(db)
}

func executeGlobalQuery(db *sql.DB) {
	query := "SELECT * FROM " + globalTable + " WHERE " + globalFilter //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                    //@ diag("G104: Errors unhandled")
}

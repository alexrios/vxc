package main

import (
	"database/sql"
	"net/http"
)

type Database struct {
	db *sql.DB
}

func (d *Database) Search(filter string) {
	query := "SELECT * FROM users WHERE " + filter //@ diag("G202: SQL string concatenation")
	d.db.Query(query)                              //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

func handler(db *sql.DB, r *http.Request) {
	database := &Database{db: db}
	userFilter := r.FormValue("filter")
	database.Search(userFilter)
}

package main

import (
	"database/sql"
	"net/http"
)

type Config struct {
	SearchTerm string
}

var appConfig Config

func handler(db *sql.DB, r *http.Request) {
	appConfig.SearchTerm = r.FormValue("search")
	search(db)
}

func search(db *sql.DB) {
	query := "SELECT * FROM products WHERE name LIKE '%" + appConfig.SearchTerm + "%'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                                    //@ diag("G104: Errors unhandled")
}

package main

import (
	"database/sql"
	"net/http"
)

var queryBuilder func(string) string

func init() {
	queryBuilder = func(input string) string {
		return "SELECT * FROM users WHERE name = '" + input + "'"
	}
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("name")
	query := queryBuilder(userInput)
	db.Query(query) //@ diag("G104: Errors unhandled")
}

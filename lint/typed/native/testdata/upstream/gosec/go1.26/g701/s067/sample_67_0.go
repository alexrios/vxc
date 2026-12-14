package main

import (
	"database/sql"
	"net/http"
)

type CustomString string

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("id")
	custom := CustomString(userInput)
	str := string(custom)
	query := "SELECT * FROM users WHERE id = '" + str + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                         //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

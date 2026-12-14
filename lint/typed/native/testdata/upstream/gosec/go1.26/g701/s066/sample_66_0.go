package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("data")
	var iface interface{} = userInput
	str, _ := iface.(string)
	query := "SELECT * FROM users WHERE data = '" + str + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                           //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

package main

import (
	"database/sql"
	"net/http"
	"strconv"
)

func handler(db *sql.DB, r *http.Request) {
	userID, err := strconv.Atoi(r.FormValue("id"))
	if err == nil {
		query := "SELECT * FROM users WHERE id = " + strconv.Itoa(userID) //@ diag("G202: SQL string concatenation")
		db.Query(query)                                                   //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
	}
}

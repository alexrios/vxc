package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var data interface{} = r.FormValue("data")
	str := data.(string)
	query := "SELECT * FROM users WHERE id = '" + str + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                         //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

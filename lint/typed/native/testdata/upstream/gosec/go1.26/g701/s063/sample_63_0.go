package main

import (
	"database/sql"
	"net/http"
	"unsafe"
)

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("data")
	bytes := []byte(userInput)
	ptr := unsafe.Pointer(&bytes[0]) //@ diag("G103: Use of unsafe calls should be audited")
	str := *(*string)(ptr)
	query := "SELECT * FROM users WHERE data = '" + str + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                           //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

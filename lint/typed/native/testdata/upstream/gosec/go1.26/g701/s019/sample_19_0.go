package main

import (
	"database/sql"
	"net/http"
	"unsafe"
)

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("data")
	bytes := []byte(input)
	ptr := unsafe.Pointer(&bytes[0]) //@ diag("G103: Use of unsafe calls should be audited")
	_ = ptr
	query := "INSERT INTO logs VALUES ('" + input + "')" //@ diag("G202: SQL string concatenation")
	db.Exec(query)                                       //@ diag("G104: Errors unhandled"), diag("G701: SQL injection via taint analysis")
}

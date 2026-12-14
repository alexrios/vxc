package main

import (
	"database/sql"
	"net/http"
	"unsafe"
)

func unsafeConvert(s string) string {
	bytes := []byte(s)
	ptr := unsafe.Pointer(&bytes[0]) //@ diag("G103: Use of unsafe calls should be audited")
	_ = ptr
	return s
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("data")
	converted := unsafeConvert(input)
	db.Query("INSERT INTO logs VALUES ('" + converted + "')") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

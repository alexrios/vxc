package main

import (
	"database/sql"
	"net/http"
)

type ComplexData struct {
	Field1 string
	Field2 string
}

func buildComplexData(input string) *ComplexData {
	d := &ComplexData{}
	d.Field1 = input
	d.Field2 = "safe"
	return d
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("input")
	data := buildComplexData(userInput)
	db.Query("SELECT * FROM data WHERE value = '" + data.Field1 + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

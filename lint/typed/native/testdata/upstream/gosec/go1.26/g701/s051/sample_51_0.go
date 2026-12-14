package main

import (
	"database/sql"
	"net/http"
)

type Container struct {
	Data string
}

func createAndUpdate(initial string, update string) *Container {
	c := &Container{Data: initial}
	c.Data = update
	return c
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("input")
	container := createAndUpdate("safe", userInput)
	db.Query("SELECT * FROM data WHERE value = '" + container.Data + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

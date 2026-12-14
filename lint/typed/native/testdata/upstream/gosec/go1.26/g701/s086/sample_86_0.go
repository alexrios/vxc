package main

import (
	"database/sql"
	"net/http"
)

type QueryExecutor interface {
	Execute(db *sql.DB, query string)
}

type SimpleExecutor struct{}

func (e *SimpleExecutor) Execute(db *sql.DB, query string) {
	db.Query(query) //@ diag("G104: Errors unhandled")
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("query")
	query := "SELECT * FROM users WHERE " + userInput

	var executor QueryExecutor = &SimpleExecutor{}
	executor.Execute(db, query)
}

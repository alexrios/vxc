package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("name")
	result := processLevel1(userInput)
	executeQuery(db, result)
}

func processLevel1(input string) string {
	return processLevel2(input)
}

func processLevel2(input string) string {
	return processLevel3(input)
}

func processLevel3(input string) string {
	return "SELECT * FROM users WHERE name = '" + input + "'"
}

func executeQuery(db *sql.DB, query string) {
	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

package main

import (
	"database/sql"
	"os"
)

func handler(db *sql.DB) {
	userInput := os.Getenv("USER_ID")
	db.Query("DELETE FROM users WHERE id = " + userInput) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

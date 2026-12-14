package main

import (
	"database/sql"
	"net/http"
)

func getElement(arr []string, idx int) string {
	if idx >= 0 && idx < len(arr) {
		return arr[idx]
	}
	return ""
}

func handler(db *sql.DB, r *http.Request) {
	data := []string{r.FormValue("a"), r.FormValue("b"), r.FormValue("c")}
	element := getElement(data, 2)
	db.Query("DELETE FROM users WHERE id = '" + element + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

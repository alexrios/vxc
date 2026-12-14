package main

import (
	"database/sql"
	"net/http"
)

func getFirst(items []string) string {
	if len(items) > 0 {
		return items[0]
	}
	return ""
}

func handler(db *sql.DB, r *http.Request) {
	ids := []string{r.FormValue("id1"), r.FormValue("id2")}
	firstID := getFirst(ids)
	db.Query("DELETE FROM users WHERE id = " + firstID) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

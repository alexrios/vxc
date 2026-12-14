package main

import (
	"database/sql"
	"net/http"
)

func getArrayElement(arr [3]string, idx int) string {
	return arr[idx]
}

func handler(db *sql.DB, r *http.Request) {
	userArray := [3]string{r.FormValue("a"), r.FormValue("b"), r.FormValue("c")}
	element := getArrayElement(userArray, 1)
	db.Query("DELETE FROM users WHERE id = '" + element + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}

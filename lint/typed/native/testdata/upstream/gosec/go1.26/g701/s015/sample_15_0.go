package main

import (
	"database/sql"
	"fmt"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var val interface{} = r.FormValue("value")
	query := fmt.Sprintf("SELECT * FROM data WHERE value = '%v'", val) //@ diag("G201: SQL string formatting")
	db.Query(query)                                                    //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

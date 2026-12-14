// strings.Builder assembling a constant SQL fragment - should NOT flag
package main

import (
	"database/sql"
	"strings"
)

func main() {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		panic(err)
	}
	ids := []int{1, 2, 3}
	var ph strings.Builder
	for i := range ids {
		if i > 0 {
			ph.WriteString(",")
		}
		ph.WriteString("?")
	}
	placeholders := ph.String()
	q := "SELECT col1 FROM table1 WHERE id IN (" + placeholders + ")"
	rows, err := db.Query(q)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}

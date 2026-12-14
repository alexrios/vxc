package main

import (
	"encoding/json"
	"net/http"
)

type User struct {
	Name string
}

func handler(w http.ResponseWriter, r *http.Request) {
	data := r.FormValue("data")
	var user User
	json.Unmarshal([]byte(data), &user) //@ diag("G104: Errors unhandled")
	_ = user
}

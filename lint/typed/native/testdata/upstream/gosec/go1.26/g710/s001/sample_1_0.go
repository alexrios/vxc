package main

import (
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	dest := r.FormValue("redirect")
	http.Redirect(w, r, "/proxy?to="+dest, http.StatusSeeOther) //@ diag("G710: Open redirect via taint analysis")
}

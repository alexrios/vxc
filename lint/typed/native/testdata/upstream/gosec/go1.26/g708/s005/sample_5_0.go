package main

import (
	"html"
	"net/http"
	"text/template"
)

var tmpl = template.Must(template.New("page").Parse(`<h1>Hello {{.}}</h1>`))

func handler(w http.ResponseWriter, r *http.Request) {
	safe := html.EscapeString(r.FormValue("name"))
	tmpl.Execute(w, safe) //@ diag("G104: Errors unhandled")
}

package main

import (
	"os"
	"text/template"
)

func main() {
	tmpl := template.Must(template.New("page").Parse(`Hello {{.}}`))
	tmpl.Execute(os.Stdout, "World") //@ diag("G104: Errors unhandled")
}

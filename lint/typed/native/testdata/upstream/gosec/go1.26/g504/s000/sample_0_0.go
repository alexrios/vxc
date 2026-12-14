package main

import (
	"net/http"
	"net/http/cgi" //@ diag("G504: Blocklisted import net/http/cgi: Go versions < 1.6.3 are vulnerable to Httpoxy attack: (CVE-2016-5386)")
)

func main() {
	cgi.Serve(http.FileServer(http.Dir("/usr/share/doc"))) //@ diag("G104: Errors unhandled")
}

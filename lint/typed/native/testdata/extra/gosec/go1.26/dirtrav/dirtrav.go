package dirtrav

import "net/http"

func Serve() {
	http.Handle("/", http.FileServer(http.Dir("/")))
	http.Handle("/tmp/", http.FileServer(http.Dir("/tmp")))
	http.Handle("/srv/", http.FileServer(http.Dir("/srv")))
}

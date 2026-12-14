package main

import "encoding/json"

type LogEntry struct {
	User     string
	Password string
}

func main() {
	pw := "secret123"
	_, _ = json.Marshal(LogEntry{ //@ diag("G117: Marshaled struct field \"Password\" (JSON key \"Password\") matches secret pattern")
		User:     "admin",
		Password: pw,
	})
}

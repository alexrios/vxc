package main

import "encoding/json"

type LogEntry struct {
	User     string
	Password string
}

func mask(s string) string { return "****" }

func main() {
	_, _ = json.Marshal(&LogEntry{
		User:     "admin",
		Password: mask("secret123"),
	})
}

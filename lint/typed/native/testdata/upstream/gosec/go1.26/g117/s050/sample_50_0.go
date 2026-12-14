package main

import "encoding/json"

type Credentials struct {
	Username string
	Password string
}

type LogEntry struct {
	User     string
	Password string
}

func logCreds(c Credentials) {
	_, _ = json.Marshal(LogEntry{ //@ diag("G117: Marshaled struct field \"Password\" (JSON key \"Password\") matches secret pattern")
		User:     c.Username,
		Password: c.Password,
	})
}

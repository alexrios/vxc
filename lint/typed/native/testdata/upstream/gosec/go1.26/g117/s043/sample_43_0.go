package main

import "encoding/json"

type Credentials struct {
	Username string
	Password string
}

func (c Credentials) String() string {
	b, _ := json.Marshal(c) //@ diag("G117: Marshaled struct field \"Password\" (JSON key \"Password\") matches secret pattern")
	return string(b)
}

package main

import "encoding/json"

type Config struct {
	Token string `json:"auth_token"`
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"Token\" (JSON key \"auth_token\") matches secret pattern")
}

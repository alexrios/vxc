package main

import "encoding/json"

type Config struct {
	Safe, Password string
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"Password\" (JSON key \"Password\") matches secret pattern")
}

package main

import "encoding/json"

type Config struct {
	Password string
}

func main() {
	_, _ = json.Marshal(map[string]Config{"x": {}}) //@ diag("G117: Marshaled struct field \"Password\" (JSON key \"Password\") matches secret pattern")
}

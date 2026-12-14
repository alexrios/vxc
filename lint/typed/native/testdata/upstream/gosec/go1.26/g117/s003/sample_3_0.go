package main

import "encoding/json"

type Config struct {
	Password string `json:"text_field"`
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"Password\" (JSON key \"text_field\") matches secret pattern")
}

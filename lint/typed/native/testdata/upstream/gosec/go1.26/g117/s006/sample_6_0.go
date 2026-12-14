package main

import "encoding/json"

type Config struct {
	Key string `json:"access-key"`
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"Key\" (JSON key \"access-key\") matches secret pattern")
}

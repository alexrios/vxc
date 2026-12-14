package main

import "encoding/json"

type Config struct {
	SafeField string `json:"api_key"`
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"SafeField\" (JSON key \"api_key\") matches secret pattern")
}

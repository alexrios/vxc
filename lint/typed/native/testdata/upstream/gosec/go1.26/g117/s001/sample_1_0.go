package main

import "encoding/json"

type Config struct {
	APIKey *string `json:"api_key"`
}

func main() {
	_, _ = json.MarshalIndent(Config{}, "", "  ") //@ diag("G117: Marshaled struct field \"APIKey\" (JSON key \"api_key\") matches secret pattern")
}

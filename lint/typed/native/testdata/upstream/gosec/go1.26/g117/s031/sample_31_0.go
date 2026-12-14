package main

import "encoding/json"

type Config struct {
	RedactionTokens []string `json:"redactionTokens,omitempty"`
}

func main() {
	_, _ = json.Marshal(Config{})
}

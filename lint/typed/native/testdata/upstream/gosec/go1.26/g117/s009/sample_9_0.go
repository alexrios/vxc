package main

import "encoding/json"

type Config struct {
	RefreshTokens []string `json:"refresh_tokens"`
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"RefreshTokens\" (JSON key \"refresh_tokens\") matches secret pattern")
}

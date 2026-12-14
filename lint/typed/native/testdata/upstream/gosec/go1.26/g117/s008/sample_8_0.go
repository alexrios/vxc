package main

import "encoding/json"

type Config struct {
	ApiTokens []string
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"ApiTokens\" (JSON key \"ApiTokens\") matches secret pattern")
}

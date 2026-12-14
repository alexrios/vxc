package main

import "encoding/json"

type Config struct {
	AccessTokens []*string
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"AccessTokens\" (JSON key \"AccessTokens\") matches secret pattern")
}

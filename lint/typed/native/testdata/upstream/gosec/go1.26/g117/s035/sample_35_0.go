package main

import "encoding/json"

type Config struct {
	APIKey string `json:"api_key"`
}

func main() {
	_, _ = json.Marshal(Config{}) // #nosec G117 -- public key
}

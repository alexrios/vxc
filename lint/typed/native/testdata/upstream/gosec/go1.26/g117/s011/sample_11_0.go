package main

import "encoding/json"

type Config struct {
	CustomSecret string `json:"my_custom_secret"`
}

func main() {
	_, _ = json.Marshal(Config{})
}

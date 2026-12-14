package main

import "encoding/json"

type Config struct {
	password string `json:"password"`
}

func main() {
	_, _ = json.Marshal(Config{})
}

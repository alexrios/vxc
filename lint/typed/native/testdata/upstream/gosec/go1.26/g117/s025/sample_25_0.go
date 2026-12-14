package main

import "encoding/json"

type Config struct {
	UserID string `json:"user_id"`
}

func main() {
	_, _ = json.Marshal(Config{})
}

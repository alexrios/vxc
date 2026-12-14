package main

import "encoding/json"

type Config struct {
	SafeField string `json:"-,"`
}

func main() {
	_, _ = json.Marshal(Config{})
}

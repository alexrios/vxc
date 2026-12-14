package main

import "encoding/json"

type Config struct {
	Password string `json:"-"`
}

func main() {
	_, _ = json.Marshal(Config{})
}

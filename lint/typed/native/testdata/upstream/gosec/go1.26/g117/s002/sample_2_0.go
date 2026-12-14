package main

import (
	"encoding/json"
	"os"
)

type Config struct {
	PrivateKey []byte `json:"private_key"`
}

func main() {
	_ = json.NewEncoder(os.Stdout).Encode(Config{}) //@ diag("G117: Marshaled struct field \"PrivateKey\" (JSON key \"private_key\") matches secret pattern")
}

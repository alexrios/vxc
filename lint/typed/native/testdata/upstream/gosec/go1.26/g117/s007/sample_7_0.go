package main

import "encoding/json"

type Config struct {
	Secret string `json:",omitempty"`
}

func main() {
	_, _ = json.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"Secret\" (JSON key \"Secret\") matches secret pattern")
}

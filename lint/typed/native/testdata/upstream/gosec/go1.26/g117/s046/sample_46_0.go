package main

import "encoding/json"

type Credentials struct {
	Username string
	Password string
}

func (c Credentials) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct{ Username string }{Username: c.Username})
}

func main() {
	_, _ = json.Marshal([]Credentials{{}})
}

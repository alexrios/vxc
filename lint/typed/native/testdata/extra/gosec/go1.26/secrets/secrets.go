package secrets

import (
	"encoding/json"
	"fmt"
)

type Settings struct {
	Password     string `json:"password"`
	CustomSecret string `json:"my_custom_secret"`
	Name         string `json:"name"`
}

func Dump() {
	b, err := json.Marshal(Settings{})
	fmt.Println(string(b), err)
}

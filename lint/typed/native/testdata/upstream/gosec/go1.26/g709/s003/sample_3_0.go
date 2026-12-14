package main

import (
	"encoding/gob"
	"os"
)

type User struct {
	Name string
}

func main() {
	f, _ := os.Open("data.gob")
	defer f.Close()
	var user User
	dec := gob.NewDecoder(f)
	dec.Decode(&user) //@ diag("G104: Errors unhandled")
	_ = user
}

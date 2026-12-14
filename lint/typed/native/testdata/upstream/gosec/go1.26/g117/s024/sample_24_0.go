package main

import "github.com/BurntSushi/toml"
import "os"

type Config struct {
	Password string `toml:"-"`
}

func main() {
	_ = toml.NewEncoder(os.Stdout).Encode(Config{})
}

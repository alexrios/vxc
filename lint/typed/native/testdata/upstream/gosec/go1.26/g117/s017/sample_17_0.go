package main

import "github.com/BurntSushi/toml"
import "os"

type Config struct {
	Password string `toml:"password"`
}

func main() {
	_ = toml.NewEncoder(os.Stdout).Encode(Config{}) //@ diag("G117: Marshaled struct field \"Password\" (TOML key \"password\") matches secret pattern")
}

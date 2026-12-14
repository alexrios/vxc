package main

import "go.yaml.in/yaml/v3"

type Config struct {
	Password string `yaml:"password"`
}

func main() {
	_, _ = yaml.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"Password\" (YAML key \"password\") matches secret pattern")
}

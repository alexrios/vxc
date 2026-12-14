package main

import "go.yaml.in/yaml/v3"

type Config struct {
	Password string `yaml:"-"`
}

func main() {
	_, _ = yaml.Marshal(Config{})
}

package main

import "encoding/xml"

type Config struct {
	Password string `xml:"-"`
}

func main() {
	_, _ = xml.Marshal(Config{})
}

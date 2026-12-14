package main

import "encoding/xml"

type Config struct {
	SafeField string `xml:"api_key"`
}

func main() {
	_, _ = xml.Marshal(Config{}) //@ diag("G117: Marshaled struct field \"SafeField\" (XML key \"api_key\") matches secret pattern")
}

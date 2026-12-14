package main

import "encoding/json"

type Secret struct {
	Token string
}

func (s Secret) MarshalYAML() (interface{}, error) {
	type safe struct {
		Token string
	}
	b, err := json.Marshal(safe{Token: redact(s.Token)})
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func redact(s string) string { return "***" }

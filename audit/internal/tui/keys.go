package tui

import (
	"encoding/base64"
	"unicode/utf8"
)

// Key is one decoded keypress: a name such as "up", "tab", "enter", "esc", "backspace", "ctrl-c", or the typed character.
type Key string

// Decode turns raw terminal input into keys and returns the bytes of an unfinished escape sequence to keep for the next read.
func Decode(in []byte) ([]Key, []byte) {
	var keys []Key
	for len(in) > 0 {
		k, n, ok := decodeOne(in)
		if !ok {
			return keys, in
		}
		if k != "" {
			keys = append(keys, k)
		}
		in = in[n:]
	}
	return keys, nil
}

func decodeOne(in []byte) (Key, int, bool) {
	switch in[0] {
	case 0x1b:
		return decodeEscape(in)
	case '\t':
		return "tab", 1, true
	case '\r', '\n':
		return "enter", 1, true
	case 0x7f, '\b':
		return "backspace", 1, true
	case 0x03:
		return "ctrl-c", 1, true
	}
	if in[0] < 0x20 {
		return "", 1, true
	}
	r, n := utf8.DecodeRune(in)
	if r == utf8.RuneError && n == 1 {
		return "", 1, true
	}
	return Key(string(r)), n, true
}

func decodeEscape(in []byte) (Key, int, bool) {
	if len(in) == 1 {
		return "esc", 1, true
	}
	if in[1] != '[' {
		return "esc", 1, true
	}
	if len(in) < 3 {
		return "", 0, false
	}
	switch in[2] {
	case 'A':
		return "up", 3, true
	case 'B':
		return "down", 3, true
	case 'C':
		return "right", 3, true
	case 'D':
		return "left", 3, true
	}
	return "", 3, true
}

// OSC52 returns the escape sequence that asks the terminal to copy text to the system clipboard.
func OSC52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

package tui

import "unicode/utf8"

// Update applies one key to s and returns the new state and the text to copy, empty when nothing is copied.
func Update(s State, k Key) (State, string) {
	if s.Editing {
		return editKey(s, k), ""
	}
	switch k {
	case "q", "ctrl-c":
		s.Done = true
	case "j", "down":
		s.Cursor = clampCursor(s.Cursor+1, len(s.Visible()))
	case "k", "up":
		s.Cursor = clampCursor(s.Cursor-1, len(s.Visible()))
	case "tab":
		s.Kind = s.Kind.next()
		s.Cursor = 0
		s.Notice = ""
	case "/":
		s.Editing = true
		s.Notice = ""
	case "esc":
		s.Filter, s.Cursor = "", 0
	case "y":
		return copyPrompt(s)
	}
	return s, ""
}

func copyPrompt(s State) (State, string) {
	it, ok := s.Selected()
	if !ok {
		s.Notice = "nothing selected"
		return s, ""
	}
	s.Notice = "fix prompt copied"
	return s, it.Prompt
}

func editKey(s State, k Key) State {
	switch {
	case k == "enter":
		s.Editing = false
	case k == "esc":
		s.Filter, s.Editing = "", false
	case k == "backspace":
		s.Filter = dropLastRune(s.Filter)
	case k == "ctrl-c":
		s.Done = true
	case utf8.RuneCountInString(string(k)) == 1:
		s.Filter += string(k)
	default:
		return s
	}
	s.Cursor = 0
	return s
}

func dropLastRune(s string) string {
	if s == "" {
		return s
	}
	_, n := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-n]
}

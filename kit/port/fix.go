package port

// TextEdit replaces the byte range [Start, End) in File with NewText.
type TextEdit struct {
	File    string
	Start   int
	End     int
	NewText []byte
}

// SuggestedFix is an atomic set of text edits with a short description.
type SuggestedFix struct {
	Message string
	Edits   []TextEdit
}

// FindingFix pairs a finding index with the suggested fixes emitted for it.
type FindingFix struct {
	Finding int
	Fixes   []SuggestedFix
}

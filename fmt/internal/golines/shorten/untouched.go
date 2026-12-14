package shorten

import (
	"bytes"
	"strings"
)

// Untouched reports whether Process returns content unchanged, for a content that go/format leaves unchanged:
// no line to shorten, no struct tags to align, no annotation to remove and no comment to shorten.
func (s *Shortener) Untouched(content []byte) bool {
	lines := strings.Split(string(content), "\n")
	if _, n := s.annotateLongLines(lines); s.shouldContinue(n, 0, lines) {
		return false
	}
	if !bytes.Equal(removeAnnotations(content), content) {
		return false
	}
	return s.commentsShortener == nil || bytes.Equal(s.commentsShortener.Process(content), content)
}

package swaggo

import "slices"

// AnnotationsInPlace applies edits in reverse order so the analyzer sees the same writes to its input as swaggoswag.
func AnnotationsInPlace(filename string, src []byte) ([]byte, error) {
	edits, err := annotationEdits(filename, src)
	if err != nil {
		return nil, err
	}
	for _, e := range slices.Backward(edits) {
		end := e.begin + len(e.replacement)
		if end > e.end {
			src = slices.Grow(src, end-e.end)
		}
		src = append(src[:end], src[e.end:]...)
		copy(src[e.begin:end], e.replacement)
	}
	return src, nil
}

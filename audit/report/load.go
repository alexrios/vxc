package report

import (
	"encoding/json"
	"fmt"
	"os"
)

// Load reads the JSON report at path and canonicalizes its rule ids.
func Load(path string) (*Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("decode report %s: %w", path, err)
	}
	r.CanonicalizeRules()
	return &r, nil
}

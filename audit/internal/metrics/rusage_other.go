//go:build !linux

package metrics

func readUsage() (usage, error) {
	return usage{}, nil
}

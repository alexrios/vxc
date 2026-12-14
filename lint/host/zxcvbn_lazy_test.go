package host_test

import (
	"sync"
	"testing"

	zxcvbn "github.com/versatile-sh/vxc/lint/internal/upstream/ccojocar/zxcvbn-go"
)

func TestPasswordStrengthEntropyUnchangedOnConcurrentFirstUse(t *testing.T) {
	want := map[string]float64{
		"password":                0,
		"P@ssw0rd":                1,
		"qwerty":                  2.322,
		"1234":                    2,
		"147258369":               15.964,
		"alice2024":               12.885,
		"Tr0ub4dor&3":             43.189,
		"u&1K@n357":               33.395,
		"JOlI1u/SeP6GM5WcKiKWQw_": 124.565,
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for password, entropy := range want {
				if got := zxcvbn.PasswordStrength(password, nil).Entropy; got != entropy {
					t.Errorf("PasswordStrength(%q).Entropy = %v, want %v", password, got, entropy)
				}
			}
		}()
	}
	wg.Wait()
}

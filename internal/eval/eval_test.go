package eval

import "testing"

func TestAllGatesPass(t *testing.T) {
	for _, result := range Run() {
		if !result.Passed {
			t.Errorf("gate %s failed: %s", result.Name, result.Detail)
		}
	}
}

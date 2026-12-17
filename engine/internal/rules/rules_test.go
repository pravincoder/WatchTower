package rules

import (
	"path/filepath"
	"testing"
)

func TestEngineRules(t *testing.T) {
	tests := []struct {
		name          string
		fixture       string
		expectedRules []string
	}{
		{
			name:          "vulnerable sample triggers all 6 rules",
			fixture:       filepath.Join("..", "..", "..", "testdata", "vulnerable_sample.py"),
			expectedRules: []string{"SEC-001", "SEC-002", "SEC-003", "AI-001", "ML-001", "ML-002"},
		},
		{
			name:          "clean sample triggers 0 diagnostics",
			fixture:       filepath.Join("..", "..", "..", "testdata", "clean_sample.py"),
			expectedRules: nil,
		},
	}

	eng := NewEngine(DefaultRules())

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diags, err := eng.ScanFiles([]string{tc.fixture})
			if err != nil {
				t.Fatalf("ScanFiles(%s) failed: %v", tc.fixture, err)
			}

			if len(tc.expectedRules) == 0 {
				if len(diags) != 0 {
					t.Fatalf("expected 0 diagnostics for %s, got %d: %+v", tc.fixture, len(diags), diags)
				}
				return
			}

			found := make(map[string]bool)
			for _, d := range diags {
				found[d.RuleID] = true
			}

			for _, ruleID := range tc.expectedRules {
				if !found[ruleID] {
					t.Errorf("expected rule %s to fire on %s, but it did not (found: %+v)", ruleID, tc.fixture, diags)
				}
			}
		})
	}
}

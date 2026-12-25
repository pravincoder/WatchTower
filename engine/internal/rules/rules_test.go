package rules

import (
	"path/filepath"
	"strings"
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
				parts := strings.Split(d.Message, "\n")
				if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
					t.Errorf("%s needs a title, impact and fix: %q", d.RuleID, d.Message)
				}
				if d.RuleID == "SEC-002" && strings.Contains(d.Message, "weights_only") {
					t.Error("pickle findings must not recommend a PyTorch-only option")
				}
			}

			for _, ruleID := range tc.expectedRules {
				if !found[ruleID] {
					t.Errorf("expected rule %s to fire on %s, but it did not (found: %+v)", ruleID, tc.fixture, diags)
				}
			}
		})
	}
}

func TestSentinelIgnoreComments(t *testing.T) {
	eng := NewDefaultEngine()
	src := []byte(`import pickle

# sentinel-ignore
OPENAI_API_KEY = "sk-proj-1234567890abcdef1234567890abcdef"

def load_data(b):
    return pickle.loads(b)  # sentinel-ignore: SEC-002

def other_load(b):
    return pickle.loads(b)
`)

	diags, err := eng.ScanBytes("sample.py", src)
	if err != nil {
		t.Fatalf("ScanBytes failed: %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 remaining diagnostic (other_load), got %d: %+v", len(diags), diags)
	}
	if diags[0].RuleID != "SEC-002" || diags[0].Range.Start.Line != 9 {
		t.Fatalf("unexpected remaining diagnostic: %+v", diags[0])
	}
}

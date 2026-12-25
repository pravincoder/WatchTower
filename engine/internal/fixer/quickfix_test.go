package fixer

import (
	"testing"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

func TestBuildDeterministicFix(t *testing.T) {
	const uri = "file:///tmp/app.py"

	tests := []struct {
		name      string
		source    string
		diag      model.LSPDiagnostic
		wantTitle string
		wantRange model.LSPRange
		wantText  string
		wantNil   bool
	}{
		{
			name:   "SEC-001 replaces hardcoded secret with os.environ.get",
			source: `API_KEY = "sk-proj-1234567890abcdef1234567890abcdef"`,
			diag: model.LSPDiagnostic{
				Code:    "SEC-001",
				Message: `Hardcoded secret matching prefix "sk-" detected`,
				Range: model.LSPRange{
					Start: model.LSPPosition{Line: 0, Character: 10},
					End:   model.LSPPosition{Line: 0, Character: 52},
				},
			},
			wantTitle: "Sentinel: Replace secret with os.environ.get()",
			wantRange: model.LSPRange{
				Start: model.LSPPosition{Line: 0, Character: 10},
				End:   model.LSPPosition{Line: 0, Character: 52},
			},
			wantText: `os.environ.get("API_KEY", "")`,
		},
		{
			name:   "SEC-002 torch.load inserts weights_only=True before closing paren",
			source: `model = torch.load("weights.pt")`,
			diag: model.LSPDiagnostic{
				Code:    "SEC-002",
				Message: "Unsafe deserialization via torch.load() without weights_only=True can lead to arbitrary code execution",
				Range: model.LSPRange{
					Start: model.LSPPosition{Line: 0, Character: 8},
					End:   model.LSPPosition{Line: 0, Character: 32},
				},
			},
			wantTitle: "Sentinel: Add weights_only=True",
			wantRange: model.LSPRange{
				Start: model.LSPPosition{Line: 0, Character: 31},
				End:   model.LSPPosition{Line: 0, Character: 31},
			},
			wantText: ", weights_only=True",
		},
		{
			name:   "SEC-002 pickle.loads returns nil",
			source: `pickle.loads(data)`,
			diag: model.LSPDiagnostic{
				Code:    "SEC-002",
				Message: "Unsafe deserialization via pickle.loads() without weights_only=True",
				Range: model.LSPRange{
					Start: model.LSPPosition{Line: 0, Character: 0},
					End:   model.LSPPosition{Line: 0, Character: 18},
				},
			},
			wantNil: true,
		},
		{
			name: "ML-002 inserts @torch.inference_mode() above def line",
			source: `class Predictor:
    def predict(self, x):
        return self.model(x)
`,
			diag: model.LSPDiagnostic{
				Code:    "ML-002",
				Message: "Inference call inside predict() is not wrapped in torch.no_grad() or torch.inference_mode()",
				Range: model.LSPRange{
					Start: model.LSPPosition{Line: 2, Character: 15},
					End:   model.LSPPosition{Line: 2, Character: 28},
				},
			},
			wantTitle: "Sentinel: Add @torch.inference_mode() decorator",
			wantRange: model.LSPRange{
				Start: model.LSPPosition{Line: 1, Character: 0},
				End:   model.LSPPosition{Line: 1, Character: 0},
			},
			wantText: "    @torch.inference_mode()\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			action := BuildDeterministicFix(uri, []byte(tc.source), tc.diag)
			if tc.wantNil {
				if action != nil {
					t.Fatalf("expected nil CodeAction, got %+v", action)
				}
				return
			}
			if action == nil {
				t.Fatalf("expected non-nil CodeAction")
			}
			if action.Title != tc.wantTitle {
				t.Errorf("Title: got %q, want %q", action.Title, tc.wantTitle)
			}
			edits := action.Edit.Changes[uri]
			if tc.diag.Code == "SEC-002" {
				if len(edits) != 1 {
					t.Fatal(edits)
				}
			} else if len(edits) != 2 || edits[1].NewText != map[string]string{"SEC-001": "import os\n", "ML-002": "import torch\n"}[tc.diag.Code] {
				t.Fatalf("missing dependency edit: %+v", edits)
			}
			if edits[0].Range != tc.wantRange {
				t.Errorf("Range: got %+v, want %+v", edits[0].Range, tc.wantRange)
			}
			if edits[0].NewText != tc.wantText {
				t.Errorf("NewText: got %q, want %q", edits[0].NewText, tc.wantText)
			}
		})
	}
}

func TestTorchArgumentEdits(t *testing.T) {
	const uri = "file:///example.py"
	for _, tc := range []struct{ source, want string }{
		{"torch.load(path, weights_only=False)", "torch.load(path, weights_only=True)"},
		{"torch.load(\n    path, # keep me\n)", "torch.load(\n    path, weights_only=True, # keep me\n)"},
		{"torch.load(path, **options)", ""},
		{"torch.load(path, weights_only=flag)", ""},
	} {
		d := model.LSPDiagnostic{Code: "SEC-002", Message: "torch.load", Range: model.LSPRange{End: model.PositionAt(tc.source, len(tc.source))}}
		action := BuildDeterministicFix(uri, []byte(tc.source), d)
		if tc.want == "" {
			if action != nil {
				t.Errorf("unexpected edit for %s", tc.source)
			}
			continue
		}
		if action == nil || len(action.Edit.Changes[uri]) != 1 {
			t.Fatalf("expected one edit for %s", tc.source)
		}
		edit := action.Edit.Changes[uri][0]
		a, b, ok := model.ByteRange(tc.source, edit.Range)
		if !ok || tc.source[:a]+edit.NewText+tc.source[b:] != tc.want {
			t.Errorf("wrong edit for %s: %+v", tc.source, edit)
		}
	}
}

func TestSecretFixPreservesTemplateFields(t *testing.T) {
	for _, source := range []string{`f"sk-DUMMY-{suffix}"`, `"sk-DUMMY-{{suffix}}"`} {
		diag := model.LSPDiagnostic{Code: "SEC-001", Range: model.LSPRange{End: model.PositionAt(source, len(source))}}
		if action := BuildDeterministicFix("file:///app.py", []byte(source), diag); action != nil {
			t.Errorf("whole-string replacement would remove a template field in %s", source)
		}
	}
}

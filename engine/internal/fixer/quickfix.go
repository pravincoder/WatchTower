package fixer

import (
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

// BuildDeterministicFix returns an instant zero-LLM CodeAction quick fix for
// supported rules (SEC-001, SEC-002 torch.load, ML-002), or nil if none applies.
func BuildDeterministicFix(uri string, source []byte, diag model.LSPDiagnostic) *model.CodeAction {
	switch diag.Code {
	case "SEC-001":
		return &model.CodeAction{
			Title:       "Sentinel: Replace secret with os.environ.get()",
			Kind:        "quickfix",
			Diagnostics: []model.LSPDiagnostic{diag},
			Edit: &model.WorkspaceEdit{
				Changes: map[string][]model.TextEdit{
					uri: {
						{
							Range:   diag.Range,
							NewText: `os.environ.get("API_KEY", "")`,
						},
					},
				},
			},
		}

	case "SEC-002":
		if !strings.Contains(diag.Message, "torch.load") {
			return nil
		}
		endLine := diag.Range.End.Line
		endCol := diag.Range.End.Character
		if endCol == 0 {
			return nil
		}
		insertPos := model.LSPPosition{Line: endLine, Character: endCol - 1}
		return &model.CodeAction{
			Title:       "Sentinel: Add weights_only=True",
			Kind:        "quickfix",
			Diagnostics: []model.LSPDiagnostic{diag},
			Edit: &model.WorkspaceEdit{
				Changes: map[string][]model.TextEdit{
					uri: {
						{
							Range:   model.LSPRange{Start: insertPos, End: insertPos},
							NewText: ", weights_only=True",
						},
					},
				},
			},
		}

	case "ML-002":
		lines := strings.Split(string(source), "\n")
		defLine := int(diag.Range.Start.Line)
		if defLine >= len(lines) {
			defLine = len(lines) - 1
		}
		found := false
		for defLine >= 0 {
			trimmed := strings.TrimSpace(lines[defLine])
			if strings.HasPrefix(trimmed, "def ") || strings.HasPrefix(trimmed, "async def ") {
				found = true
				break
			}
			defLine--
		}
		if !found {
			return nil
		}

		rawLine := lines[defLine]
		indent := rawLine[:len(rawLine)-len(strings.TrimLeft(rawLine, " \t"))]
		insertPos := model.LSPPosition{Line: uint32(defLine), Character: 0}
		return &model.CodeAction{
			Title:       "Sentinel: Add @torch.inference_mode() decorator",
			Kind:        "quickfix",
			Diagnostics: []model.LSPDiagnostic{diag},
			Edit: &model.WorkspaceEdit{
				Changes: map[string][]model.TextEdit{
					uri: {
						{
							Range:   model.LSPRange{Start: insertPos, End: insertPos},
							NewText: indent + "@torch.inference_mode()\n",
						},
					},
				},
			},
		}

	default:
		return nil
	}
}

package rules

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// SecSecretsRule detects exposed .env files and hardcoded secrets in Python string literals.
type SecSecretsRule struct{}

func (r *SecSecretsRule) ID() string {
	return "SEC-001"
}

var knownSecretPrefixes = []string{"sk-", "ghp_", "AKIA"}

func (r *SecSecretsRule) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	base := filepath.Base(pf.Path)
	if strings.HasPrefix(base, ".env") {
		return []model.Diagnostic{
			{
				RuleID:   r.ID(),
				Category: model.CategorySecurity,
				Severity: model.SeverityCritical,
				FilePath: pf.Path,
				Range: model.Range{
					Start: model.Position{Line: 0, Column: 0},
					End:   model.Position{Line: 0, Column: 0},
				},
				Message:     fmt.Sprintf("Environment file %q may contain hardcoded secrets and should not be committed or exposed", base),
				CodeSnippet: base,
			},
		}, nil
	}

	if pf.Tree == nil {
		return nil, nil
	}

	var diags []model.Diagnostic
	const query = `(string) @str`
	err := parser.RunQuery(pf, query, func(captures map[string]*sitter.Node) {
		node, ok := captures["str"]
		if !ok {
			return
		}

		val := stripPythonStringQuotes(node.Utf8Text(pf.Source))
		if val == "" || isSlovakLocale(val) {
			return
		}

		reason := ""
		for _, prefix := range knownSecretPrefixes {
			if strings.HasPrefix(val, prefix) {
				reason = fmt.Sprintf("Hardcoded secret matching prefix %q detected", prefix)
				break
			}
		}

		if reason == "" && len(val) >= 20 && !strings.ContainsAny(val, " \t\r\n") {
			if entropy := shannonEntropy(val); entropy > 4.5 {
				reason = fmt.Sprintf("High-entropy string literal (entropy %.2f) may be a hardcoded secret", entropy)
			}
		}

		if reason != "" {
			diags = append(diags, model.Diagnostic{
				RuleID:      r.ID(),
				Category:    model.CategorySecurity,
				Severity:    model.SeverityCritical,
				FilePath:    pf.Path,
				Range:       nodeRange(node),
				Message:     reason,
				CodeSnippet: nodeSnippet(node, pf.Source),
			})
		}
	})
	if err != nil {
		return nil, err
	}

	return diags, nil
}

func shannonEntropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	counts := make(map[rune]int)
	total := 0
	for _, ch := range s {
		counts[ch]++
		total++
	}
	var entropy float64
	for _, count := range counts {
		p := float64(count) / float64(total)
		entropy -= p * math.Log2(p)
	}
	return entropy
}

// Slovak language tags share the sk- prefix with API keys.
func isSlovakLocale(value string) bool {
	return len(value) == 5 && strings.HasPrefix(value, "sk-") && value[3] >= 'A' && value[3] <= 'Z' && value[4] >= 'A' && value[4] <= 'Z'
}

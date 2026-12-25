package rules

import (
	"math"
	"path/filepath"
	"regexp"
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
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return environmentFindings(pf), nil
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

		reason := secretReason(node, pf.Source)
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

// Jinja-style substitutions inside ordinary strings are plain text to Tree-sitter.
var templateField = regexp.MustCompile(`\{\{\s*[a-zA-Z_][a-zA-Z_0-9.]*\s*\}\}`)

func secretReason(node *sitter.Node, src []byte) string {
	// Never join text across substitutions. The expression itself is code, and
	// the string query visits any quoted literals inside it independently.
	var parts []string
	dynamic := false
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		switch child.Kind() {
		case "interpolation":
			dynamic = true
		case "string_content":
			parts = append(parts, child.Utf8Text(src))
		}
	}
	if !dynamic {
		parts = []string{stripPythonStringQuotes(node.Utf8Text(src))}
	}
	for _, part := range parts {
		fields := templateField.Split(part, -1)
		for _, val := range fields {
			if val == "" || isSlovakLocale(val) {
				continue
			}
			for _, prefix := range knownSecretPrefixes {
				if strings.HasPrefix(val, prefix) && (!(dynamic || len(fields) > 1) || len(val) > len(prefix)) {
					return "This looks like an API key in your code\nAnyone who can read the code could use the key.\nIf it is real, move it to an environment variable. Replace the key if you already shared it."
				}
			}
			if len(val) >= 20 && !strings.ContainsAny(val, " \t\r\n") && shannonEntropy(val) > 4.5 {
				return "This value may be a secret\nThe mix of characters looks like a generated password or token. It could also be a public ID.\nCheck what the value is used for. If it grants access, read it from an environment variable."
			}
		}
	}
	return ""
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

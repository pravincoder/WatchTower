package rules

import (
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// nodeRange converts a Tree-sitter node's byte/point span into a 0-indexed model.Range.
func nodeRange(n *sitter.Node) model.Range {
	start := n.StartPosition()
	end := n.EndPosition()
	return model.Range{
		Start: model.Position{
			Line:   uint32(start.Row),
			Column: uint32(start.Column),
		},
		End: model.Position{
			Line:   uint32(end.Row),
			Column: uint32(end.Column),
		},
	}
}

// nodeSnippet returns a trimmed code snippet for the given node, capped for readability.
func nodeSnippet(n *sitter.Node, src []byte) string {
	text := strings.TrimSpace(n.Utf8Text(src))
	if len(text) > 160 {
		return text[:157] + "..."
	}
	return text
}

// hasDescendantKind reports whether node or any of its descendants has the given AST kind.
func hasDescendantKind(n *sitter.Node, kind string) bool {
	if n == nil {
		return false
	}
	if n.Kind() == kind {
		return true
	}
	count := n.ChildCount()
	for i := uint(0); i < count; i++ {
		if hasDescendantKind(n.Child(i), kind) {
			return true
		}
	}
	return false
}

// stripPythonStringQuotes removes leading string prefixes (f, r, b, u) and surrounding quotes.
func stripPythonStringQuotes(raw string) string {
	s := strings.TrimSpace(raw)
	for len(s) > 0 && (s[0] == 'f' || s[0] == 'F' || s[0] == 'r' || s[0] == 'R' || s[0] == 'b' || s[0] == 'B' || s[0] == 'u' || s[0] == 'U') {
		s = s[1:]
	}
	for _, q := range []string{`"""`, `'''`, `"`, `'`} {
		if len(s) >= 2*len(q) && strings.HasPrefix(s, q) && strings.HasSuffix(s, q) {
			return s[len(q) : len(s)-len(q)]
		}
	}
	return s
}

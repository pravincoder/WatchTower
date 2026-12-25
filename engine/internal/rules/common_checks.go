package rules

import (
	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

func warning(pf *parser.ParsedFile, n *sitter.Node, id, message string) model.Diagnostic {
	return model.Diagnostic{RuleID: id, FilePath: pf.Path, Severity: model.SeverityWarn, Category: model.CategoryStyle, Range: nodeRange(n), Message: message}
}

type literalIdentity struct{}

func (*literalIdentity) ID() string { return "PY-001" }
func (r *literalIdentity) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	if pf.Tree == nil {
		return nil, nil
	}
	var out []model.Diagnostic
	err := parser.RunQuery(pf, "(comparison_operator) @cmp", func(m map[string]*sitter.Node) {
		n := m["cmp"]
		for i := uint(1); i+1 < n.ChildCount(); i++ {
			op := n.Child(i)
			if op.Kind() != "is" && op.Kind() != "is not" {
				continue
			}
			for _, other := range []*sitter.Node{n.Child(i - 1), n.Child(i + 1)} {
				switch other.Kind() {
				case "integer", "float", "string":
					out = append(out, warning(pf, n, r.ID(), "This comparison checks identity instead of value\nTwo strings or numbers can have the same value but be different objects.\nUse == for equal values or != for different values."))
					return
				}
			}
		}
	})
	return out, err
}

type scriptChecks struct{}

func (*scriptChecks) ID() string { return "JS" }
func (*scriptChecks) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	var out []model.Diagnostic
	const query = `(binary_expression operator: ["==" "===" "!=" "!=="] @op) @comparison
 (if_statement condition: (parenthesized_expression (assignment_expression) @assignment))`
	err := parser.RunQuery(pf, query, func(m map[string]*sitter.Node) {
		if n := m["assignment"]; n != nil {
			out = append(out, warning(pf, n, "JS-002", "This if condition changes a value\nA single = assigns a value before testing it. That can send the code down the wrong branch.\nUse === to compare values. If the assignment is intentional, move it before the if statement."))
		} else if n := m["comparison"]; n != nil {
			for _, field := range []string{"left", "right"} {
				part := n.ChildByFieldName(field)
				if part == nil || (part.Utf8Text(pf.Source) != "NaN" && part.Utf8Text(pf.Source) != "Number.NaN") {
					continue
				}
				out = append(out, warning(pf, n, "JS-003", "This comparison cannot tell if a value is NaN\nNaN is never equal to itself, so a direct comparison gives the same result every time.\nUse Number.isNaN(value) to check for NaN or !Number.isNaN(value) for the opposite."))
				break
			}
		}
	})
	return out, err
}

package rules

import (
	"fmt"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// SecSQLiRule detects SQL injection risks in execute/executemany calls using f-strings or + concatenation.
type SecSQLiRule struct{}

func (r *SecSQLiRule) ID() string {
	return "SEC-003"
}

func (r *SecSQLiRule) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	if pf.Tree == nil {
		return nil, nil
	}

	var diags []model.Diagnostic
	const query = `
(call
  function: (attribute
    attribute: (identifier) @fn)
  arguments: (argument_list) @args) @call`

	err := parser.RunQuery(pf, query, func(captures map[string]*sitter.Node) {
		fnNode := captures["fn"]
		argsNode := captures["args"]
		callNode := captures["call"]
		if fnNode == nil || argsNode == nil || callNode == nil {
			return
		}

		fn := fnNode.Utf8Text(pf.Source)
		if fn != "execute" && fn != "executemany" {
			return
		}

		if argsNode.NamedChildCount() == 0 {
			return
		}
		firstArg := argsNode.NamedChild(0)
		if firstArg == nil {
			return
		}

		// Resolve a direct assignment in the same basic block only.
		if firstArg.Kind() == "identifier" {
			stmt := callNode
			for stmt.Parent() != nil && stmt.Parent().Kind() != "block" && stmt.Parent().Kind() != "module" {
				stmt = stmt.Parent()
			}
			for prev := stmt.PrevNamedSibling(); prev != nil; prev = prev.PrevNamedSibling() {
				if prev.Kind() == "comment" {
					continue
				}
				if prev.Kind() != "expression_statement" {
					break
				}
				assign := prev.NamedChild(0)
				if assign == nil || assign.Kind() != "assignment" {
					break
				}
				left := assign.ChildByFieldName("left")
				if left == nil || left.Kind() != "identifier" {
					break
				}
				if left.Utf8Text(pf.Source) == firstArg.Utf8Text(pf.Source) {
					firstArg = assign.ChildByFieldName("right")
					if firstArg == nil {
						return
					}
					break
				}
			}
		}
		vulnerable := false
		switch firstArg.Kind() {
		case "string":
			if hasDescendantKind(firstArg, "interpolation") {
				vulnerable = true
			}
		case "binary_operator":
			op := firstArg.ChildByFieldName("operator")
			if op != nil && op.Utf8Text(pf.Source) == "+" {
				vulnerable = true
			}
		}

		if !vulnerable {
			return
		}

		diags = append(diags, model.Diagnostic{
			RuleID:      r.ID(),
			Category:    model.CategorySecurity,
			Severity:    model.SeverityError,
			FilePath:    pf.Path,
			Range:       nodeRange(callNode),
			Message:     fmt.Sprintf("Values are mixed into the SQL query\nIf a value comes from a user, it could change what the database reads or updates.\nUse your database driver’s placeholders and pass the values separately to %s().", fn),
			CodeSnippet: nodeSnippet(callNode, pf.Source),
		})
	})
	if err != nil {
		return nil, err
	}

	return diags, nil
}

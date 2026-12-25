package rules

import (
	"fmt"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// MLLeakageRule detects .fit() or .fit_transform() calls before train_test_split() in the same scope.
type MLLeakageRule struct{}

func (r *MLLeakageRule) ID() string {
	return "ML-001"
}

func (r *MLLeakageRule) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	if pf.Tree == nil {
		return nil, nil
	}

	var diags []model.Diagnostic
	root := pf.Tree.RootNode()
	r.checkScope(root, pf, &diags)
	return diags, nil
}

type fitCall struct {
	node *sitter.Node
	name string
	line uint
}

func (r *MLLeakageRule) checkScope(scopeNode *sitter.Node, pf *parser.ParsedFile, diags *[]model.Diagnostic) {
	var fitCalls []fitCall
	var maxSplitLine uint
	hasSplit := false

	var walk func(n *sitter.Node, isScopeRoot bool)
	walk = func(n *sitter.Node, isScopeRoot bool) {
		if n == nil {
			return
		}

		// Recurse into nested function/class scopes independently instead of mixing scopes.
		if !isScopeRoot && (n.Kind() == "function_definition" || n.Kind() == "class_definition") {
			r.checkScope(n, pf, diags)
			return
		}

		if n.Kind() == "call" {
			fn := n.ChildByFieldName("function")
			if fn != nil {
				switch fn.Kind() {
				case "attribute":
					attr := fn.ChildByFieldName("attribute")
					if attr != nil {
						method := attr.Utf8Text(pf.Source)
						if method == "fit" || method == "fit_transform" {
							fitCalls = append(fitCalls, fitCall{
								node: n,
								name: method,
								line: n.StartPosition().Row,
							})
						}
					}
				case "identifier":
					if fn.Utf8Text(pf.Source) == "train_test_split" {
						line := n.StartPosition().Row
						if !hasSplit || line > maxSplitLine {
							maxSplitLine = line
							hasSplit = true
						}
					}
				}
			}
		}

		count := n.NamedChildCount()
		for i := uint(0); i < count; i++ {
			walk(n.NamedChild(i), false)
		}
	}

	walk(scopeNode, true)

	if !hasSplit {
		return
	}

	for _, fc := range fitCalls {
		if fc.line < maxSplitLine {
			*diags = append(*diags, model.Diagnostic{
				RuleID:      r.ID(),
				Category:    model.CategoryMLLeak,
				Severity:    model.SeverityWarn,
				FilePath:    pf.Path,
				Range:       nodeRange(fc.node),
				Message:     fmt.Sprintf(".%s() runs before the train/test split\nIf this step learns from the test data, your model can score better than it will on new data.\nSplit the data first. Fit on the training set only, then use transform() on the test set.", fc.name),
				CodeSnippet: nodeSnippet(fc.node, pf.Source),
			})
		}
	}
}

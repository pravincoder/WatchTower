package rules

import (
	"fmt"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// SecDeserRule detects unsafe deserialization calls (pickle, joblib, torch.load without weights_only=True).
type SecDeserRule struct{}

func (r *SecDeserRule) ID() string {
	return "SEC-002"
}

func (r *SecDeserRule) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	if pf.Tree == nil {
		return nil, nil
	}

	var diags []model.Diagnostic
	const query = `
(call
  function: (attribute
    object: (identifier) @mod
    attribute: (identifier) @fn)
  arguments: (argument_list) @args) @call`

	err := parser.RunQuery(pf, query, func(captures map[string]*sitter.Node) {
		modNode := captures["mod"]
		fnNode := captures["fn"]
		argsNode := captures["args"]
		callNode := captures["call"]
		if modNode == nil || fnNode == nil || argsNode == nil || callNode == nil {
			return
		}

		mod := modNode.Utf8Text(pf.Source)
		fn := fnNode.Utf8Text(pf.Source)

		isUnsafeTarget := (mod == "pickle" && (fn == "load" || fn == "loads")) ||
			(mod == "joblib" && fn == "load") ||
			(mod == "torch" && fn == "load")
		if !isUnsafeTarget {
			return
		}

		if hasWeightsOnlyTrue(argsNode, pf.Source) {
			return
		}

		diags = append(diags, model.Diagnostic{
			RuleID:      r.ID(),
			Category:    model.CategorySecurity,
			Severity:    model.SeverityCritical,
			FilePath:    pf.Path,
			Range:       nodeRange(callNode),
			Message:     fmt.Sprintf("Unsafe deserialization via %s.%s() without weights_only=True can lead to arbitrary code execution", mod, fn),
			CodeSnippet: nodeSnippet(callNode, pf.Source),
		})
	})
	if err != nil {
		return nil, err
	}

	return diags, nil
}

func hasWeightsOnlyTrue(args *sitter.Node, src []byte) bool {
	count := args.NamedChildCount()
	for i := uint(0); i < count; i++ {
		arg := args.NamedChild(i)
		if arg == nil || arg.Kind() != "keyword_argument" {
			continue
		}
		nameNode := arg.ChildByFieldName("name")
		valNode := arg.ChildByFieldName("value")
		if nameNode != nil && valNode != nil &&
			nameNode.Utf8Text(src) == "weights_only" &&
			valNode.Kind() == "true" {
			return true
		}
	}
	return false
}

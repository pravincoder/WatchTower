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

		if fn != "load" && fn != "loads" {
			return
		}
		mod = resolveModule(callNode, mod, pf.Source)
		isUnsafeTarget := (mod == "pickle" && (fn == "load" || fn == "loads")) ||
			(mod == "joblib" && fn == "load") ||
			(mod == "torch" && fn == "load")
		if !isUnsafeTarget {
			return
		}

		if mod == "torch" && hasWeightsOnlyTrue(argsNode, pf.Source) {
			return
		}

		message := fmt.Sprintf("%s.%s() can run code hidden in the data\nSomeone who controls that data could run commands on your computer.\nOnly load data from a source you trust. For simple data, use JSON instead.", mod, fn)
		if mod == "torch" {
			message = "torch.load() may run code from the model file\nSome PyTorch settings let a model file run commands on your computer.\nUse a trusted file and set weights_only=True when loading model weights."
		}
		diags = append(diags, model.Diagnostic{
			RuleID:      r.ID(),
			Category:    model.CategorySecurity,
			Severity:    model.SeverityCritical,
			FilePath:    pf.Path,
			Range:       nodeRange(callNode),
			Message:     message,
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

func resolveModule(call *sitter.Node, name string, src []byte) string {
	for n := call; n != nil; n = n.Parent() {
		parent := n.Parent()
		if parent == nil || (parent.Kind() != "module" && parent.Kind() != "block") {
			continue
		}
		for prev := n.PrevNamedSibling(); prev != nil; prev = prev.PrevNamedSibling() {
			if prev.Kind() == "expression_statement" {
				if expr := prev.NamedChild(0); expr != nil {
					if left := expr.ChildByFieldName("left"); left != nil && left.Utf8Text(src) == name {
						return ""
					}
				}
			}
			if prev.Kind() != "import_statement" {
				continue
			}
			for i := uint(0); i < prev.NamedChildCount(); i++ {
				item := prev.NamedChild(i)
				if item.Kind() == "aliased_import" && item.ChildByFieldName("alias").Utf8Text(src) == name {
					return item.ChildByFieldName("name").Utf8Text(src)
				}
				if item.Utf8Text(src) == name {
					return name
				}
			}
		}
	}
	return name
}

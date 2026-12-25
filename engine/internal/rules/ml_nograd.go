package rules

import (
	"fmt"
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// MLNoGradRule flags inference calls inside predict*/infer* functions missing torch.no_grad() or inference_mode().
type MLNoGradRule struct{}

func (r *MLNoGradRule) ID() string {
	return "ML-002"
}

func (r *MLNoGradRule) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	if pf.Tree == nil {
		return nil, nil
	}

	var diags []model.Diagnostic
	r.walkNode(pf.Tree.RootNode(), pf, &diags)
	return diags, nil
}

func (r *MLNoGradRule) walkNode(n *sitter.Node, pf *parser.ParsedFile, diags *[]model.Diagnostic) {
	if n == nil {
		return
	}

	if n.Kind() == "function_definition" {
		nameNode := n.ChildByFieldName("name")
		bodyNode := n.ChildByFieldName("body")
		if nameNode != nil && bodyNode != nil {
			fnName := nameNode.Utf8Text(pf.Source)
			if (strings.HasPrefix(fnName, "predict") || strings.HasPrefix(fnName, "infer")) &&
				!hasInferenceDecorator(n, pf.Source) {
				r.scanBody(bodyNode, fnName, false, pf, diags)
			}
		}
	}

	count := n.NamedChildCount()
	for i := uint(0); i < count; i++ {
		r.walkNode(n.NamedChild(i), pf, diags)
	}
}

func (r *MLNoGradRule) scanBody(n *sitter.Node, fnName string, inNoGrad bool, pf *parser.ParsedFile, diags *[]model.Diagnostic) {
	if n == nil {
		return
	}

	if n.Kind() == "with_statement" {
		if isNoGradWithStatement(n, pf.Source) {
			return
		}
	}

	// Do not descend into nested functions; walkNode handles them separately.
	if n.Kind() == "function_definition" {
		return
	}

	if n.Kind() == "call" && !inNoGrad && inferenceTarget(n, pf.Source) {
		*diags = append(*diags, model.Diagnostic{
			RuleID:      r.ID(),
			Category:    model.CategoryMLLeak,
			Severity:    model.SeverityWarn,
			FilePath:    pf.Path,
			Range:       nodeRange(n),
			Message:     fmt.Sprintf("%s() may use extra memory for predictions\nPyTorch may track calculations for training even when you only need a prediction.\nIf you don’t need gradients, add @torch.inference_mode() above the function or use a torch.no_grad() block around the model call.", fnName),
			CodeSnippet: nodeSnippet(n, pf.Source),
		})
	}

	count := n.NamedChildCount()
	for i := uint(0); i < count; i++ {
		r.scanBody(n.NamedChild(i), fnName, inNoGrad, pf, diags)
	}
}

func hasInferenceDecorator(fnNode *sitter.Node, src []byte) bool {
	parent := fnNode.Parent()
	if parent == nil || parent.Kind() != "decorated_definition" {
		return false
	}
	count := parent.NamedChildCount()
	for i := uint(0); i < count; i++ {
		child := parent.NamedChild(i)
		if child != nil && child.Kind() == "decorator" {
			text := child.Utf8Text(src)
			if strings.Contains(text, "inference_mode") || strings.Contains(text, "no_grad") {
				return true
			}
		}
	}
	return false
}

func isNoGradWithStatement(withNode *sitter.Node, src []byte) bool {
	count := withNode.NamedChildCount()
	for i := uint(0); i < count; i++ {
		child := withNode.NamedChild(i)
		if child != nil && child.Kind() == "with_clause" {
			text := child.Utf8Text(src)
			if strings.Contains(text, "no_grad") || strings.Contains(text, "inference_mode") {
				return true
			}
		}
	}
	return false
}

func inferenceTarget(n *sitter.Node, src []byte) bool {
	fn := n.ChildByFieldName("function")
	if fn == nil {
		return false
	}
	name := strings.ToLower(fn.Utf8Text(src))
	for _, part := range strings.Split(name, ".") {
		if strings.Contains(part, "model") || part == "net" || part == "network" || part == "forward" || part == "torch" || part == "encoder" || part == "decoder" {
			return true
		}
	}
	return false
}

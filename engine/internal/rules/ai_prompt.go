package rules

import (
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// AIPromptRule detects f-string interpolation into system prompts or system role messages.
type AIPromptRule struct{}

func (r *AIPromptRule) ID() string {
	return "AI-001"
}

func (r *AIPromptRule) Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error) {
	if pf.Tree == nil {
		return nil, nil
	}

	var diags []model.Diagnostic
	seen := make(map[uint]bool)

	addDiag := func(node *sitter.Node, msg string) {
		startByte := node.StartByte()
		if seen[startByte] {
			return
		}
		seen[startByte] = true
		diags = append(diags, model.Diagnostic{
			RuleID:      r.ID(),
			Category:    model.CategoryAIHygiene,
			Severity:    model.SeverityError,
			FilePath:    pf.Path,
			Range:       nodeRange(node),
			Message:     msg,
			CodeSnippet: nodeSnippet(node, pf.Source),
		})
	}

	// Case 1: Assignment to a variable containing "system_prompt"
	const assignQuery = `
(assignment
  left: (identifier) @var
  right: (string) @str)`
	if err := parser.RunQuery(pf, assignQuery, func(captures map[string]*sitter.Node) {
		varNode := captures["var"]
		strNode := captures["str"]
		if varNode == nil || strNode == nil {
			return
		}
		if strings.Contains(strings.ToLower(varNode.Utf8Text(pf.Source)), "system_prompt") &&
			hasDescendantKind(strNode, "interpolation") {
			addDiag(strNode, "Dynamic f-string interpolation into system_prompt variable risks prompt injection")
		}
	}); err != nil {
		return nil, err
	}

	// Case 2: Dictionary pair with key "system" and interpolated f-string value
	const pairQuery = `
(pair
  key: (string) @key
  value: (string) @val)`
	if err := parser.RunQuery(pf, pairQuery, func(captures map[string]*sitter.Node) {
		keyNode := captures["key"]
		valNode := captures["val"]
		if keyNode == nil || valNode == nil {
			return
		}
		if stripPythonStringQuotes(keyNode.Utf8Text(pf.Source)) == "system" &&
			hasDescendantKind(valNode, "interpolation") {
			addDiag(valNode, "Dynamic f-string interpolation in \"system\" prompt entry risks prompt injection")
		}
	}); err != nil {
		return nil, err
	}

	// Case 3: OpenAI/chat message dict {"role": "system", "content": f"..."}
	const dictQuery = `(dictionary) @dict`
	if err := parser.RunQuery(pf, dictQuery, func(captures map[string]*sitter.Node) {
		dictNode := captures["dict"]
		if dictNode == nil {
			return
		}
		hasSystemRole := false
		var contentFString *sitter.Node

		count := dictNode.NamedChildCount()
		for i := uint(0); i < count; i++ {
			pair := dictNode.NamedChild(i)
			if pair == nil || pair.Kind() != "pair" {
				continue
			}
			k := pair.ChildByFieldName("key")
			v := pair.ChildByFieldName("value")
			if k == nil || v == nil || k.Kind() != "string" || v.Kind() != "string" {
				continue
			}
			keyText := stripPythonStringQuotes(k.Utf8Text(pf.Source))
			valText := stripPythonStringQuotes(v.Utf8Text(pf.Source))
			if keyText == "role" && valText == "system" {
				hasSystemRole = true
			}
			if keyText == "content" && hasDescendantKind(v, "interpolation") {
				contentFString = v
			}
		}

		if hasSystemRole && contentFString != nil {
			addDiag(contentFString, "Dynamic f-string interpolation inside \"role\": \"system\" prompt risks prompt injection")
		}
	}); err != nil {
		return nil, err
	}

	return diags, nil
}

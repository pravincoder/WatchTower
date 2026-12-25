package fixer

import (
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// BuildDeterministicFix only edits syntax nodes matching the diagnostic exactly.
func BuildDeterministicFix(uri string, source []byte, diag model.LSPDiagnostic) *model.CodeAction {
	if !strings.HasSuffix(uri, ".py") {
		return nil
	}
	text := string(source)
	a, b, ok := model.ByteRange(text, diag.Range)
	if !ok || a == b {
		return nil
	}
	pf, err := parser.ParsePythonFile(uri, source)
	if err != nil {
		return nil
	}
	defer pf.Close()
	root := pf.Tree.RootNode()
	if root.HasError() {
		return nil
	}
	node := root.NamedDescendantForByteRange(uint(a), uint(b))
	if node == nil || int(node.StartByte()) != a || int(node.EndByte()) != b {
		return nil
	}
	var title, dependency string
	edit := model.TextEdit{Range: diag.Range}
	switch diag.Code {
	case "SEC-001":
		// Replacing a whole template would also discard its dynamic fields.
		if node.Kind() != "string" || strings.Contains(node.Utf8Text(source), "{") {
			return nil
		}
		title = "Replace secret with os.environ.get()"
		dependency = "os"
		edit.NewText = `os.environ.get("API_KEY", "")`
	case "SEC-002":
		if node.Kind() != "call" || !strings.Contains(diag.Message, "torch.load") {
			return nil
		}
		args := node.ChildByFieldName("arguments")
		if args == nil || args.Kind() != "argument_list" {
			return nil
		}
		title = "Add weights_only=True"
		var last, value *sitter.Node
		for i := uint(0); i < args.NamedChildCount(); i++ {
			arg := args.NamedChild(i)
			switch arg.Kind() {
			case "comment":
				continue
			case "dictionary_splat":
				return nil
			case "keyword_argument":
				if arg.ChildByFieldName("name").Utf8Text(source) == "weights_only" {
					if value != nil {
						return nil
					}
					value = arg.ChildByFieldName("value")
					if value.Kind() != "false" {
						return nil
					}
				}
			}
			last = arg
		}
		if last == nil {
			return nil
		}
		a = int(last.EndByte())
		b = a
		edit.NewText = ", weights_only=True"
		if value != nil {
			a = int(value.StartByte())
			b = int(value.EndByte())
			edit.NewText = "True"
		}
		edit.Range = model.LSPRange{Start: model.PositionAt(text, a), End: model.PositionAt(text, b)}
	case "ML-002":
		if node.Kind() != "call" {
			return nil
		}
		for node != nil && node.Kind() != "function_definition" {
			node = node.Parent()
		}
		if node == nil {
			return nil
		}
		title = "Add @torch.inference_mode() decorator"
		dependency = "torch"
		start := int(node.StartByte())
		a = strings.LastIndexByte(text[:start], '\n') + 1
		b = a
		pos := model.PositionAt(text, a)
		edit = model.TextEdit{Range: model.LSPRange{Start: pos, End: pos}, NewText: text[a:start] + "@torch.inference_mode()\n"}
	default:
		return nil
	}
	edits := []model.TextEdit{edit}
	candidate := text[:a] + edit.NewText + text[b:]
	// Insert before the enclosing module statement, preserving any docstring and future imports.
	if dependency != "" {
		top := node
		for top.Parent() != nil && top.Parent().Kind() != "module" {
			top = top.Parent()
		}
		if !importedBefore(top, dependency, source) {
			offset := strings.LastIndexByte(text[:top.StartByte()], '\n') + 1
			line := "import " + dependency + "\n"
			pos := model.PositionAt(text, offset)
			if offset == a {
				edits[0].NewText = line + edit.NewText
			} else {
				edits = append(edits, model.TextEdit{Range: model.LSPRange{Start: pos, End: pos}, NewText: line})
			}
			candidate = candidate[:offset] + line + candidate[offset:]
		}
	}
	checked, err := parser.ParsePythonFile(uri, []byte(candidate))
	if err != nil {
		return nil
	}
	defer checked.Close()
	if checked.Tree.RootNode().HasError() {
		return nil
	}
	return &model.CodeAction{Title: "Sentinel: " + title, Kind: "quickfix", Diagnostics: []model.LSPDiagnostic{diag}, Edit: &model.WorkspaceEdit{Changes: map[string][]model.TextEdit{uri: edits}}}
}

func importedBefore(top *sitter.Node, name string, source []byte) bool {
	for n := top.PrevNamedSibling(); n != nil; n = n.PrevNamedSibling() {
		if n.Kind() == "import_statement" {
			for i := uint(0); i < n.NamedChildCount(); i++ {
				if n.NamedChild(i).Utf8Text(source) == name {
					return true
				}
			}
		}
	}
	return false
}

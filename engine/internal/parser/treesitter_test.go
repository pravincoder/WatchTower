package parser

import (
	"os"
	"path/filepath"
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestParseVulnerableSample(t *testing.T) {
	samplePath := filepath.Join("..", "..", "..", "testdata", "vulnerable_sample.py")
	src, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", samplePath, err)
	}

	pf, err := ParsePythonFile(samplePath, src)
	if err != nil {
		t.Fatalf("ParsePythonFile failed: %v", err)
	}
	defer pf.Close()

	if pf.Tree.RootNode().HasError() {
		t.Fatalf("expected no syntax errors in %s", samplePath)
	}

	var funcNames []string
	query := `(function_definition name: (identifier) @fn_name)`
	err = RunQuery(pf, query, func(captures map[string]*sitter.Node) {
		if node, ok := captures["fn_name"]; ok {
			funcNames = append(funcNames, node.Utf8Text(pf.Source))
		}
	})
	if err != nil {
		t.Fatalf("RunQuery failed: %v", err)
	}

	expected := []string{
		"load_user_session",
		"get_user_by_name",
		"build_messages",
		"train_pipeline",
		"predict",
	}
	if len(funcNames) != len(expected) {
		t.Fatalf("expected %d functions %v, got %d (%v)", len(expected), expected, len(funcNames), funcNames)
	}
	for i, name := range expected {
		if funcNames[i] != name {
			t.Errorf("function[%d]: expected %q, got %q", i, name, funcNames[i])
		}
	}
}

package parser

import (
	"fmt"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

// ParsedFile holds a parsed Python source file and its Tree-sitter AST.
type ParsedFile struct {
	Path   string
	Source []byte
	Tree   *sitter.Tree
	Lang   *sitter.Language
}

// Close frees the underlying C memory for the Tree-sitter syntax tree.
func (pf *ParsedFile) Close() {
	if pf != nil && pf.Tree != nil {
		pf.Tree.Close()
		pf.Tree = nil
	}
}

// ParsePythonFile parses Python source bytes into a ParsedFile.
// Each call creates its own Parser instance so it is safe to call concurrently.
func ParsePythonFile(path string, source []byte) (*ParsedFile, error) {
	lang := sitter.NewLanguage(python.Language())
	p := sitter.NewParser()
	defer p.Close()

	if err := p.SetLanguage(lang); err != nil {
		return nil, fmt.Errorf("set python language: %w", err)
	}

	tree := p.Parse(source, nil)
	if tree == nil {
		return nil, fmt.Errorf("failed to parse %s", path)
	}

	return &ParsedFile{
		Path:   path,
		Source: source,
		Tree:   tree,
		Lang:   lang,
	}, nil
}

// RunQuery compiles an S-expression query and invokes handler for each match
// with a map of capture name to *sitter.Node.
func RunQuery(pf *ParsedFile, scmQuery string, handler func(captures map[string]*sitter.Node)) error {
	if pf == nil || pf.Tree == nil {
		return fmt.Errorf("cannot run query on nil parsed file")
	}

	q, qErr := sitter.NewQuery(pf.Lang, scmQuery)
	if qErr != nil {
		return qErr
	}
	defer q.Close()

	qc := sitter.NewQueryCursor()
	defer qc.Close()

	captureNames := q.CaptureNames()
	matches := qc.Matches(q, pf.Tree.RootNode(), pf.Source)

	for {
		match := matches.Next()
		if match == nil {
			break
		}

		captures := make(map[string]*sitter.Node, len(match.Captures))
		for i := range match.Captures {
			c := match.Captures[i]
			if int(c.Index) < len(captureNames) {
				node := c.Node
				captures[captureNames[c.Index]] = &node
			}
		}
		handler(captures)
	}

	return nil
}

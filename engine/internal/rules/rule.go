package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	"github.com/pravincoder/sentinel-vscode/engine/internal/walker"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Rule defines a deterministic static analysis check over a parsed file.
type Rule interface {
	ID() string
	Evaluate(pf *parser.ParsedFile) ([]model.Diagnostic, error)
}

// Engine runs a set of Rules concurrently across workspace files.
type Engine struct {
	rules      []Rule
	production bool
	workers    int
}

// NewEngine creates an Engine with the given rules and a bounded worker pool
// sized to runtime.NumCPU().
func NewEngine(rules []Rule) *Engine {
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	return &Engine{
		rules:   rules,
		workers: workers,
	}
}

// NewDefaultEngine creates an Engine configured with all built-in Sentinel rules.
func NewDefaultEngine() *Engine {
	return NewEnvironmentEngine(os.Getenv("WATCHTOWER_ENVIRONMENT"))
}

func NewEnvironmentEngine(mode string) *Engine {
	e := NewEngine(DefaultRules())
	e.production = mode == "production"
	return e
}

// DefaultRules includes language-specific checks selected in ScanBytes.
func DefaultRules() []Rule {
	return []Rule{
		&SecSecretsRule{},
		&SecDeserRule{},
		&SecSQLiRule{},
		&AIPromptRule{},
		&MLLeakageRule{},
		&MLNoGradRule{}, &literalIdentity{}, &scriptChecks{},
	}
}

type fileResult struct {
	diagnostics []model.Diagnostic
	err         error
}

// ScanFiles evaluates all rules across the provided file paths in parallel
// and returns diagnostics sorted deterministically by FilePath and Range.Start.Line.
func (e *Engine) ScanFiles(paths []string) ([]model.Diagnostic, error) {
	if len(paths) == 0 {
		return []model.Diagnostic{}, nil
	}

	pathCh := make(chan string, len(paths))
	resCh := make(chan fileResult, len(paths))

	var wg sync.WaitGroup
	numWorkers := e.workers
	if len(paths) < numWorkers {
		numWorkers = len(paths)
	}

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range pathCh {
				diags, err := e.scanFile(path)
				resCh <- fileResult{diagnostics: diags, err: err}
			}
		}()
	}

	for _, p := range paths {
		pathCh <- p
	}
	close(pathCh)

	wg.Wait()
	close(resCh)

	all := make([]model.Diagnostic, 0)
	for res := range resCh {
		if res.err != nil {
			return nil, res.err
		}
		all = append(all, res.diagnostics...)
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].FilePath != all[j].FilePath {
			return all[i].FilePath < all[j].FilePath
		}
		if all[i].Range.Start.Line != all[j].Range.Start.Line {
			return all[i].Range.Start.Line < all[j].Range.Start.Line
		}
		if all[i].Range.Start.Column != all[j].Range.Start.Column {
			return all[i].Range.Start.Column < all[j].Range.Start.Column
		}
		return all[i].RuleID < all[j].RuleID
	})

	return all, nil
}

func (e *Engine) scanFile(path string) ([]model.Diagnostic, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return e.ScanBytes(path, src)
}

// ScanBytes evaluates all rules against an in-memory file buffer.
func (e *Engine) ScanBytes(path string, src []byte) ([]model.Diagnostic, error) {
	var pf *parser.ParsedFile
	var err error
	base := filepath.Base(path)
	script := walker.IsScript(base) && !strings.HasPrefix(base, ".env")
	if script {
		pf, err = parser.ParseScript(path, src)
		if err != nil {
			return nil, err
		}
		defer pf.Close()
	} else if strings.HasPrefix(base, ".env") {
		pf = &parser.ParsedFile{
			Path:   path,
			Source: src,
		}
	} else {
		pf, err = parser.ParsePythonFile(path, src)
		if err != nil {
			return nil, err
		}
		defer pf.Close()
	}

	var diags []model.Diagnostic
	lines := strings.Split(string(src), "\n")
	if script {
		// Only real line comments can suppress a script finding.
		lines = make([]string, len(lines))
		err = parser.RunQuery(pf, "(comment) @comment", func(m map[string]*sitter.Node) {
			n := m["comment"]
			if text := n.Utf8Text(src); strings.HasPrefix(text, "// sentinel-ignore") {
				lines[n.StartPosition().Row] = "#" + text[2:]
			}
		})
		if err != nil {
			return nil, err
		}
	}
	for _, r := range e.rules {
		_, scriptOnly := r.(*scriptChecks)
		if script != scriptOnly && r.ID() != "SEC-001" {
			continue
		}
		found, err := r.Evaluate(pf)
		if err != nil {
			return nil, err
		}
		for _, d := range found {
			if isIgnoredDiagnostic(lines, d) {
				continue
			}
			diags = append(diags, d)
		}
	}
	extra, err := e.readiness(pf, script)
	if err != nil {
		return nil, err
	}
	for _, d := range extra {
		if !isIgnoredDiagnostic(lines, d) {
			diags = append(diags, d)
		}
	}
	return diags, nil
}

func isIgnoredDiagnostic(lines []string, d model.Diagnostic) bool {
	lineIdx := int(d.Range.Start.Line)
	if lineIdx < 0 || lineIdx >= len(lines) {
		return false
	}
	if lineHasSentinelIgnore(lines[lineIdx], d.RuleID) {
		return true
	}
	if lineIdx > 0 && lineHasSentinelIgnore(lines[lineIdx-1], d.RuleID) {
		return true
	}
	return false
}

func lineHasSentinelIgnore(line, ruleID string) bool {
	idx := strings.Index(line, "# sentinel-ignore")
	if idx < 0 {
		return false
	}
	rest := strings.TrimSpace(line[idx+len("# sentinel-ignore"):])
	if rest == "" || !strings.HasPrefix(rest, ":") {
		return true
	}
	target := strings.TrimSpace(strings.TrimPrefix(rest, ":"))
	if target == "" {
		return true
	}
	for _, tok := range strings.FieldsFunc(target, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	}) {
		if strings.EqualFold(tok, ruleID) {
			return true
		}
	}
	return false
}

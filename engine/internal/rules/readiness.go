package rules

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Empty severity disables a check in that mode. Existing security rules
// run independently and keep their original severity.
type policy struct {
	dev, prod model.Severity
	message   string
}

const warn = model.SeverityWarn
const failure = model.SeverityError

var policies = map[string]policy{
	"JS-001":  {"", warn, "A debugger statement is still in the code\nThis can pause the app when developer tools are open.\nRemove the debugger statement when you finish testing."},
	"REL-001": {warn, warn, "This error is silently ignored\nThe program can continue even if the operation failed.\nHandle the failure or explain in a comment why it is safe to ignore."},
	"REL-002": {warn, warn, "This request has no timeout\nIf the server stops responding, the program could wait indefinitely.\nPass a timeout to requests or set a limit in the calling code."},
	"REL-003": {warn, warn, "This path points to one user’s computer\nOther machines may store the file somewhere else.\nBuild the path from the project folder or a configurable location."},
	"REL-004": {warn, failure, "An unfinished function reports success\nThe function promises success even though a TODO marks the work as incomplete.\nImplement the missing step or return an explicit failure."},
	"DEP-001": {"", warn, "This API address points to localhost\nIn a browser, localhost means the visitor’s own computer. A hosted API may be unreachable there.\nUse the deployed API address or a relative URL. Keep localhost only for an intentional local service."},
	"DEP-002": {"", failure, "Debug mode is enabled\nA public app may show internal details when something fails.\nTurn off debug mode in the deployed configuration."},
	"DEP-003": {"", warn, "The app is set to use mock data\nUsers may see sample results instead of live data.\nDisable the mock switch and verify the live data source."},
	"DEP-004": {"", warn, "The API address is empty\nRequests may go to the wrong server unless another setting supplies the address.\nCheck the deployment settings or use an explicit relative path."},
}

func localContext(path string) bool {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(path)), "/")
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "tests", "test", "__tests__", "fixtures", "docs", "examples", "development", "mocks", "local", "electron":
			return true
		}
	}
	file := "." + parts[len(parts)-1] + "."
	for _, token := range []string{".test.", ".spec.", ".stories.", ".dev.", ".development.", ".local.", ".mock.", ".example.", ".test_", "_test.", ".docker.", ".ollama."} {
		if strings.Contains(file, token) {
			return true
		}
	}
	return false
}

func (e *Engine) readiness(pf *parser.ParsedFile, script bool) ([]model.Diagnostic, error) {
	if pf.Tree == nil || localContext(pf.Path) {
		return nil, nil
	}
	var result []model.Diagnostic
	add := func(id string, n *sitter.Node) {
		p := policies[id]
		level := p.dev
		if e.production {
			level = p.prod
		}
		if level == "" {
			return
		}
		d := warning(pf, n, id, p.message)
		d.Severity = level
		result = append(result, d)
	}
	query := `(except_clause (block) @handler)
 (call function: (_) @fn arguments: (argument_list) @args) @call
 (assignment left: (identifier) @name right: (_) @value)
 (function_definition body: (block) @body)`
	if script {
		query = `(catch_clause body: (statement_block) @handler)
 (call_expression function: (_) @fn arguments: (arguments) @args) @call
 (variable_declarator name: (identifier) @name value: (_) @value)
 (debugger_statement) @debug
 (function_declaration body: (statement_block) @body)
 (arrow_function body: (statement_block) @body)`
	}
	src := pf.Source
	err := parser.RunQuery(pf, query, func(m map[string]*sitter.Node) {
		if n := m["debug"]; n != nil {
			add("JS-001", n)
		}
		if n := m["handler"]; n != nil && !n.HasError() {
			if script && n.NamedChildCount() == 0 {
				add("REL-001", n.Parent())
			}
			if !script && n.NamedChildCount() == 1 && n.NamedChild(0).Kind() == "pass_statement" && !hasDescendantKind(n.Parent(), "comment") {
				add("REL-001", n.Parent())
			}
		}
		if n := m["body"]; n != nil {
			todo := false
			for i := uint(0); i < n.Parent().NamedChildCount(); i++ {
				child := n.Parent().NamedChild(i)
				if child.Kind() == "comment" && strings.Contains(strings.ToUpper(child.Utf8Text(src)), "TODO") {
					todo = true
				}
			}
			for i := uint(0); i < n.NamedChildCount(); i++ {
				child := n.NamedChild(i)
				if child.Kind() == "comment" {
					todo = todo || strings.Contains(strings.ToUpper(child.Utf8Text(src)), "TODO")
					continue
				}
				if child.Kind() != "return_statement" || (strings.TrimSuffix(child.Utf8Text(src), ";") != "return true" && child.Utf8Text(src) != "return True") {
					return
				}
				if todo {
					add("REL-004", child)
				}
				return
			}
		}
		if name := m["name"]; name != nil {
			key := strings.ToLower(strings.ReplaceAll(name.Utf8Text(src), "_", ""))
			value := m["value"]
			if value.Kind() == "true" {
				switch key {
				case "debug", "debugmode":
					add("DEP-002", value)
				case "usemockdata", "usemocks", "mockenabled", "usemockapi":
					add("DEP-003", value)
				}
			}
			if value.Kind() == "string" {
				v := strings.Trim(value.Utf8Text(src), "'\"")
				if key == "apiurl" || key == "apibaseurl" || key == "apiendpoint" {
					if v == "" {
						add("DEP-004", value)
					} else if loopback(v) {
						add("DEP-001", value)
					}
				}
				if strings.HasSuffix(key, "path") || strings.HasSuffix(key, "dir") {
					if personal(v) {
						add("REL-003", value)
					}
				}
			}
		}
		if fn := m["fn"]; fn != nil {
			name := fn.Utf8Text(src)
			args := m["args"]
			if !script && strings.HasPrefix(name, "requests.") {
				switch name {
				case "requests.get", "requests.post", "requests.put", "requests.delete", "requests.patch", "requests.head", "requests.request":
					for i := uint(0); i < args.NamedChildCount(); i++ {
						arg := args.NamedChild(i)
						if arg.Kind() == "dictionary_splat" {
							return
						}
						if k := arg.ChildByFieldName("name"); k != nil && k.Utf8Text(src) == "timeout" {
							return
						}
					}
					if !args.HasError() {
						add("REL-002", fn)
					}
				}
			}
			if !script && name == "app.run" {
				for i := uint(0); i < args.NamedChildCount(); i++ {
					arg := args.NamedChild(i)
					if k, v := arg.ChildByFieldName("name"), arg.ChildByFieldName("value"); k != nil && v != nil && k.Utf8Text(src) == "debug" && v.Kind() == "true" {
						add("DEP-002", arg)
					}
				}
			}
			if arg := args.NamedChild(0); arg != nil && arg.Kind() == "string" {
				v := strings.Trim(arg.Utf8Text(src), "'\"")
				if script && (name == "fetch" || name == "window.fetch" || name == "axios.get" || name == "axios.post") && loopback(v) {
					add("DEP-001", arg)
				}
				if (name == "open" || name == "Path" || name == "fs.readFile" || name == "fs.readFileSync") && personal(v) {
					add("REL-003", arg)
				}
			}
		}
	})
	return result, err
}

func personal(v string) bool {
	v = strings.ReplaceAll(strings.ToLower(v), "\\\\", "/")
	v = strings.ReplaceAll(v, "\\", "/")
	return strings.HasPrefix(v, "/users/") || strings.HasPrefix(v, "/home/") || strings.HasPrefix(v, "c:/users/")
}
func loopback(v string) bool {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Port() == "11434" || u.Port() == "1234" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

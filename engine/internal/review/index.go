package review

import (
	"crypto/sha256"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	"github.com/pravincoder/sentinel-vscode/engine/internal/rules"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

type symbol struct {
	Location
	name, signature string
	digest          [32]byte
	required        int
}
type call struct {
	Location
	name     string
	supplied int
}
type index struct {
	before, after map[string]symbol
	imports       map[string]map[string]string
	calls         []call
	engine        *rules.Engine
	bodies        map[[32]byte][]Location
}

func newIndex() *index {
	return &index{bodies: map[[32]byte][]Location{}, before: map[string]symbol{}, after: map[string]symbol{}, imports: map[string]map[string]string{}, engine: rules.NewDefaultEngine()}
}

func isTest(p string) bool {
	base := path.Base(p)
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || strings.Contains("/"+p, "/tests/")
}

func (c *Change) add(line int, kind, message string) {
	c.Issues = append(c.Issues, Issue{Location{c.File, line}, kind, message})
}

func (idx *index) parse(file string, src []byte, c *Change, old bool, r *Report) {
	pf, err := parser.ParsePythonFile(file, src)
	if err != nil {
		r.Warnings = append(r.Warnings, file+": parse failed")
		return
	}
	defer pf.Close()
	root := pf.Tree.RootNode()
	if root.HasError() {
		r.Warnings = append(r.Warnings, file+": incomplete syntax, references may be missing")
	}
	if !old {
		idx.imports[file] = map[string]string{}
	}
	if c != nil {
		ds, err := idx.engine.ScanBytes(file, src)
		if err != nil {
			r.Warnings = append(r.Warnings, file+": static analysis failed")
		}
		for _, d := range ds {
			line := int(d.Range.Start.Line) + 1
			if c.lines[line] {
				c.add(line, d.RuleID, d.Message)
			}
		}
	}
	var visit func(*sitter.Node, string)
	visit = func(n *sitter.Node, scope string) {
		line := int(n.StartPosition().Row) + 1
		text := func(x *sitter.Node) string {
			if x == nil {
				return ""
			}
			return x.Utf8Text(src)
		}
		field := func(key string) string { return text(n.ChildByFieldName(key)) }
		switch n.Kind() {
		case "class_definition", "function_definition":
			name := scope + field("name")
			sig := field("parameters") + field("superclasses")
			if n.Kind() == "class_definition" {
				sig = "class " + name + sig
			}
			if ret := field("return_type"); ret != "" {
				sig += " -> " + ret
			}
			node := n
			if parent := n.Parent(); parent != nil && parent.Kind() == "decorated_definition" {
				node = parent
			}
			def := symbol{Location: Location{file, line}, name: name, signature: sig, digest: sha256.Sum256([]byte(text(node))), required: -1}
			if node == n && scope == "" && n.Kind() == "function_definition" {
				def.required = simpleArity(n.ChildByFieldName("parameters"), true)
			}
			if !old && n.Kind() == "function_definition" {
				body := field("body")
				if strings.Count(body, "\n") >= 3 {
					hash := sha256.Sum256([]byte(body))
					idx.bodies[hash] = append(idx.bodies[hash], def.Location)
				}
			}
			if old {
				idx.before[file+"#"+name] = def
			} else {
				idx.after[file+"#"+name] = def
			}
			scope = name + "."
		case "call":
			if !old {
				idx.calls = append(idx.calls, call{Location{file, line}, field("function"), simpleArity(n.ChildByFieldName("arguments"), false)})
			}
		case "import_statement", "import_from_statement":
			if !old {
				module := field("module_name")
				if strings.HasPrefix(module, ".") {
					dir := path.Dir(file)
					tail := strings.TrimLeft(module, ".")
					for i := 1; i < len(module)-len(tail); i++ {
						dir = path.Dir(dir)
					}
					module = strings.Trim(strings.ReplaceAll(dir, "/", ".")+"."+tail, ".")
				}
				for i := uint(0); i < n.NamedChildCount(); i++ {
					child := n.NamedChild(i)
					if child.Kind() != "aliased_import" && child.Kind() != "dotted_name" {
						continue
					}
					name, alias := text(child), ""
					if child.Kind() == "aliased_import" {
						name = text(child.ChildByFieldName("name"))
						alias = text(child.ChildByFieldName("alias"))
					} else if name == module {
						continue
					}
					if alias == "" {
						alias = name
						if module == "" {
							alias, _, _ = strings.Cut(name, ".")
							name = alias
						}
					}
					if module != "" {
						name = strings.TrimRight(module, ".") + "." + name
					}
					idx.imports[file][alias] = name
				}
			}
		}
		if c != nil && c.lines[line] {
			switch n.Kind() {
			case "ERROR":
				c.add(line, "Syntax", "Python cannot read this line\nThe file may fail to run.\nCheck this line and the one above for missing quotes, brackets or a colon.")
			case "except_clause":
				if strings.HasPrefix(strings.TrimSpace(text(n)), "except:") {
					c.add(line, "Error handling", "This except block catches every error\nIt can hide bugs and even prevent Ctrl+C from stopping the program.\nCatch only the errors you expect, such as ValueError for invalid input.")
				}
			case "default_parameter", "typed_default_parameter":
				if v := n.ChildByFieldName("value"); v != nil && (v.Kind() == "list" || v.Kind() == "dictionary" || v.Kind() == "set") {
					c.add(line, "Shared default", "Calls to this function share the same default value\nChanges made during one call can affect the next call.\nUse None as the default and create a fresh value inside the function when needed.")
				}
			}
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			visit(n.NamedChild(i), scope)
		}
	}
	visit(root, "")
}

// Resolve explicit imports first. A method call on an unknown receiver is
// deliberately labelled as a possibility, never a confirmed type match.
func (idx *index) match(def symbol, use call) (string, bool) {
	module := strings.TrimSuffix(strings.TrimSuffix(strings.ReplaceAll(def.File, "/", "."), ".py"), ".__init__")
	name, rest, _ := strings.Cut(use.name, ".")
	if imported, ok := idx.imports[use.File][name]; ok {
		if rest != "" {
			imported += "." + rest
		}
		if strings.HasSuffix("."+module+"."+def.name, "."+strings.TrimLeft(imported, ".")) {
			return "Imported call", true
		}
		return "", false
	}
	if def.File == use.File && use.name == def.name {
		return "Same file", true
	}
	if strings.Contains(def.name, ".") && strings.Contains(use.name, ".") && path.Base(strings.ReplaceAll(use.name, ".", "/")) == path.Base(strings.ReplaceAll(def.name, ".", "/")) {
		return "Possible method call", true
	}
	return "", false
}

func (idx *index) finish(r *Report) {
	changed := map[string]*Change{}
	for _, c := range r.Changes {
		changed[c.File] = c
	}
	for _, locations := range idx.bodies {
		if len(locations) < 2 {
			continue
		}
		for i, loc := range locations {
			c := changed[loc.File]
			if c == nil || !c.lines[loc.Line] {
				continue
			}
			other := locations[(i+1)%len(locations)]
			c.add(loc.Line, "Duplicate body", fmt.Sprintf("Two functions have the same code\nA fix here may also be needed in %s at line %d.\nIf both functions should always behave the same way, move the shared code into one helper.", other.File, other.Line))
		}
	}
	calls := map[string][]call{}
	for _, use := range idx.calls {
		key := use.name
		if imp, ok := idx.imports[use.File][key]; ok {
			key = imp
		}
		leaf := key[strings.LastIndex(key, ".")+1:]
		calls[leaf] = append(calls[leaf], use)
	}
	keys := map[string]bool{}
	for k := range idx.before {
		keys[k] = true
	}
	for k, s := range idx.after {
		if changed[s.File] != nil {
			keys[k] = true
		}
	}
	var ordered []string
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)
	for _, key := range ordered {
		prev, was := idx.before[key]
		def, now := idx.after[key]
		status := "Body changed"
		switch {
		case !now:
			def = prev
			status = "Removed"
		case !was:
			status = "Added"
		case prev.digest == def.digest:
			continue
		case prev.signature != def.signature:
			status = "Signature changed"
		}
		impact := &Impact{Location: def.Location, Name: def.name, Status: status, Before: prev.signature}
		if now {
			impact.After = def.signature
		}
		tested := false
		for _, use := range calls[def.name[strings.LastIndex(def.name, ".")+1:]] {
			if note, ok := idx.match(def, use); ok {
				if status == "Signature changed" && use.supplied >= 0 && use.supplied >= prev.required && prev.required >= 0 && use.supplied < def.required {
					note = fmt.Sprintf("Check arguments · %d passed, %d required", use.supplied, def.required)
				}
				test := isTest(use.File)
				tested = tested || (test && note != "Possible method call")
				impact.References = append(impact.References, Reference{use.Location, test, note})
			}
		}
		if now && !tested && !isTest(def.File) && !strings.HasPrefix(def.signature, "class ") {
			changed[def.File].add(def.Line, "Test suggestion", fmt.Sprintf("No direct test call found for %s. Check indirect coverage or add a focused test.", def.name))
		}
		r.Impacts = append(r.Impacts, impact)
	}
}

// Return -1 when a static argument count could be misleading.
func simpleArity(list *sitter.Node, parameters bool) int {
	if list == nil || list.HasError() || list.Kind() == "generator_expression" {
		return -1
	}
	count := 0
	for i := uint(0); i < list.NamedChildCount(); i++ {
		kind := list.NamedChild(i).Kind()
		if kind == "comment" {
			continue
		}
		if parameters {
			switch kind {
			case "identifier", "typed_parameter":
				if child := list.NamedChild(i).NamedChild(0); child != nil && (child.Kind() == "list_splat_pattern" || child.Kind() == "dictionary_splat_pattern") {
					return -1
				}
			case "default_parameter", "typed_default_parameter":
				continue
			default:
				return -1
			}
		} else if kind == "keyword_argument" || kind == "list_splat" || kind == "dictionary_splat" {
			return -1
		}
		count++
	}
	return count
}

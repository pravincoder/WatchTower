package rules

import "testing"

func TestReassignedNames(t *testing.T) {
	engine := NewEngine(DefaultRules())
	for _, source := range []string{
		"import pickle as p\np = other\np.loads(data)",
		"query=f'hello {name}'\nquery='SELECT 1'\ncursor.execute(query)",
		"def predict_total(values):\n    return sum(values)",
	} {
		ds, err := engine.ScanBytes("example.py", []byte(source))
		if err != nil || len(ds) != 0 {
			t.Errorf("%q yielded %+v, %v", source, ds, err)
		}
	}
}

func TestLanguageRouting(t *testing.T) {
	e := NewEnvironmentEngine("production")
	for _, tc := range []struct{ file, source, code string }{
		{"a.tsx", "const view = (n: number) => <b>{n !== Number.NaN}</b>", "JS-003"},
		{"a.jsx", "if (ready = true) render(<App />)", "JS-002"},
		{"a.py", "if x is not 0: pass", "PY-001"},
		{"a.js", "debugger;", "JS-001"},
		{"a.ts", "const key: string = 'sk-DUMMY'", "SEC-001"},
	} {
		ds, err := e.ScanBytes(tc.file, []byte(tc.source))
		if err != nil || len(ds) != 1 || ds[0].RuleID != tc.code {
			t.Errorf("%s: %v %+v", tc.file, err, ds)
		}
	}
}

package rules

import (
	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"testing"
)

func TestReadiness(t *testing.T) {
	for _, tc := range []struct{ path, source, dev, prod string }{
		{"client.ts", "fetch('http://localhost:3000/api')", "", "DEP-001"},
		{"main.py", "DEBUG = True", "", "DEP-002"},
		{"main.py", "app.run(debug=True)", "", "DEP-002"},
		{"app.jsx", "const useMockData = true", "", "DEP-003"},
		{"app.js", "const apiBaseUrl = ''", "", "DEP-004"},
		{"app.js", "try { save() } catch (e) {}", "REL-001", "REL-001"},
		{"app.py", "try:\n save()\nexcept Exception:\n pass", "REL-001", "REL-001"},
		{"app.py", "requests.get(url)", "REL-002", "REL-002"},
		{"app.py", "requests.get(url,timeout=5)", "", ""},
		{"app.py", "open('/Users/example/a.csv')", "REL-003", "REL-003"},
		{"app.py", "def pay():\n # TODO implement\n return True", "REL-004", "REL-004"},
		{"app.js", "function pay(){/* TODO implement */return true;}", "REL-004", "REL-004"},
		{"app.test.ts", "debugger;", "", ""},
		{"app.js", "fetch('http://localhost:11434/api')", "", ""},
		{"app.js", "try { save() } catch { /* expected */ }", "", ""},
		{"app.dev.js", "fetch('http://localhost/api')", "", ""},
		{"app.js", "// sentinel-ignore: DEP-001\nfetch('http://localhost/api')", "", ""},
		{"tests/app.js", "const token='sk-DUMMY'", "SEC-001", "SEC-001"},
	} {
		for mode, want := range map[string]string{"development": tc.dev, "production": tc.prod} {
			ds, err := NewEnvironmentEngine(mode).ScanBytes(tc.path, []byte(tc.source))
			if err != nil || (want == "" && len(ds) > 0) || (want != "" && (len(ds) != 1 || ds[0].RuleID != want)) {
				t.Errorf("%s %s: %v %+v", mode, tc.source, err, ds)
			}
			if want == "REL-004" && len(ds) > 0 && (ds[0].Severity == model.SeverityError) != (mode == "production") {
				t.Error("wrong severity")
			}
		}
	}
}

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

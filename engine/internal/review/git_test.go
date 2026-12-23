package review

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestWorkingTree(t *testing.T) {
	t.Chdir(t.TempDir())
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	write := func(p, src string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("pricing.py", "def price(x):\n    return x\n")
	write("removed.py", "def legacy(): pass\n")
	write("test_cart.py", "from pricing import price as total\nassert total(1)==1\n")
	write("cart.py", "import pricing as p\nfrom removed import legacy\np.price(1)\nlegacy()\n")
	write("other.py", "from unrelated import price\nprice(1)\n")
	run("add", ".")
	run("-c", "user.email=test@example.org", "-c", "user.name=Fixture", "commit", "-qm", "fixture")
	write("pricing.py", "def price(x, tax):\n    return x+tax\n")
	run("add", "pricing.py")
	run("rm", "-q", "removed.py")
	write("new file.py", "def collect(items=[]):\n    return items\n")
	r, err := Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Impacts) != 3 || len(r.Changes) != 3 {
		t.Fatalf("%+v", r)
	}
	for _, imp := range r.Impacts {
		switch imp.Name {
		case "price":
			if imp.Status != "Signature changed" || len(imp.References) != 2 || !imp.References[1].Test || !strings.Contains(imp.References[0].Note, "1 passed, 2 required") {
				t.Fatalf("%+v", imp)
			}
		case "legacy":
			if imp.Status != "Removed" || len(imp.References) != 1 {
				t.Fatalf("%+v", imp)
			}
		}
	}
	if r.Changes[0].Added != 2 || len(r.Changes[0].Issues) != 2 || !strings.Contains(r.Changes[0].Patch, "+2 ") {
		t.Fatalf("%+v", r.Changes[0])
	}
	run("add", ".")
	run("-c", "user.email=test@example.org", "-c", "user.name=Fixture", "commit", "-qm", "updated")
	clean, err := Run(context.Background())
	if err != nil || len(clean.Changes) != 0 || len(clean.Impacts) != 0 {
		t.Fatalf("clean tree: %+v %v", clean, err)
	}
}

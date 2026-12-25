package rules

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

func TestEnvironmentTrackingChanges(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, data)
		}
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	engine := NewDefaultEngine()
	check := func(want model.Severity) {
		t.Helper()
		ds, err := engine.ScanBytes(filepath.Join(dir, ".env"), []byte("TOKEN=dummy"))
		if err != nil || (want == "" && len(ds) != 0) || (want != "" && (len(ds) != 1 || ds[0].Severity != want)) {
			t.Fatalf("want %s, got %+v %v", want, ds, err)
		}
	}
	git("init", "-q")
	write(".env", "TOKEN=dummy")
	check(model.SeverityWarn)
	git("add", ".env")
	write(".gitignore", ".env\n")
	check(model.SeverityError)
	git("rm", "--cached", ".env")
	check("")
	write(".gitignore", "")
	check(model.SeverityWarn)
	t.Setenv("PATH", t.TempDir())
	check("")
}

func TestTemplateDoesNotEchoCredentials(t *testing.T) {
	const dummy = "synthetic-only-1234"
	ds, err := NewDefaultEngine().ScanBytes(".env.example", []byte("API_KEY=\nDB_PASSWORD="+dummy))
	if err != nil || len(ds) != 1 || ds[0].Range.Start.Line != 1 {
		t.Fatalf("unexpected findings: %d %v", len(ds), err)
	}
	data, err := json.Marshal(ds)
	if err != nil || strings.Contains(string(data), dummy) {
		t.Fatal("unsafe template diagnostic")
	}
}

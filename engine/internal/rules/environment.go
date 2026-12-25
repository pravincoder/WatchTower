package rules

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
)

// Git lists indexed paths even when a later ignore rule matches them.
// Untracked, ignored paths are excluded. Never send file contents to Git.
func environmentFindings(pf *parser.ParsedFile) []model.Diagnostic {
	name := filepath.Base(pf.Path)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".example", ".sample", ".template", ".dist":
		return templateFindings(pf)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--literal-pathspecs", "-c", "core.fsmonitor=false", "ls-files", "-z", "-t", "--cached", "--others", "--exclude-standard", "--", name)
	cmd.Dir = filepath.Dir(pf.Path)
	result, err := cmd.Output()
	if err != nil || len(result) == 0 {
		return nil
	}
	d := model.Diagnostic{RuleID: "SEC-001", FilePath: pf.Path, Category: model.CategorySecurity, Severity: model.SeverityError,
		Message: "Git is tracking " + name + "\nAnyone who receives a commit containing this file could see its passwords or keys. Adding an ignore rule alone won’t stop tracking.\nAdd the file to .gitignore and remove it from Git’s index while keeping your local copy. Replace any secrets you already shared."}
	if result[0] == '?' {
		d.Severity = model.SeverityWarn
		d.Message = "Git could add " + name + " to your next commit\nThis file is untracked, but Git does not ignore it. Staging all changes could include private settings.\nAdd " + name + " to the .gitignore in this folder if the file is private."
	}
	return []model.Diagnostic{d}
}

// Templates are meant to be shared. Flag likely credentials without copying
// the value into a diagnostic, log, or code snippet.
func templateFindings(pf *parser.ParsedFile) []model.Diagnostic {
	var out []model.Diagnostic
	for i, line := range strings.Split(string(pf.Source), "\n") {
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(key), "export "))
		if !ok || key == "" || strings.HasPrefix(key, "#") {
			continue
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "#") {
			continue
		}
		value, _, _ = strings.Cut(value, " #")
		value = strings.Trim(strings.TrimSpace(value), "'\"")
		lower := strings.ToLower(value)
		if value == "" || strings.HasPrefix(value, "$") || strings.HasPrefix(value, "<") || strings.HasPrefix(lower, "your") || strings.Contains(lower, "placeholder") || strings.HasPrefix(lower, "example") || strings.HasPrefix(lower, "dummy") || strings.HasPrefix(lower, "sk-dummy") || strings.HasPrefix(lower, "sk-example") || strings.Trim(lower, "x*.-_") == "" {
			continue
		}
		upper := strings.ToUpper(key)
		sensitive := false
		for _, part := range []string{"PASSWORD", "PASSWD", "SECRET", "TOKEN", "API_KEY", "PRIVATE_KEY", "ACCESS_KEY"} {
			if strings.Contains(upper, part) {
				sensitive = true
			}
		}
		for _, prefix := range knownSecretPrefixes {
			if strings.HasPrefix(value, prefix) && len(value) > 12 {
				sensitive = true
			}
		}
		if !sensitive || lower == "changeme" || lower == "password" || lower == "replace_me" {
			continue
		}
		start := strings.Index(line, key)
		out = append(out, model.Diagnostic{RuleID: "SEC-001", FilePath: pf.Path, Category: model.CategorySecurity, Severity: model.SeverityError, Range: model.Range{Start: model.Position{Line: uint32(i), Column: uint32(start)}, End: model.Position{Line: uint32(i), Column: uint32(start + len(key))}}, Message: "This template may contain a real credential\nPeople often share example files. Anyone who gets a copy could see this value.\nLeave the value empty or use a placeholder. Keep real credentials in a private file and replace any you already shared."})
	}
	return out
}

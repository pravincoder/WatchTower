package walker

import (
	"io/fs"
	"path/filepath"
	"strings"
)

var skippedDirs = map[string]bool{
	".git":         true,
	".venv":        true,
	".idea":        true,
	".vscode":      true,
	"node_modules": true,
	"__pycache__":  true,
}

func IsScript(name string) bool {
	switch filepath.Ext(name) {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts":
		return true
	}
	return false
}
func Supported(name string) bool {
	return strings.HasSuffix(name, ".py") || strings.HasPrefix(name, ".env") || IsScript(name)
}

// WalkSourceFiles returns supported files,
// skipping hidden directories (.git, .venv, .idea, .vscode), node_modules, and __pycache__.
func WalkSourceFiles(root string) ([]string, error) {
	var files []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		name := d.Name()
		if d.IsDir() {
			if path != root && (skippedDirs[name] || (strings.HasPrefix(name, ".") && name != "." && name != "..")) {
				return filepath.SkipDir
			}
			return nil
		}

		if d.Type().IsRegular() && Supported(name) && !strings.HasSuffix(name, ".min.js") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return files, nil
}

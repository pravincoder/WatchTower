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

// WalkPythonFiles walks root recursively and returns all .py and .env* file paths,
// skipping hidden directories (.git, .venv, .idea, .vscode), node_modules, and __pycache__.
func WalkPythonFiles(root string) ([]string, error) {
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

		if strings.HasSuffix(name, ".py") || strings.HasPrefix(name, ".env") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return files, nil
}

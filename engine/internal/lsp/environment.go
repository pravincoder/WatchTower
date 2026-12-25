package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Debounce Git's index updates and recheck only environment files.
func (s *Server) environmentChanged(uris []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, uri := range uris {
		path, err := uriToPath(uri)
		if err != nil {
			continue
		}
		base := filepath.Base(path)
		if strings.HasPrefix(base, ".env") {
			if _, known := s.tier1Diags[uri]; !known {
				s.tier1Diags[uri] = nil
			}
		} else if base != ".gitignore" && base != "index" && base != "exclude" {
			continue
		}
		changed = true
	}
	if changed {
		if s.envTimer != nil {
			s.envTimer.Stop()
		}
		s.envTimer = time.AfterFunc(debounceDelay, s.refreshEnvironment)
	}
}

func (s *Server) refreshEnvironment() {
	s.mu.Lock()
	paths := map[string]string{}
	for uri := range s.tier1Diags {
		if path, err := uriToPath(uri); err == nil && strings.HasPrefix(filepath.Base(path), ".env") {
			paths[uri] = path
		}
	}
	s.mu.Unlock()
	for uri, path := range paths {
		s.mu.Lock()
		text, open := s.documents[uri]
		s.mu.Unlock()
		if !open {
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				s.mu.Lock()
				if _, nowOpen := s.documents[uri]; !nowOpen {
					delete(s.tier1Diags, uri)
					_ = s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{URI: uri, Diagnostics: []LSPDiagnostic{}})
				}
				s.mu.Unlock()
				continue
			}
			if err != nil {
				continue
			}
			text = string(data)
		}
		s.analyzeDocument(uri, text)
	}
}

package lsp

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/rules"
	"github.com/pravincoder/sentinel-vscode/engine/internal/walker"
)

const debounceDelay = 300 * time.Millisecond

// Server implements a stateful LSP server backed by the Sentinel rules engine.
type Server struct {
	conn   *Conn
	engine *rules.Engine

	rootURI string

	mu        sync.Mutex
	documents map[string]string
	timers    map[string]*time.Timer
}

// NewServer creates an LSP Server reading from r, writing to w, and evaluating via engine.
func NewServer(r io.Reader, w io.Writer, engine *rules.Engine) *Server {
	return &Server{
		conn:      NewConn(r, w),
		engine:    engine,
		documents: make(map[string]string),
		timers:    make(map[string]*time.Timer),
	}
}

// Run processes incoming JSON-RPC messages until exit or EOF.
func (s *Server) Run() error {
	for {
		msg, err := s.conn.ReadMessage()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		exit, err := s.handleMessage(msg)
		if err != nil {
			log.Printf("error handling method %q: %v", msg.Method, err)
		}
		if exit {
			return nil
		}
	}
}

func (s *Server) handleMessage(msg *RPCMessage) (bool, error) {
	switch msg.Method {
	case "initialize":
		var params InitializeParams
		if len(msg.Params) > 0 {
			if err := json.Unmarshal(msg.Params, &params); err != nil {
				return false, err
			}
		}
		s.mu.Lock()
		s.rootURI = params.RootURI
		s.mu.Unlock()

		res := InitializeResult{
			Capabilities: ServerCapabilities{
				TextDocumentSync: 1,
			},
		}
		return false, s.conn.SendResponse(msg.ID, res)

	case "initialized":
		s.mu.Lock()
		rootURI := s.rootURI
		s.mu.Unlock()
		if rootURI != "" {
			go s.scanWorkspace(rootURI)
		}
		return false, nil

	case "textDocument/didOpen":
		var params DidOpenTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		uri := params.TextDocument.URI
		text := params.TextDocument.Text

		s.mu.Lock()
		s.documents[uri] = text
		s.mu.Unlock()

		s.analyzeDocument(uri, text)
		return false, nil

	case "textDocument/didChange":
		var params DidChangeTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		if len(params.ContentChanges) == 0 {
			return false, nil
		}
		uri := params.TextDocument.URI
		text := params.ContentChanges[len(params.ContentChanges)-1].Text

		s.mu.Lock()
		s.documents[uri] = text
		if existing, ok := s.timers[uri]; ok {
			existing.Stop()
		}
		s.timers[uri] = time.AfterFunc(debounceDelay, func() {
			s.mu.Lock()
			latest, open := s.documents[uri]
			s.mu.Unlock()
			if open {
				s.analyzeDocument(uri, latest)
			}
		})
		s.mu.Unlock()
		return false, nil

	case "textDocument/didSave":
		var params DidSaveTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		uri := params.TextDocument.URI

		s.mu.Lock()
		if existing, ok := s.timers[uri]; ok {
			existing.Stop()
			delete(s.timers, uri)
		}
		if params.Text != nil {
			s.documents[uri] = *params.Text
		}
		text, ok := s.documents[uri]
		s.mu.Unlock()

		if !ok {
			if p, err := uriToPath(uri); err == nil {
				if data, err := os.ReadFile(p); err == nil {
					text = string(data)
				}
			}
		}

		s.analyzeDocument(uri, text)
		return false, nil

	case "textDocument/didClose":
		var params DidCloseTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		uri := params.TextDocument.URI

		s.mu.Lock()
		if existing, ok := s.timers[uri]; ok {
			existing.Stop()
			delete(s.timers, uri)
		}
		delete(s.documents, uri)
		s.mu.Unlock()

		return false, s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
			URI:         uri,
			Diagnostics: []LSPDiagnostic{},
		})

	case "shutdown":
		if msg.ID != nil {
			return false, s.conn.SendResponse(msg.ID, nil)
		}
		return false, nil

	case "exit":
		return true, nil

	default:
		if msg.ID != nil {
			return false, s.conn.SendResponse(msg.ID, nil)
		}
		return false, nil
	}
}

func (s *Server) scanWorkspace(rootURI string) {
	rootPath, err := uriToPath(rootURI)
	if err != nil {
		log.Printf("invalid rootURI %q: %v", rootURI, err)
		return
	}

	files, err := walker.WalkPythonFiles(rootPath)
	if err != nil {
		log.Printf("workspace walk failed for %q: %v", rootPath, err)
		return
	}

	diags, err := s.engine.ScanFiles(files)
	if err != nil {
		log.Printf("workspace scan failed: %v", err)
		return
	}

	byFile := make(map[string][]model.Diagnostic, len(files))
	for _, f := range files {
		byFile[f] = nil
	}
	for _, d := range diags {
		byFile[d.FilePath] = append(byFile[d.FilePath], d)
	}

	for path, fileDiags := range byFile {
		if err := s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
			URI:         pathToURI(path),
			Diagnostics: ToLSPDiagnostics(fileDiags),
		}); err != nil {
			log.Printf("publishDiagnostics failed for %q: %v", path, err)
		}
	}
}

func (s *Server) analyzeDocument(uri, text string) {
	path, err := uriToPath(uri)
	if err != nil {
		log.Printf("uriToPath(%q) failed: %v", uri, err)
		return
	}

	base := filepath.Base(path)
	if !strings.HasSuffix(base, ".py") && !strings.HasPrefix(base, ".env") {
		return
	}

	diags, err := s.engine.ScanBytes(path, []byte(text))
	if err != nil {
		log.Printf("ScanBytes(%q) failed: %v", path, err)
		return
	}

	if err := s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
		URI:         uri,
		Diagnostics: ToLSPDiagnostics(diags),
	}); err != nil {
		log.Printf("publishDiagnostics(%q) failed: %v", uri, err)
	}
}

func uriToPath(rawURI string) (string, error) {
	u, err := url.Parse(rawURI)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" {
		return "", fmt.Errorf("unsupported URI scheme %q", u.Scheme)
	}
	p := u.Path
	// Handle Windows drive-letter URIs like file:///C:/Users/...
	if len(p) >= 3 && p[0] == '/' &&
		((p[1] >= 'A' && p[1] <= 'Z') || (p[1] >= 'a' && p[1] <= 'z')) &&
		p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p), nil
}

func pathToURI(path string) string {
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	slash := filepath.ToSlash(path)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{
		Scheme: "file",
		Path:   slash,
	}).String()
}

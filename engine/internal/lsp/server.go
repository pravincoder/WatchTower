package lsp

import (
	"context"
	"crypto/sha256"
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

	"github.com/pravincoder/sentinel-vscode/engine/internal/fixer"
	"github.com/pravincoder/sentinel-vscode/engine/internal/llm"
	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/parser"
	"github.com/pravincoder/sentinel-vscode/engine/internal/rules"
	"github.com/pravincoder/sentinel-vscode/engine/internal/walker"
)

const debounceDelay = 300 * time.Millisecond

type aiCacheEntry struct {
	hash  [32]byte
	diags []model.Diagnostic
}

// Server implements a stateful LSP server backed by the Sentinel rules engine.
type Server struct {
	conn   *Conn
	engine *rules.Engine

	rootURIs []string
	envTimer *time.Timer

	mu           sync.Mutex
	versions     map[string]int
	versioned    bool
	fixCancels   map[string]context.CancelFunc
	documents    map[string]string
	timers       map[string]*time.Timer
	tier1Diags   map[string][]model.Diagnostic
	aiCache      map[string]aiCacheEntry
	aiCancels    map[string]context.CancelFunc
	llmConfig    llm.Config
	deepScanMode string
}

// NewServer creates an LSP Server reading from r, writing to w, and evaluating via engine.
func NewServer(r io.Reader, w io.Writer, engine *rules.Engine) *Server {
	deepScan := os.Getenv("SENTINEL_AI_DEEP_SCAN")
	if deepScan == "" {
		deepScan = "onSave"
	}
	return &Server{
		conn:         NewConn(r, w),
		engine:       engine,
		versions:     make(map[string]int),
		fixCancels:   make(map[string]context.CancelFunc),
		documents:    make(map[string]string),
		timers:       make(map[string]*time.Timer),
		tier1Diags:   make(map[string][]model.Diagnostic),
		aiCache:      make(map[string]aiCacheEntry),
		aiCancels:    make(map[string]context.CancelFunc),
		llmConfig:    loadLLMConfigFromEnv(),
		deepScanMode: deepScan,
	}
}

func loadLLMConfigFromEnv() llm.Config {
	provider := os.Getenv("SENTINEL_AI_PROVIDER")
	if provider == "" {
		provider = "auto"
	}
	baseURL := os.Getenv("SENTINEL_AI_BASE_URL")
	if baseURL == "" {
		baseURL = llm.DefaultBaseURL
	}
	modelName := os.Getenv("SENTINEL_AI_MODEL")
	if modelName == "" {
		modelName = llm.DefaultModel
	}
	return llm.Config{
		ProviderType: provider,
		BaseURL:      baseURL,
		Model:        modelName,
		APIKey:       os.Getenv("SENTINEL_AI_API_KEY"),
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
	// Ignore responses to server-initiated requests (e.g. workspace/applyEdit).
	if msg.Method == "" {
		return false, nil
	}

	switch msg.Method {
	case "initialize":
		var params InitializeParams
		if len(msg.Params) > 0 {
			if err := json.Unmarshal(msg.Params, &params); err != nil {
				return false, err
			}
		}
		var roots []string
		for _, wf := range params.WorkspaceFolders {
			if wf.URI != "" {
				roots = append(roots, wf.URI)
			}
		}
		if len(roots) == 0 && params.RootURI != "" {
			roots = append(roots, params.RootURI)
		}
		if len(roots) == 0 && params.RootPath != "" {
			roots = append(roots, pathToURI(params.RootPath))
		}

		s.mu.Lock()
		s.rootURIs = roots
		s.mu.Unlock()

		s.versioned = params.Capabilities.Workspace.WorkspaceEdit.DocumentChanges
		res := InitializeResult{
			Capabilities: ServerCapabilities{
				TextDocumentSync:   1,
				CodeActionProvider: true,
				ExecuteCommandProvider: &ExecuteCommandOptions{
					Commands: []string{"sentinel.aiFix", "sentinel.aiDeepScan"},
				},
			},
		}
		return false, s.conn.SendResponse(msg.ID, res)

	case "initialized":
		s.mu.Lock()
		roots := append([]string(nil), s.rootURIs...)
		s.mu.Unlock()
		if len(roots) > 0 {
			go func() {
				for _, r := range roots {
					s.scanWorkspace(r)
				}
			}()
		}
		return false, nil

	case "workspace/didChangeWatchedFiles":
		var params struct{ Changes []struct{ URI string } }
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		var uris []string
		for _, change := range params.Changes {
			uris = append(uris, change.URI)
		}
		s.environmentChanged(uris)
		return false, nil
	case "workspace/didChangeConfiguration":
		var params DidChangeConfigurationParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		s.updateLLMConfig(params.Settings)
		return false, nil

	case "textDocument/didOpen":
		var params DidOpenTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		uri := params.TextDocument.URI
		text := params.TextDocument.Text

		s.mu.Lock()
		s.cancelPending(uri)
		s.versions[uri] = params.TextDocument.Version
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
		s.cancelPending(uri)
		s.versions[uri] = params.TextDocument.Version
		s.documents[uri] = text
		delete(s.tier1Diags, uri)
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
		if params.Text != nil && s.documents[uri] != *params.Text {
			s.cancelPending(uri)
			delete(s.tier1Diags, uri)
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

		s.mu.Lock()
		mode := s.deepScanMode
		s.mu.Unlock()
		if mode == "onSave" {
			go s.runAIDeepScan(uri, text, false)
		}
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
		s.cancelPending(uri)
		delete(s.versions, uri)
		delete(s.aiCache, uri)
		delete(s.documents, uri)
		s.mu.Unlock()

		// Keep full-repo diagnostics active after closing a tab by re-reading from disk.
		if p, err := uriToPath(uri); err == nil {
			if data, err := os.ReadFile(p); err == nil {
				s.analyzeDocument(uri, string(data))
				return false, nil
			}
		}

		s.mu.Lock()
		delete(s.tier1Diags, uri)
		s.mu.Unlock()

		return false, s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
			URI:         uri,
			Diagnostics: []LSPDiagnostic{},
		})

	case "textDocument/codeAction":
		var params CodeActionParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		actions := s.buildCodeActions(params)
		return false, s.conn.SendResponse(msg.ID, actions)

	case "workspace/executeCommand":
		var params ExecuteCommandParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return false, err
		}
		if err := s.conn.SendResponse(msg.ID, nil); err != nil {
			return false, err
		}
		if params.Command == "sentinel.aiFix" {
			go s.executeAIFix(params.Arguments)
		} else if params.Command == "sentinel.aiDeepScan" {
			go s.executeAIDeepScanCommand(params.Arguments)
		}
		return false, nil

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

// Caller holds mu. Invalidate pending work even when the new text is identical.
func (s *Server) cancelPending(uri string) {
	if cancel := s.fixCancels[uri]; cancel != nil {
		cancel()
		delete(s.fixCancels, uri)
	}
	if cancel := s.aiCancels[uri]; cancel != nil {
		cancel()
		delete(s.aiCancels, uri)
		_ = s.conn.SendNotification("sentinel/aiScanState", map[string]string{"status": "idle", "uri": uri})
	}
}

func (s *Server) updateLLMConfig(rawSettings json.RawMessage) {
	if len(rawSettings) == 0 {
		return
	}
	var payload struct {
		Sentinel *struct {
			AI *aiSettings `json:"ai"`
		} `json:"sentinel"`
		AI *aiSettings `json:"ai"`
	}
	if err := json.Unmarshal(rawSettings, &payload); err != nil {
		log.Printf("failed to parse configuration: %v", err)
		return
	}

	var ai *aiSettings
	if payload.Sentinel != nil && payload.Sentinel.AI != nil {
		ai = payload.Sentinel.AI
	} else if payload.AI != nil {
		ai = payload.AI
	}
	if ai == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.llmConfig
	if ai.Provider != nil {
		s.llmConfig.ProviderType = *ai.Provider
	}
	if ai.BaseURL != nil {
		s.llmConfig.BaseURL = *ai.BaseURL
	}
	if ai.Model != nil {
		s.llmConfig.Model = *ai.Model
	}
	if ai.APIKey != nil {
		s.llmConfig.APIKey = *ai.APIKey
	}
	changed := previous != s.llmConfig
	if ai.DeepScan != nil && *ai.DeepScan != "" {
		s.deepScanMode = *ai.DeepScan
	}
	if changed {
		for uri, cancel := range s.fixCancels {
			cancel()
			delete(s.fixCancels, uri)
		}
	}
	if changed || s.deepScanMode == "off" {
		for uri, cancel := range s.aiCancels {
			cancel()
			delete(s.aiCancels, uri)
		}
		for uri := range s.aiCache {
			delete(s.aiCache, uri)
			if text, open := s.documents[uri]; open {
				s.publishLocked(uri, text)
			}
		}
	}
}

type aiSettings struct {
	Provider *string `json:"provider"`
	BaseURL  *string `json:"baseUrl"`
	Model    *string `json:"model"`
	APIKey   *string `json:"apiKey"`
	DeepScan *string `json:"deepScan"`
}

func (s *Server) buildCodeActions(params CodeActionParams) []CodeAction {
	uri := params.TextDocument.URI

	s.mu.Lock()
	text, ok := s.documents[uri]
	version := s.versions[uri]
	s.mu.Unlock()
	if !strings.HasSuffix(uri, ".py") {
		return []CodeAction{}
	}

	if !ok {
		if p, err := uriToPath(uri); err == nil {
			if data, err := os.ReadFile(p); err == nil {
				text = string(data)
			}
		}
	}

	actions := make([]CodeAction, 0)
	srcBytes := []byte(text)

	for _, diag := range params.Context.Diagnostics {
		if diag.Source != "" && diag.Source != "sentinel" {
			continue
		}
		if quickFix := fixer.BuildDeterministicFix(uri, srcBytes, diag); quickFix != nil {
			actions = append(actions, *quickFix)
			continue
		}

		snippet := extractRangeText(text, diag.Range)
		if snippet == "" || diag.Code == "SEC-001" {
			continue
		}
		actions = append(actions, CodeAction{
			Title:       "Sentinel: Fix with AI",
			Kind:        "quickfix",
			Diagnostics: []LSPDiagnostic{diag},
			Command: &Command{
				Title:     "Sentinel: Fix with AI",
				Command:   "sentinel.aiFix",
				Arguments: []any{uri, diag.Range, diag.Code, diag.Message, snippet, version},
			},
		})
	}

	return actions
}

func (s *Server) executeAIFix(args []json.RawMessage) {
	if len(args) < 5 {
		_ = s.conn.SendNotification("window/showMessage", ShowMessageParams{
			Type:    1,
			Message: "Sentinel AI Fix: invalid command arguments",
		})
		return
	}

	var (
		uri     string
		rng     model.LSPRange
		ruleID  string
		message string
		snippet string
	)
	if err := json.Unmarshal(args[0], &uri); err != nil {
		return
	}
	if err := json.Unmarshal(args[1], &rng); err != nil {
		return
	}
	if err := json.Unmarshal(args[2], &ruleID); err != nil {
		return
	}
	if err := json.Unmarshal(args[3], &message); err != nil {
		return
	}
	if err := json.Unmarshal(args[4], &snippet); err != nil {
		return
	}

	s.mu.Lock()
	cfg := s.llmConfig
	text, open := s.documents[uri]
	version := s.versions[uri]
	a, b, valid := model.ByteRange(text, rng)
	var expected int
	if !open || !valid || snippet == "" || !strings.HasSuffix(uri, ".py") || text[a:b] != snippet || (len(args) > 5 && (json.Unmarshal(args[5], &expected) != nil || expected != version)) {
		s.mu.Unlock()
		return
	}
	if old := s.fixCancels[uri]; old != nil {
		old()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.fixCancels[uri] = cancel
	s.mu.Unlock()

	provider := llm.NewProvider(cfg)
	fixed, err := llm.GenerateAndVerifyFix(ctx, provider, ruleID, message, snippet, func(candidate string) error {
		pf, parseErr := parser.ParsePythonFile("fix.py", []byte(text[:a]+candidate+text[b:]))
		if parseErr != nil {
			return parseErr
		}
		defer pf.Close()
		if pf.Tree.RootNode().HasError() {
			return fmt.Errorf("generated Python snippet has syntax errors")
		}
		return nil
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	delete(s.fixCancels, uri)
	if s.versions[uri] != version || s.documents[uri] != text {
		return
	}
	if err != nil {
		_ = s.conn.SendNotification("sentinel/aiError", map[string]string{
			"message": fmt.Sprintf("Sentinel AI Fix failed: %v", err),
		})
		return
	}

	edits := []TextEdit{{Range: rng, NewText: fixed}}
	edit := WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}
	if s.versioned {
		d := model.DocumentEdit{Edits: edits}
		d.TextDocument.URI = uri
		d.TextDocument.Version = version
		edit = WorkspaceEdit{DocumentChanges: []model.DocumentEdit{d}}
	}
	if err := s.conn.SendRequest("workspace/applyEdit", ApplyWorkspaceEditParams{Label: "Sentinel: Fix with AI", Edit: edit}); err != nil {
		log.Printf("workspace/applyEdit failed: %v", err)
	}
}

func extractRangeText(text string, rng model.LSPRange) string {
	a, b, ok := model.ByteRange(text, rng)
	if !ok {
		return ""
	}
	return text[a:b]
}

func editorDiagnostics(text string, diags []model.Diagnostic) []LSPDiagnostic {
	out := ToLSPDiagnostics(diags)
	lines := strings.Split(text, "\n")
	for i := range out {
		for _, p := range []*model.LSPPosition{&out[i].Range.Start, &out[i].Range.End} {
			if int(p.Line) < len(lines) {
				line := lines[p.Line]
				p.Character = model.UTF16Column(line[:min(int(p.Character), len(line))])
			}
		}
	}
	return out
}

func (s *Server) scanWorkspace(rootURI string) {
	rootPath, err := uriToPath(rootURI)
	if err != nil {
		log.Printf("invalid rootURI %q: %v", rootURI, err)
		return
	}

	files, err := walker.WalkSourceFiles(rootPath)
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
		uri := pathToURI(path)
		data, _ := os.ReadFile(path)
		s.mu.Lock()
		if _, open := s.documents[uri]; open {
			s.mu.Unlock()
			continue
		}
		s.tier1Diags[uri] = fileDiags
		if err := s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
			URI:         uri,
			Diagnostics: editorDiagnostics(string(data), fileDiags),
		}); err != nil {
			log.Printf("publishDiagnostics failed for %q: %v", path, err)
		}
		s.mu.Unlock()
	}
}

func (s *Server) analyzeDocument(uri, text string) {
	path, err := uriToPath(uri)
	if err != nil {
		log.Printf("uriToPath(%q) failed: %v", uri, err)
		return
	}

	base := filepath.Base(path)
	if !walker.Supported(base) {
		return
	}

	diags, err := s.engine.ScanBytes(path, []byte(text))
	if err != nil {
		log.Printf("ScanBytes(%q) failed: %v", path, err)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if current, open := s.documents[uri]; open && current != text {
		return
	}
	s.tier1Diags[uri] = diags
	s.publishLocked(uri, text)
}

func (s *Server) publishLocked(uri, text string) {
	currentHash := sha256.Sum256([]byte(text))
	var version *int
	if v, ok := s.versions[uri]; ok {
		version = &v
	}
	merged := make([]model.Diagnostic, 0, len(s.tier1Diags[uri]))
	merged = append(merged, s.tier1Diags[uri]...)
	if cached, ok := s.aiCache[uri]; ok && cached.hash == currentHash {
		merged = append(merged, cached.diags...)
	}
	log.Printf("[sentinel-lsp] analyzing uri=%q diags=%d", uri, len(merged))

	if err := s.conn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
		URI:         uri,
		Version:     version,
		Diagnostics: editorDiagnostics(text, merged),
	}); err != nil {
		log.Printf("publishDiagnostics(%q) failed: %v", uri, err)
	}
}

func (s *Server) executeAIDeepScanCommand(args []json.RawMessage) {
	if len(args) < 1 {
		return
	}
	var uri string
	if err := json.Unmarshal(args[0], &uri); err != nil || uri == "" {
		return
	}

	s.mu.Lock()
	text, ok := s.documents[uri]
	s.mu.Unlock()

	if !ok {
		if p, err := uriToPath(uri); err == nil {
			if data, err := os.ReadFile(p); err == nil {
				text = string(data)
			}
		}
	}
	if text == "" {
		return
	}
	s.runAIDeepScan(uri, text, true)
}

func (s *Server) runAIDeepScan(uri, text string, force bool) {
	path, err := uriToPath(uri)
	if err != nil || !strings.HasSuffix(filepath.Base(path), ".py") {
		return
	}

	sum := sha256.Sum256([]byte(text))

	s.mu.Lock()
	if s.deepScanMode == "off" || s.documents[uri] != text || (!force && s.deepScanMode != "onSave") {
		s.mu.Unlock()
		return
	}
	if !force {
		if cached, ok := s.aiCache[uri]; ok && cached.hash == sum {
			s.mu.Unlock()
			return
		}
	}
	if prevCancel, ok := s.aiCancels[uri]; ok {
		prevCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.aiCancels[uri] = cancel
	cfg := s.llmConfig
	defer cancel()
	provider := llm.NewProvider(cfg)
	label := cfg.Model
	if cli, ok := provider.(*llm.CLIAgentClient); ok {
		label = cli.Type
	}

	_ = s.conn.SendNotification("sentinel/aiScanState", map[string]any{
		"status": "scanning",
		"uri":    uri,
		"model":  label,
	})

	s.mu.Unlock()
	aiDiags, err := provider.AnalyzeCode(ctx, path, text)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	delete(s.aiCancels, uri)
	if err != nil {
		log.Printf("[sentinel-ai] deep scan failed for %q: %v", path, err)
		_ = s.conn.SendNotification("sentinel/aiScanState", map[string]any{
			"status":  "error",
			"uri":     uri,
			"message": err.Error(),
		})
		if force {
			_ = s.conn.SendNotification("sentinel/aiError", map[string]string{
				"message": fmt.Sprintf("Watchtower AI scan failed. %v", err),
			})
		}
		return
	}

	log.Printf("[sentinel-ai] deep scan uri=%q ai_diags=%d", uri, len(aiDiags))

	s.aiCache[uri] = aiCacheEntry{hash: sum, diags: aiDiags}
	s.publishLocked(uri, text)
	_ = s.conn.SendNotification("sentinel/aiScanState", map[string]any{
		"status": "done",
		"uri":    uri,
		"count":  len(aiDiags),
		"model":  label,
	})
}

func uriToPath(rawURI string) (string, error) {
	u, err := url.Parse(rawURI)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" {
		return "", fmt.Errorf("unsupported URI scheme %q", u.Scheme)
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		p = u.Path
	}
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

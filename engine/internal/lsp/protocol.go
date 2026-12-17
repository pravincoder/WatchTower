package lsp

import (
	"encoding/json"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

// RPCError represents a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// RPCMessage represents a JSON-RPC 2.0 request, notification, or response.
type RPCMessage struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  any              `json:"result,omitempty"`
	Error   *RPCError        `json:"error,omitempty"`
}

// InitializeParams captures the client initialization parameters.
type InitializeParams struct {
	ProcessID int    `json:"processId,omitempty"`
	RootURI   string `json:"rootUri,omitempty"`
}

// ServerCapabilities advertises the LSP capabilities supported by Sentinel.
type ServerCapabilities struct {
	TextDocumentSync int `json:"textDocumentSync"`
}

// InitializeResult is returned in response to the initialize request.
type InitializeResult struct {
	Capabilities ServerCapabilities `json:"capabilities"`
}

// TextDocumentIdentifier identifies a text document by URI.
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// VersionedTextDocumentIdentifier identifies a specific version of a text document.
type VersionedTextDocumentIdentifier struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
}

// TextDocumentItem represents an open text document transferred from client to server.
type TextDocumentItem struct {
	URI        string `json:"uri"`
	LanguageID string `json:"languageId"`
	Version    int    `json:"version"`
	Text       string `json:"text"`
}

// TextDocumentContentChangeEvent describes a full-document content change.
type TextDocumentContentChangeEvent struct {
	Text string `json:"text"`
}

// DidOpenTextDocumentParams is sent when a document is opened in the editor.
type DidOpenTextDocumentParams struct {
	TextDocument TextDocumentItem `json:"textDocument"`
}

// DidChangeTextDocumentParams is sent when a document's content changes.
type DidChangeTextDocumentParams struct {
	TextDocument   VersionedTextDocumentIdentifier  `json:"textDocument"`
	ContentChanges []TextDocumentContentChangeEvent `json:"contentChanges"`
}

// DidSaveTextDocumentParams is sent when a document is saved.
type DidSaveTextDocumentParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Text         *string                `json:"text,omitempty"`
}

// DidCloseTextDocumentParams is sent when a document is closed.
type DidCloseTextDocumentParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
}

// LSPDiagnostic represents a diagnostic in the Language Server Protocol format.
type LSPDiagnostic struct {
	Range    model.Range `json:"range"`
	Severity int         `json:"severity"`
	Code     string      `json:"code,omitempty"`
	Source   string      `json:"source,omitempty"`
	Message  string      `json:"message"`
}

// PublishDiagnosticsParams is the payload for textDocument/publishDiagnostics notifications.
type PublishDiagnosticsParams struct {
	URI         string          `json:"uri"`
	Diagnostics []LSPDiagnostic `json:"diagnostics"`
}

// ToLSPDiagnostics converts Sentinel model.Diagnostics into non-nil LSPDiagnostics.
func ToLSPDiagnostics(diags []model.Diagnostic) []LSPDiagnostic {
	out := make([]LSPDiagnostic, 0, len(diags))
	for _, d := range diags {
		out = append(out, LSPDiagnostic{
			Range:    d.Range,
			Severity: mapSeverity(d.Severity),
			Code:     d.RuleID,
			Source:   "sentinel",
			Message:  d.Message,
		})
	}
	return out
}

func mapSeverity(sev model.Severity) int {
	switch sev {
	case model.SeverityCritical, model.SeverityError:
		return 1
	case model.SeverityWarn:
		return 2
	case model.SeverityInfo:
		return 3
	default:
		return 2
	}
}

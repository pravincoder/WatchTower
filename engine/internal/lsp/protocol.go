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

// RPCResponse represents a JSON-RPC 2.0 success response where Result is always serialized.
type RPCResponse struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Result  any              `json:"result"`
}

// RPCErrorResponse represents a JSON-RPC 2.0 error response.
type RPCErrorResponse struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Error   *RPCError        `json:"error"`
}

// WorkspaceFolder represents a workspace root sent during initialize.
type WorkspaceFolder struct {
	URI  string `json:"uri"`
	Name string `json:"name"`
}

// InitializeParams captures the client initialization parameters.
type InitializeParams struct {
	Capabilities struct {
		Workspace struct {
			WorkspaceEdit struct {
				DocumentChanges bool `json:"documentChanges"`
			} `json:"workspaceEdit"`
		} `json:"workspace"`
	} `json:"capabilities"`
	ProcessID        int               `json:"processId,omitempty"`
	RootURI          string            `json:"rootUri,omitempty"`
	RootPath         string            `json:"rootPath,omitempty"`
	WorkspaceFolders []WorkspaceFolder `json:"workspaceFolders,omitempty"`
}

// ExecuteCommandOptions advertises commands supported by the server.
type ExecuteCommandOptions struct {
	Commands []string `json:"commands"`
}

// ServerCapabilities advertises the LSP capabilities supported by Sentinel.
type ServerCapabilities struct {
	TextDocumentSync       int                    `json:"textDocumentSync"`
	CodeActionProvider     bool                   `json:"codeActionProvider,omitempty"`
	ExecuteCommandProvider *ExecuteCommandOptions `json:"executeCommandProvider,omitempty"`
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
type LSPDiagnostic = model.LSPDiagnostic

// PublishDiagnosticsParams is the payload for textDocument/publishDiagnostics notifications.
type PublishDiagnosticsParams struct {
	Version     *int            `json:"version,omitempty"`
	URI         string          `json:"uri"`
	Diagnostics []LSPDiagnostic `json:"diagnostics"`
}

// TextEdit represents a textual edit applicable to a text document.
type TextEdit = model.TextEdit

// WorkspaceEdit represents changes to many resources managed in the workspace.
type WorkspaceEdit = model.WorkspaceEdit

// ApplyWorkspaceEditParams is sent by the server to request workspace/applyEdit.
type ApplyWorkspaceEditParams struct {
	Label string        `json:"label,omitempty"`
	Edit  WorkspaceEdit `json:"edit"`
}

// ShowMessageParams is sent by the server for window/showMessage notifications.
type ShowMessageParams struct {
	Type    int    `json:"type"`
	Message string `json:"message"`
}

// Command represents a reference to a command.
type Command = model.Command

// CodeActionContext contains additional diagnostic information about the context in which a code action is run.
type CodeActionContext struct {
	Diagnostics []LSPDiagnostic `json:"diagnostics"`
}

// CodeActionParams is sent by the client for textDocument/codeAction requests.
type CodeActionParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Range        model.LSPRange         `json:"range"`
	Context      CodeActionContext      `json:"context"`
}

// CodeAction represents a change that can be performed in code.
type CodeAction = model.CodeAction

// ExecuteCommandParams is sent by the client for workspace/executeCommand requests.
type ExecuteCommandParams struct {
	Command   string            `json:"command"`
	Arguments []json.RawMessage `json:"arguments,omitempty"`
}

// DidChangeConfigurationParams is sent by the client when configuration settings change.
type DidChangeConfigurationParams struct {
	Settings json.RawMessage `json:"settings"`
}

// ToLSPDiagnostics converts Sentinel model.Diagnostics into non-nil LSPDiagnostics.
func ToLSPDiagnostics(diags []model.Diagnostic) []LSPDiagnostic {
	out := make([]LSPDiagnostic, 0, len(diags))
	for _, d := range diags {
		out = append(out, LSPDiagnostic{
			Range: model.LSPRange{
				Start: model.LSPPosition{
					Line:      d.Range.Start.Line,
					Character: d.Range.Start.Column,
				},
				End: model.LSPPosition{
					Line:      d.Range.End.Line,
					Character: d.Range.End.Column,
				},
			},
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

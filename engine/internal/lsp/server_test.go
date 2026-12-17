package lsp

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/rules"
)

func TestServerSessionLifecycle(t *testing.T) {
	c2sReader, c2sWriter := io.Pipe()
	s2cReader, s2cWriter := io.Pipe()

	srv := NewServer(c2sReader, s2cWriter, rules.NewDefaultEngine())
	client := NewConn(s2cReader, c2sWriter)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.Run()
		_ = s2cWriter.Close()
	}()

	sendReq := func(id int, method string, params any) {
		t.Helper()
		rawID := json.RawMessage([]byte{byte('0' + id)})
		rawParams, err := json.Marshal(params)
		if err != nil {
			t.Fatalf("marshal params: %v", err)
		}
		if err := client.writeMessage(RPCMessage{
			JSONRPC: "2.0",
			ID:      &rawID,
			Method:  method,
			Params:  rawParams,
		}); err != nil {
			t.Fatalf("sendReq(%s): %v", method, err)
		}
	}

	// 1. Initialize
	sendReq(1, "initialize", InitializeParams{ProcessID: 1})
	initResp, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("read initialize response: %v", err)
	}
	if initResp.ID == nil || string(*initResp.ID) != "1" {
		t.Fatalf("expected initialize response id 1, got %v", initResp.ID)
	}

	// 2. didOpen with vulnerable code
	docURI := "file:///tmp/sentinel_test_app.py"
	vulnCode := "import pickle\n\ndef load(b):\n    return pickle.loads(b)\n"
	if err := client.SendNotification("textDocument/didOpen", DidOpenTextDocumentParams{
		TextDocument: TextDocumentItem{
			URI:        docURI,
			LanguageID: "python",
			Version:    1,
			Text:       vulnCode,
		},
	}); err != nil {
		t.Fatalf("send didOpen: %v", err)
	}

	diagMsg, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("read publishDiagnostics after didOpen: %v", err)
	}
	if diagMsg.Method != "textDocument/publishDiagnostics" {
		t.Fatalf("expected textDocument/publishDiagnostics, got %q", diagMsg.Method)
	}
	var pub1 PublishDiagnosticsParams
	if err := json.Unmarshal(diagMsg.Params, &pub1); err != nil {
		t.Fatalf("unmarshal publishDiagnostics: %v", err)
	}
	if pub1.URI != docURI {
		t.Errorf("expected URI %q, got %q", docURI, pub1.URI)
	}
	if len(pub1.Diagnostics) == 0 || pub1.Diagnostics[0].Code != "SEC-002" {
		t.Fatalf("expected SEC-002 diagnostic, got %+v", pub1.Diagnostics)
	}

	// 3. didChange with fixed code (debounced 300ms)
	cleanCode := "import json\n\ndef load(b):\n    return json.loads(b)\n"
	if err := client.SendNotification("textDocument/didChange", DidChangeTextDocumentParams{
		TextDocument: VersionedTextDocumentIdentifier{URI: docURI, Version: 2},
		ContentChanges: []TextDocumentContentChangeEvent{
			{Text: cleanCode},
		},
	}); err != nil {
		t.Fatalf("send didChange: %v", err)
	}

	diagCh := make(chan *RPCMessage, 1)
	errCh := make(chan error, 1)
	go func() {
		m, e := client.ReadMessage()
		if e != nil {
			errCh <- e
			return
		}
		diagCh <- m
	}()

	select {
	case err := <-errCh:
		t.Fatalf("read publishDiagnostics after didChange: %v", err)
	case diagMsg2 := <-diagCh:
		var pub2 PublishDiagnosticsParams
		if err := json.Unmarshal(diagMsg2.Params, &pub2); err != nil {
			t.Fatalf("unmarshal second publishDiagnostics: %v", err)
		}
		if len(pub2.Diagnostics) != 0 {
			t.Fatalf("expected 0 diagnostics after fix, got %+v", pub2.Diagnostics)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for debounced publishDiagnostics")
	}

	// 4. shutdown & exit
	sendReq(2, "shutdown", struct{}{})
	shutdownResp, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("read shutdown response: %v", err)
	}
	if shutdownResp.ID == nil || string(*shutdownResp.ID) != "2" {
		t.Fatalf("expected shutdown response id 2, got %v", shutdownResp.ID)
	}

	if err := client.SendNotification("exit", struct{}{}); err != nil {
		t.Fatalf("send exit: %v", err)
	}
	_ = c2sWriter.Close()

	if err := <-serverErr; err != nil {
		t.Fatalf("server.Run exited with error: %v", err)
	}
}

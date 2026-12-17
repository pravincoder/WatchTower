package lsp

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestSendNilResultIncludesResultNull(t *testing.T) {
	var buf bytes.Buffer
	conn := NewConn(&buf, &buf)

	id := json.RawMessage(`2`)
	if err := conn.SendResponse(&id, nil); err != nil {
		t.Fatalf("SendResponse(nil) failed: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, `"result":null`) {
		t.Fatalf("expected \"result\":null in JSON-RPC response, got %q", out)
	}
}

func TestTransportRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	conn := NewConn(&buf, &buf)

	id := json.RawMessage(`1`)
	if err := conn.SendResponse(&id, InitializeResult{
		Capabilities: ServerCapabilities{TextDocumentSync: 1},
	}); err != nil {
		t.Fatalf("SendResponse failed: %v", err)
	}

	msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage failed: %v", err)
	}
	if msg.JSONRPC != "2.0" {
		t.Errorf("expected jsonrpc 2.0, got %q", msg.JSONRPC)
	}
	if msg.ID == nil || string(*msg.ID) != "1" {
		t.Errorf("expected id 1, got %v", msg.ID)
	}
}

func TestTransportConcurrentWrites(t *testing.T) {
	pr, pw := io.Pipe()
	writerConn := NewConn(bytes.NewReader(nil), pw)
	readerConn := NewConn(pr, io.Discard)

	const numMessages = 20
	var wg sync.WaitGroup
	for i := 0; i < numMessages; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			err := writerConn.SendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
				URI:         "file:///tmp/app.py",
				Diagnostics: []LSPDiagnostic{},
			})
			if err != nil {
				t.Errorf("concurrent SendNotification(%d) failed: %v", idx, err)
			}
		}(i)
	}

	go func() {
		wg.Wait()
		_ = pw.Close()
	}()

	received := 0
	for {
		msg, err := readerConn.ReadMessage()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("ReadMessage failed after %d messages: %v", received, err)
		}
		if msg.Method != "textDocument/publishDiagnostics" {
			t.Errorf("unexpected method %q", msg.Method)
		}
		received++
	}

	if received != numMessages {
		t.Fatalf("expected %d messages, got %d", numMessages, received)
	}
}

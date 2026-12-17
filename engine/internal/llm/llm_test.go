package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

func TestOpenAICompatClient(t *testing.T) {
	var gotAuth string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]string{
						"role":    "assistant",
						"content": "```python\ncursor.execute(\"SELECT * FROM users WHERE username = ?\", (username,))\n```",
					},
				},
			},
		})
	}))
	defer srv.Close()

	client := NewOpenAICompatClient(Config{
		ProviderType: "openai_compat",
		BaseURL:      srv.URL + "/v1/",
		Model:        "qwen2.5-coder:7b",
		APIKey:       "test-key",
	})

	fix, err := client.SuggestFix(context.Background(), "SEC-003", "SQL injection", `cursor.execute(f"SELECT * FROM users WHERE username = '{username}'")`)
	if err != nil {
		t.Fatalf("SuggestFix failed: %v", err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("expected path /v1/chat/completions, got %q", gotPath)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("expected Bearer test-key, got %q", gotAuth)
	}
	want := `cursor.execute("SELECT * FROM users WHERE username = ?", (username,))`
	if fix != want {
		t.Errorf("expected %q, got %q", want, fix)
	}
}

func TestCLIAgentClient(t *testing.T) {
	dir := t.TempDir()

	okScript := filepath.Join(dir, "mock_ok.sh")
	if err := os.WriteFile(okScript, []byte("#!/bin/sh\necho '```python'\necho 'x = 1'\necho '```'\n"), 0755); err != nil {
		t.Fatalf("write okScript: %v", err)
	}

	client := &CLIAgentClient{
		Type:       "claude-cli",
		BinaryPath: okScript,
		Timeout:    5 * time.Second,
	}
	fix, err := client.SuggestFix(context.Background(), "AI-001", "prompt injection", "f'{x}'")
	if err != nil {
		t.Fatalf("CLIAgentClient ok failed: %v", err)
	}
	if fix != "x = 1" {
		t.Errorf("expected 'x = 1', got %q", fix)
	}

	failScript := filepath.Join(dir, "mock_fail.sh")
	if err := os.WriteFile(failScript, []byte("#!/bin/sh\necho 'not logged in' >&2\nexit 1\n"), 0755); err != nil {
		t.Fatalf("write failScript: %v", err)
	}

	failClient := &CLIAgentClient{
		Type:       "gemini-cli",
		BinaryPath: failScript,
		Timeout:    5 * time.Second,
	}
	_, err = failClient.SuggestFix(context.Background(), "AI-001", "prompt injection", "f'{x}'")
	if err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("expected stderr error containing 'not logged in', got %v", err)
	}

	sleepScript := filepath.Join(dir, "mock_sleep.sh")
	if err := os.WriteFile(sleepScript, []byte("#!/bin/sh\nsleep 2\n"), 0755); err != nil {
		t.Fatalf("write sleepScript: %v", err)
	}

	timeoutClient := &CLIAgentClient{
		Type:       "codex-cli",
		BinaryPath: sleepScript,
		Timeout:    100 * time.Millisecond,
	}
	_, err = timeoutClient.SuggestFix(context.Background(), "AI-001", "prompt injection", "f'{x}'")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

type fakeProvider struct {
	responses []string
	calls     int
}

func (f *fakeProvider) SuggestFix(_ context.Context, _, _, _ string) (string, error) {
	idx := f.calls
	f.calls++
	if idx >= len(f.responses) {
		return "", errors.New("no more responses")
	}
	return f.responses[idx], nil
}

func (f *fakeProvider) AnalyzeCode(_ context.Context, _, _ string) ([]model.Diagnostic, error) {
	return nil, nil
}

func TestAnalyzeCodeParsesJSONAndRespectsIgnore(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]string{
						"role":    "assistant",
						"content": "```json\n[{\"line\":2,\"severity\":\"ERROR\",\"rule_id\":\"AI-SSRF-001\",\"message\":\"Unvalidated URL in requests.get\"},{\"line\":4,\"severity\":\"WARN\",\"rule_id\":\"AI-AUTH-001\",\"message\":\"Should be ignored\"}]\n```",
					},
				},
			},
		})
	}))
	defer srv.Close()

	client := NewOpenAICompatClient(Config{
		ProviderType: "openai_compat",
		BaseURL:      srv.URL + "/v1",
	})

	code := "import requests\nresp = requests.get(user_url)\n# sentinel-ignore\ntoken = 'abc'\n"
	diags, err := client.AnalyzeCode(context.Background(), "app.py", code)
	if err != nil {
		t.Fatalf("AnalyzeCode failed: %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic (line 4 suppressed), got %d: %+v", len(diags), diags)
	}
	if diags[0].RuleID != "AI-SSRF-001" || diags[0].Range.Start.Line != 1 {
		t.Errorf("unexpected diagnostic: %+v", diags[0])
	}
}

func TestGenerateAndVerifyFix(t *testing.T) {
	p := &fakeProvider{
		responses: []string{
			"def broken(:",
			"def fixed():\n    return 42",
		},
	}

	attempts := 0
	got, err := GenerateAndVerifyFix(context.Background(), p, "ML-001", "leakage", "bad()", func(s string) error {
		attempts++
		if strings.Contains(s, "broken") {
			return errors.New("syntax error")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("GenerateAndVerifyFix failed: %v", err)
	}
	if attempts != 2 || p.calls != 2 {
		t.Errorf("expected 2 attempts, got attempts=%d calls=%d", attempts, p.calls)
	}
	if !strings.Contains(got, "return 42") {
		t.Errorf("unexpected fix result: %q", got)
	}
}

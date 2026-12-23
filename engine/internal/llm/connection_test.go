package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestHostedFailureMessages(t *testing.T) {
	for status, hint := range map[int]string{401: "API key", 403: "permission", 404: "model ID", 429: "quota", 503: "availability"} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer fake-token" || r.URL.Path != "/v1/chat/completions" {
					t.Error("incorrect auth or route")
				}
				http.Error(w, "fake-token private server detail", status)
			}))
			defer srv.Close()
			client := NewOpenAICompatClient(Config{BaseURL: srv.URL + "/v1", APIKey: "fake-token"})
			_, err := client.AnalyzeCode(context.Background(), "sample.py", "pass")
			if err == nil || !strings.Contains(err.Error(), hint) || strings.Contains(err.Error(), "fake-token") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestMissingCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, spec := range supportedCLIs {
		_, err := (&CLIAgentClient{Type: spec.providerType}).runPrompt(context.Background(), "test")
		if err == nil || !strings.Contains(err.Error(), "cannot find "+spec.binary) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestOllamaLocalIntegration(t *testing.T) {
	model := os.Getenv("WATCHTOWER_TEST_OLLAMA_MODEL")
	if model == "" {
		t.Skip("requires local Ollama")
	}
	c := NewOpenAICompatClient(Config{Model: model})
	_, err := c.AnalyzeCode(context.Background(), "example.py", "print(42)")
	if err != nil {
		t.Fatal(err)
	}
}

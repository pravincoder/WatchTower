package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

// OpenAICompatClient talks to any OpenAI-compatible /chat/completions endpoint
// (Ollama, LM Studio, vLLM, OpenAI, OpenRouter, Groq).
type OpenAICompatClient struct {
	BaseURL    string
	Model      string
	APIKey     string
	HTTPClient *http.Client
}

// NewOpenAICompatClient creates an OpenAICompatClient with per-request deadlines.
func NewOpenAICompatClient(cfg Config) *OpenAICompatClient {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	model := cfg.Model
	if model == "" {
		model = DefaultModel
	}
	return &OpenAICompatClient{
		BaseURL: baseURL,
		Model:   model,
		APIKey:  cfg.APIKey,
		HTTPClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionRequest struct {
	ResponseFormat json.RawMessage `json:"response_format,omitempty"`
	Temperature    *float64        `json:"temperature,omitempty"`
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// SuggestFix requests a fixed code snippet from the configured chat completions API.
func (c *OpenAICompatClient) SuggestFix(ctx context.Context, ruleID, message, snippet string) (string, error) {
	raw, err := c.chatComplete(
		ctx,
		90*time.Second,
		"You are a senior Python security engineer. Return ONLY the fixed code snippet with no markdown fences and no explanation.",
		buildFixPrompt(ruleID, message, snippet), false,
	)
	if err != nil {
		return "", err
	}
	return stripCodeFences(raw), nil
}

// AnalyzeCode performs a dynamic AI security and ML hygiene audit on a Python file.
func (c *OpenAICompatClient) AnalyzeCode(ctx context.Context, filePath, code string) ([]model.Diagnostic, error) {
	raw, err := c.chatComplete(
		ctx,
		120*time.Second,
		"You are a senior Python security auditor. Return ONLY valid JSON arrays matching the requested schema.",
		buildAnalysisPrompt(filePath, code), false,
	)
	if err != nil {
		return nil, err
	}
	return parseAnalysisFindings(raw, filePath, code)
}

func (c *OpenAICompatClient) chatComplete(ctx context.Context, timeout time.Duration, systemPrompt, userPrompt string, review bool) (string, error) {
	u, err := url.Parse(strings.TrimRight(c.BaseURL, "/"))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid provider URL. Enter an HTTP or HTTPS base URL without credentials or query parameters")
	}
	switch u.Hostname() {
	case "api.openai.com", "api.groq.com", "openrouter.ai":
		if strings.TrimSpace(c.APIKey) == "" {
			return "", fmt.Errorf("%s needs an API key. Use Configure AI or set SENTINEL_AI_API_KEY before starting VS Code", u.Host)
		}
	}
	if localOllama(u) {
		if u.Hostname() == "localhost" {
			u.Host = "127.0.0.1:11434"
		}
		if err := ensureOllama(ctx, u.Host); err != nil {
			return "", err
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload := chatCompletionRequest{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	if review && localOllama(u) {
		payload.Temperature = new(float64)
		payload.ResponseFormat = json.RawMessage(`{"type":"json_schema","json_schema":{"name":"review","schema":{"type":"array","maxItems":5,"items":{"type":"object","properties":{"line":{"type":"integer"},"message":{"type":"string"}},"required":["line","message"],"additionalProperties":false}}}}`)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal chat request: %w", err)
	}

	endpoint := u.String() + "/chat/completions"
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", connectionError(err, u.Host)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", statusError(resp.StatusCode, u, c.Model, respBytes)
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("%s did not return chat JSON. Check the API base URL, including /v1", u.Host)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("%s reported an API error. Check the selected model and account access", u.Host)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("empty response. Choose a chat model that supports text output")
	}

	return parsed.Choices[0].Message.Content, nil
}

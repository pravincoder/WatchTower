package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

// NewOpenAICompatClient creates an OpenAICompatClient with a 20s timeout.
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
			Timeout: 60 * time.Second,
		},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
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
		30*time.Second,
		"You are a senior Python security engineer. Return ONLY the fixed code snippet with no markdown fences and no explanation.",
		buildFixPrompt(ruleID, message, snippet),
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
		60*time.Second,
		"You are a senior Python security auditor. Return ONLY valid JSON arrays matching the requested schema.",
		buildAnalysisPrompt(filePath, code),
	)
	if err != nil {
		return nil, err
	}
	return parseAnalysisFindings(raw, filePath, code)
}

func (c *OpenAICompatClient) chatComplete(ctx context.Context, timeout time.Duration, systemPrompt, userPrompt string) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload := chatCompletionRequest{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.1,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal chat request: %w", err)
	}

	endpoint := strings.TrimRight(c.BaseURL, "/") + "/chat/completions"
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
		return "", fmt.Errorf("request to %s failed: %w", endpoint, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("API returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("API error: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("API returned no choices")
	}

	return parsed.Choices[0].Message.Content, nil
}

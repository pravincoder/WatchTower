package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

const (
	DefaultBaseURL = "http://localhost:11434/v1"
	DefaultModel   = "qwen2.5-coder:7b"
)

// Config configures the AI fix provider.
type Config struct {
	ProviderType string // "auto", "openai_compat", "claude-cli", "codex-cli", "gemini-cli"
	BaseURL      string // e.g. "http://localhost:11434/v1"
	Model        string // e.g. "qwen2.5-coder:7b"
	APIKey       string // optional; omitted for local servers
}

// Provider suggests a fixed Python code snippet for a diagnostic finding
// and can perform dynamic AI security/hygiene analysis on a file.
type Provider interface {
	SuggestFix(ctx context.Context, ruleID, message, snippet string) (string, error)
	AnalyzeCode(ctx context.Context, filePath, code string) ([]model.Diagnostic, error)
}

// NewProvider returns a Provider based on cfg, auto-detecting installed CLI agents
// when ProviderType is "auto" or empty and falling back to OpenAICompatClient.
func NewProvider(cfg Config) Provider {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}

	switch cfg.ProviderType {
	case "", "auto":
		if clis := DetectInstalledCLIs(); len(clis) > 0 {
			return &CLIAgentClient{
				Type:    clis[0],
				Timeout: 45 * time.Second,
			}
		}
		return NewOpenAICompatClient(cfg)
	case "claude-cli", "codex-cli", "gemini-cli":
		return &CLIAgentClient{
			Type:    cfg.ProviderType,
			Timeout: 45 * time.Second,
		}
	default:
		return NewOpenAICompatClient(cfg)
	}
}

func buildFixPrompt(ruleID, message, snippet string) string {
	return fmt.Sprintf(
		"Fix the following Python security/hygiene issue.\nRule: %s\nIssue: %s\n\nCode snippet:\n%s\n\nReturn ONLY the fixed Python code snippet with no markdown code fences and no explanation.",
		ruleID, message, snippet,
	)
}

func stripCodeFences(s string) string {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "```") {
		lines = lines[1:]
	}
	if len(lines) >= 1 && strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func buildAnalysisPrompt(filePath, code string) string {
	lines := strings.Split(code, "\n")
	var numbered strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&numbered, "%d: %s\n", i+1, line)
	}
	return fmt.Sprintf(
		"Perform a concise dynamic security, AI hygiene, and ML correctness audit on this Python file (%s).\n"+
			"Focus on logic/dataflow flaws (e.g., SSRF, path traversal, command injection, insecure auth/JWT, unvalidated LLM output execution, subtle ML leakage or race conditions).\n"+
			"Return ONLY a JSON array of at most 5 objects with keys: \"line\" (1-indexed integer), \"severity\" (\"ERROR\" or \"WARN\"), \"rule_id\" (e.g. \"AI-SEC-001\"), \"message\" (plain English: a short problem title, the impact and a specific fix, separated by escaped newlines. Avoid jargon).\n"+
			"If no additional issues exist, return []. No markdown fences or prose.\n\nCode:\n%s",
		filePath, numbered.String(),
	)
}

type aiFinding struct {
	Line     int    `json:"line"`
	Severity string `json:"severity"`
	RuleID   string `json:"rule_id"`
	Message  string `json:"message"`
}

func parseAnalysisFindings(raw, filePath, code string) ([]model.Diagnostic, error) {
	cleaned := stripCodeFences(raw)

	var findings []aiFinding
	if err := json.Unmarshal([]byte(cleaned), &findings); err != nil {
		// Try extracting JSON object wrapper like {"findings": [...]} or {"issues": [...]}
		objStart := strings.IndexByte(cleaned, '{')
		objEnd := strings.LastIndexByte(cleaned, '}')
		arrStart := strings.IndexByte(cleaned, '[')
		arrEnd := strings.LastIndexByte(cleaned, ']')

		parsed := false
		if objStart >= 0 && objEnd > objStart && (arrStart < 0 || objStart < arrStart) {
			var wrapper struct {
				Findings    []aiFinding `json:"findings"`
				Issues      []aiFinding `json:"issues"`
				Diagnostics []aiFinding `json:"diagnostics"`
			}
			if wErr := json.Unmarshal([]byte(cleaned[objStart:objEnd+1]), &wrapper); wErr == nil {
				if len(wrapper.Findings) > 0 {
					findings = wrapper.Findings
				} else if len(wrapper.Issues) > 0 {
					findings = wrapper.Issues
				} else {
					findings = wrapper.Diagnostics
				}
				parsed = true
			}
		}
		if !parsed && arrStart >= 0 && arrEnd > arrStart {
			if aErr := json.Unmarshal([]byte(cleaned[arrStart:arrEnd+1]), &findings); aErr == nil {
				parsed = true
			}
		}
		if !parsed {
			return nil, fmt.Errorf("parse AI analysis JSON: %w", err)
		}
	}

	lines := strings.Split(code, "\n")
	out := make([]model.Diagnostic, 0, len(findings))
	for _, f := range findings {
		if f.Line < 1 || f.Line > len(lines) || strings.TrimSpace(f.Message) == "" {
			continue
		}
		lineIdx := uint32(f.Line - 1)
		lineText := lines[lineIdx]
		if strings.Contains(lineText, "# sentinel-ignore") ||
			(lineIdx > 0 && strings.Contains(lines[lineIdx-1], "# sentinel-ignore")) {
			continue
		}

		sev := model.SeverityWarn
		if strings.EqualFold(f.Severity, "ERROR") || strings.EqualFold(f.Severity, "CRITICAL") {
			sev = model.SeverityError
		}
		ruleID := strings.TrimSpace(f.RuleID)
		if ruleID == "" {
			ruleID = "AI-DEEP"
		}

		startCol := uint32(len(lineText) - len(strings.TrimLeft(lineText, " \t")))
		endCol := uint32(len(lineText))
		if endCol < startCol {
			endCol = startCol
		}

		out = append(out, model.Diagnostic{
			RuleID:   ruleID,
			Category: model.CategorySecurity,
			Severity: sev,
			FilePath: filePath,
			Range: model.Range{
				Start: model.Position{Line: lineIdx, Column: startCol},
				End:   model.Position{Line: lineIdx, Column: endCol},
			},
			Message:     "[AI Audit] " + strings.TrimSpace(f.Message),
			CodeSnippet: strings.TrimSpace(lineText),
		})
	}
	return out, nil
}

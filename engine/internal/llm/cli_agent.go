package llm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
)

type cliSpec struct {
	providerType string
	binary       string
}

var supportedCLIs = []cliSpec{
	{providerType: "claude-cli", binary: "claude"},
	{providerType: "codex-cli", binary: "codex"},
	{providerType: "gemini-cli", binary: "gemini"},
}

// DetectInstalledCLIs returns the provider types for any installed headless CLI
// agents found on PATH in priority order: claude-cli, codex-cli, gemini-cli.
func DetectInstalledCLIs() []string {
	var found []string
	for _, spec := range supportedCLIs {
		if _, err := exec.LookPath(spec.binary); err == nil {
			found = append(found, spec.providerType)
		}
	}
	return found
}

// CLIAgentClient invokes a local coding CLI agent in headless single-shot mode.
type CLIAgentClient struct {
	Type       string
	BinaryPath string // optional override for testing
	Timeout    time.Duration
}

// SuggestFix runs the configured CLI agent with separate stdout/stderr buffers
// and never passes permission-bypass flags.
func (c *CLIAgentClient) SuggestFix(ctx context.Context, ruleID, message, snippet string) (string, error) {
	raw, err := c.runPrompt(ctx, buildFixPrompt(ruleID, message, snippet))
	if err != nil {
		return "", err
	}
	return stripCodeFences(raw), nil
}

// AnalyzeCode runs the configured CLI agent to perform a dynamic AI audit on a Python file.
func (c *CLIAgentClient) AnalyzeCode(ctx context.Context, filePath, code string) ([]model.Diagnostic, error) {
	raw, err := c.runPrompt(ctx, buildAnalysisPrompt(filePath, code))
	if err != nil {
		return nil, err
	}
	return parseAnalysisFindings(raw, filePath, code)
}

func (c *CLIAgentClient) runPrompt(ctx context.Context, prompt string) (string, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	bin, args, err := c.commandArgs(prompt)
	if err != nil {
		return "", err
	}

	cmd := exec.CommandContext(runCtx, bin, args...)
	if c.Type == "codex-cli" {
		cmd.Stdin = strings.NewReader(prompt)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		name := strings.TrimSuffix(c.Type, "-cli")
		detail := strings.ToLower(stderr.String())
		switch {
		case runCtx.Err() == context.DeadlineExceeded:
			return "", fmt.Errorf("%s timed out after %s. Check the connection or try a smaller file", name, timeout)
		case errors.Is(err, exec.ErrNotFound):
			return "", fmt.Errorf("Watchtower cannot find %s. Install the %s CLI, then restart the analysis engine. If installed, check its location with 'which %s' in Terminal", name, name, name)
		case strings.Contains(detail, "not logged in"), strings.Contains(detail, "authenticat"), strings.Contains(detail, "login"), strings.Contains(detail, "401"), strings.Contains(detail, "api key"):
			return "", fmt.Errorf("%s is not logged in or its credentials expired. Run '%s' in Terminal and sign in, then retry", name, name)
		case strings.Contains(detail, "quota"), strings.Contains(detail, "429"), strings.Contains(detail, "rate limit"):
			return "", fmt.Errorf("%s usage limit reached. Check your plan or retry later", name)
		case strings.Contains(detail, "network"), strings.Contains(detail, "connect"):
			return "", fmt.Errorf("%s could not reach its service. Check your network and retry", name)
		case strings.Contains(detail, "node:"):
			return "", fmt.Errorf("%s could not start Node.js. Check your Node installation and restart the engine", name)
		}
		return "", fmt.Errorf("%s failed (%v). Run '%s' in Terminal to check installation and sign-in", name, err, name)
	}

	return stdout.String(), nil
}

func (c *CLIAgentClient) commandArgs(prompt string) (string, []string, error) {
	bin := c.BinaryPath
	switch c.Type {
	case "claude-cli":
		if bin == "" {
			bin = "claude"
		}
		return bin, []string{"-p", prompt}, nil
	case "codex-cli":
		if bin == "" {
			bin = "codex"
		}
		return bin, []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only", "-"}, nil
	case "gemini-cli":
		if bin == "" {
			bin = "gemini"
		}
		return bin, []string{"-p", prompt}, nil
	default:
		return "", nil, fmt.Errorf("unsupported CLI provider %q", c.Type)
	}
}

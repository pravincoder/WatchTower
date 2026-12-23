package llm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func localOllama(u *url.URL) bool {
	return u.Scheme == "http" && u.Port() == "11434" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

// Only launch the installed desktop app for the standard local Ollama port.
// Wait for the listener before posting, so a slow launch never repeats a prompt.
func ensureOllama(ctx context.Context, host string) error {
	ready := func() bool {
		conn, err := (&net.Dialer{Timeout: 500 * time.Millisecond}).DialContext(ctx, "tcp", host)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	}
	if ready() {
		return nil
	}
	if runtime.GOOS == "darwin" && ctx.Err() == nil {
		launch, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if exec.CommandContext(launch, "/usr/bin/open", "-g", "-j", "-a", "/Applications/Ollama.app").Run() == nil {
			for !ready() {
				select {
				case <-launch.Done():
					return fmt.Errorf("Ollama did not start within 15 seconds. Open Ollama and check that its server is listening on port 11434")
				case <-time.After(250 * time.Millisecond):
				}
			}
			return nil
		}
	}
	return fmt.Errorf("Ollama is offline. Open the Ollama app or run 'ollama serve', then retry")
}

func connectionError(err error, host string) error {
	var dns *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%s took too long to respond. Try a smaller model or a shorter file", host)
	case errors.As(err, &dns):
		return fmt.Errorf("cannot resolve %s. Check the API address and network connection", host)
	case strings.Contains(err.Error(), "x509"):
		return fmt.Errorf("could not verify the TLS certificate for %s. Check the endpoint and certificate", host)
	default:
		return fmt.Errorf("cannot connect to %s. Check that the server is running and the API address and port are correct", host)
	}
}

func statusError(status int, u *url.URL, model string, body []byte) error {
	switch status {
	case 401, 403:
		return fmt.Errorf("%s rejected access (HTTP %d). Check your API key and permission to use %s", u.Host, status, model)
	case 404:
		if localOllama(u) {
			return fmt.Errorf("Ollama could not find %q. Choose an installed model in Configure AI or download it in Ollama", model)
		}
		return fmt.Errorf("%s returned 404. Check the API base URL and model ID %q", u.Host, model)
	case 429:
		return fmt.Errorf("%s rate limit or quota reached. Check your usage or retry later", u.Host)
	case 400, 422:
		return fmt.Errorf("%s rejected the request (HTTP %d). Check model %q, chat support and input length", u.Host, status, model)
	case 413:
		return fmt.Errorf("file too large for %s. Try a smaller file", u.Host)
	}
	if localOllama(u) && strings.Contains(strings.ToLower(string(body)), "memory") {
		return fmt.Errorf("Ollama could not load %q with available memory. Select a smaller model", model)
	}
	return fmt.Errorf("%s returned HTTP %d. Check provider availability and retry", u.Host, status)
}

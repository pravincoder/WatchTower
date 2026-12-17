package llm

import (
	"context"
	"fmt"
)

const maxFixAttempts = 3

// GenerateAndVerifyFix runs up to 3 attempts against p, feeding any previous
// verification failure back into the next prompt until verify(candidate) returns nil.
func GenerateAndVerifyFix(
	ctx context.Context,
	p Provider,
	ruleID, message, original string,
	verify func(string) error,
) (string, error) {
	if p == nil {
		return "", fmt.Errorf("nil AI provider")
	}

	currentSnippet := original
	currentMessage := message
	var lastErr error

	for attempt := 1; attempt <= maxFixAttempts; attempt++ {
		candidate, err := p.SuggestFix(ctx, ruleID, currentMessage, currentSnippet)
		if err != nil {
			lastErr = err
			continue
		}

		if verify == nil {
			return candidate, nil
		}

		if err := verify(candidate); err == nil {
			return candidate, nil
		} else {
			lastErr = err
			currentSnippet = candidate
			currentMessage = fmt.Sprintf(
				"%s\nPrevious attempt failed verification (%v). Fix the syntax/logic error and return valid Python only.",
				message, err,
			)
		}
	}

	return "", fmt.Errorf("failed to generate verified fix after %d attempts: %w", maxFixAttempts, lastErr)
}

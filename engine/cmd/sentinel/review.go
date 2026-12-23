package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/pravincoder/sentinel-vscode/engine/internal/llm"
	"github.com/pravincoder/sentinel-vscode/engine/internal/review"
)

func runReview(ai bool) int {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	var result any
	var err error
	if ai {
		var req struct {
			Provider, BaseURL, APIKey, Model, Patch string
			Lines                                   []int
		}
		if json.NewDecoder(io.LimitReader(os.Stdin, 256<<10)).Decode(&req) != nil {
			fmt.Fprintln(os.Stderr, "Invalid review request")
			return 1
		}
		allowed := map[int]bool{}
		for _, line := range req.Lines {
			allowed[line] = true
		}
		cfg := llm.Config{ProviderType: req.Provider, BaseURL: req.BaseURL, Model: req.Model, APIKey: req.APIKey}
		result, err = llm.ReviewPatch(ctx, cfg, req.Patch, allowed)
	} else {
		result, err = review.Run(ctx)
	}
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

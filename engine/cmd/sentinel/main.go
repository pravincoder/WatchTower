package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/pravincoder/sentinel-vscode/engine/internal/lsp"
	"github.com/pravincoder/sentinel-vscode/engine/internal/model"
	"github.com/pravincoder/sentinel-vscode/engine/internal/rules"
	"github.com/pravincoder/sentinel-vscode/engine/internal/walker"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printUsage()
		return 2
	}

	switch args[0] {
	case "review", "review-ai":
		return runReview(args[0] == "review-ai")
	case "scan":
		return runScan(args[1:])
	case "serve":
		return runServe()
	default:
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage:")
	fmt.Fprintln(os.Stderr, "  sentinel scan --path <dir> [--format json|text]")
	fmt.Fprintln(os.Stderr, "  sentinel serve")
	fmt.Fprintln(os.Stderr, "  sentinel review  (run from a Git root)")
}

func runServe() int {
	log.SetOutput(os.Stderr)
	engine := rules.NewDefaultEngine()
	srv := lsp.NewServer(os.Stdin, os.Stdout, engine)
	if err := srv.Run(); err != nil {
		log.Printf("sentinel LSP server exited with error: %v", err)
		return 1
	}
	return 0
}

func runScan(args []string) int {
	scanCmd := flag.NewFlagSet("scan", flag.ContinueOnError)
	mode := scanCmd.String("environment", "development", "development or production")
	pathFlag := scanCmd.String("path", ".", "Directory or workspace path to scan")
	formatFlag := scanCmd.String("format", "json", "Output format: json or text")

	if err := scanCmd.Parse(args); err != nil {
		return 2
	}

	if *formatFlag != "json" && *formatFlag != "text" {
		fmt.Fprintf(os.Stderr, "Unsupported format %q: must be json or text\n", *formatFlag)
		return 2
	}

	files, err := walker.WalkSourceFiles(*pathFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error walking path %q: %v\n", *pathFlag, err)
		return 2
	}

	if *mode != "development" && *mode != "production" {
		fmt.Fprintln(os.Stderr, "Choose development or production")
		return 2
	}
	eng := rules.NewEnvironmentEngine(*mode)
	diags, err := eng.ScanFiles(files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error scanning files: %v\n", err)
		return 2
	}

	switch *formatFlag {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(diags); err != nil {
			fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
			return 2
		}
	case "text":
		for _, d := range diags {
			fmt.Printf("%s:%d:%d [%s] %s: %s\n",
				d.FilePath,
				d.Range.Start.Line+1,
				d.Range.Start.Column+1,
				d.Severity,
				d.RuleID,
				d.Message,
			)
		}
	}

	for _, d := range diags {
		if d.Severity == model.SeverityCritical || d.Severity == model.SeverityError {
			return 1
		}
	}
	return 0
}

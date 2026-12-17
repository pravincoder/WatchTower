package model

// Severity represents the severity level of a diagnostic finding.
type Severity string

const (
	SeverityCritical Severity = "CRITICAL"
	SeverityError    Severity = "ERROR"
	SeverityWarn     Severity = "WARN"
	SeverityInfo     Severity = "INFO"
)

// Category represents the domain category of a diagnostic finding.
type Category string

const (
	CategorySecurity  Category = "SECURITY"
	CategoryAIHygiene Category = "AI_HYGIENE"
	CategoryMLLeak    Category = "ML_LEAK"
	CategoryStyle     Category = "STYLE"
)

// Position represents a 0-indexed line and column coordinate compatible with VS Code LSP.
type Position struct {
	Line   uint32 `json:"line"`
	Column uint32 `json:"column"`
}

// Range represents a start and end Position span in a source file.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Diagnostic represents a single static analysis finding.
type Diagnostic struct {
	RuleID      string   `json:"rule_id"`
	Category    Category `json:"category"`
	Severity    Severity `json:"severity"`
	FilePath    string   `json:"file_path"`
	Range       Range    `json:"range"`
	Message     string   `json:"message"`
	CodeSnippet string   `json:"code_snippet"`
}

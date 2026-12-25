package model

// Audit represents a pass with checked IDs or a list of findings in source order.
type Audit struct {
	Pass       bool
	CheckedIDs []string
	Findings   []AuditFinding
}

// AuditFinding records the parsed fields and the trimmed original line.
type AuditFinding struct {
	ID           string
	Quote        string
	Explanation  string
	Untestable   bool
	OriginalLine string
}

// AuditFindingIdentity identifies a finding independently of its explanation.
type AuditFindingIdentity struct {
	ID         string
	Quote      string
	Untestable bool
}

// MissingAuditExplanationError carries the identities of all submitted findings in source order.
type MissingAuditExplanationError struct {
	Findings []AuditFindingIdentity
}

func (*MissingAuditExplanationError) Error() string {
	return "audit finding is missing an explanation"
}

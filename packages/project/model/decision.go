package model

// DecisionScope describes whether a choice explicitly links to requirements.
type DecisionScope string

const (
	DecisionScoped   DecisionScope = "scoped"
	DecisionUnscoped DecisionScope = "unscoped"
)

// DecisionEntry is one choice from a module's inline Decisions or its archive.
type DecisionEntry struct {
	Text        string // Choice text without the attribution and @spec marker.
	IDs         []string
	Scope       DecisionScope
	Origin      string // Originating change slug, when known.
	Path        string // Originating archive path, when available.
	Provenance  string // Originating change's Provenance section, when available.
	Retained    bool   // The current module Decisions contains the choice.
	RemovedBy   string // Retiring change slug, when known.
	RemovedPath string // Retiring archive path, when available.
}

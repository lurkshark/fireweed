package project

import (
	"github.com/lurkshark/fireweed/packages/project/internal/fixture"
	"github.com/lurkshark/fireweed/packages/project/internal/history"
	"github.com/lurkshark/fireweed/packages/project/internal/queue"
	"github.com/lurkshark/fireweed/packages/project/model"
)

type Snapshot = model.Snapshot
type Module = model.Module
type Change = model.Change
type SpecHistoryEntry = model.SpecHistoryEntry
type ConditionalCase = model.ConditionalCase
type StaleSpec = model.StaleSpec
type Diagnostic = model.Diagnostic
type AgentProfile = model.AgentProfile
type PromptTransport = model.PromptTransport

const (
	PromptStdin  = model.PromptStdin
	PromptInline = model.PromptInline
	PromptFile   = model.PromptFile
	PromptBoth   = model.PromptBoth
	PromptNone   = model.PromptNone
)

func Load(root string) (Snapshot, error) { return fixture.Load(root) }

func LoadAt(root, revision string) (Snapshot, error) { return fixture.LoadAt(root, revision) }

func CheckCompatibility(config map[string]any) error { return fixture.CheckCompatibility(config) }

// ResolveAgentCommand selects an agent command and reports audit inheritance.
func ResolveAgentCommand(config map[string]any, role, alias string) (command any, usesWorkerDefault bool, err error) {
	return fixture.ResolveAgentCommand(config, role, alias)
}

// ResolveAgentProfile selects an agent and reports its prompt transport.
func ResolveAgentProfile(config map[string]any, role, alias string) (AgentProfile, error) {
	return fixture.ResolveAgentProfile(config, role, alias)
}

func ValidateGraph(modules []Module) error { return fixture.ValidateGraph(modules) }

func NewChange(root, module, slug string) (string, error) {
	return fixture.NewChange(root, module, slug)
}

func Queue(root string) ([]Change, error) { return queue.Queue(root) }

func Project(root, through string) (Snapshot, error) { return queue.Project(root, through) }

func Stamp(root, change string) error { return queue.Stamp(root, change) }

func StampMissing(root, change string) error { return queue.StampMissing(root, change) }

func StaleSpecs(root, change string) ([]StaleSpec, error) { return queue.StaleSpecs(root, change) }

func Check(root string) []Diagnostic { return queue.Check(root) }

// ConditionalCases lists obligations through a pending change selected as in Project.
// An empty through selects the applied project. When implementation is true,
// cases that require the selected pending change are also due.
func ConditionalCases(root, through string, implementation bool) ([]ConditionalCase, error) {
	return queue.ConditionalCases(root, through, implementation)
}

func SpecHistory(root, module, id string) ([]SpecHistoryEntry, error) {
	return history.SpecHistory(root, module, id)
}

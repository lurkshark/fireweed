package project

import (
	"github.com/lurkshark/fireweed/packages/project/internal/buildcache"
	"github.com/lurkshark/fireweed/packages/project/internal/fixture"
	"github.com/lurkshark/fireweed/packages/project/internal/history"
	"github.com/lurkshark/fireweed/packages/project/internal/queue"
	"github.com/lurkshark/fireweed/packages/project/model"
)

type Snapshot = model.Snapshot
type Module = model.Module
type Change = model.Change
type SpecHistoryEntry = model.SpecHistoryEntry
type DecisionEntry = model.DecisionEntry
type DecisionScope = model.DecisionScope
type ConditionalCase = model.ConditionalCase
type StaleSpec = model.StaleSpec
type Diagnostic = model.Diagnostic
type AgentProfile = model.AgentProfile
type PromptTransport = model.PromptTransport
type HostPolicy = model.HostPolicy
type HostRole = model.HostRole
type AuditDelivery = model.AuditDelivery
type BuildPolicy = model.BuildPolicy
type BuildCachePolicy = model.BuildCachePolicy
type BuildCacheEntry = model.BuildCacheEntry

const (
	PromptStdin  = model.PromptStdin
	PromptInline = model.PromptInline
	PromptFile   = model.PromptFile
	PromptBoth   = model.PromptBoth
	PromptNone   = model.PromptNone

	AuditDisabled = model.AuditDisabled
	AuditCommand  = model.AuditCommand
	AuditToolFree = model.AuditToolFree
	AuditTrusted  = model.AuditTrusted

	DecisionScoped   = model.DecisionScoped
	DecisionUnscoped = model.DecisionUnscoped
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

// ResolveHostPolicy resolves delegation roles and audit delivery from the approved configuration.
func ResolveHostPolicy(config map[string]any) (HostPolicy, error) {
	return fixture.ResolveHostPolicy(config)
}

// ResolveBuildPolicy reads the optional build settings from project configuration.
func ResolveBuildPolicy(config map[string]any) (BuildPolicy, error) {
	return buildcache.ResolveBuildPolicy(config)
}

// AcquireBuildCache returns the cache environment assignment and a function
// that releases this acquisition. Call release when the caller is done using it.
func AcquireBuildCache(root string, policy BuildCachePolicy) (env map[string]string, release func() error, err error) {
	return buildcache.AcquireBuildCache(root, policy)
}

// BuildCacheUsage reports the repository's owned build cache entries.
func BuildCacheUsage(root string) ([]BuildCacheEntry, error) {
	return buildcache.BuildCacheUsage(root)
}

// PlanBuildCacheCleanup previews inactive owned entries eligible for cleanup.
func PlanBuildCacheCleanup(root string) ([]BuildCacheEntry, error) {
	return buildcache.PlanBuildCacheCleanup(root)
}

// CleanBuildCache rechecks the requested keys and reports entries it removed.
func CleanBuildCache(root string, keys []string) ([]BuildCacheEntry, error) {
	return buildcache.CleanBuildCache(root, keys)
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

// Decisions returns a module's retained and historical choices. An empty id or
// origin leaves that selector unrestricted. ID lookups also include unscoped choices.
func Decisions(root, module, id, origin string) ([]DecisionEntry, error) {
	return history.Decisions(root, module, id, origin)
}

package model

// HostPolicy describes the roles available to a caller that selects delegation.
type HostPolicy struct {
	Enabled       bool
	Worker        HostRole
	Auditor       HostRole
	AuditDelivery AuditDelivery
}

// HostRole identifies a role by its configured alias and any required selections.
// An empty model or effort leaves that selection to the host.
type HostRole struct {
	Alias  string
	Model  string
	Effort string
}

// AuditDelivery describes how the audit proceeds under delegation.
type AuditDelivery string

const (
	AuditDisabled AuditDelivery = "disabled"
	AuditCommand  AuditDelivery = "command"
	AuditToolFree AuditDelivery = "tool-free"
	AuditTrusted  AuditDelivery = "trusted"
)

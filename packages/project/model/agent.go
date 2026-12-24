package model

// AgentProfile holds the selected alias, command and prompt transport for a role.
type AgentProfile struct {
	Alias             string
	Command           any
	UsesWorkerDefault bool
	Transport         PromptTransport
}

// PromptTransport describes how the selected agent receives its prompt.
type PromptTransport string

const (
	PromptStdin  PromptTransport = "stdin"
	PromptInline PromptTransport = "inline"
	PromptFile   PromptTransport = "file"
	PromptBoth   PromptTransport = "both"
	PromptNone   PromptTransport = "none"
)

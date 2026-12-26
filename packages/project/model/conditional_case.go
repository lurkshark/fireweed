package model

// ConditionalCase records an exact JUnit testcase and its prerequisite change.
type ConditionalCase struct {
	Change    string // Declaring change slug.
	Module    string
	ID        string
	Classname string
	Name      string
	Requires  string // Prerequisite change slug.
	Reason    string
	Due       bool
}

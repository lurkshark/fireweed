package model

import "time"

type Repository struct {
	Root      string
	CommonDir string
	Head      string
	Branch    string
}

type Change struct {
	Path    string
	OldPath string
	Status  string
}

type Request struct {
	// Args is the complete argv. Args[0] names the executable and is resolved
	// through PATH when it contains no slash. Run never prepends git.
	Args []string
	Dir  string
	Env  map[string]string
	// UnsetEnv names variables to omit from the child environment, even if set in Env.
	UnsetEnv []string
	Input    []byte
	Timeout  time.Duration
}

type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

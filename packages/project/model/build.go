package model

// BuildPolicy holds optional settings for project build processes.
type BuildPolicy struct {
	Tools []string
	Env   map[string]*string // A nil value removes the named environment variable.
	Cache *BuildCachePolicy  // Nil when managed caching is disabled.
}

// BuildCachePolicy identifies a repository-owned cache and its environment variable.
type BuildCachePolicy struct {
	Key          string
	Variable     string
	MinFreeBytes uint64
}

// BuildCacheEntry describes one owned cache entry.
type BuildCacheEntry struct {
	Key    string
	Path   string // Absolute directory supplied to build processes.
	Bytes  int64  // Total bytes of cached files.
	Active bool
}

package buildcache

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/project/internal/source"
	"github.com/lurkshark/fireweed/packages/project/model"
)

var (
	cacheKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	toolName = regexp.MustCompile(`^[A-Za-z0-9_.+-]+$`)
	envName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func validKey(key string) bool {
	return cacheKey.MatchString(key) && key != "." && key != ".."
}

func validVariable(name string) bool {
	return envName.MatchString(name) && name != "FIREWEED_BIN"
}

func settingError(setting, message string) error {
	return source.FileError("C01", setting, fmt.Errorf("%s", message))
}

func ResolveBuildPolicy(config map[string]any) (model.BuildPolicy, error) {
	var policy model.BuildPolicy
	raw, present := config["build"]
	if !present {
		return policy, nil
	}
	build, ok := raw.(map[string]any)
	if !ok {
		return policy, settingError("build", "must be a mapping")
	}
	for field := range build {
		switch field {
		case "tools", "env", "cache":
		default:
			return policy, settingError("build", "supports only tools, env and cache")
		}
	}
	var err error
	if raw, present := build["tools"]; present {
		policy.Tools, err = resolveTools(raw)
		if err != nil {
			return model.BuildPolicy{}, err
		}
	}
	if raw, present := build["env"]; present {
		policy.Env, err = resolveEnv(raw)
		if err != nil {
			return model.BuildPolicy{}, err
		}
	}
	if raw, present := build["cache"]; present {
		cache, err := resolveCache(raw)
		if err != nil {
			return model.BuildPolicy{}, err
		}
		if _, exists := policy.Env[cache.Variable]; exists {
			return model.BuildPolicy{}, settingError("build.env", "conflicts with build.cache.variable")
		}
		policy.Cache = &cache
	}
	return policy, nil
}

func resolveTools(raw any) ([]string, error) {
	invalid := settingError("build.tools", "must be a list of executable names without paths")
	var tools []string
	switch entries := raw.(type) {
	case []string:
		tools = slices.Clone(entries)
	case []any:
		tools = make([]string, 0, len(entries))
		for _, entry := range entries {
			tool, ok := entry.(string)
			if !ok {
				return nil, invalid
			}
			tools = append(tools, tool)
		}
	default:
		return nil, invalid
	}
	for _, tool := range tools {
		if !toolName.MatchString(tool) || tool == "." || tool == ".." {
			return nil, invalid
		}
	}
	return tools, nil
}

func resolveEnv(raw any) (map[string]*string, error) {
	entries, ok := raw.(map[string]any)
	if !ok {
		return nil, settingError("build.env", "must be a mapping")
	}
	env := make(map[string]*string, len(entries))
	for name, value := range entries {
		text, isString := value.(string)
		if !validVariable(name) || (value != nil && (!isString || strings.ContainsRune(text, 0))) {
			return nil, settingError("build.env", "requires valid, unreserved variable names with strings or null")
		}
		if isString {
			env[name] = &text
		} else {
			env[name] = nil
		}
	}
	return env, nil
}

func resolveCache(raw any) (model.BuildCachePolicy, error) {
	var cache model.BuildCachePolicy
	fields, ok := raw.(map[string]any)
	if !ok {
		return cache, settingError("build.cache", "must be a mapping")
	}
	for field := range fields {
		switch field {
		case "key", "variable", "min_free_bytes":
		default:
			return cache, settingError("build.cache", "supports only key, variable and min_free_bytes")
		}
	}
	cache.Key, _ = fields["key"].(string)
	if !validKey(cache.Key) {
		return cache, settingError("build.cache.key", "must be a single safe directory name")
	}
	cache.Variable, _ = fields["variable"].(string)
	if !validVariable(cache.Variable) {
		return cache, settingError("build.cache.variable", "must be a valid, unreserved environment variable name")
	}
	if raw, present := fields["min_free_bytes"]; present {
		switch value := raw.(type) {
		case int:
			cache.MinFreeBytes, ok = uint64(value), value >= 0
		case int64:
			cache.MinFreeBytes, ok = uint64(value), value >= 0
		case uint:
			cache.MinFreeBytes = uint64(value)
		case uint64:
			cache.MinFreeBytes = value
		default:
			ok = false
		}
		if !ok {
			return cache, settingError("build.cache.min_free_bytes", "must be a nonnegative integer")
		}
	}
	return cache, nil
}

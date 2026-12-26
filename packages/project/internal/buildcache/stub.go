package buildcache

import (
	"errors"

	"github.com/lurkshark/fireweed/packages/project/model"
)

var errUnimplemented = errors.New("project build cache is unimplemented")

func ResolveBuildPolicy(map[string]any) (model.BuildPolicy, error) {
	return model.BuildPolicy{}, errUnimplemented
}

func AcquireBuildCache(string, model.BuildCachePolicy) (map[string]string, func() error, error) {
	return nil, nil, errUnimplemented
}

func BuildCacheUsage(string) ([]model.BuildCacheEntry, error) {
	return nil, errUnimplemented
}

func PlanBuildCacheCleanup(string) ([]model.BuildCacheEntry, error) {
	return nil, errUnimplemented
}

func CleanBuildCache(string, []string) ([]model.BuildCacheEntry, error) {
	return nil, errUnimplemented
}

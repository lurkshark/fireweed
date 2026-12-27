package entry

import (
	"fmt"
	"strings"

	"github.com/lurkshark/fireweed/packages/project"
)

type cacheRow struct {
	Key    string `json:"key"`
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	Active bool   `json:"active"`
}

func (c command) cacheCommand(root string) response {
	snapshot, err := project.Load(root)
	if err != nil {
		return configFailure(err)
	}
	policy, err := project.ResolveBuildPolicy(snapshot.Config)
	if err != nil {
		return configFailure(err)
	}

	var entries []project.BuildCacheEntry
	heading, empty := "Build cache usage", "No owned build caches."
	switch {
	case c.arg(0) == "":
		entries, err = project.BuildCacheUsage(root)
	case c.has("--dry-run"):
		entries, err = project.PlanBuildCacheCleanup(root)
		heading, empty = "Build cache cleanup plan (dry run)", "No inactive owned build caches to remove."
	default:
		entries, err = cleanBuildCache(root)
		heading, empty = "Removed build caches", "No build caches removed."
	}
	if err != nil {
		return operationFailure(err, "Correct the reported cache issue and retry.")
	}

	data := struct {
		Enabled bool       `json:"enabled"`
		Entries []cacheRow `json:"entries"`
	}{policy.Cache != nil, make([]cacheRow, 0, len(entries))}
	var plain strings.Builder
	if !data.Enabled {
		fmt.Fprintln(&plain, "Managed build caching is disabled in fireweed.yaml.")
	}
	fmt.Fprintln(&plain, heading)
	if len(entries) == 0 {
		fmt.Fprintln(&plain, empty)
	}
	for _, entry := range entries {
		data.Entries = append(data.Entries, cacheRow(entry))
		activity := "inactive"
		if entry.Active {
			activity = "active"
		}
		fmt.Fprintf(&plain, "%s  %q  %d bytes  %s\n", entry.Key, entry.Path, entry.Bytes, activity)
	}
	return output(plain.String(), data)
}

func cleanBuildCache(root string) ([]project.BuildCacheEntry, error) {
	plan, err := project.PlanBuildCacheCleanup(root)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(plan))
	for _, entry := range plan {
		keys = append(keys, entry.Key)
	}
	return project.CleanBuildCache(root, keys)
}
